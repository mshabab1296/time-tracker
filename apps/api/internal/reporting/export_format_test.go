package reporting

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestReportExportsContainCompleteDetailedAndGroupedData(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	first, second := uuid.New(), uuid.New()
	data := reportData{
		Request: reportRequest{Timezone: "UTC", Location: time.UTC, Start: start, End: start, DateGrouping: "day", GroupBy: []string{"project"}},
		Entries: []reportEntry{
			{ID: first, UserName: "Member", ProjectName: "Project A", Description: "=Review & plan", SourceType: "MANUAL", StartedAt: start.Add(time.Hour), EndedAt: start.Add(2 * time.Hour), TicketReferences: []string{"APP-1"}},
			{ID: second, UserName: "Member", ProjectName: "Project A", Description: "Fix ünicode", SourceType: "TIMER", StartedAt: start.Add(3 * time.Hour), EndedAt: start.Add(4 * time.Hour)},
		},
		Duration: map[uuid.UUID]int64{first: 3600, second: 3600},
		Total:    7200,
	}
	grouped := []summaryRow{{Values: []groupValue{{Dimension: "project", Key: "project-a", Label: "Project A"}}, DurationSeconds: 7200}}
	for _, summaryMode := range []bool{false, true} {
		for _, format := range []string{"csv", "excel", "pdf", "json"} {
			t.Run(format+"/"+map[bool]string{false: "detailed", true: "summary"}[summaryMode], func(t *testing.T) {
				content, contentType, extension, err := renderExport(format, data, grouped, summaryMode)
				if err != nil || len(content) == 0 || contentType == "" || extension == "" {
					t.Fatalf("renderExport() = %d bytes, %q, %q, %v", len(content), contentType, extension, err)
				}
				switch format {
				case "csv":
					if !strings.Contains(string(content), "Project A") || !summaryMode && !strings.Contains(string(content), "'=Review & plan") {
						t.Fatalf("incomplete CSV: %s", content)
					}
				case "excel":
					archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
					if err != nil {
						t.Fatal(err)
					}
					var sheet []byte
					for _, file := range archive.File {
						if file.Name != "xl/worksheets/sheet1.xml" {
							continue
						}
						reader, err := file.Open()
						if err != nil {
							t.Fatal(err)
						}
						sheet, err = io.ReadAll(reader)
						_ = reader.Close()
						if err != nil {
							t.Fatal(err)
						}
					}
					var parsed struct {
						Rows []struct{} `xml:"sheetData>row"`
					}
					if err := xml.Unmarshal(sheet, &parsed); err != nil || len(parsed.Rows) != map[bool]int{false: 3, true: 2}[summaryMode] {
						t.Fatalf("invalid workbook rows=%d: %v", len(parsed.Rows), err)
					}
					if !strings.Contains(string(sheet), "Project A") || !summaryMode && !strings.Contains(string(sheet), "=Review &amp; plan") {
						t.Fatalf("missing inline text in workbook: %s", sheet)
					}
				case "pdf":
					if !bytes.HasPrefix(content, []byte("%PDF-")) || !bytes.Contains(content, []byte("%%EOF")) {
						t.Fatal("PDF structure is missing")
					}
				case "json":
					var payload struct {
						View  string            `json:"view"`
						Items []json.RawMessage `json:"items"`
					}
					if err := json.Unmarshal(content, &payload); err != nil || len(payload.Items) != map[bool]int{false: 2, true: 1}[summaryMode] {
						t.Fatalf("invalid JSON items=%d: %v", len(payload.Items), err)
					}
				}
			})
		}
	}
}
