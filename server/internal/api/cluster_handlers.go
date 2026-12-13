package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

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

type createClusterReq struct {
	Name       string         `json:"name" binding:"required"`
	FSID       string         `json:"fsid"`
	Capability string         `json:"capability"`
	AZID       string         `json:"az_id"`
	Params     map[string]any `json:"params"`
}

// GET /v1/clusters —— 纳管单位是 cluster（ADR-27/ADR-35），列表按 capability/health 筛选。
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

// POST /v1/clusters —— 新建集群是一张异步工单，不在这里同步建集群。
// 真正的 bootstrap 由 Agent 消费 cluster.create 任务完成（ADR-35：Server 不碰 cephadm）。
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
