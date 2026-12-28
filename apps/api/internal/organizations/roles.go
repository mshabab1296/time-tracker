package organizations

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MemberRoleHandler struct{ Database *pgxpool.Pool }

func (handler MemberRoleHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	organizationID, actorID, ok := requireAdmin(writer, request, handler.Database)
	if !ok {
		return
	}
	memberID, ok := pathUUID(writer, request, "userID")
	if !ok {
		return
	}
	var input struct {
		Role string `json:"role"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	if input.Role != "MANAGER" && input.Role != "MEMBER" {
		respondError(writer, http.StatusBadRequest, "VALIDATION_ERROR", "Only MEMBER and MANAGER roles are supported.")
		return
	}
	ctx := request.Context()
	tx, err := handler.Database.Begin(ctx)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to change member role.")
		return
	}
	defer tx.Rollback(ctx)
	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2 FOR UPDATE`, organizationID, memberID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(writer, http.StatusNotFound, "MEMBER_NOT_FOUND", "Member not found.")
		return
	}
	if err == nil && role == "ADMIN" {
		respondError(writer, http.StatusBadRequest, "VALIDATION_ERROR", "An administrator's role cannot be changed.")
		return
	}
	if err == nil && role == "MANAGER" && input.Role == "MEMBER" {
		// Use the same user-level advisory lock as timer and manual-entry writes.
		// The membership row is already locked, so privileged writes finish first.
		_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, memberID.String())
		var unassignedTimer bool
		if err == nil {
			err = tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM time_entries te WHERE te.organization_id=$1 AND te.user_id=$2
				AND te.status IN ('RUNNING','PAUSED')
				AND NOT EXISTS (SELECT 1 FROM project_assignments pa WHERE pa.project_id=te.project_id AND pa.user_id=te.user_id)
			)`, organizationID, memberID).Scan(&unassignedTimer)
		}
		if err == nil && unassignedTimer {
			respondError(writer, http.StatusConflict, "ROLE_CHANGE_HAS_ACTIVE_TIMER", "Stop the manager's active timer on an unassigned project before changing their role to Member.")
			return
		}
	}
	if err == nil && role != input.Role {
		action := "MEMBER_PROMOTED"
		if input.Role == "MEMBER" {
			action = "MEMBER_DEMOTED"
		}
		var auditID uuid.UUID
		auditID, err = uuid.NewV7()
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE memberships SET role = $3, updated_at = CURRENT_TIMESTAMP WHERE organization_id = $1 AND user_id = $2`, organizationID, memberID, input.Role)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id, metadata) VALUES ($1, $2, $3, $4, 'USER', $5, jsonb_build_object('role', jsonb_build_object('before', $6::text, 'after', $7::text)))`, auditID, organizationID, actorID, action, memberID, role, input.Role)
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to change member role.")
		return
	}
	respond(writer, http.StatusOK, map[string]any{"id": memberID, "role": input.Role})
}
