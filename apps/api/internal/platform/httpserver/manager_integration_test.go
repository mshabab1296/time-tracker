package httpserver

import (
	"context"
	"io"
	"log/slog"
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

func TestManagerPermissions(t *testing.T) {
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
	org, manager, member, admin := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	defer func() {
		for _, table := range []string{"audit_logs", "tickets", "tags", "projects", "memberships"} {
			_, _ = pool.Exec(ctx, "DELETE FROM "+table+" WHERE organization_id=$1", org)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, org)
		_, _ = pool.Exec(ctx, `DELETE FROM sessions WHERE user_id IN ($1,$2,$3)`, manager, member, admin)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3)`, manager, member, admin)
	}()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id,name) VALUES ($1,'Manager permission test')`, org)
	for _, item := range []struct {
		id   uuid.UUID
		role string
	}{{manager, "MANAGER"}, {member, "MEMBER"}, {admin, "ADMIN"}} {
		exec(`INSERT INTO users (id,email,password_hash,name,email_verified_at) VALUES ($1,$2,'unused','Test user',CURRENT_TIMESTAMP)`, item.id, item.id.String()+"@example.com")
		exec(`INSERT INTO memberships (id,organization_id,user_id,role) VALUES ($1,$2,$3,$4)`, uuid.New(), org, item.id, item.role)
		exec(`INSERT INTO sessions (id,user_id,token_hash,csrf_token_hash,expires_at) VALUES ($1,$2,$3,$4,$5)`, uuid.New(), item.id, auth.HashActionToken(item.id.String()), auth.HashActionToken("csrf-"+item.id.String()), time.Now().Add(time.Hour))
	}
	server := New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "http://localhost", false)
	base := "/api/v1/organizations/" + org.String()
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", base + "/members", "", 200},
		{"POST", base + "/projects", `{"name":"Manager project"}`, 201},
		{"GET", base + "/projects", "", 200},
		{"POST", base + "/tags", `{"name":"Manager tag"}`, 201},
		{"POST", base + "/tickets", `{"reference":"MGR-1","title":"Manager ticket"}`, 201},
		{"GET", base + "/timesheet-imports", "", 200},
		{"GET", "/api/v1/reports/entries?organizationId=" + org.String() + "&userId=" + member.String(), "", 200},
		{"GET", "/api/v1/time-entries?organizationId=" + org.String() + "&userId=all", "", 200},
		{"GET", "/api/v1/timer/active?organizationId=" + org.String() + "&userId=" + member.String(), "", 200},
		{"PATCH", base, `{"name":"Forbidden","timezone":"UTC"}`, 403},
		{"GET", base + "/invitations", "", 403},
		{"POST", base + "/invitations", `{"email":"someone@example.com"}`, 403},
		{"POST", base + "/invitations/" + uuid.NewString() + "/resend", "", 403},
		{"DELETE", base + "/invitations/" + uuid.NewString(), "", 403},
		{"DELETE", base + "/members/" + member.String(), "", 403},
		{"PATCH", base + "/members/" + manager.String() + "/role", `{"role":"ADMIN"}`, 403},
		{"GET", base + "/jira-connection", "", 403},
		{"POST", base + "/jira-connection", `{}`, 403},
		{"DELETE", base + "/jira-connection", "", 403},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.AddCookie(&http.Cookie{Name: "timetracker_session", Value: manager.String()})
			req.Header.Set("X-CSRF-Token", "csrf-"+manager.String())
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}
