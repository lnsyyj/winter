// Package task 实现 ADR-36「任务表即队列」的服务端语义，以及任务元数据规则。
// 队列的唯一真相是 PG tasks 表；本包不引入任何 MQ 依赖。
package task

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// IdempotencyKey 按《API 与数据模型设计》§4 生成幂等键：
// sha256(cluster_id + 0x00 + type + 0x00 + canonical(params)) 的十六进制串。
//
// 参数：
//   - clusterID：目标集群 UUID 字符串；无集群的任务传空串。
//   - taskType：任务类型（如 "cluster.create"），参与哈希，不同类型即使参数相同也不冲突。
//   - params：任务参数，任意可 JSON 序列化的值；序列化失败时按 "null" 处理。
//
// 返回值：64 字符的十六进制 SHA-256 摘要；相同输入永远得到相同键（确定性）。
//
// 关键设计：
//   - encoding/json 对 map 的 key 排序，因此同一组参数无论提交顺序、
//     无论来自 Web 还是内部调用，都得到同一份 canonical JSON——这是幂等成立的前提。
//   - 字段间写入 0 字节分隔，避免 ("ab","c") 与 ("a","bc") 拼出相同串的歧义。
//
// 副作用：无——纯函数，不写库、不改 params。
// 注意事项：调用方应把此键与 tasks.idempotency_key 的唯一约束配合，
//
//	才能在重复提交时命中同一行而非创建两条任务；本函数只生成键，不做去重。
func IdempotencyKey(clusterID, taskType string, params any) string {
	canonical, err := json.Marshal(params)
	if err != nil {
		canonical = []byte("null")
	}
	h := sha256.New()
	_, _ = h.Write([]byte(clusterID))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(taskType))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(canonical)
	return hex.EncodeToString(h.Sum(nil))
}
