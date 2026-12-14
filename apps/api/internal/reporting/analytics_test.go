package reporting

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAnalyticsUsesFullEntriesAndPreservesLinkedGroupTotals(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	projectID, userID, firstTicket, secondTicket := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	entries := []reportEntry{
		{ID: uuid.New(), SourceType: "MANUAL", StartedAt: start.Add(time.Hour), EndedAt: start.Add(2 * time.Hour), ProjectID: projectID, ProjectName: "Project", UserID: userID, UserName: "Member", TicketIDs: []uuid.UUID{firstTicket, secondTicket}, TicketReferences: []string{"APP-1", "APP-2"}},
		{ID: uuid.New(), SourceType: "MANUAL", StartedAt: start.AddDate(0, 0, 2).Add(time.Hour), EndedAt: start.AddDate(0, 0, 2).Add(3 * time.Hour), ProjectID: projectID, ProjectName: "Project", UserID: userID, UserName: "Member"},
	}
	data := reportData{Request: reportRequest{Start: start, End: start.AddDate(0, 0, 2), RangeEnd: start.AddDate(0, 0, 3), Location: time.UTC}, Entries: entries}
	grouping, groups, err := buildAnalytics(data)
	if err != nil || grouping != "day" {
		t.Fatalf("grouping=%q err=%v", grouping, err)
	}
	if len(groups["date"]) != 2 || groups["date"][0].DurationSeconds != 3600 || groups["date"][1].DurationSeconds != 7200 {
		t.Fatalf("date groups=%+v", groups["date"])
	}
	if len(groups["project"]) != 1 || groups["project"][0].DurationSeconds != 10800 {
		t.Fatalf("project groups=%+v", groups["project"])
	}
	if len(groups["ticket"]) != 3 || groups["ticket"][0].Label != "No ticket" || groups["ticket"][0].DurationSeconds != 7200 {
		t.Fatalf("ticket groups=%+v", groups["ticket"])
	}
}
