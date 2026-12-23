package jira

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ Database *pgxpool.Pool }
type connection struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organizationId"`
	SiteURL        string    `json:"siteUrl"`
	WebhookSecret  string    `json:"webhookSecret"`
}

func (h Handler) Get(w http.ResponseWriter, r *http.Request) {
	org, _, ok := h.admin(w, r, false)
	if !ok {
		return
	}
	var c connection
	err := h.Database.QueryRow(r.Context(), `SELECT id, organization_id, site_url, webhook_secret FROM jira_connections WHERE organization_id=$1`, org).Scan(&c.ID, &c.OrganizationID, &c.SiteURL, &c.WebhookSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, 200, nil)
		return
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to load Jira connection.")
		return
	}
	respond(w, 200, c)
}

func (h Handler) Connect(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.admin(w, r, true)
	if !ok {
		return
	}
	var input struct {
		SiteURL string `json:"siteUrl"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "VALIDATION_ERROR", "Provide one Jira site URL.")
		return
	}
	site, ok := normalizeSiteURL(input.SiteURL)
	if !ok {
		fail(w, 400, "VALIDATION_ERROR", "Provide a Jira Cloud site URL such as https://example.atlassian.net.")
		return
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	c := connection{ID: id, OrganizationID: org, SiteURL: site, WebhookSecret: hex.EncodeToString(secret)}
	tx, err := h.Database.Begin(r.Context())
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `INSERT INTO jira_connections (id, organization_id, created_by_user_id, site_url, webhook_secret) VALUES ($1,$2,$3,$4,$5)`, id, org, actor, site, c.WebhookSecret)
	if duplicate(err) {
		fail(w, 409, "JIRA_ALREADY_CONNECTED", "Disconnect the current Jira site before connecting another.")
		return
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	if err = audit(r, tx, org, actor, "JIRA_CONNECTED", "JIRA_CONNECTION", id); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to connect Jira.")
		return
	}
	respond(w, 201, c)
}

func (h Handler) Disconnect(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.admin(w, r, true)
	if !ok {
		return
	}
	tx, err := h.Database.Begin(r.Context())
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to disconnect Jira.")
		return
	}
	defer tx.Rollback(r.Context())
	var id uuid.UUID
	err = tx.QueryRow(r.Context(), `DELETE FROM jira_connections WHERE organization_id=$1 RETURNING id`, org).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "JIRA_NOT_CONNECTED", "No Jira connection was found.")
		return
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to disconnect Jira.")
		return
	}
	if err = audit(r, tx, org, actor, "JIRA_DISCONNECTED", "JIRA_CONNECTION", id); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to disconnect Jira.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to disconnect Jira.")
		return
	}
	respond(w, 200, map[string]bool{"disconnected": true})
}

func normalizeSiteURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		u.RawQuery != "" || u.Fragment != "" ||
		!strings.HasSuffix(host, ".atlassian.net") || host == ".atlassian.net" ||
		(u.Path != "" && u.Path != "/") {
		return "", false
	}
	return "https://" + host, true
}

func validSignature(secret string, body []byte, header string) bool {
	method, signature, ok := strings.Cut(header, "=")
	if !ok || method != "sha256" || len(signature) != sha256.Size*2 {
		return false
	}
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hmac.Equal(mac.Sum(nil), provided)
}

func (h Handler) admin(w http.ResponseWriter, r *http.Request, write bool) (uuid.UUID, uuid.UUID, bool) {
	org, err := uuid.Parse(r.PathValue("organizationID"))
	if err != nil || org == uuid.Nil {
		fail(w, 400, "VALIDATION_ERROR", "Organization identifier is invalid.")
		return uuid.Nil, uuid.Nil, false
	}
	var actor uuid.UUID
	var ok bool
	if write {
		actor, ok = auth.AuthenticatedUserID(w, r, h.Database)
	} else {
		actor, ok = auth.AuthenticatedUserIDForRead(w, r, h.Database)
	}
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	var role string
	if err = h.Database.QueryRow(r.Context(), `SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2`, org, actor).Scan(&role); err != nil || role != "ADMIN" {
		fail(w, 403, "FORBIDDEN", "Only an Admin can manage Jira integration.")
		return uuid.Nil, uuid.Nil, false
	}
	return org, actor, true
}

func audit(r *http.Request, tx pgx.Tx, org, actor uuid.UUID, action, targetType string, target uuid.UUID) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id) VALUES ($1,$2,$3,$4,$5,$6)`, id, org, actor, action, targetType, target)
	return err
}
func duplicate(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "error": nil, "meta": map[string]any{}})
}
func fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": nil, "error": map[string]string{"code": code, "message": message}, "meta": map[string]any{}})
}
