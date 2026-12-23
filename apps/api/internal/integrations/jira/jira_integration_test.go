package jira

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type jiraFixture struct {
	pool          *pgxpool.Pool
	org, otherOrg uuid.UUID
	admin, member uuid.UUID
	session, csrf string
}

func setupJira(t *testing.T) *jiraFixture {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	f := &jiraFixture{
		pool: pool, org: uuid.New(), otherOrg: uuid.New(),
		admin: uuid.New(), member: uuid.New(),
		session: uuid.NewString(), csrf: uuid.NewString(),
	}
	f.exec(t, `INSERT INTO organizations (id,name,timezone) VALUES ($1,'Jira integration','UTC'),($2,'Other organization','UTC')`, f.org, f.otherOrg)
	f.exec(t, `INSERT INTO users (id,email,password_hash,name,timezone,email_verified_at) VALUES ($1,$2,'unused','Jira admin','UTC',CURRENT_TIMESTAMP),($3,$4,'unused','Jira member','UTC',CURRENT_TIMESTAMP)`, f.admin, f.admin.String()+"@example.test", f.member, f.member.String()+"@example.test")
	f.exec(t, `INSERT INTO memberships (id,organization_id,user_id,role) VALUES ($1,$2,$3,'ADMIN'),($4,$5,$6,'MEMBER')`, uuid.New(), f.org, f.admin, uuid.New(), f.org, f.member)
	f.exec(t, `INSERT INTO sessions (id,user_id,token_hash,csrf_token_hash,expires_at) VALUES ($1,$2,$3,$4,$5)`, uuid.New(), f.admin, auth.HashActionToken(f.session), auth.HashActionToken(f.csrf), time.Now().Add(time.Hour))
	t.Cleanup(func() {
		ctx := context.Background()
		for _, query := range []string{
			`DELETE FROM jira_connections WHERE organization_id=$1`,
			`DELETE FROM tickets WHERE organization_id=$1`,
			`DELETE FROM audit_logs WHERE organization_id=$1`,
			`DELETE FROM memberships WHERE organization_id=$1`,
			`DELETE FROM organizations WHERE id=$1`,
		} {
			if _, err := pool.Exec(ctx, query, f.org); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, f.otherOrg); err != nil {
			t.Errorf("cleanup other org: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, f.admin); err != nil {
			t.Errorf("cleanup sessions: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id=$1 OR id=$2`, f.admin, f.member); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
		pool.Close()
	})
	return f
}

func (f *jiraFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *jiraFixture) adminCall(t *testing.T, handler http.HandlerFunc, method, path, org string, body []byte, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.SetPathValue("organizationID", org)
	req.AddCookie(&http.Cookie{Name: "timetracker_session", Value: f.session})
	if method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", f.csrf)
	}
	response := httptest.NewRecorder()
	handler(response, req)
	if response.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
	return response
}

func webhookCall(t *testing.T, handler http.HandlerFunc, connectionID uuid.UUID, secret string, body []byte, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/jira/webhooks/"+connectionID.String(), bytes.NewReader(body))
	req.SetPathValue("connectionID", connectionID.String())
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	req.Header.Set("X-Hub-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	response := httptest.NewRecorder()
	handler(response, req)
	if response.Code != status {
		t.Fatalf("webhook returned %d, want %d: %s", response.Code, status, response.Body.String())
	}
	return response
}

func TestJiraIssueCreatedImportAndRetry(t *testing.T) {
	f := setupJira(t)
	h := Handler{Database: f.pool}
	path := "/api/v1/organizations/" + f.org.String() + "/jira-connection"
	f.adminCall(t, h.Get, http.MethodGet, path, f.otherOrg.String(), nil, http.StatusForbidden)
	connected := f.adminCall(t, h.Connect, http.MethodPost, path, f.org.String(), []byte(`{"siteUrl":"https://lavalogic.atlassian.net"}`), http.StatusCreated)
	var envelope struct {
		Data connection `json:"data"`
	}
	if err := json.Unmarshal(connected.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	c := envelope.Data
	if c.ID == uuid.Nil || c.OrganizationID != f.org || c.SiteURL != "https://lavalogic.atlassian.net" || len(c.WebhookSecret) != 64 {
		t.Fatalf("invalid connection response: %s", connected.Body.String())
	}
	f.adminCall(t, h.Connect, http.MethodPost, path, f.org.String(), []byte(`{"siteUrl":"https://other.atlassian.net"}`), http.StatusConflict)
	body := []byte(`{"webhookEvent":"jira:issue_created","issue":{"id":"10001","key":"APP-1","fields":{"summary":"Investigate bug"}}}`)
	webhookCall(t, h.Webhook, c.ID, "wrong secret", body, http.StatusUnauthorized)
	response := webhookCall(t, h.Webhook, c.ID, c.WebhookSecret, body, http.StatusOK)
	if !bytes.Contains(response.Body.Bytes(), []byte(`"created":true`)) {
		t.Fatalf("issue not created: %s", response.Body.String())
	}
	response = webhookCall(t, h.Webhook, c.ID, c.WebhookSecret, body, http.StatusOK)
	if !bytes.Contains(response.Body.Bytes(), []byte(`"created":false`)) {
		t.Fatalf("duplicate delivery not idempotent: %s", response.Body.String())
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM tickets WHERE organization_id=$1 AND reference='APP-1' AND title='Investigate bug'`, f.org).Scan(&count); err != nil || count != 1 {
		t.Fatalf("imported tickets = %d, err = %v", count, err)
	}
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM tickets WHERE organization_id=$1`, f.otherOrg).Scan(&count); err != nil || count != 0 {
		t.Fatalf("other organization tickets = %d, err = %v", count, err)
	}
	// A preexisting reference is linked without changing its title.
	f.exec(t, `INSERT INTO tickets (id,organization_id,created_by_user_id,reference,title) VALUES ($1,$2,$3,'APP-2','Locally edited')`, uuid.New(), f.org, f.admin)
	body = []byte(`{"webhookEvent":"jira:issue_created","issue":{"id":"10002","key":"APP-2","fields":{"summary":"Jira summary"}}}`)
	response = webhookCall(t, h.Webhook, c.ID, c.WebhookSecret, body, http.StatusOK)
	if !bytes.Contains(response.Body.Bytes(), []byte(`"created":false`)) {
		t.Fatalf("existing ticket was not linked: %s", response.Body.String())
	}
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM tickets WHERE organization_id=$1 AND reference='APP-2' AND title='Locally edited'`, f.org).Scan(&count); err != nil || count != 1 {
		t.Fatalf("existing ticket changed, count=%d err=%v", count, err)
	}
	f.adminCall(t, h.Disconnect, http.MethodDelete, path, f.org.String(), nil, http.StatusOK)
	webhookCall(t, h.Webhook, c.ID, c.WebhookSecret, body, http.StatusUnauthorized)
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM tickets WHERE organization_id=$1`, f.org).Scan(&count); err != nil || count != 2 {
		t.Fatalf("disconnect lost tickets, count=%d err=%v", count, err)
	}
}

func TestJiraWebhookIgnoresOtherEvents(t *testing.T) {
	f := setupJira(t)
	h := Handler{Database: f.pool}
	path := fmt.Sprintf("/api/v1/organizations/%s/jira-connection", f.org)
	connected := f.adminCall(t, h.Connect, http.MethodPost, path, f.org.String(), []byte(`{"siteUrl":"https://lavalogic.atlassian.net"}`), http.StatusCreated)
	var result struct {
		Data connection `json:"data"`
	}
	if err := json.Unmarshal(connected.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"id":"10003","key":"APP-3","fields":{"summary":"Updated"}}}`)
	response := webhookCall(t, h.Webhook, result.Data.ID, result.Data.WebhookSecret, body, http.StatusOK)
	if !bytes.Contains(response.Body.Bytes(), []byte(`"ignored":true`)) {
		t.Fatalf("event was not ignored: %s", response.Body.String())
	}
}
