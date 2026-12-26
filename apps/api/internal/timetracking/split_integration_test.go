package timetracking

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type splitFixture struct {
	pool                                      *pgxpool.Pool
	handler                                   Handler
	organizationID, ownerID, adminID          uuid.UUID
	projectID, newProjectID, tagID, ticketID  uuid.UUID
	unassignedProjectID                       uuid.UUID
	ownerSession, adminSession, ownerC, admnC string
}

func newSplitFixture(t *testing.T) *splitFixture {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	f := &splitFixture{pool: pool, handler: Handler{Database: pool}, organizationID: newID(t), ownerID: newID(t), adminID: newID(t), projectID: newID(t), newProjectID: newID(t), unassignedProjectID: newID(t), tagID: newID(t), ticketID: newID(t)}
	f.ownerSession, f.ownerC = "split-owner-"+f.ownerID.String(), "split-owner-csrf-"+f.ownerID.String()
	f.adminSession, f.admnC = "split-admin-"+f.adminID.String(), "split-admin-csrf-"+f.adminID.String()
	t.Cleanup(func() {
		for _, statement := range []string{
			`DELETE FROM time_entries WHERE organization_id = $1`, `DELETE FROM timesheet_imports WHERE organization_id = $1`,
			`DELETE FROM audit_logs WHERE organization_id = $1`, `DELETE FROM tickets WHERE organization_id = $1`, `DELETE FROM tags WHERE organization_id = $1`,
			`DELETE FROM project_assignments WHERE project_id IN (SELECT id FROM projects WHERE organization_id = $1)`, `DELETE FROM projects WHERE organization_id = $1`,
			`DELETE FROM memberships WHERE organization_id = $1`, `DELETE FROM organizations WHERE id = $1`,
		} {
			if _, err := pool.Exec(context.Background(), statement, f.organizationID); err != nil {
				t.Errorf("cleanup %s: %v", statement, err)
			}
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM sessions WHERE user_id IN ($1, $2)`, f.ownerID, f.adminID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1, $2)`, f.ownerID, f.adminID)
		pool.Close()
	})
	for _, user := range []struct {
		id            uuid.UUID
		session, csrf string
	}{{f.ownerID, f.ownerSession, f.ownerC}, {f.adminID, f.adminSession, f.admnC}} {
		f.exec(t, `INSERT INTO users (id, email, password_hash, name, timezone, email_verified_at) VALUES ($1, $2, 'not-used', 'Split user', 'Asia/Kolkata', CURRENT_TIMESTAMP)`, user.id, "split-"+user.id.String()+"@example.com")
		f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at) VALUES ($1, $2, $3, $4, $5)`, newID(t), user.id, auth.HashActionToken(user.session), auth.HashActionToken(user.csrf), time.Now().Add(time.Hour))
	}
	f.exec(t, `INSERT INTO organizations (id, name, timezone) VALUES ($1, 'Split test', 'UTC')`, f.organizationID)
	f.exec(t, `INSERT INTO memberships (id, organization_id, user_id, role) VALUES ($1, $3, $4, 'MEMBER'), ($2, $3, $5, 'ADMIN')`, newID(t), newID(t), f.organizationID, f.ownerID, f.adminID)
	f.exec(t, `INSERT INTO projects (id, organization_id, name) VALUES ($1, $4, 'Old'), ($2, $4, 'New'), ($3, $4, 'Unassigned')`, f.projectID, f.newProjectID, f.unassignedProjectID, f.organizationID)
	f.exec(t, `INSERT INTO project_assignments (id, project_id, user_id) VALUES ($4, $1, $3), ($5, $2, $3)`, f.projectID, f.newProjectID, f.ownerID, newID(t), newID(t))
	f.exec(t, `INSERT INTO tags (id, organization_id, name) VALUES ($1, $2, 'Billable')`, f.tagID, f.organizationID)
	f.exec(t, `INSERT INTO tickets (id, organization_id, created_by_user_id, reference, title) VALUES ($1, $2, $3, 'NEW-1', 'New work')`, f.ticketID, f.organizationID, f.adminID)
	return f
}

func (f *splitFixture) exec(t *testing.T, statement string, values ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), statement, values...); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// addEntry stores an entry with the original tag. Timers get their history from events.
func (f *splitFixture) addEntry(t *testing.T, sourceType, status string, startedAt time.Time, endedAt *time.Time, events ...timerEvent) uuid.UUID {
	t.Helper()
	id := newID(t)
	var seconds int64
	if endedAt != nil {
		seconds = int64(endedAt.Sub(startedAt).Seconds())
	}
	f.exec(t, `INSERT INTO time_entries (id, organization_id, user_id, project_id, description, source_type, status, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, 'Old task', $5, $6, $7, $8, $9)`, id, f.organizationID, f.ownerID, f.projectID, sourceType, status, startedAt, endedAt, seconds)
	f.exec(t, `INSERT INTO time_entry_tags (time_entry_id, tag_id) VALUES ($1, $2)`, id, f.tagID)
	for index, event := range events {
		f.exec(t, `INSERT INTO timer_events (id, time_entry_id, event_type, occurred_at, sequence_number) VALUES ($1, $2, $3, $4, $5)`, newID(t), id, event.Type, event.At, index+1)
	}
	return id
}

func (f *splitFixture) call(t *testing.T, action http.HandlerFunc, method string, entryID uuid.UUID, body map[string]any, admin bool) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	session, csrf := f.ownerSession, f.ownerC
	if admin {
		session, csrf = f.adminSession, f.admnC
	}
	routed := func(writer http.ResponseWriter, request *http.Request) {
		request.SetPathValue("entryID", entryID.String())
		action(writer, request)
	}
	return invokeAt(t, routed, method, "/split?organizationId="+f.organizationID.String(), string(encoded), session, csrf)
}

func (f *splitFixture) body(t *testing.T, entryID uuid.UUID, point map[string]any) map[string]any {
	t.Helper()
	var updatedAt time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT updated_at FROM time_entries WHERE id = $1`, entryID).Scan(&updatedAt); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"expectedUpdatedAt": updatedAt, "projectId": f.newProjectID, "description": " New task ", "tagIds": []uuid.UUID{}, "ticketIds": []uuid.UUID{f.ticketID}}
	for key, value := range point {
		body[key] = value
	}
	return body
}

type splitResult struct {
	Data struct {
		First, Second struct {
			ID              uuid.UUID
			Status          string
			StartedAt       time.Time
			EndedAt         *time.Time
			DurationSeconds int64
		}
		AsOf time.Time
	}
	Error struct{ Code string }
}

func decodeSplit(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) splitResult {
	t.Helper()
	var result splitResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != status || result.Error.Code != code {
		t.Fatalf("status=%d body=%s, want %d %s", recorder.Code, recorder.Body.String(), status, code)
	}
	return result
}

func (f *splitFixture) entryCount(t *testing.T) (count int) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM time_entries WHERE organization_id = $1`, f.organizationID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestSplitCompletedAndActiveEntries(t *testing.T) {
	f := newSplitFixture(t)
	now := time.Now().UTC().Truncate(time.Minute)
	base := now.Add(-2 * time.Hour)
	points := map[string]map[string]any{
		"first duration":  {"firstDurationMinutes": 60},
		"first end":       {"firstEndedAt": base.Add(time.Hour)},
		"second start":    {"secondStartedAt": base.Add(time.Hour)},
		"end and start":   {"firstEndedAt": base.Add(time.Hour), "secondStartedAt": base.Add(75 * time.Minute)},
		"second duration": {"secondDurationMinutes": 60},
	}
	for _, kind := range []string{"MANUAL", "TIMER", "RUNNING", "PAUSED"} {
		for name, point := range points {
			t.Run(kind+" "+name, func(t *testing.T) {
				f.exec(t, `DELETE FROM time_entries WHERE organization_id = $1`, f.organizationID)
				f.exec(t, `DELETE FROM audit_logs WHERE organization_id = $1`, f.organizationID)
				start := timerEvent{"START", base}
				var entryID uuid.UUID
				status := "STOPPED"
				switch kind {
				case "MANUAL":
					entryID = f.addEntry(t, "MANUAL", status, base, &now)
				case "TIMER":
					entryID = f.addEntry(t, "TIMER", status, base, &now, start, timerEvent{"STOP", now})
				case "RUNNING":
					status = kind
					entryID = f.addEntry(t, "TIMER", status, base, nil, start)
				case "PAUSED":
					status = kind
					entryID = f.addEntry(t, "TIMER", status, base, nil, start, timerEvent{"PAUSE", now})
				}
				body := f.body(t, entryID, point)
				previewBody := map[string]any{"expectedUpdatedAt": body["expectedUpdatedAt"]}
				for key, value := range point {
					previewBody[key] = value
				}
				preview := decodeSplit(t, f.call(t, f.handler.PreviewSplit, http.MethodPost, entryID, previewBody, false), http.StatusOK, "")
				if f.entryCount(t) != 1 {
					t.Fatal("preview saved an entry")
				}
				body["asOf"] = preview.Data.AsOf
				saved := decodeSplit(t, f.call(t, f.handler.Split, http.MethodPost, entryID, body, false), http.StatusCreated, "")
				first, second := saved.Data.First, saved.Data.Second
				if first.ID != entryID || second.ID == uuid.Nil || first.Status != "STOPPED" || second.Status != status {
					t.Fatalf("unexpected parts: %+v", saved.Data)
				}
				if !first.EndedAt.Equal(*preview.Data.First.EndedAt) || !second.StartedAt.Equal(preview.Data.Second.StartedAt) {
					t.Fatalf("saved %+v differs from preview %+v", saved.Data, preview.Data)
				}
				wantGap := time.Duration(0)
				if name == "end and start" {
					wantGap = 15 * time.Minute
				}
				if gap := second.StartedAt.Sub(*first.EndedAt); gap != wantGap {
					t.Fatalf("gap=%s want %s", gap, wantGap)
				}
				if delta := first.EndedAt.Sub(base.Add(time.Hour)); delta < 0 || delta > 61*time.Second {
					t.Fatalf("first part ends at %s", first.EndedAt)
				}

				var oldDescription, newDescription string
				var oldProject, newProject uuid.UUID
				var oldTags, newTags, newTickets, audits int
				if err := f.pool.QueryRow(context.Background(), `SELECT o.description, n.description, o.project_id, n.project_id,
					(SELECT COUNT(*) FROM time_entry_tags WHERE time_entry_id = o.id), (SELECT COUNT(*) FROM time_entry_tags WHERE time_entry_id = n.id),
					(SELECT COUNT(*) FROM time_entry_tickets WHERE time_entry_id = n.id),
					(SELECT COUNT(*) FROM audit_logs WHERE (action = 'TIME_ENTRY_SPLIT' AND target_id = o.id AND metadata->>'newEntryId' = n.id::text) OR (action = 'TIME_ENTRY_CREATED' AND target_id = n.id))
					FROM time_entries o, time_entries n WHERE o.id = $1 AND n.id = $2`, first.ID, second.ID).Scan(&oldDescription, &newDescription, &oldProject, &newProject, &oldTags, &newTags, &newTickets, &audits); err != nil {
					t.Fatal(err)
				}
				if oldDescription != "Old task" || newDescription != "New task" || oldProject != f.projectID || newProject != f.newProjectID || oldTags != 1 || newTags != 0 || newTickets != 1 || audits != 2 {
					t.Fatalf("details: %q %q tags=%d,%d tickets=%d audits=%d", oldDescription, newDescription, oldTags, newTags, newTickets, audits)
				}

				if kind == "RUNNING" || kind == "PAUSED" {
					// The new task must behave like any other active timer.
					stopped := invoke(t, f.handler.Stop, http.MethodPost, `{"entryId":"`+second.ID.String()+`"}`, f.ownerSession, f.ownerC)
					if stopped.Code != http.StatusOK || decodeEntry(t, stopped).Data.Status != "STOPPED" {
						t.Fatalf("stop new timer: %s", stopped.Body.String())
					}
				}
				if again := f.call(t, f.handler.Split, http.MethodPost, entryID, body, false); again.Code != http.StatusConflict {
					t.Fatalf("repeated split status=%d", again.Code)
				}
				if f.entryCount(t) != 2 {
					t.Fatal("repeated split added an entry")
				}
			})
		}
	}
}

func TestSplitRejections(t *testing.T) {
	f := newSplitFixture(t)
	end := time.Now().UTC().Truncate(time.Minute)
	start := end.Add(-2 * time.Hour)
	entryID := f.addEntry(t, "MANUAL", "STOPPED", start, &end)
	valid := map[string]any{"firstDurationMinutes": 60}
	with := func(changes map[string]any) map[string]any {
		body := f.body(t, entryID, valid)
		for key, value := range changes {
			if value == nil {
				delete(body, key)
			} else {
				body[key] = value
			}
		}
		return body
	}
	split := f.handler.Split
	for name, test := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"empty part":         {with(map[string]any{"firstDurationMinutes": 120}), 400, "INVALID_SPLIT"},
		"outside entry":      {with(map[string]any{"firstDurationMinutes": 121}), 400, "INVALID_SPLIT"},
		"no split point":     {with(map[string]any{"firstDurationMinutes": nil}), 400, "INVALID_SPLIT"},
		"two split points":   {with(map[string]any{"secondDurationMinutes": 5}), 400, "INVALID_SPLIT"},
		"blank description":  {with(map[string]any{"description": "  "}), 400, "VALIDATION_ERROR"},
		"unassigned project": {with(map[string]any{"projectId": f.unassignedProjectID}), 403, "INVALID_ENTRY_SELECTION"},
		"unknown ticket":     {with(map[string]any{"ticketIds": []uuid.UUID{newID(t)}}), 403, "INVALID_ENTRY_SELECTION"},
		"stale version":      {with(map[string]any{"expectedUpdatedAt": start}), 409, "TIME_ENTRY_CHANGED"},
		"missing version":    {with(map[string]any{"expectedUpdatedAt": nil}), 409, "TIME_ENTRY_CHANGED"},
	} {
		t.Run(name, func(t *testing.T) {
			decodeSplit(t, f.call(t, split, http.MethodPost, entryID, test.body, false), test.status, test.code)
		})
	}
	decodeSplit(t, f.call(t, split, http.MethodPost, entryID, with(nil), true), 403, "FORBIDDEN")
	decodeSplit(t, f.call(t, f.handler.SplitSource, http.MethodGet, entryID, nil, true), 403, "FORBIDDEN")
	decodeSplit(t, f.call(t, split, http.MethodPost, newID(t), with(nil), false), 404, "TIME_ENTRY_NOT_FOUND")

	importID, importedID := newID(t), newID(t)
	f.exec(t, `INSERT INTO timesheet_imports (id, organization_id, source, file_sha256, imported_by, row_count) VALUES ($1, $2, 'QUIDLO', $3, $4, 1)`, importID, f.organizationID, strings.Repeat("a", 64), f.adminID)
	f.exec(t, `INSERT INTO time_entries (id, organization_id, user_id, project_id, description, source_type, status, started_at, ended_at, duration_seconds, import_id) VALUES ($1, $2, $3, $4, 'Imported', 'IMPORTED', 'STOPPED', $5, $6, 7200, $7)`, importedID, f.organizationID, f.ownerID, f.projectID, start, end, importID)
	decodeSplit(t, f.call(t, split, http.MethodPost, importedID, f.body(t, importedID, valid), false), 403, "IMPORTED_ENTRY_READ_ONLY")
	if f.entryCount(t) != 2 {
		t.Fatal("a rejected split saved an entry")
	}

	// Stopping the timer elsewhere makes an open dialog stale.
	timerID := f.addEntry(t, "TIMER", "RUNNING", end, nil, timerEvent{"START", end})
	body := f.body(t, timerID, map[string]any{"firstEndedAt": end.Add(time.Second)})
	if stopped := invoke(t, f.handler.Stop, http.MethodPost, fmt.Sprintf(`{"entryId":"%s"}`, timerID), f.ownerSession, f.ownerC); stopped.Code != http.StatusOK {
		t.Fatal(stopped.Body.String())
	}
	decodeSplit(t, f.call(t, split, http.MethodPost, timerID, body, false), 409, "TIME_ENTRY_CHANGED")
}

func TestSplitFailureLeavesOriginalUntouched(t *testing.T) {
	f := newSplitFixture(t)
	end := time.Now().UTC().Truncate(time.Minute)
	start := end.Add(-2 * time.Hour)
	entryID := f.addEntry(t, "TIMER", "STOPPED", start, &end, timerEvent{"START", start}, timerEvent{"STOP", end})
	// Reject the last write of the split, after both parts have been written.
	trigger := "split_fail_" + strings.ReplaceAll(f.organizationID.String(), "-", "")
	f.exec(t, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure'; END $$`, trigger))
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), fmt.Sprintf(`DROP FUNCTION %s() CASCADE`, trigger)) })
	f.exec(t, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW WHEN (NEW.organization_id = '%s' AND NEW.action = 'TIME_ENTRY_CREATED') EXECUTE FUNCTION %s()`, trigger, f.organizationID, trigger))
	decodeSplit(t, f.call(t, f.handler.Split, http.MethodPost, entryID, f.body(t, entryID, map[string]any{"firstDurationMinutes": 30}), false), 500, "INTERNAL_ERROR")
	var endedAt time.Time
	var seconds int64
	var events int
	if err := f.pool.QueryRow(context.Background(), `SELECT ended_at, duration_seconds, (SELECT COUNT(*) FROM timer_events WHERE time_entry_id = te.id) FROM time_entries te WHERE id = $1`, entryID).Scan(&endedAt, &seconds, &events); err != nil {
		t.Fatal(err)
	}
	if !endedAt.Equal(end) || seconds != 7200 || events != 2 || f.entryCount(t) != 1 {
		t.Fatalf("original changed: end=%s seconds=%d events=%d", endedAt, seconds, events)
	}
}
