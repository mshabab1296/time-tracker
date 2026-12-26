package imports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Resolve names before duplicate detection. A project created since preview
// can be reused, but must not receive any new access grants.
func createImportProjects(ctx context.Context, tx pgx.Tx, org, actor uuid.UUID, names []string, projects map[string]uuid.UUID) (map[uuid.UUID]bool, error) {
	created := make(map[uuid.UUID]bool)
	// Preserve the first spelling in the workbook for case variants.
	for _, name := range names {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		result, err := tx.Exec(ctx, `INSERT INTO projects (id, organization_id, name) VALUES ($1,$2,$3)
            ON CONFLICT (organization_id, lower(name)) DO NOTHING`, id, org, name)
		if err != nil {
			return nil, err
		}
		if result.RowsAffected() == 0 {
			err = tx.QueryRow(ctx, `SELECT id FROM projects WHERE organization_id=$1 AND lower(name)=lower($2) FOR KEY SHARE`, org, name).Scan(&id)
			if err != nil {
				return nil, err
			}
		} else {
			auditID, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id)
                VALUES ($1,$2,$3,'PROJECT_CREATED','PROJECT',$4)`, auditID, org, actor, id); err != nil {
				return nil, err
			}
			created[id] = true
		}
		projects[name] = id
	}
	return created, nil
}

func assignImportProjects(ctx context.Context, tx pgx.Tx, org, actor uuid.UUID, rows []Row, people, projects map[string]uuid.UUID, created map[uuid.UUID]bool) error {
	if len(created) == 0 {
		return nil
	}
	type assignment struct{ project, user uuid.UUID }
	seen := make(map[assignment]bool)
	var ids, projectIDs, users, audits []uuid.UUID
	for _, row := range rows {
		pair := assignment{projects[row.Project], people[row.Person]}
		if !created[pair.project] || seen[pair] {
			continue
		}
		seen[pair] = true
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		auditID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		ids = append(ids, id)
		projectIDs = append(projectIDs, pair.project)
		users = append(users, pair.user)
		audits = append(audits, auditID)
	}
	// Admins already have access to every project.
	_, err := tx.Exec(ctx, `WITH pairs AS (
        SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::uuid[], $4::uuid[]) AS p(id, project_id, user_id, audit_id)
    ), assigned AS (
        INSERT INTO project_assignments (id, project_id, user_id)
        SELECT p.id, p.project_id, p.user_id FROM pairs p
        JOIN memberships m ON m.user_id=p.user_id AND m.organization_id=$5 AND m.role='MEMBER'
        RETURNING id, project_id
    )
    INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id)
    SELECT p.audit_id, $5, $6, 'PROJECT_ASSIGNED', 'PROJECT', a.project_id
    FROM assigned a JOIN pairs p ON p.id=a.id`, ids, projectIDs, users, audits, org, actor)
	return err
}
