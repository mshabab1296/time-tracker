package jira

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type issueCreated struct {
	Event string `json:"webhookEvent"`
	Issue struct {
		ID     string `json:"id"`
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
		} `json:"fields"`
	} `json:"issue"`
}

func (h Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	connectionID, err := uuid.Parse(r.PathValue("connectionID"))
	if err != nil || connectionID == uuid.Nil {
		fail(w, 401, "INVALID_WEBHOOK", "Webhook authentication failed.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		fail(w, 413, "WEBHOOK_TOO_LARGE", "Webhook body is too large.")
		return
	}
	var org, actor uuid.UUID
	var secret string
	err = h.Database.QueryRow(r.Context(), `SELECT organization_id, created_by_user_id, webhook_secret FROM jira_connections WHERE id=$1`, connectionID).Scan(&org, &actor, &secret)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 401, "INVALID_WEBHOOK", "Webhook authentication failed.")
		return
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	if !validSignature(secret, body, r.Header.Get("X-Hub-Signature")) {
		fail(w, 401, "INVALID_WEBHOOK", "Webhook authentication failed.")
		return
	}
	var payload issueCreated
	if json.Unmarshal(body, &payload) != nil {
		fail(w, 400, "INVALID_WEBHOOK", "Webhook body is invalid.")
		return
	}
	if payload.Event != "jira:issue_created" {
		respond(w, 200, map[string]bool{"ignored": true})
		return
	}
	payload.Issue.ID = strings.TrimSpace(payload.Issue.ID)
	payload.Issue.Key = strings.TrimSpace(payload.Issue.Key)
	payload.Issue.Fields.Summary = strings.TrimSpace(payload.Issue.Fields.Summary)
	if payload.Issue.ID == "" || len(payload.Issue.ID) > 100 || payload.Issue.Key == "" || len(payload.Issue.Key) > 100 || payload.Issue.Fields.Summary == "" {
		fail(w, 400, "INVALID_WEBHOOK", "Jira issue ID, key, and summary are required.")
		return
	}
	title := []rune(payload.Issue.Fields.Summary)
	if len(title) > 200 {
		title = title[:200]
	}
	tx, err := h.Database.Begin(r.Context())
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	defer tx.Rollback(r.Context())
	var locked uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT id FROM jira_connections WHERE id=$1 AND webhook_secret=$2 FOR UPDATE`, connectionID, secret).Scan(&locked)
	if err != nil {
		fail(w, 401, "INVALID_WEBHOOK", "Webhook authentication failed.")
		return
	}
	var ticketID uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT ticket_id FROM jira_ticket_links WHERE connection_id=$1 AND external_issue_id=$2`, connectionID, payload.Issue.ID).Scan(&ticketID)
	if err == nil {
		respond(w, 200, map[string]any{"ticketId": ticketID, "created": false})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	ticketID, err = uuid.NewV7()
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO tickets (id, organization_id, created_by_user_id, reference, title) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`, ticketID, org, actor, payload.Issue.Key, string(title)).Scan(&ticketID)
	created := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(r.Context(), `SELECT id FROM tickets WHERE organization_id=$1 AND lower(reference)=lower($2)`, org, payload.Issue.Key).Scan(&ticketID)
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO jira_ticket_links (connection_id, organization_id, external_issue_id, ticket_id) VALUES ($1,$2,$3,$4)`, connectionID, org, payload.Issue.ID, ticketID)
	if duplicate(err) {
		fail(w, 409, "JIRA_ISSUE_CONFLICT", "This ticket is linked to another Jira issue.")
		return
	}
	if err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	action := "TICKET_LINKED_FROM_JIRA"
	if created {
		action = "TICKET_CREATED_FROM_JIRA"
	}
	if err = audit(r, tx, org, actor, action, "TICKET", ticketID); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "INTERNAL_ERROR", "Unable to import Jira issue.")
		return
	}
	respond(w, 200, map[string]any{"ticketId": ticketID, "created": created})
}
