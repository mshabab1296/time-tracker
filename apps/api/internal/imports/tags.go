package imports

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func sourceTags(cell string) []string {
	var names []string
	for _, part := range strings.FieldsFunc(cell, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		if name := strings.TrimSpace(part); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// Resolve only the rows that survived duplicate detection. Creation, audit
// records and entry links all roll back if any mapping fails.
func resolveTags(ctx context.Context, tx pgx.Tx, org, actor uuid.UUID, rows []Row, choices map[string]string) ([][]uuid.UUID, string, error) {
	resolved := make(map[string]uuid.UUID)
	existing := make(map[uuid.UUID]bool)
	result := make([][]uuid.UUID, len(rows))
	for i, row := range rows {
		for _, name := range sourceTags(row.Tags) {
			choice := choices[name]
			if choice == "ignore" {
				continue
			}
			id, ok := resolved[name]
			if !ok {
				var err error
				if choice == "create" {
					if len(name) > 100 {
						return nil, "This tag name is too long to create. Select an existing tag or ignore it.", nil
					}
					id, err = createImportTag(ctx, tx, org, actor, name)
					if err != nil {
						return nil, "", err
					}
				} else {
					id, err = uuid.Parse(choice)
					if err != nil || id == uuid.Nil {
						return nil, fmt.Sprintf("Choose a mapping for tag %q.", name), nil
					}
					existing[id] = true
				}
				resolved[name] = id
			}
			if !slices.Contains(result[i], id) {
				result[i] = append(result[i], id)
				if len(result[i]) > 50 {
					return nil, fmt.Sprintf("Row %d exceeds the limit of 50 tags per entry.", row.SourceRow), nil
				}
			}
		}
	}
	if len(existing) > 0 {
		ids := make([]uuid.UUID, 0, len(existing))
		for id := range existing {
			ids = append(ids, id)
		}
		var count int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT id FROM tags WHERE organization_id=$1 AND id=ANY($2) FOR KEY SHARE) AS selected`, org, ids).Scan(&count)
		if err != nil {
			return nil, "", err
		}
		if count != len(ids) {
			return nil, "A selected tag does not belong to this workspace.", nil
		}
	}
	return result, "", nil
}

func createImportTag(ctx context.Context, tx pgx.Tx, org, actor uuid.UUID, name string) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	inserted, err := tx.Exec(ctx, `INSERT INTO tags (id, organization_id, name) VALUES ($1,$2,$3)
		ON CONFLICT (organization_id, lower(name)) DO NOTHING`, id, org, name)
	if err != nil {
		return uuid.Nil, err
	}
	if inserted.RowsAffected() == 0 {
		err = tx.QueryRow(ctx, `SELECT id FROM tags WHERE organization_id=$1 AND lower(name)=lower($2) FOR KEY SHARE`, org, name).Scan(&id)
		return id, err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id)
		VALUES ($1,$2,$3,'TAG_CREATED','TAG',$4)`, auditID, org, actor, id)
	return id, err
}
