package organizations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/fortune-tech/time-tracker/apps/api/internal/permissions"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMemberRoleChanges(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	org, otherOrg := testUUID(t), testUUID(t)
	admin, member, outsider := testUUID(t), testUUID(t), testUUID(t)
	project, entryID := testUUID(t), testUUID(t)
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM time_entries WHERE id=$1`, entryID)
		_, _ = pool.Exec(ctx, `DELETE FROM project_assignments WHERE project_id=$1`, project)
		_, _ = pool.Exec(ctx, `DELETE FROM projects WHERE id=$1`, project)
		for _, query := range []string{`DELETE FROM audit_logs WHERE organization_id IN ($1,$2)`, `DELETE FROM memberships WHERE organization_id IN ($1,$2)`, `DELETE FROM organizations WHERE id IN ($1,$2)`} {
			_, _ = pool.Exec(ctx, query, org, otherOrg)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM sessions WHERE user_id IN ($1,$2,$3)`, admin, member, outsider)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3)`, admin, member, outsider)
	}()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []uuid.UUID{admin, member, outsider} {
		exec(`INSERT INTO users (id,email,password_hash,name,email_verified_at) VALUES ($1,$2,'unused','Test user',CURRENT_TIMESTAMP)`, id, id.String()+"@example.com")
		exec(`INSERT INTO sessions (id,user_id,token_hash,csrf_token_hash,expires_at) VALUES ($1,$2,$3,$4,$5)`, testUUID(t), id, auth.HashActionToken(id.String()), auth.HashActionToken("csrf-"+id.String()), time.Now().Add(time.Hour))
	}
	exec(`INSERT INTO organizations (id,name) VALUES ($1,'Promotion test'),($2,'Other organization')`, org, otherOrg)
	exec(`INSERT INTO memberships (id,organization_id,user_id,role) VALUES ($1,$2,$3,'ADMIN'),($4,$2,$5,'MEMBER'),($6,$7,$5,'MEMBER'),($8,$7,$9,'ADMIN')`, testUUID(t), org, admin, testUUID(t), member, testUUID(t), otherOrg, testUUID(t), outsider)
	call := func(actor, organization, target uuid.UUID, body string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body))
		req.SetPathValue("organizationID", organization.String())
		req.SetPathValue("userID", target.String())
		req.AddCookie(&http.Cookie{Name: "timetracker_session", Value: actor.String()})
		req.Header.Set("X-CSRF-Token", "csrf-"+actor.String())
		rec := httptest.NewRecorder()
		MemberRoleHandler{Database: pool}.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("status=%d want=%d body=%s", rec.Code, want, rec.Body.String())
		}
	}
	call(member, org, member, `{"role":"ADMIN"}`, http.StatusForbidden)
	call(outsider, org, member, `{"role":"ADMIN"}`, http.StatusForbidden)
	call(admin, org, outsider, `{"role":"MANAGER"}`, http.StatusNotFound)
	call(admin, org, member, `{"role":"ADMIN"}`, http.StatusBadRequest)
	call(admin, org, admin, `{"role":"MANAGER"}`, http.StatusBadRequest)
	call(admin, org, member, `{"role":"OWNER"}`, http.StatusBadRequest)
	call(admin, org, member, `{"role":"MEMBER"}`, http.StatusOK)
	call(admin, org, member, `{"role":"MANAGER"}`, http.StatusOK)
	call(admin, org, member, `{"role":"MANAGER"}`, http.StatusOK)
	call(member, org, member, `{"role":"MEMBER"}`, http.StatusForbidden)
	var managerRole string
	if err := pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2`, org, member).Scan(&managerRole); err != nil || managerRole != "MANAGER" {
		t.Fatalf("manager role=%s err=%v", managerRole, err)
	}
	call(admin, org, member, `{"role":"ADMIN"}`, http.StatusBadRequest)
	call(admin, org, admin, `{"role":"MEMBER"}`, http.StatusBadRequest)
	call(member, org, admin, `{"role":"MANAGER"}`, http.StatusForbidden)
	var role, otherRole string
	if err := pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2`, org, member).Scan(&role); err != nil || role != "MANAGER" {
		t.Fatalf("promoted role=%s err=%v", role, err)
	}
	if err := pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2`, otherOrg, member).Scan(&otherRole); err != nil || otherRole != "MEMBER" {
		t.Fatalf("other organization role=%s err=%v", otherRole, err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND actor_user_id=$2 AND target_id=$3 AND action='MEMBER_PROMOTED'`, org, admin, member).Scan(&count); err != nil || count != 1 {
		t.Fatalf("promotion audit count=%d err=%v", count, err)
	}
	// The existing session now has operational permissions without needing to log in again.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("organizationID", org.String())
	req.AddCookie(&http.Cookie{Name: "timetracker_session", Value: member.String()})
	rec := httptest.NewRecorder()
	MembersHandler{Database: pool}.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("promoted manager cannot list members: %d %s", rec.Code, rec.Body.String())
	}
	// A Manager has access to all projects, so an active timer can be on an
	// unassigned project. Both running and paused timers block demotion there.
	exec(`INSERT INTO projects (id,organization_id,name) VALUES ($1,$2,'Manager project')`, project, org)
	exec(`INSERT INTO time_entries (id,organization_id,user_id,project_id,description,source_type,status,started_at) VALUES ($1,$2,$3,$4,'Manager task','TIMER','RUNNING',CURRENT_TIMESTAMP)`, entryID, org, member, project)
	call(admin, org, member, `{"role":"MEMBER"}`, http.StatusConflict)
	exec(`UPDATE time_entries SET status='PAUSED' WHERE id=$1`, entryID)
	call(admin, org, member, `{"role":"MEMBER"}`, http.StatusConflict)
	// A retained assignment makes the same active timer safe to keep.
	exec(`INSERT INTO project_assignments (id,project_id,user_id) VALUES ($1,$2,$3)`, testUUID(t), project, member)
	call(admin, org, member, `{"role":"MEMBER"}`, http.StatusOK)
	call(admin, org, member, `{"role":"MEMBER"}`, http.StatusOK)
	if err := pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2`, org, member).Scan(&role); err != nil || role != "MEMBER" {
		t.Fatalf("demoted role=%s err=%v", role, err)
	}
	var status string
	var assigned bool
	if err := pool.QueryRow(ctx, `SELECT status, EXISTS(SELECT 1 FROM project_assignments WHERE project_id=$2 AND user_id=$3) FROM time_entries WHERE id=$1`, entryID, project, member).Scan(&status, &assigned); err != nil || status != "PAUSED" || !assigned {
		t.Fatalf("timer or assignment changed: status=%s assigned=%v err=%v", status, assigned, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND target_id=$2 AND actor_user_id=$3 AND action='MEMBER_DEMOTED' AND metadata->'role'->>'before'='MANAGER' AND metadata->'role'->>'after'='MEMBER'`, org, member, admin).Scan(&count); err != nil || count != 1 {
		t.Fatalf("demotion audit count=%d err=%v", count, err)
	}
	rec = httptest.NewRecorder()
	MembersHandler{Database: pool}.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demoted member retains manager permissions: %d %s", rec.Code, rec.Body.String())
	}
	// The administrator can promote the member again.
	call(admin, org, member, `{"role":"MANAGER"}`, http.StatusOK)
	// A privileged transaction that has already locked the role may finish;
	// the demotion cannot complete until that transaction releases its lock.
	writeTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writeTx.Rollback(ctx)
	if allowed, err := permissions.LockOperationalRole(ctx, writeTx, org, member); err != nil || !allowed {
		t.Fatalf("lock Manager permissions: allowed=%v err=%v", allowed, err)
	}
	demotionCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	demotionReq := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"role":"MEMBER"}`)).WithContext(demotionCtx)
	demotionReq.SetPathValue("organizationID", org.String())
	demotionReq.SetPathValue("userID", member.String())
	demotionReq.AddCookie(&http.Cookie{Name: "timetracker_session", Value: admin.String()})
	demotionReq.Header.Set("X-CSRF-Token", "csrf-"+admin.String())
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		r := httptest.NewRecorder()
		MemberRoleHandler{Database: pool}.ServeHTTP(r, demotionReq)
		done <- r
	}()
	select {
	case r := <-done:
		t.Fatalf("demotion returned before the in-progress write released its role lock: %d %s", r.Code, r.Body.String())
	case <-time.After(100 * time.Millisecond):
	}
	if err := writeTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.Code != http.StatusOK {
			t.Fatalf("demotion after write completed: %d %s", r.Code, r.Body.String())
		}
	case <-demotionCtx.Done():
		t.Fatal("demotion did not finish after releasing the role lock")
	}
	writeReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Forbidden"}`))
	writeReq.SetPathValue("organizationID", org.String())
	writeReq.AddCookie(&http.Cookie{Name: "timetracker_session", Value: member.String()})
	writeReq.Header.Set("X-CSRF-Token", "csrf-"+member.String())
	rec = httptest.NewRecorder()
	TagsHandler{Database: pool}.ServeHTTP(rec, writeReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demoted member can still create tags: %d %s", rec.Code, rec.Body.String())
	}
}
