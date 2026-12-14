// Package api 的集群管理端点：列表（可按 capability/health 过滤）与新建（异步工单）。
// 纳管单位是 cluster（ADR-27/ADR-35）；Server 只存元数据与派单，不碰 cephadm。
package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// clusterListItem 是集群列表接口返回的单条记录。
// 字段含义：ID/FSID/AZID 为 UUID 字符串（可空者用 omitempty）；Capability 为纳管能力
//
//	（managed/limited）；Health 与 CephVersion 为最近一次同步的快照（可空）；
//	DriftState 为状态对账结果；CreatedAt/LastSyncAt 为创建与最后同步时间
//	（LastSyncAt 为指针，NULL 时前端可区分「从未同步」）。
type clusterListItem struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	FSID        string     `json:"fsid,omitempty"`
	AZID        string     `json:"az_id,omitempty"`
	Capability  string     `json:"capability"`
	CephVersion string     `json:"ceph_version,omitempty"`
	Health      string     `json:"health,omitempty"`
	DriftState  string     `json:"drift_state"`
	CreatedAt   time.Time  `json:"created_at"`
	LastSyncAt  *time.Time `json:"last_sync_at"`
}

// createClusterReq 是新建集群请求体。
// 字段：Name 必填且 <=128 字符；Capability 可空（默认 "managed"，仅允许 managed/limited）；
//
//	FSID 与 AZID 可空但若提供必须是合法 UUID；Params 为附加参数（透传给 cluster.create 任务）。
//
// 副作用：无——纯请求体结构。
type createClusterReq struct {
	Name       string         `json:"name" binding:"required"`
	FSID       string         `json:"fsid"`
	Capability string         `json:"capability"`
	AZID       string         `json:"az_id"`
	Params     map[string]any `json:"params"`
}

// listClusters 处理 GET /v1/clusters：分页返回集群列表，可按 capability/health 过滤。
//
// 参数：c —— gin 上下文；query 参数 page/size（分页）、capability、health（过滤）。
// 返回值：无——写 JSON {items,total,page,size}。
//
// 关键实现：
//   - 用 buildFilter 生成**动态** WHERE 子句（而非 `($1=” or col=$1)`），
//     这样提供过滤条件时查询规划器能走索引；用户值仍通过 $N 参数绑定，不进 SQL 文本。
//   - 先 count 再分页查询；limit/offset 占位符从 len(args)+1 开始编号，避免与过滤参数冲突。
//   - items 初始化为空切片而非 nil，保证空列表 JSON 输出 [] 而非 null（前端 .map 需要）。
//
// 副作用：两次只读查询，不修改数据。
// 注意事项：错误详情只进日志（slogError），客户端只拿到通用 500 消息。
func (s *Server) listClusters(c *gin.Context) {
	p := s.parsePagination(c)
	capability := c.Query("capability")
	health := c.Query("health")

	// Dynamic predicates instead of `($1='' or col=$1)` so the planner can use
	// indexes when a filter is supplied. Values remain parameterized.
	where, args := buildFilter([]filterValue{
		{column: "capability", value: capability},
		{column: "health", value: health},
	})

	var total int
	if err := s.db.Pool.QueryRow(c,
		`select count(*) from clusters `+where, args...).Scan(&total); err != nil {
		slogError("failed to count clusters", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query clusters")
		return
	}

	limitArg := "$" + strconv.Itoa(len(args)+1)
	offsetArg := "$" + strconv.Itoa(len(args)+2)
	rows, err := s.db.Pool.Query(c, `
		select id::text, name, coalesce(fsid, ''), coalesce(az_id::text, ''), capability,
		       coalesce(ceph_version, ''), coalesce(health, ''), drift_state,
		       created_at, last_sync_at
		  from clusters `+where+`
		 order by created_at desc
		 limit `+limitArg+` offset `+offsetArg,
		append(args, p.Size, p.Offset)...)
	if err != nil {
		slogError("failed to query clusters", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query clusters")
		return
	}
	defer rows.Close()

	items := make([]clusterListItem, 0)
	for rows.Next() {
		var it clusterListItem
		var lastSync pgtype.Timestamptz
		if err := rows.Scan(&it.ID, &it.Name, &it.FSID, &it.AZID, &it.Capability,
			&it.CephVersion, &it.Health, &it.DriftState, &it.CreatedAt, &lastSync); err != nil {
			slogError("failed to scan cluster row", err)
			fail(c, http.StatusInternalServerError, codeInternal, "failed to query clusters")
			return
		}
		it.LastSyncAt = timestamptzPtr(lastSync)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		slogError("failed to iterate cluster rows", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query clusters")
		return
	}
	c.JSON(http.StatusOK, pageResult(items, total, p))
}

// createCluster 处理 POST /v1/clusters：新建集群是一张**异步工单**，不在这里同步建集群。
// 真正的 bootstrap 由 Agent 消费 cluster.create 任务完成（ADR-35：Server 不碰 cephadm）。
//
// 参数：c —— gin 上下文，JSON 请求体为 createClusterReq。返回值：无——写响应。
//
// 校验顺序（失败即 400）：name 必填且 <=128 字符；capability 默认 "managed"，
//
//	仅允许 managed/limited；az_id 与 fsid 若提供必须是合法 UUID。
//
// 流程：把 name/capability/(fsid)/(az_id) 合并进 Params，调用 submitTask 提交
//
//	"cluster.create" 任务；成功返回 202 {task_id,status}，幂等命中时响应头带
//	Idempotency-Replayed: true。
//
// 关键副作用：通过 submitTask 写 tasks 表一行（由审计中间件同步写 intent/result）。
// 注意事项：返回 202（Accepted）而非 200/201——表示工单已受理、执行尚未完成；
//
//	前端必须以 task_id 轮询状态，不能假设集群已就绪。
func (s *Server) createCluster(c *gin.Context) {
	var req createClusterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "name is required")
		return
	}
	if len(req.Name) > 128 {
		fail(c, http.StatusBadRequest, codeBadRequest, "name exceeds 128 characters")
		return
	}
	if req.Capability == "" {
		req.Capability = "managed"
	}
	if req.Capability != "managed" && req.Capability != "limited" {
		fail(c, http.StatusBadRequest, codeBadRequest, "capability must be managed or limited")
		return
	}
	if req.AZID != "" {
		if _, err := uuid.Parse(req.AZID); err != nil {
			fail(c, http.StatusBadRequest, codeBadRequest, "az_id is not a valid UUID")
			return
		}
	}
	if req.FSID != "" {
		if _, err := uuid.Parse(req.FSID); err != nil {
			fail(c, http.StatusBadRequest, codeBadRequest, "fsid is not a valid UUID")
			return
		}
	}

	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	params["name"] = req.Name
	params["capability"] = req.Capability
	if req.FSID != "" {
		params["fsid"] = req.FSID
	}
	if req.AZID != "" {
		params["az_id"] = req.AZID
	}

	id, status, replayed, err := s.submitTask(c, createTaskReq{
		Type:   "cluster.create",
		Params: params,
	})
	if err != nil {
		taskSubmitError(c, err)
		return
	}
	if replayed {
		c.Header("Idempotency-Replayed", "true")
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id, "status": status})
}
