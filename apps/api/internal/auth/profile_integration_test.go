package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProfileTimezoneUpdate(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	userID, sessionID := uuid.New(), uuid.New()
	_, err = pool.Exec(context.Background(), `INSERT INTO users (id, email, password_hash, name, timezone) VALUES ($1, $2, 'not-used', 'Before', 'UTC')`, userID, "profile-timezone-"+userID.String()+"@example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM sessions WHERE user_id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	}()

	const sessionToken, csrfToken = "profile-timezone-session", "profile-timezone-csrf"
	_, err = pool.Exec(context.Background(), `INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at) VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP + INTERVAL '1 hour')`, sessionID, userID, tokenHash(sessionToken), tokenHash(csrfToken))
	if err != nil {
		t.Fatal(err)
	}

	patch := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/profile", bytes.NewBufferString(body))
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
		request.Header.Set("X-CSRF-Token", csrfToken)
		recorder := httptest.NewRecorder()
		ProfileHandler{Database: pool}.ServeHTTP(recorder, request)
		return recorder
	}

	invalid := patch(`{"name":"Changed","timezone":"Not/A_Timezone"}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid timezone status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	var name, timezone string
	if err := pool.QueryRow(context.Background(), `SELECT name, timezone FROM users WHERE id = $1`, userID).Scan(&name, &timezone); err != nil {
		t.Fatal(err)
	}
	if name != "Before" || timezone != "UTC" {
		t.Fatalf("invalid update changed profile name=%q timezone=%q", name, timezone)
	}

	updated := patch(`{"name":"Changed","timezone":"Asia/Kolkata"}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", updated.Code, updated.Body.String())
	}
	var response struct {
		Data struct {
			Name     string `json:"name"`
			Timezone string `json:"timezone"`
		} `json:"data"`
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.Name != "Changed" || response.Data.Timezone != "Asia/Kolkata" {
		t.Fatalf("unexpected profile response: %s", updated.Body.String())
	}

	legacy := patch(`{"name":"Renamed"}`)
	if legacy.Code != http.StatusOK {
		t.Fatalf("name-only update status=%d body=%s", legacy.Code, legacy.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `SELECT name, timezone FROM users WHERE id = $1`, userID).Scan(&name, &timezone); err != nil {
		t.Fatal(err)
	}
	if name != "Renamed" || timezone != "Asia/Kolkata" {
		t.Fatalf("saved profile name=%q timezone=%q", name, timezone)
	}
}
