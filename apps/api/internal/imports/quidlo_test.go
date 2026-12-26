package imports

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func workbook(t *testing.T, sheet string) []byte {
	t.Helper()
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	file, err := archive.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(sheet)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestParseQuidloXLSXSample(t *testing.T) {
	path := os.Getenv("QUIDLO_SAMPLE")
	if path == "" {
		t.Skip("QUIDLO_SAMPLE is not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseQuidloXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, row := range rows {
		total += row.DurationSeconds
	}
	if len(rows) != 18 || total != 3306*60 {
		t.Fatalf("unexpected sample summary: %d rows, %d seconds", len(rows), total)
	}
}

func TestParseQuidloXLSXSkipsTotalsAndRoundsDecimalHours(t *testing.T) {
	header := []string{"month", "date", "person", "duration", "tasks", "project", "tags"}
	var xml strings.Builder
	xml.WriteString(`<worksheet><sheetData><row r="1">`)
	for index, name := range header {
		xml.WriteString(`<c r="` + string(rune('A'+index)) + `1" t="inlineStr"><is><t>` + name + `</t></is></c>`)
	}
	xml.WriteString(`</row><row r="2"><c r="A2" t="inlineStr"><is><t>whole period</t></is></c><c r="D2"><v>1.93</v></c></row>`)
	xml.WriteString(`<row r="3"><c r="A3" t="inlineStr"><is><t>2026-M12</t></is></c></row>`)
	xml.WriteString(`<row r="4"><c r="B4" t="inlineStr"><is><t>2026-12-01</t></is></c><c r="C4" t="inlineStr"><is><t>Jane</t></is></c><c r="D4"><v>1.93</v></c><c r="E4" t="inlineStr"><is><t>Investigation</t></is></c><c r="F4" t="inlineStr"><is><t>Core</t></is></c></row></sheetData></worksheet>`)
	rows, err := ParseQuidloXLSX(workbook(t, xml.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].SourceRow != 4 || rows[0].DurationSeconds != 116*60 || rows[0].Date != "2026-12-01" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestParseQuidloXLSXRejectsWrongColumns(t *testing.T) {
	_, err := ParseQuidloXLSX(workbook(t, `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>wrong</t></is></c></row></sheetData></worksheet>`))
	if err == nil {
		t.Fatal("expected header validation error")
	}
}

func TestParseQuidloXLSXLimitsRowsToOneDay(t *testing.T) {
	sheet := `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>month</t></is></c><c r="B1" t="inlineStr"><is><t>date</t></is></c><c r="C1" t="inlineStr"><is><t>person</t></is></c><c r="D1" t="inlineStr"><is><t>duration</t></is></c><c r="E1" t="inlineStr"><is><t>tasks</t></is></c><c r="F1" t="inlineStr"><is><t>project</t></is></c><c r="G1" t="inlineStr"><is><t>tags</t></is></c></row><row r="2"><c r="B2" t="inlineStr"><is><t>2026-12-01</t></is></c><c r="C2" t="inlineStr"><is><t>Jane</t></is></c><c r="D2"><v>HOURS</v></c><c r="E2" t="inlineStr"><is><t>Work</t></is></c><c r="F2" t="inlineStr"><is><t>Core</t></is></c></row></sheetData></worksheet>`
	if _, err := ParseQuidloXLSX(workbook(t, strings.Replace(sheet, "HOURS", "24", 1))); err != nil {
		t.Fatalf("24 hours must be accepted: %v", err)
	}
	if _, err := ParseQuidloXLSX(workbook(t, strings.Replace(sheet, "HOURS", "24.02", 1))); err == nil || !strings.Contains(err.Error(), "more than 24 hours") {
		t.Fatalf("more than 24 hours must be rejected: %v", err)
	}
}
