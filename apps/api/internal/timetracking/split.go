package timetracking

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type splitPreviewRequest struct {
	splitPoint
	ExpectedUpdatedAt time.Time `json:"expectedUpdatedAt"`
}

type splitRequest struct {
	splitPreviewRequest
	ProjectID   uuid.UUID   `json:"projectId"`
	TicketIDs   []uuid.UUID `json:"ticketIds"`
	Description string      `json:"description"`
	TagIDs      []uuid.UUID `json:"tagIds"`
}

type splittableEntry struct {
	splitSource
	ID          uuid.UUID
	UserID      uuid.UUID
	Timezone    string
	ProjectID   uuid.UUID
	ProjectName string
	Description string
	UpdatedAt   time.Time
}

// SplitSource returns the current state of an entry or active timer that its
// owner is about to split. Its updatedAt value guards the later save.
func (handler Handler) SplitSource(writer http.ResponseWriter, request *http.Request) {
	actorID, ok := auth.AuthenticatedUserIDForRead(writer, request, handler.Database)
	if !ok {
		return
	}
	organizationID, entryID, ok := splitTarget(writer, request, handler, actorID)
	if !ok {
		return
	}
	source, ok := loadSplittable(writer, request, handler.Database, organizationID, entryID, actorID, false)
	if !ok {
		return
	}
	seconds, _ := trackedSeconds(source.splitSource, time.Now().UTC())
	respond(writer, http.StatusOK, map[string]any{"id": source.ID, "sourceType": source.SourceType, "status": source.Status, "timezone": source.Timezone, "projectId": source.ProjectID, "projectName": source.ProjectName, "description": source.Description, "startedAt": source.StartedAt, "endedAt": source.EndedAt, "durationSeconds": seconds, "updatedAt": source.UpdatedAt})
}

// PreviewSplit reports both resulting parts without saving anything.
func (handler Handler) PreviewSplit(writer http.ResponseWriter, request *http.Request) {
	actorID, ok := auth.AuthenticatedUserID(writer, request, handler.Database)
	if !ok {
		return
	}
	organizationID, entryID, ok := splitTarget(writer, request, handler, actorID)
	if !ok {
		return
	}
	var input splitPreviewRequest
	if !decodeJSON(writer, request, &input) {
		return
	}
	source, ok := loadSplittable(writer, request, handler.Database, organizationID, entryID, actorID, false)
	if !ok || !splitVersionMatches(writer, source, input.ExpectedUpdatedAt) {
		return
	}
	now := time.Now().UTC()
	first, second, problem := planSplit(source.splitSource, input.splitPoint, now)
	if problem != "" {
		respondError(writer, http.StatusBadRequest, "INVALID_SPLIT", problem)
		return
	}
	respond(writer, http.StatusOK, map[string]any{"first": splitPartResponse(source.ID, first), "second": splitPartResponse(uuid.Nil, second), "asOf": now})
}

// Split divides one entry in a single transaction. The original keeps its ID and
// details and becomes the first part. The second part is a new entry which, for
// an active timer, becomes the active timer.
func (handler Handler) Split(writer http.ResponseWriter, request *http.Request) {
	actorID, ok := auth.AuthenticatedUserID(writer, request, handler.Database)
	if !ok {
		return
	}
	organizationID, entryID, ok := splitTarget(writer, request, handler, actorID)
	if !ok {
		return
	}
	var input splitRequest
	if !decodeJSON(writer, request, &input) {
		return
	}
	description, descriptionValid := normalizedDescription(input.Description)
	if !descriptionValid || input.ProjectID == uuid.Nil || !validTagIDs(input.TagIDs) || !validTicketIDs(input.TicketIDs) {
		respondError(writer, http.StatusBadRequest, "VALIDATION_ERROR", "Provide a project, task description (up to 200 characters), and up to 50 unique tags and tickets for the new task.")
		return
	}
	fail := func() {
		respondError(writer, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to split the time entry.")
	}
	tx, err := handler.Database.BeginTx(request.Context(), pgx.TxOptions{})
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(request.Context())
	if !lockUser(request, tx, actorID) {
		fail()
		return
	}
	source, ok := loadSplittable(writer, request, tx, organizationID, entryID, actorID, true)
	if !ok || !splitVersionMatches(writer, source, input.ExpectedUpdatedAt) {
		return
	}
	if !validateSelection(request, tx, actorID, organizationID, input.ProjectID, input.TagIDs) || !validTicketSelection(request, tx, organizationID, input.TicketIDs) {
		respondError(writer, http.StatusForbidden, "INVALID_ENTRY_SELECTION", "Select an assigned project, tickets, and tags from the same organization.")
		return
	}
	first, second, problem := planSplit(source.splitSource, input.splitPoint, time.Now().UTC())
	if problem != "" {
		respondError(writer, http.StatusBadRequest, "INVALID_SPLIT", problem)
		return
	}
	secondID, err := uuid.NewV7()
	if err != nil {
		fail()
		return
	}

	// The original must be shortened and stopped before the second part exists:
	// completed entries may not overlap and a user has only one active timer.
	_, err = tx.Exec(request.Context(), `UPDATE time_entries SET status = 'STOPPED', ended_at = $1, duration_seconds = $2, updated_at = clock_timestamp() WHERE id = $3`, first.EndedAt, first.DurationSeconds, source.ID)
	if err == nil {
		storedSeconds := second.DurationSeconds
		if second.EndedAt == nil {
			storedSeconds = 0 // An active timer's duration comes from its events.
		}
		_, err = tx.Exec(request.Context(), `INSERT INTO time_entries (id, organization_id, user_id, project_id, description, source_type, status, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, secondID, organizationID, actorID, input.ProjectID, description, source.SourceType, second.Status, second.StartedAt, second.EndedAt, storedSeconds)
	}
	if isOverlapConstraintViolation(err) {
		respondError(writer, http.StatusConflict, "TIME_ENTRY_OVERLAP", "The split overlaps an existing time entry.")
		return
	}
	if err == nil {
		_, err = tx.Exec(request.Context(), `DELETE FROM timer_events WHERE time_entry_id = $1`, source.ID)
	}
	if err == nil {
		err = insertTimerEvents(request, tx, source.ID, first.Events)
	}
	if err == nil {
		err = insertTimerEvents(request, tx, secondID, second.Events)
	}
	if err == nil {
		err = replaceTags(request, tx, secondID, input.TagIDs)
	}
	if err == nil {
		err = replaceTickets(request, tx, organizationID, secondID, input.TicketIDs)
	}
	if err == nil {
		err = auditSplit(request, tx, organizationID, actorID, source, first, secondID)
	}
	if err == nil {
		err = auditTimeEntry(request, tx, organizationID, actorID, "TIME_ENTRY_CREATED", secondID)
	}
	if err == nil {
		err = tx.Commit(request.Context())
	}
	if err != nil {
		fail()
		return
	}
	respond(writer, http.StatusCreated, map[string]any{"first": splitPartResponse(source.ID, first), "second": splitPartResponse(secondID, second)})
}

func splitTarget(writer http.ResponseWriter, request *http.Request, handler Handler, actorID uuid.UUID) (uuid.UUID, uuid.UUID, bool) {
	organizationID, ok := requestedOrganization(writer, request, handler, actorID)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	entryID, err := uuid.Parse(request.PathValue("entryID"))
	if err != nil || entryID == uuid.Nil {
		respondError(writer, http.StatusBadRequest, "VALIDATION_ERROR", "A time entry identifier is required.")
		return uuid.Nil, uuid.Nil, false
	}
	return organizationID, entryID, true
}

func loadSplittable(writer http.ResponseWriter, request *http.Request, database querier, organizationID, entryID, actorID uuid.UUID, forUpdate bool) (splittableEntry, bool) {
	query := `SELECT te.id, te.user_id, u.timezone, te.project_id, p.name, te.description, te.source_type, te.status, te.started_at, te.ended_at, te.updated_at
		FROM time_entries te JOIN users u ON u.id = te.user_id JOIN projects p ON p.id = te.project_id
		WHERE te.id = $1 AND te.organization_id = $2`
	if forUpdate {
		query += ` FOR UPDATE OF te`
	}
	var entry splittableEntry
	err := database.QueryRow(request.Context(), query, entryID, organizationID).Scan(&entry.ID, &entry.UserID, &entry.Timezone, &entry.ProjectID, &entry.ProjectName, &entry.Description, &entry.SourceType, &entry.Status, &entry.StartedAt, &entry.EndedAt, &entry.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(writer, http.StatusNotFound, "TIME_ENTRY_NOT_FOUND", "Time entry not found.")
		return splittableEntry{}, false
	}
	if err == nil && !canManageCompletedEntry(actorID, entry.UserID) {
		respondError(writer, http.StatusForbidden, "FORBIDDEN", "You cannot split this time entry.")
		return splittableEntry{}, false
	}
	if err == nil && entry.SourceType == "IMPORTED" {
		respondError(writer, http.StatusForbidden, "IMPORTED_ENTRY_READ_ONLY", "Imported entries have no clock times and cannot be split.")
		return splittableEntry{}, false
	}
	if err == nil {
		entry.Events, err = loadTimerEvents(request, database, entry.ID)
	}
	if err != nil {
		respondError(writer, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the time entry.")
		return splittableEntry{}, false
	}
	return entry, true
}

func loadTimerEvents(request *http.Request, database querier, entryID uuid.UUID) ([]timerEvent, error) {
	rows, err := database.Query(request.Context(), `SELECT event_type, occurred_at FROM timer_events WHERE time_entry_id = $1 ORDER BY sequence_number`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []timerEvent
	for rows.Next() {
		var event timerEvent
		if err := rows.Scan(&event.Type, &event.At); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func insertTimerEvents(request *http.Request, tx pgx.Tx, entryID uuid.UUID, events []timerEvent) error {
	for index, event := range events {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(request.Context(), `INSERT INTO timer_events (id, time_entry_id, event_type, occurred_at, sequence_number) VALUES ($1, $2, $3, $4, $5)`, id, entryID, event.Type, event.At, index+1); err != nil {
			return err
		}
	}
	return nil
}

func splitVersionMatches(writer http.ResponseWriter, entry splittableEntry, expected time.Time) bool {
	if entry.UpdatedAt.Equal(expected) {
		return true
	}
	respondError(writer, http.StatusConflict, "TIME_ENTRY_CHANGED", "This entry changed after you opened it. Close this window and open Split again.")
	return false
}

func trackedSeconds(source splitSource, now time.Time) (int64, bool) {
	if source.SourceType == "MANUAL" {
		return int64(source.EndedAt.Sub(source.StartedAt).Seconds()), true
	}
	return duration(source.Events, now)
}

func auditSplit(request *http.Request, tx pgx.Tx, organizationID, actorID uuid.UUID, source splittableEntry, first splitPart, secondID uuid.UUID) error {
	metadata, err := json.Marshal(map[string]any{
		"newEntryId": secondID,
		"status":     map[string]any{"before": source.Status, "after": first.Status},
		"endedAt":    map[string]any{"before": source.EndedAt, "after": first.EndedAt},
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(request.Context(), `INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id, metadata) VALUES ($1, $2, $3, 'TIME_ENTRY_SPLIT', 'TIME_ENTRY', $4, $5::jsonb)`, uuid.Must(uuid.NewV7()), organizationID, actorID, source.ID, string(metadata))
	return err
}

func splitPartResponse(id uuid.UUID, part splitPart) map[string]any {
	response := map[string]any{"status": part.Status, "startedAt": part.StartedAt, "endedAt": part.EndedAt, "durationSeconds": part.DurationSeconds}
	if id != uuid.Nil {
		response["id"] = id
	}
	return response
}
