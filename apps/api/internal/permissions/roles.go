package permissions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CanManageOperations grants operational privileges, not organization administration.
func CanManageOperations(role string) bool {
	return role == "ADMIN" || role == "MANAGER"
}

// LockOperationalRole checks current permission and holds a shared membership lock
// until the write commits or rolls back, serializing with role changes.
func LockOperationalRole(ctx context.Context, tx pgx.Tx, organizationID, actorID uuid.UUID) (bool, error) {
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2 FOR SHARE`, organizationID, actorID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && CanManageOperations(role), err
}
