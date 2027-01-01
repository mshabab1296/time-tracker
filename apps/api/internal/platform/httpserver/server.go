package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/fortune-tech/time-tracker/apps/api/internal/auth"
	"github.com/fortune-tech/time-tracker/apps/api/internal/imports"
	"github.com/fortune-tech/time-tracker/apps/api/internal/integrations/jira"
	"github.com/fortune-tech/time-tracker/apps/api/internal/organizations"
	platformemail "github.com/fortune-tech/time-tracker/apps/api/internal/platform/email"
	"github.com/fortune-tech/time-tracker/apps/api/internal/reporting"
	"github.com/fortune-tech/time-tracker/apps/api/internal/tickets"
	"github.com/fortune-tech/time-tracker/apps/api/internal/timetracking"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(database *pgxpool.Pool, logger *slog.Logger, sender platformemail.Sender, webBaseURL string, cookieSecure bool) http.Handler {
	mux := http.NewServeMux()
	metrics := newRequestMetrics()
	mux.HandleFunc("GET /metrics", metrics.serveHTTP)
	mux.HandleFunc("GET /health/live", live)
	mux.HandleFunc("GET /health/ready", ready(database))
	mux.HandleFunc("GET /api/v1", apiRoot)
	mux.Handle("POST /api/v1/auth/register", auth.RegisterHandler{Database: database, Email: sender, WebBaseURL: webBaseURL})
	mux.Handle("POST /api/v1/auth/verify-email", auth.VerifyEmailHandler{Database: database})
	mux.Handle("POST /api/v1/auth/login", auth.LoginHandler{Database: database, CookieSecure: cookieSecure})
	mux.Handle("POST /api/v1/auth/logout", auth.LogoutHandler{Database: database, CookieSecure: cookieSecure})
	mux.Handle("GET /api/v1/auth/me", auth.MeHandler{Database: database})
	mux.Handle("PATCH /api/v1/profile", auth.ProfileHandler{Database: database})
	mux.Handle("POST /api/v1/auth/password-reset/request", auth.PasswordResetRequestHandler{Database: database, Email: sender, WebBaseURL: webBaseURL})
	mux.Handle("POST /api/v1/auth/password-reset/confirm", auth.PasswordResetConfirmHandler{Database: database})
	mux.Handle("POST /api/v1/auth/resend-verification", auth.ResendVerificationHandler{Database: database, Email: sender, WebBaseURL: webBaseURL})
	mux.Handle("POST /api/v1/organizations", organizations.CreateHandler{Database: database})
	mux.Handle("GET /api/v1/organizations", organizations.ListHandler{Database: database})
	mux.Handle("PATCH /api/v1/organizations/{organizationID}", organizations.UpdateHandler{Database: database})
	mux.Handle("GET /api/v1/organizations/{organizationID}/members", organizations.MembersHandler{Database: database})
	mux.Handle("DELETE /api/v1/organizations/{organizationID}/members/{userID}", organizations.RemoveMemberHandler{Database: database})
	mux.Handle("PATCH /api/v1/organizations/{organizationID}/members/{userID}/role", organizations.MemberRoleHandler{Database: database})
	mux.Handle("GET /api/v1/organizations/{organizationID}/projects", organizations.ProjectsHandler{Database: database})
	mux.Handle("POST /api/v1/organizations/{organizationID}/projects", organizations.ProjectsHandler{Database: database})
	mux.Handle("PATCH /api/v1/organizations/{organizationID}/projects/{projectID}", organizations.ProjectHandler{Database: database})
	mux.Handle("DELETE /api/v1/organizations/{organizationID}/projects/{projectID}", organizations.ProjectHandler{Database: database})
	mux.Handle("POST /api/v1/organizations/{organizationID}/projects/{projectID}/assignments/{userID}", organizations.AssignmentHandler{Database: database})
	mux.Handle("DELETE /api/v1/organizations/{organizationID}/projects/{projectID}/assignments/{userID}", organizations.AssignmentHandler{Database: database})
	mux.Handle("GET /api/v1/organizations/{organizationID}/tags", organizations.TagsHandler{Database: database})
	mux.Handle("POST /api/v1/organizations/{organizationID}/tags", organizations.TagsHandler{Database: database})
	mux.Handle("PATCH /api/v1/organizations/{organizationID}/tags/{tagID}", organizations.TagHandler{Database: database})
	mux.Handle("DELETE /api/v1/organizations/{organizationID}/tags/{tagID}", organizations.TagHandler{Database: database})
	mux.HandleFunc("GET /api/v1/organizations/{organizationID}/tickets", tickets.Handler{Database: database}.List)
	mux.HandleFunc("POST /api/v1/organizations/{organizationID}/tickets", tickets.Handler{Database: database}.Create)
	mux.HandleFunc("GET /api/v1/organizations/{organizationID}/tickets/{ticketID}", tickets.Handler{Database: database}.Get)
	mux.HandleFunc("PATCH /api/v1/organizations/{organizationID}/tickets/{ticketID}", tickets.Handler{Database: database}.Update)
	mux.HandleFunc("DELETE /api/v1/organizations/{organizationID}/tickets/{ticketID}", tickets.Handler{Database: database}.Delete)
	mux.HandleFunc("GET /api/v1/organizations/{organizationID}/jira-connection", jira.Handler{Database: database}.Get)
	mux.HandleFunc("POST /api/v1/organizations/{organizationID}/jira-connection", jira.Handler{Database: database}.Connect)
	mux.HandleFunc("DELETE /api/v1/organizations/{organizationID}/jira-connection", jira.Handler{Database: database}.Disconnect)
	mux.HandleFunc("POST /api/v1/integrations/jira/webhooks/{connectionID}", jira.Handler{Database: database}.Webhook)
	mux.Handle("POST /api/v1/organizations/{organizationID}/invitations", organizations.InvitationCreateHandler{Database: database, Email: sender, WebBaseURL: webBaseURL})
	mux.Handle("GET /api/v1/organizations/{organizationID}/invitations", organizations.OrganizationInvitationListHandler{Database: database})
	mux.Handle("POST /api/v1/organizations/{organizationID}/invitations/{invitationID}/resend", organizations.InvitationResendHandler{Database: database, Email: sender, WebBaseURL: webBaseURL})
	mux.Handle("DELETE /api/v1/organizations/{organizationID}/invitations/{invitationID}", organizations.InvitationCancelHandler{Database: database})
	mux.Handle("GET /api/v1/invitations", organizations.InvitationListHandler{Database: database})
	mux.Handle("POST /api/v1/invitations/accept-token", organizations.InvitationTokenAcceptHandler{Database: database})
	mux.Handle("POST /api/v1/invitations/{invitationID}/{decision}", organizations.InvitationDecisionHandler{Database: database})
	mux.HandleFunc("POST /api/v1/timer/start", timetracking.Handler{Database: database}.Start)
	mux.HandleFunc("POST /api/v1/timer/pause", timetracking.Handler{Database: database}.Pause)
	mux.HandleFunc("POST /api/v1/timer/resume", timetracking.Handler{Database: database}.Resume)
	mux.HandleFunc("POST /api/v1/timer/stop", timetracking.Handler{Database: database}.Stop)
	mux.HandleFunc("PATCH /api/v1/timer/active", timetracking.Handler{Database: database}.UpdateActive)
	mux.HandleFunc("GET /api/v1/timer/active", timetracking.Handler{Database: database}.Active)
	mux.HandleFunc("GET /api/v1/timer/active/self", timetracking.Handler{Database: database}.OwnActive)
	mux.HandleFunc("GET /api/v1/time-entries/today", timetracking.Handler{Database: database}.TodayEntries)
	mux.HandleFunc("GET /api/v1/time-entries/week-summary", timetracking.Handler{Database: database}.WeekSummary)
	mux.HandleFunc("POST /api/v1/time-entries/manual", timetracking.Handler{Database: database}.CreateManual)
	mux.HandleFunc("GET /api/v1/time-entries", timetracking.Handler{Database: database}.ListCompleted)
	mux.HandleFunc("POST /api/v1/organizations/{organizationID}/timesheet-imports/preview", imports.Handler{Database: database}.Preview)
	mux.HandleFunc("POST /api/v1/organizations/{organizationID}/timesheet-imports", imports.Handler{Database: database}.Commit)
	mux.HandleFunc("GET /api/v1/organizations/{organizationID}/timesheet-imports", imports.Handler{Database: database}.List)
	mux.HandleFunc("DELETE /api/v1/organizations/{organizationID}/timesheet-imports/{importID}", imports.Handler{Database: database}.Delete)
	mux.HandleFunc("GET /api/v1/time-entries/{entryID}", timetracking.Handler{Database: database}.CompletedDetail)
	mux.HandleFunc("PATCH /api/v1/time-entries/{entryID}", timetracking.Handler{Database: database}.UpdateCompleted)
	mux.HandleFunc("DELETE /api/v1/time-entries/{entryID}", timetracking.Handler{Database: database}.DeleteCompleted)
	mux.HandleFunc("GET /api/v1/time-entries/{entryID}/split", timetracking.Handler{Database: database}.SplitSource)
	mux.HandleFunc("POST /api/v1/time-entries/{entryID}/split/preview", timetracking.Handler{Database: database}.PreviewSplit)
	mux.HandleFunc("POST /api/v1/time-entries/{entryID}/split", timetracking.Handler{Database: database}.Split)
	mux.HandleFunc("PUT /api/v1/time-entries/{entryID}/events", timetracking.Handler{Database: database}.UpdateTimerEvents)
	mux.HandleFunc("GET /api/v1/reports/entries", reporting.Handler{Database: database}.Entries)
	mux.HandleFunc("GET /api/v1/reports/summary", reporting.Handler{Database: database}.Summary)
	mux.HandleFunc("GET /api/v1/reports/analytics", reporting.Handler{Database: database}.Analytics)
	mux.HandleFunc("GET /api/v1/reports/export", reporting.Handler{Database: database}.Export)
	return metrics.observe(withRequestLogging(logger, mux))
}

func live(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}, "error": nil, "meta": map[string]any{}})
}

func ready(database *pgxpool.Pool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ctx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
		defer cancel()
		if err := database.Ping(ctx); err != nil {
			writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"data": nil, "error": map[string]string{"code": "SERVICE_UNAVAILABLE", "message": "Service is not ready."}, "meta": map[string]any{}})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}, "error": nil, "meta": map[string]any{}})
	}
}

func apiRoot(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"data": map[string]string{"service": "timetracker-api"}, "error": nil, "meta": map[string]any{}})
}

func withRequestLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := request.Header.Get("X-Request-ID")
		if !validRequestID(requestID) {
			requestID = uuid.NewString()
		}
		writer.Header().Set("X-Request-ID", requestID)
		startedAt := time.Now()
		response := &statusWriter{ResponseWriter: writer}
		defer func() {
			if recovered := recover(); recovered != nil {
				// Panic values can contain secrets. Record only safe request context.
				logger.Error("request panic recovered", "requestId", requestID, "method", request.Method, "path", request.URL.Path)
				if response.status == 0 {
					writeJSON(response, http.StatusInternalServerError, map[string]any{"data": nil, "error": map[string]string{"code": "INTERNAL_ERROR", "message": "Unable to process the request."}, "meta": map[string]string{"requestId": requestID}})
				}
			}
			level := slog.LevelInfo
			if response.code() >= 500 {
				level = slog.LevelError
			}
			logger.Log(request.Context(), level, "request completed", "requestId", requestID, "method", request.Method, "path", request.URL.Path, "status", response.code(), "durationMs", time.Since(startedAt).Milliseconds())
		}()
		next.ServeHTTP(response, request)
	})
}

func validRequestID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' || char == ':' {
			continue
		}
		return false
	}
	return true
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}
