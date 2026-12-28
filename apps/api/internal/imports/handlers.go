package imports

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/fortune-tech/time-tracker/apps/api/internal/permissions"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ Database *pgxpool.Pool }

const previewPageSize = 20

type mapping struct {
	People   map[string]string `json:"people"`
	Projects map[string]string `json:"projects"`
	Tags     map[string]string `json:"tags"`
}

func (handler Handler) Preview(writer http.ResponseWriter, request *http.Request) {
	organizationID, _, ok := handler.authorize(writer, request, true)
	if !ok {
		return
	}
	rows, hash, ok := readWorkbook(writer, request)
	if !ok {
		return
	}
	page := 1
	if raw := request.FormValue("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > maxImportRows/previewPageSize {
			respondError(writer, 400, "VALIDATION_ERROR", "Page must be between 1 and 500.")
			return
		}
	}
	people := map[string]bool{}
	projects := map[string]bool{}
	var total int64
	tags := map[string]bool{}
	for _, row := range rows {
		people[row.Person] = true
		projects[row.Project] = true
		total += row.DurationSeconds
		for _, name := range sourceTags(row.Tags) {
			tags[name] = true
		}
	}
	personNames := sortedKeys(people)
	projectNames := sortedKeys(projects)
	var duplicate bool
	if err := handler.Database.QueryRow(request.Context(), `SELECT EXISTS(SELECT 1 FROM timesheet_imports WHERE organization_id = $1 AND source = 'QUIDLO' AND file_sha256 = $2)`, organizationID, hash).Scan(&duplicate); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to check the import.")
		return
	}
	respond(writer, 200, map[string]any{"source": "QUIDLO", "rowCount": len(rows), "totalDurationSeconds": total, "people": personNames, "projects": projectNames, "rows": previewRows(rows, page), "page": page, "pageSize": previewPageSize, "duplicate": duplicate, "hasSourceTags": len(tags) > 0, "tags": sortedKeys(tags)})
}

func previewRows(rows []Row, page int) []Row {
	start := (page - 1) * previewPageSize
	if start > len(rows) {
		start = len(rows)
	}
	end := start + previewPageSize
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end]
}

func (handler Handler) Commit(writer http.ResponseWriter, request *http.Request) {
	organizationID, actorID, ok := handler.authorize(writer, request, true)
	if !ok {
		return
	}
	rows, hash, ok := readWorkbook(writer, request)
	if !ok {
		return
	}
	var selected mapping
	if err := json.Unmarshal([]byte(request.FormValue("mapping")), &selected); err != nil {
		respondError(writer, 400, "VALIDATION_ERROR", "Map each person, project and tag before importing.")
		return
	}
	people := make(map[string]uuid.UUID)
	locations := make(map[uuid.UUID]*time.Location)
	projects := make(map[string]uuid.UUID)
	var projectNamesToCreate []string
	for _, row := range rows {
		if _, exists := people[row.Person]; !exists {
			id, err := uuid.Parse(selected.People[row.Person])
			if err != nil || id == uuid.Nil {
				respondError(writer, 400, "VALIDATION_ERROR", "Every source person needs a member mapping.")
				return
			}
			var timezone string
			err = handler.Database.QueryRow(request.Context(), `SELECT u.timezone FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.organization_id = $1 AND m.user_id = $2`, organizationID, id).Scan(&timezone)
			if err != nil {
				respondError(writer, 400, "VALIDATION_ERROR", "A mapped member does not belong to this organization.")
				return
			}
			location, err := time.LoadLocation(timezone)
			if err != nil {
				location = time.UTC
			}
			locations[id] = location
			people[row.Person] = id
		}
		if _, exists := projects[row.Project]; !exists {
			if selected.Projects[row.Project] == "create" {
				if len(row.Project) > 100 {
					respondError(writer, 400, "VALIDATION_ERROR", "Map project names longer than 100 bytes to an existing project.")
					return
				}
				projectNamesToCreate = append(projectNamesToCreate, row.Project)
				projects[row.Project] = uuid.Nil // Resolve inside the import transaction.
				continue
			}
			id, err := uuid.Parse(selected.Projects[row.Project])
			if err != nil || id == uuid.Nil {
				respondError(writer, 400, "VALIDATION_ERROR", "Every source project needs a project mapping.")
				return
			}
			var valid bool
			err = handler.Database.QueryRow(request.Context(), `SELECT EXISTS(SELECT 1 FROM projects WHERE organization_id = $1 AND id = $2)`, organizationID, id).Scan(&valid)
			if err != nil || !valid {
				respondError(writer, 400, "VALIDATION_ERROR", "A mapped project does not belong to this organization.")
				return
			}
			projects[row.Project] = id
		}
	}
	tx, err := handler.Database.Begin(request.Context())
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to start the import.")
		return
	}
	defer tx.Rollback(request.Context())
	// Serialize imports per organization so concurrent workbooks cannot both pass
	// the duplicate checks below.
	if _, err := tx.Exec(request.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('timesheet_import:' || $1::text, 0))`, organizationID.String()); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to start the import.")
		return
	}
	if !lockImportAccess(writer, request, tx, organizationID, actorID) {
		return
	}
	var sameFile bool
	if err := tx.QueryRow(request.Context(), `SELECT EXISTS(SELECT 1 FROM timesheet_imports WHERE organization_id = $1 AND source = 'QUIDLO' AND file_sha256 = $2)`, organizationID, hash).Scan(&sameFile); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to check the import.")
		return
	}
	if sameFile {
		respondError(writer, 409, "IMPORT_ALREADY_EXISTS", "This workbook has already been imported into this organization.")
		return
	}
	createdProjects, err := createImportProjects(request.Context(), tx, organizationID, actorID, projectNamesToCreate, projects)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to create import projects.")
		return
	}
	newRows, err := withoutImportedRows(request.Context(), tx, organizationID, rows, people, projects)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to check the import.")
		return
	}
	skipped := len(rows) - len(newRows)
	if len(newRows) == 0 {
		respondError(writer, 409, "IMPORT_ALREADY_EXISTS", "Every entry in this workbook has already been imported.")
		return
	}
	if skipped > 0 && request.FormValue("duplicates") != "skip" {
		verb := "have"
		if skipped == 1 {
			verb = "has"
		}
		respondError(writer, 409, "DUPLICATE_ENTRIES", fmt.Sprintf("%d of %d entries %s already been imported. Nothing was imported yet.", skipped, len(rows), verb))
		return
	}
	tagIDs, message, err := resolveTags(request.Context(), tx, organizationID, actorID, newRows, selected.Tags)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to save import tags.")
		return
	}
	if message != "" {
		respondError(writer, 422, "INVALID_TAG_MAPPING", message)
		return
	}
	if err := assignImportProjects(request.Context(), tx, organizationID, actorID, newRows, people, projects, createdProjects); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to assign import projects.")
		return
	}
	importID, err := uuid.NewV7()
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
		return
	}
	if _, err := tx.Exec(request.Context(), `INSERT INTO timesheet_imports (id, organization_id, source, file_sha256, imported_by, row_count) VALUES ($1, $2, 'QUIDLO', $3, $4, $5)`, importID, organizationID, hash, actorID, len(newRows)); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
		return
	}
	var total int64
	values := make([][]any, 0, len(newRows))
	var links [][]any
	for i, row := range newRows {
		// Imported work has no clock time, so every entry starts at the member's midnight.
		userID := people[row.Person]
		startedAt, err := time.ParseInLocation("2006-01-02", row.Date, locations[userID])
		if err != nil {
			respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
			return
		}
		entryID, err := uuid.NewV7()
		if err != nil {
			respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
			return
		}
		values = append(values, []any{entryID, organizationID, userID, projects[row.Project], row.Description, "IMPORTED", "STOPPED", startedAt, startedAt.Add(time.Duration(row.DurationSeconds) * time.Second), row.DurationSeconds, importID})
		for _, tagID := range tagIDs[i] {
			links = append(links, []any{entryID, tagID})
		}
		total += row.DurationSeconds
	}
	// COPY keeps large imports to one round trip instead of one per row.
	columns := []string{"id", "organization_id", "user_id", "project_id", "description", "source_type", "status", "started_at", "ended_at", "duration_seconds", "import_id"}
	if _, err := tx.CopyFrom(request.Context(), pgx.Identifier{"time_entries"}, columns, pgx.CopyFromRows(values)); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
		return
	}
	if len(links) > 0 {
		if _, err := tx.CopyFrom(request.Context(), pgx.Identifier{"time_entry_tags"}, []string{"time_entry_id", "tag_id"}, pgx.CopyFromRows(links)); err != nil {
			respondError(writer, 500, "INTERNAL_ERROR", "Unable to save import tags.")
			return
		}
	}
	if err := tx.Commit(request.Context()); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to save the import.")
		return
	}
	respond(writer, 201, map[string]any{"id": importID, "source": "QUIDLO", "rowCount": len(newRows), "skippedCount": skipped, "totalDurationSeconds": total})
}

type entryKey struct {
	UserID, ProjectID uuid.UUID
	Date, Description string
	DurationSeconds   int64
}

// withoutImportedRows drops rows that match an entry already imported into the
// organization. Matching is by count: two identical rows in the workbook against
// one stored entry leaves one new row, because Quidlo can export genuine repeats.
func withoutImportedRows(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, rows []Row, people, projects map[string]uuid.UUID) ([]Row, error) {
	firstDate, lastDate := rows[0].Date, rows[0].Date
	for _, row := range rows {
		firstDate, lastDate = min(firstDate, row.Date), max(lastDate, row.Date)
	}
	stored, err := tx.Query(ctx, `SELECT te.user_id, te.project_id, (te.started_at AT TIME ZONE u.timezone)::date::text, te.description, te.duration_seconds, COUNT(*) FROM time_entries te JOIN users u ON u.id = te.user_id WHERE te.organization_id = $1 AND te.source_type = 'IMPORTED' AND (te.started_at AT TIME ZONE u.timezone)::date BETWEEN $2::text::date AND $3::text::date GROUP BY 1, 2, 3, 4, 5`, organizationID, firstDate, lastDate)
	if err != nil {
		return nil, err
	}
	defer stored.Close()
	remaining := make(map[entryKey]int)
	for stored.Next() {
		var key entryKey
		var count int
		if err := stored.Scan(&key.UserID, &key.ProjectID, &key.Date, &key.Description, &key.DurationSeconds, &count); err != nil {
			return nil, err
		}
		remaining[key] = count
	}
	if err := stored.Err(); err != nil {
		return nil, err
	}
	result := make([]Row, 0, len(rows))
	for _, row := range rows {
		key := entryKey{UserID: people[row.Person], ProjectID: projects[row.Project], Date: row.Date, Description: row.Description, DurationSeconds: row.DurationSeconds}
		if remaining[key] > 0 {
			remaining[key]--
			continue
		}
		result = append(result, row)
	}
	return result, nil
}

func (handler Handler) List(writer http.ResponseWriter, request *http.Request) {
	organizationID, _, ok := handler.authorize(writer, request, false)
	if !ok {
		return
	}
	rows, err := handler.Database.Query(request.Context(), `SELECT id, source, row_count, created_at FROM timesheet_imports WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 50`, organizationID)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to load imports.")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id uuid.UUID
		var source string
		var count int
		var createdAt time.Time
		if err := rows.Scan(&id, &source, &count, &createdAt); err != nil {
			respondError(writer, 500, "INTERNAL_ERROR", "Unable to load imports.")
			return
		}
		items = append(items, map[string]any{"id": id, "source": source, "rowCount": count, "createdAt": createdAt})
	}
	if err := rows.Err(); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to load imports.")
		return
	}
	respond(writer, 200, map[string]any{"items": items})
}

func (handler Handler) Delete(writer http.ResponseWriter, request *http.Request) {
	organizationID, actorID, ok := handler.authorize(writer, request, true)
	if !ok {
		return
	}
	importID, err := uuid.Parse(request.PathValue("importID"))
	if err != nil || importID == uuid.Nil {
		respondError(writer, 400, "VALIDATION_ERROR", "Import identifier is invalid.")
		return
	}
	tx, err := handler.Database.Begin(request.Context())
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to remove the import.")
		return
	}
	defer tx.Rollback(request.Context())
	if !lockImportAccess(writer, request, tx, organizationID, actorID) {
		return
	}
	command, err := tx.Exec(request.Context(), `DELETE FROM timesheet_imports WHERE id = $1 AND organization_id = $2`, importID, organizationID)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to remove the import.")
		return
	}
	if command.RowsAffected() == 0 {
		respondError(writer, 404, "IMPORT_NOT_FOUND", "Import not found.")
		return
	}
	if err := tx.Commit(request.Context()); err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to remove the import.")
		return
	}
	respond(writer, 200, map[string]any{"deleted": true})
}

func lockImportAccess(writer http.ResponseWriter, request *http.Request, tx pgx.Tx, organizationID, actorID uuid.UUID) bool {
	allowed, err := permissions.LockOperationalRole(request.Context(), tx, organizationID, actorID)
	if err != nil {
		respondError(writer, 500, "INTERNAL_ERROR", "Unable to verify import access.")
		return false
	}
	if !allowed {
		respondError(writer, 403, "FORBIDDEN", "Only an organization admin or manager can import timesheets.")
	}
	return allowed
}

func (handler Handler) authorize(writer http.ResponseWriter, request *http.Request, write bool) (uuid.UUID, uuid.UUID, bool) {
	organizationID, err := uuid.Parse(request.PathValue("organizationID"))
	if err != nil || organizationID == uuid.Nil {
		respondError(writer, 400, "VALIDATION_ERROR", "Organization identifier is invalid.")
		return uuid.Nil, uuid.Nil, false
	}
	var actorID uuid.UUID
	var ok bool
	if write {
		actorID, ok = auth.AuthenticatedUserID(writer, request, handler.Database)
	} else {
		actorID, ok = auth.AuthenticatedUserIDForRead(writer, request, handler.Database)
	}
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	var role string
	if err := handler.Database.QueryRow(request.Context(), `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, organizationID, actorID).Scan(&role); err != nil || !permissions.CanManageOperations(role) {
		respondError(writer, 403, "FORBIDDEN", "Only an organization admin or manager can import timesheets.")
		return uuid.Nil, uuid.Nil, false
	}
	return organizationID, actorID, true
}

func readWorkbook(writer http.ResponseWriter, request *http.Request) ([]Row, string, bool) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxWorkbookBytes+(1<<20))
	if err := request.ParseMultipartForm(1 << 20); err != nil {
		respondError(writer, 400, "VALIDATION_ERROR", "Upload a supported XLSX workbook of at most 5 MB.")
		return nil, "", false
	}
	file, header, err := request.FormFile("file")
	if err != nil {
		respondError(writer, 400, "VALIDATION_ERROR", "Select a supported XLSX workbook.")
		return nil, "", false
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".xlsx") {
		respondError(writer, 400, "VALIDATION_ERROR", "Select an XLSX file.")
		return nil, "", false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxWorkbookBytes+1))
	if err != nil || len(data) > maxWorkbookBytes {
		respondError(writer, 400, "VALIDATION_ERROR", "Workbook exceeds 5 MB.")
		return nil, "", false
	}
	rows, err := ParseQuidloXLSX(data)
	if err != nil {
		respondError(writer, 400, "VALIDATION_ERROR", err.Error())
		return nil, "", false
	}
	sum := sha256.Sum256(data)
	return rows, hex.EncodeToString(sum[:]), true
}

func sortedKeys(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func respond(writer http.ResponseWriter, status int, data any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{"data": data, "error": nil, "meta": map[string]any{}})
}

func respondError(writer http.ResponseWriter, status int, code, message string) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{"data": nil, "error": map[string]string{"code": code, "message": message}, "meta": map[string]any{}})
}
