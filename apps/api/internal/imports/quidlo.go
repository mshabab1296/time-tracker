package imports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// Row is one dated duration from a Quidlo summary export. Quidlo does not
// provide start or end timestamps, so neither is inferred here.
type Row struct {
	SourceRow       int    `json:"sourceRow"`
	Date            string `json:"date"`
	Person          string `json:"person"`
	Project         string `json:"project"`
	Description     string `json:"description"`
	Tags            string `json:"tags"`
	DurationSeconds int64  `json:"durationSeconds"`
}

type sharedString struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

type worksheet struct {
	Rows []struct {
		Number int `xml:"r,attr"`
		Cells  []struct {
			Reference string `xml:"r,attr"`
			Type      string `xml:"t,attr"`
			Value     string `xml:"v"`
			Inline    struct {
				Text string `xml:"t"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

const maxWorkbookBytes = 5 << 20
const maxPartBytes = 20 << 20
const maxImportRows = 10000

func ParseQuidloXLSX(data []byte) ([]Row, error) {
	if len(data) == 0 || len(data) > maxWorkbookBytes {
		return nil, fmt.Errorf("workbook must be at most 5 MB")
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a valid XLSX workbook")
	}
	parts := make(map[string][]byte)
	for _, file := range archive.File {
		if file.Name != "xl/sharedStrings.xml" && file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		if file.UncompressedSize64 > maxPartBytes {
			return nil, fmt.Errorf("workbook part is too large")
		}
		reader, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("cannot read workbook")
		}
		part, readErr := io.ReadAll(io.LimitReader(reader, maxPartBytes+1))
		_ = reader.Close()
		if readErr != nil || len(part) > maxPartBytes {
			return nil, fmt.Errorf("workbook part is too large")
		}
		parts[file.Name] = part
	}
	if len(parts["xl/worksheets/sheet1.xml"]) == 0 {
		return nil, fmt.Errorf("first worksheet is missing")
	}
	var shared struct {
		Items []sharedString `xml:"si"`
	}
	if part := parts["xl/sharedStrings.xml"]; len(part) > 0 {
		if err := xml.Unmarshal(part, &shared); err != nil {
			return nil, fmt.Errorf("shared strings are invalid")
		}
	}
	var sheet worksheet
	if err := xml.Unmarshal(parts["xl/worksheets/sheet1.xml"], &sheet); err != nil {
		return nil, fmt.Errorf("worksheet is invalid")
	}
	if len(sheet.Rows) == 0 || len(sheet.Rows) > maxImportRows+100 {
		return nil, fmt.Errorf("workbook has no rows or too many rows")
	}
	result := make([]Row, 0, len(sheet.Rows))
	for index, raw := range sheet.Rows {
		values := make([]string, 7)
		for _, cell := range raw.Cells {
			column := columnIndex(cell.Reference)
			if column < 0 || column >= len(values) {
				continue
			}
			value := cell.Value
			switch cell.Type {
			case "s":
				stringIndex, err := strconv.Atoi(value)
				if err != nil || stringIndex < 0 || stringIndex >= len(shared.Items) {
					return nil, fmt.Errorf("row %d has an invalid string", index+1)
				}
				item := shared.Items[stringIndex]
				value = item.Text
				for _, run := range item.Runs {
					value += run.Text
				}
			case "inlineStr":
				value = cell.Inline.Text
			}
			values[column] = strings.TrimSpace(value)
		}
		rowNumber := raw.Number
		if rowNumber == 0 {
			rowNumber = index + 1
		}
		if index == 0 {
			expected := []string{"month", "date", "person", "duration", "tasks", "project", "tags"}
			for col, name := range expected {
				if !strings.EqualFold(values[col], name) {
					return nil, fmt.Errorf("expected Quidlo columns: month, date, person, duration, tasks, project, tags")
				}
			}
			continue
		}
		// Quidlo writes a whole-period total and month section headings. Neither
		// represents a time entry.
		if values[1] == "" {
			continue
		}
		date, err := time.Parse("2006-01-02", values[1])
		if err != nil || date.Format("2006-01-02") != values[1] {
			return nil, fmt.Errorf("row %d has an invalid date", rowNumber)
		}
		hours, err := strconv.ParseFloat(values[3], 64)
		if err != nil || math.IsNaN(hours) || math.IsInf(hours, 0) || hours <= 0 {
			return nil, fmt.Errorf("row %d has an invalid decimal-hour duration", rowNumber)
		}
		minutes := int64(math.Round(hours * 60))
		if minutes < 1 {
			return nil, fmt.Errorf("row %d duration rounds to zero minutes", rowNumber)
		}
		if minutes > 24*60 {
			return nil, fmt.Errorf("row %d has more than 24 hours", rowNumber)
		}
		if values[2] == "" || values[5] == "" || values[4] == "" || len([]rune(values[4])) > 200 {
			return nil, fmt.Errorf("row %d needs a person, project, and task of at most 200 characters", rowNumber)
		}
		result = append(result, Row{SourceRow: rowNumber, Date: values[1], Person: values[2], Project: values[5], Description: values[4], Tags: values[6], DurationSeconds: minutes * 60})
	}
	if len(result) == 0 || len(result) > maxImportRows {
		return nil, fmt.Errorf("workbook has no work rows or too many work rows")
	}
	return result, nil
}

func columnIndex(reference string) int {
	value := 0
	for _, letter := range reference {
		if letter < 'A' || letter > 'Z' {
			break
		}
		value = value*26 + int(letter-'A'+1)
	}
	return value - 1
}
