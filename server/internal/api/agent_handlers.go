package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lnsyyj/winter/server/internal/auth"
	"github.com/lnsyyj/winter/server/internal/task"
)

// slogClaimError records queue-operation failures with structured context.
// Kept separate so all agent endpoints log errors consistently.
func slogClaimError(err error) {
	slog.Error("agent task operation failed", "error", err)
}

// Agent pull-mode endpoints (ADR-03/19/36). Agents authenticate with a
// hashed pre-shared token; mTLS (ADR-28) will add a second check later.
// Control plane never executes Ceph commands — it only hands out work orders.

func (s *Server) requireAgent() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		// "Agent " is 6 chars (including the space); slicing [:7] would also
		// consume the first token character and never match.
		if len(h) <= 6 || h[:6] != "Agent " {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "missing Agent token")
			return
		}
		plain := h[6:]
		digest := auth.HashRefreshToken(plain)
		var agentID string
		var revokedAt *time.Time
		var expiresAt time.Time
		err := s.db.Pool.QueryRow(c,
			`select agent_id, revoked_at, expires_at from agent_tokens where token_hash = $1`,
			digest).Scan(&agentID, &revokedAt, &expiresAt)
		if err != nil || revokedAt != nil || !expiresAt.After(time.Now()) {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "Agent token invalid or expired")
			return
		}
		c.Set("agent_id", agentID)
		c.Next()
	}
}

// POST /v1/agent/tasks/claim — pull one task and take a lease.
func (s *Server) agentClaim(c *gin.Context) {
	agentID := c.GetString("agent_id")
	claimed, err := s.queue.Claim(c, agentID, task.DefaultLease)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to claim task")
		return
	}
	if claimed == nil {
		c.JSON(http.StatusOK, gin.H{"task": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"task": gin.H{
		"id":              claimed.ID,
		"type":            claimed.Type,
		"cluster_id":      claimed.ClusterID,
		"params":          string(claimed.Params),
		"attempt_count":   claimed.AttemptCount,
		"idempotency_key": claimed.IdempotencyKey,
	}})
}

type agentFinishReq struct {
	TaskID      string `json:"task_id" binding:"required"`
	Status      string `json:"status" binding:"required"`
	ErrorCode   string `json:"error_code"`
	ErrorReason string `json:"error_reason"`
}

// POST /v1/agent/tasks/:id/renew — heartbeat to extend the lease.
func (s *Server) agentRenew(c *gin.Context) {
	agentID := c.GetString("agent_id")
	ok, err := s.queue.Renew(c, c.Param("id"), agentID, task.DefaultLease)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to renew lease")
		return
	}
	if !ok {
		fail(c, http.StatusConflict, "LEASE_LOST", "lease lost or not owned by this Agent")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "renewed"})
}

// POST /v1/agent/tasks/:id/finish — report terminal result.
func (s *Server) agentFinish(c *gin.Context) {
	agentID := c.GetString("agent_id")
	var req agentFinishReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "task_id and status are required")
		return
	}
	if req.TaskID != c.Param("id") {
		fail(c, http.StatusBadRequest, codeBadRequest, "task_id does not match URL path")
		return
	}
	ok, err := s.queue.Finish(c, req.TaskID, agentID, req.Status, req.ErrorCode, req.ErrorReason)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to report task result")
		return
	}
	if !ok {
		fail(c, http.StatusConflict, "LEASE_LOST", "lease lost or not owned by this Agent")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "finished"})
}
