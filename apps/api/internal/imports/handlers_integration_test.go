package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/fortune-tech/time-tracker/apps/api/internal/reporting"
	"github.com/fortune-tech/time-tracker/apps/api/internal/timetracking"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuidloImportPreviewReportsAndRemoval(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	memberA, memberB := uuid.New(), uuid.New()
	defer pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1,$2)`, memberA, memberB)
	organizationID, userID, projectID, sessionID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM timesheet_imports WHERE organization_id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE organization_id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tags WHERE organization_id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM sessions WHERE user_id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM projects WHERE organization_id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM memberships WHERE organization_id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, organizationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	}()
	rawSession, csrf := "import-session-"+userID.String(), "import-csrf-"+userID.String()
	statements := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, email, password_hash, name, timezone, email_verified_at) VALUES ($1, $2, 'unused', 'Import tester', 'Asia/Kolkata', now())`, []any{userID, "import-" + userID.String() + "@example.com"}},
		{`INSERT INTO organizations (id, name, timezone) VALUES ($1, 'Import test', 'UTC')`, []any{organizationID}},
		{`INSERT INTO memberships (id, organization_id, user_id, role) VALUES ($1,$2,$3,'ADMIN')`, []any{uuid.New(), organizationID, userID}},
		{`INSERT INTO projects (id, organization_id, name) VALUES ($1,$2,'Mapped project')`, []any{projectID, organizationID}},
		{`INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`, []any{sessionID, userID, auth.HashActionToken(rawSession), auth.HashActionToken(csrf), time.Now().Add(time.Hour)}},
	}
	for _, statement := range statements {
		if _, err := pool.Exec(context.Background(), statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	header := []string{"month", "date", "person", "duration", "tasks", "project", "tags"}
	var sheet strings.Builder
	sheet.WriteString(`<worksheet><sheetData><row r="1">`)
	for i, name := range header {
		sheet.WriteString(`<c r="` + string(rune('A'+i)) + `1" t="inlineStr"><is><t>` + name + `</t></is></c>`)
	}
	sheet.WriteString(`</row><row r="2"><c r="A2" t="inlineStr"><is><t>whole period</t></is></c><c r="D2"><v>1.93</v></c></row>`)
	sheet.WriteString(`<row r="3"><c r="B3" t="inlineStr"><is><t>2026-12-01</t></is></c><c r="C3" t="inlineStr"><is><t>Source person</t></is></c><c r="D3"><v>1.93</v></c><c r="E3" t="inlineStr"><is><t>Investigating</t></is></c><c r="F3" t="inlineStr"><is><t>Source project</t></is></c></row></sheetData></worksheet>`)
	file := workbook(t, sheet.String())
	mappingJSON, _ := json.Marshal(mapping{People: map[string]string{"Source person": userID.String()}, Projects: map[string]string{"Source project": projectID.String()}})
	duplicates := ""
	call := func(action func(http.ResponseWriter, *http.Request), method, path string, multipartFile bool) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		var contentType string
		if multipartFile {
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "sample.xlsx")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(file); err != nil {
				t.Fatal(err)
			}
			if err := writer.WriteField("mapping", string(mappingJSON)); err != nil {
				t.Fatal(err)
			}
			if err := writer.WriteField("duplicates", duplicates); err != nil {
				t.Fatal(err)
			}
			contentType = writer.FormDataContentType()
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
		}
		request := httptest.NewRequest(method, path, &body)
		request.AddCookie(&http.Cookie{Name: "timetracker_session", Value: rawSession})
		if method != http.MethodGet {
			request.Header.Set("X-CSRF-Token", csrf)
		}
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		request.SetPathValue("organizationID", organizationID.String())
		recorder := httptest.NewRecorder()
		action(recorder, request)
		return recorder
	}
	importer := Handler{Database: pool}
	base := "/api/v1/organizations/" + organizationID.String() + "/timesheet-imports"
	preview := call(importer.Preview, http.MethodPost, base+"/preview", true)
	if preview.Code != 200 || !bytes.Contains(preview.Body.Bytes(), []byte(`"rowCount":1`)) {
		t.Fatalf("preview %d %s", preview.Code, preview.Body.String())
	}
	created := call(importer.Commit, http.MethodPost, base, true)
	if created.Code != 201 {
		t.Fatalf("import %d %s", created.Code, created.Body.String())
	}
	if duplicate := call(importer.Commit, http.MethodPost, base, true); duplicate.Code != 409 {
		t.Fatalf("duplicate %d %s", duplicate.Code, duplicate.Body.String())
	}
	// The same work in a different file must not be stored twice. A repeated row
	// beyond the stored count is new work.
	original := file
	row3 := sheet.String()[strings.Index(sheet.String(), `<row r="3">`):strings.Index(sheet.String(), `</sheetData>`)]
	file = workbook(t, strings.Replace(sheet.String(), `<worksheet>`, `<worksheet><!-- exported again -->`, 1))
	if again := call(importer.Commit, http.MethodPost, base, true); again.Code != 409 || !strings.Contains(again.Body.String(), "IMPORT_ALREADY_EXISTS") {
		t.Fatalf("re-exported workbook %d %s", again.Code, again.Body.String())
	}
	file = workbook(t, strings.Replace(sheet.String(), `</sheetData>`, strings.ReplaceAll(row3, `3"`, `4"`)+`</sheetData>`, 1))
	if overlap := call(importer.Commit, http.MethodPost, base, true); overlap.Code != 409 || !strings.Contains(overlap.Body.String(), "DUPLICATE_ENTRIES") || !strings.Contains(overlap.Body.String(), "1 of 2 entries has already") {
		t.Fatalf("overlapping workbook %d %s", overlap.Code, overlap.Body.String())
	}
	duplicates = "skip"
	extra := call(importer.Commit, http.MethodPost, base, true)
	if extra.Code != 201 || !strings.Contains(extra.Body.String(), `"rowCount":1`) || !strings.Contains(extra.Body.String(), `"skippedCount":1`) {
		t.Fatalf("skip duplicates %d %s", extra.Code, extra.Body.String())
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM timesheet_imports WHERE organization_id = $1 AND id <> (SELECT id FROM timesheet_imports WHERE organization_id = $1 ORDER BY created_at LIMIT 1)`, organizationID); err != nil {
		t.Fatal(err)
	}
	file, duplicates = original, ""
	var createdBody struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	var entryID uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM time_entries WHERE import_id = $1`, createdBody.Data.ID).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if createdBody.Data.ID.Version() != 7 || entryID.Version() != 7 {
		t.Fatalf("primary keys must be UUIDv7: import=%s entry=%s", createdBody.Data.ID, entryID)
	}
	times := timetracking.Handler{Database: pool}
	day := call(times.TodayEntries, http.MethodGet, "/api/v1/time-entries/today?organizationId="+organizationID.String()+"&date=2026-12-01", false)
	if day.Code != 200 || !bytes.Contains(day.Body.Bytes(), []byte(`"sourceType":"IMPORTED"`)) {
		t.Fatalf("day %d %s", day.Code, day.Body.String())
	}
	listed := call(times.ListCompleted, http.MethodGet, "/api/v1/time-entries?organizationId="+organizationID.String()+"&date=2026-12-01", false)
	if listed.Code != 200 || !bytes.Contains(listed.Body.Bytes(), []byte(`"total":1`)) {
		t.Fatalf("entries %d %s", listed.Code, listed.Body.String())
	}
	if !bytes.Contains(listed.Body.Bytes(), []byte(`"startedAt":null`)) || !bytes.Contains(listed.Body.Bytes(), []byte(`"entryDate":"2026-12-01"`)) {
		t.Fatalf("import must be date only: %s", listed.Body.String())
	}
	week := call(times.WeekSummary, http.MethodGet, "/api/v1/time-entries/week-summary?organizationId="+organizationID.String()+"&date=2026-12-01", false)
	if week.Code != 200 || !bytes.Contains(week.Body.Bytes(), []byte(`"durationSeconds":6960`)) {
		t.Fatalf("week %d %s", week.Code, week.Body.String())
	}
	report := reporting.Handler{Database: pool}
	detailed := call(report.Entries, http.MethodGet, "/api/v1/reports/entries?organizationId="+organizationID.String()+"&startDate=2026-12-01&endDate=2026-12-01", false)
	if detailed.Code != 200 || !bytes.Contains(detailed.Body.Bytes(), []byte(`"startedAt":null`)) {
		t.Fatalf("detailed report %d %s", detailed.Code, detailed.Body.String())
	}
	summary := call(report.Summary, http.MethodGet, "/api/v1/reports/summary?organizationId="+organizationID.String()+"&startDate=2026-12-01&endDate=2026-12-01&groupBy=date", false)
	if summary.Code != 200 || !bytes.Contains(summary.Body.Bytes(), []byte(`"totalDurationSeconds":6960`)) {
		t.Fatalf("summary %d %s", summary.Code, summary.Body.String())
	}
	store := call(report.Export, http.MethodGet, "/api/v1/reports/export?organizationId="+organizationID.String()+"&startDate=2026-12-01&endDate=2026-12-01&format=csv", false)
	if store.Code != 200 || !bytes.Contains(store.Body.Bytes(), []byte(`Entry date,Start,End`)) || !bytes.Contains(store.Body.Bytes(), []byte(`IMPORTED,2026-12-01,,`)) {
		t.Fatalf("csv export %d %s", store.Code, store.Body.String())
	}
	// The placeholder time is the member's midnight and must not block real work.
	var startsAtMidnight bool
	if err := pool.QueryRow(context.Background(), `SELECT started_at = '2026-12-01 00:00 Asia/Kolkata'::timestamptz AND ended_at = started_at + INTERVAL '6960 seconds' FROM time_entries WHERE id = $1`, entryID).Scan(&startsAtMidnight); err != nil || !startsAtMidnight {
		t.Fatalf("import must start at the member's midnight: %v %v", startsAtMidnight, err)
	}
	manualID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(context.Background(), `INSERT INTO time_entries (id, organization_id, user_id, project_id, description, source_type, status, started_at, ended_at, duration_seconds) VALUES ($1,$2,$3,$4,'Real work','MANUAL','STOPPED','2026-12-01 00:30 Asia/Kolkata','2026-12-01 01:00 Asia/Kolkata',1800)`, manualID, organizationID, userID, projectID); err != nil {
		t.Fatalf("imported time must not block a manual entry: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM time_entries WHERE id = $1`, manualID); err != nil {
		t.Fatal(err)
	}
	// Even the owner cannot edit or delete a single imported entry.
	for method, action := range map[string]func(http.ResponseWriter, *http.Request){http.MethodPatch: times.UpdateCompleted, http.MethodDelete: times.DeleteCompleted} {
		body := `{"projectId":"` + projectID.String() + `","ticketIds":[],"tagIds":[],"description":"Changed"}`
		request := httptest.NewRequest(method, "/api/v1/time-entries/"+entryID.String()+"?organizationId="+organizationID.String(), strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: "timetracker_session", Value: rawSession})
		request.Header.Set("X-CSRF-Token", csrf)
		request.Header.Set("Content-Type", "application/json")
		request.SetPathValue("entryID", entryID.String())
		recorder := httptest.NewRecorder()
		action(recorder, request)
		if recorder.Code != 403 || !strings.Contains(recorder.Body.String(), "IMPORTED_ENTRY_READ_ONLY") {
			t.Fatalf("%s imported entry %d %s", method, recorder.Code, recorder.Body.String())
		}
	}
	// Entries on one day keep the order of the source file, newest import first.
	// They all share a start time, so only the tie-breakers decide the order.
	var ordered strings.Builder
	for row := 4; row <= 7; row++ {
		ordered.WriteString(strings.ReplaceAll(strings.Replace(row3, "Investigating", "Row "+strconv.Itoa(row), 1), `3"`, strconv.Itoa(row)+`"`))
	}
	file = workbook(t, strings.Replace(sheet.String(), row3, ordered.String(), 1))
	second := call(importer.Commit, http.MethodPost, base, true)
	if second.Code != 201 {
		t.Fatalf("second import %d %s", second.Code, second.Body.String())
	}
	query := "?organizationId=" + organizationID.String()
	for name, response := range map[string]*httptest.ResponseRecorder{
		"tracker": call(times.TodayEntries, http.MethodGet, "/api/v1/time-entries/today"+query+"&date=2026-12-01", false),
		"entries": call(times.ListCompleted, http.MethodGet, "/api/v1/time-entries"+query, false),
		"report":  call(report.Entries, http.MethodGet, "/api/v1/reports/entries"+query+"&startDate=2026-12-01&endDate=2026-12-01", false),
	} {
		position := -1
		for _, description := range []string{"Row 4", "Row 5", "Row 6", "Row 7", "Investigating"} {
			next := strings.Index(response.Body.String(), `"description":"`+description+`"`)
			if next <= position {
				t.Fatalf("%s is out of source order at %q: %s", name, description, response.Body.String())
			}
			position = next
		}
	}
	request := httptest.NewRequest(http.MethodDelete, base+"/"+createdBody.Data.ID.String(), nil)
	request.AddCookie(&http.Cookie{Name: "timetracker_session", Value: rawSession})
	request.Header.Set("X-CSRF-Token", csrf)
	request.SetPathValue("organizationID", organizationID.String())
	request.SetPathValue("importID", createdBody.Data.ID.String())
	removed := httptest.NewRecorder()
	importer.Delete(removed, request)
	if removed.Code != 200 {
		t.Fatalf("remove %d %s", removed.Code, removed.Body.String())
	}
	listed = call(times.ListCompleted, http.MethodGet, "/api/v1/time-entries?organizationId="+organizationID.String(), false)
	if listed.Code != 200 || !bytes.Contains(listed.Body.Bytes(), []byte(`"total":4`)) {
		t.Fatalf("entries after removal %d %s", listed.Code, listed.Body.String())
	}

	t.Run("tag mapping", func(t *testing.T) {
		ctx := context.Background()
		tagID := uuid.Must(uuid.NewV7())
		if _, err := pool.Exec(ctx, `INSERT INTO tags (id,organization_id,name) VALUES ($1,$2,'Development')`, tagID, organizationID); err != nil {
			t.Fatal(err)
		}
		tagged := strings.Replace(row3, "</row>", `<c r="G3" t="inlineStr"><is><t>QA, Dev ; Skip&#10;Alias, QA, qa</t></is></c></row>`, 1)
		var paged strings.Builder
		for n := 3; n < 23; n++ {
			paged.WriteString(strings.ReplaceAll(row3, `3"`, strconv.Itoa(n)+`"`))
		}
		paged.WriteString(strings.ReplaceAll(tagged, `3"`, `23"`))
		file = workbook(t, strings.Replace(sheet.String(), row3, paged.String(), 1))
		firstPage := call(importer.Preview, http.MethodPost, base+"/preview", true)
		if firstPage.Code != 200 || !strings.Contains(firstPage.Body.String(), `"tags":["Alias","Dev","QA","Skip","qa"]`) || strings.Contains(firstPage.Body.String(), `"sourceRow":23`) {
			t.Fatal("preview must include tags from later pages")
		}
		file = workbook(t, strings.Replace(sheet.String(), row3, tagged, 1))
		p := call(importer.Preview, http.MethodPost, base+"/preview", true)
		if p.Code != 200 || !strings.Contains(p.Body.String(), `"tags":["Alias","Dev","QA","Skip","qa"]`) {
			t.Fatalf("tag preview %d %s", p.Code, p.Body.String())
		}
		var choices mapping
		if err := json.Unmarshal(mappingJSON, &choices); err != nil {
			t.Fatal(err)
		}
		choices.Tags = map[string]string{"QA": "create", "qa": "create", "Dev": tagID.String(), "Skip": "ignore"}
		for _, invalid := range []string{"", uuid.NewString()} {
			choices.Tags["Alias"] = invalid
			mappingJSON, _ = json.Marshal(choices)
			failed := call(importer.Commit, http.MethodPost, base, true)
			if failed.Code != 422 || !strings.Contains(failed.Body.String(), "INVALID_TAG_MAPPING") {
				t.Fatalf("invalid mapping %d %s", failed.Code, failed.Body.String())
			}
			var count int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM tags WHERE organization_id=$1`, organizationID).Scan(&count); err != nil || count != 1 {
				t.Fatalf("unexpected tag count after rollback %d: %v", count, err)
			}
		}
		choices.Tags["Alias"] = tagID.String()
		mappingJSON, _ = json.Marshal(choices)
		result := call(importer.Commit, http.MethodPost, base, true)
		if result.Code != 201 || json.Unmarshal(result.Body.Bytes(), &createdBody) != nil {
			t.Fatalf("tagged import %d %s", result.Code, result.Body.String())
		}
		filtered := call(report.Entries, http.MethodGet, "/api/v1/reports/entries"+query+"&startDate=2026-12-01&endDate=2026-12-01&tagId="+tagID.String(), false)
		if filtered.Code != 200 || !strings.Contains(filtered.Body.String(), `"total":1`) || !strings.Contains(filtered.Body.String(), `"name":"QA"`) {
			t.Fatalf("tag filter %d %s", filtered.Code, filtered.Body.String())
		}
		checkLinks := func(want int) {
			t.Helper()
			var links, tags int
			err := pool.QueryRow(ctx, `SELECT count(link.tag_id),count(distinct t.id) FROM tags t LEFT JOIN time_entry_tags link ON link.tag_id=t.id WHERE t.organization_id=$1`, organizationID).Scan(&links, &tags)
			if err != nil || links != want || tags != 2 {
				t.Fatalf("links=%d tags=%d: %v", links, tags, err)
			}
		}
		checkLinks(2)
		// Changing tags on existing work must never add time or create unused tags.
		file = workbook(t, strings.Replace(sheet.String(), row3, strings.Replace(tagged, "QA, Dev", "Unused, Dev", 1), 1))
		choices.Tags["Unused"] = "create"
		mappingJSON, _ = json.Marshal(choices)
		if again := call(importer.Commit, http.MethodPost, base, true); again.Code != 409 {
			t.Fatalf("changed tags duplicated work: %s", again.Body.String())
		}
		checkLinks(2)
		request.SetPathValue("importID", createdBody.Data.ID.String())
		rec := httptest.NewRecorder()
		importer.Delete(rec, request)
		if rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
		checkLinks(0)
	})

	t.Run("create projects and assign only their contributors", func(t *testing.T) {
		ctx := context.Background()
		for _, id := range []uuid.UUID{memberA, memberB} {
			if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,password_hash,name,timezone,email_verified_at)
				VALUES ($1,$2,'unused','Contributor','UTC',now())`, id, id.String()+"@example.com"); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO memberships (id,organization_id,user_id,role) VALUES ($1,$2,$3,'MEMBER')`, uuid.New(), organizationID, id); err != nil {
				t.Fatal(err)
			}
		}
		var work strings.Builder
		choices := mapping{People: map[string]string{"A": memberA.String(), "B": memberB.String(), "Admin": userID.String()}, Projects: map[string]string{}}
		for i, pair := range [][2]string{{"A", "Shared"}, {"A", "Shared"}, {"B", "SHARED"}, {"B", "Solo"}, {"Admin", "Solo"}, {"A", "Mapped project"}} {
			choices.Projects[pair[1]] = "create"
			work.WriteString(strings.NewReplacer("Source person", pair[0], "Source project", pair[1], `3"`, strconv.Itoa(i+3)+`"`).Replace(row3))
		}
		mappingJSON, _ = json.Marshal(choices)
		xml := strings.Replace(sheet.String(), row3, work.String(), 1)
		file = workbook(t, strings.Replace(xml, `</row></sheetData>`, `<c r="G8" t="inlineStr"><is><t>Missing</t></is></c></row></sheetData>`, 1))
		if failed := call(importer.Commit, http.MethodPost, base, true); failed.Code != 422 {
			t.Fatalf("invalid tags: %d %s", failed.Code, failed.Body.String())
		}
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM projects WHERE organization_id=$1`, organizationID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("failed import left projects: %d %v", count, err)
		}
		file = workbook(t, xml)
		result := call(importer.Commit, http.MethodPost, base, true)
		if result.Code != 201 || json.Unmarshal(result.Body.Bytes(), &createdBody) != nil {
			t.Fatalf("project import: %d %s", result.Code, result.Body.String())
		}
		var correct int
		err := pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE
			(lower(p.name)='shared' AND a.user_id IN ($2,$3)) OR (p.name='Solo' AND a.user_id=$3))
			FROM projects p JOIN project_assignments a ON a.project_id=p.id WHERE p.organization_id=$1`, organizationID, memberA, memberB).Scan(&count, &correct)
		if err != nil || count != 3 || correct != 3 {
			t.Fatalf("assignments: %d correct of %d: %v", correct, count, err)
		}
		request.SetPathValue("importID", createdBody.Data.ID.String())
		rec := httptest.NewRecorder()
		importer.Delete(rec, request)
		if rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
	})
}
