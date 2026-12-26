package reporting

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/goregular"
)

func renderExport(format string, data reportData, summary []summaryRow, grouped bool) ([]byte, string, string, error) {
	switch format {
	case "csv":
		var output bytes.Buffer
		writer := csv.NewWriter(&output)
		if grouped {
			writeSummaryCSV(writer, data, summary)
		} else {
			writeDetailedCSV(writer, data)
		}
		writer.Flush()
		return output.Bytes(), "text/csv; charset=utf-8", "csv", writer.Error()
	case "excel":
		output, err := renderExcel(exportRecords(data, summary, grouped), grouped)
		return output, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xlsx", err
	case "pdf":
		output, err := renderPDF(data, summary, grouped)
		return output, "application/pdf", "pdf", err
	case "json":
		output, err := renderJSON(data, summary, grouped)
		return output, "application/json; charset=utf-8", "json", err
	default:
		return nil, "", "", fmt.Errorf("unsupported report format %q", format)
	}
}

func exportRecords(data reportData, summary []summaryRow, grouped bool) [][]string {
	if !grouped {
		records := [][]string{{"Member", "Project", "Ticket", "Ticket title", "Description", "Tags", "Source", "Entry date", "Start", "End", "Duration seconds", "Duration"}}
		for _, entry := range data.Entries {
			seconds := data.Duration[entry.ID]
			start, end := reportEntryTimes(entry, data.Request.Location)
			records = append(records, []string{
				entry.UserName, entry.ProjectName, strings.Join(entry.TicketReferences, ", "),
				strings.Join(entry.TicketTitles, ", "), entry.Description, strings.Join(entry.TagNames, ", "),
				entry.SourceType, reportEntryDate(entry, data.Request.Location), start, end,
				strconv.FormatInt(seconds, 10), formatDuration(seconds),
			})
		}
		return records
	}
	header := make([]string, 0, len(data.Request.GroupBy)+2)
	for _, dimension := range data.Request.GroupBy {
		name := strings.ToUpper(dimension[:1]) + dimension[1:]
		if dimension == "date" {
			name += " (" + data.Request.DateGrouping + ")"
		}
		header = append(header, name)
	}
	header = append(header, "Duration seconds", "Duration")
	records := [][]string{header}
	for _, row := range summary {
		record := make([]string, 0, len(row.Values)+2)
		for _, value := range row.Values {
			record = append(record, value.Label)
		}
		records = append(records, append(record, strconv.FormatInt(row.DurationSeconds, 10), formatDuration(row.DurationSeconds)))
	}
	return records
}

func renderJSON(data reportData, summary []summaryRow, grouped bool) ([]byte, error) {
	groupBy := data.Request.GroupBy
	if groupBy == nil {
		groupBy = []string{}
	}
	items := any(summary)
	mode := "summary"
	if !grouped {
		mode = "detailed"
		entries := make([]map[string]any, 0, len(data.Entries))
		for _, entry := range data.Entries {
			entries = append(entries, entryResponse(entry, data.Duration[entry.ID], data.Request.Location))
		}
		items = entries
	}
	return json.MarshalIndent(map[string]any{
		"view": mode, "timezone": data.Request.Timezone,
		"startDate": data.Request.Start.Format("2006-01-02"), "endDate": data.Request.End.Format("2006-01-02"),
		"totalDurationSeconds": data.Total, "groupBy": groupBy,
		"dateGrouping": data.Request.DateGrouping, "items": items,
	}, "", "  ")
}

func renderExcel(records [][]string, grouped bool) ([]byte, error) {
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
	}
	sheetName := "Detailed"
	if grouped {
		sheetName = "Summary"
	}
	files["xl/workbook.xml"] = `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + sheetName + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels"} {
		file, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(file, files[name]); err != nil {
			return nil, err
		}
	}
	sheet, err := archive.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(sheet, `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`); err != nil {
		return nil, err
	}
	for rowIndex, record := range records {
		if _, err := fmt.Fprintf(sheet, `<row r="%d">`, rowIndex+1); err != nil {
			return nil, err
		}
		for columnIndex, value := range record {
			cell := fmt.Sprintf("%s%d", excelColumn(columnIndex), rowIndex+1)
			if rowIndex > 0 && columnIndex == len(record)-2 {
				if _, err := fmt.Fprintf(sheet, `<c r="%s"><v>%s</v></c>`, cell, value); err != nil {
					return nil, err
				}
				continue
			}
			if _, err := fmt.Fprintf(sheet, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">`, cell); err != nil {
				return nil, err
			}
			if err := xml.EscapeText(sheet, []byte(cleanXMLText(value))); err != nil {
				return nil, err
			}
			if _, err := io.WriteString(sheet, `</t></is></c>`); err != nil {
				return nil, err
			}
		}
		if _, err := io.WriteString(sheet, `</row>`); err != nil {
			return nil, err
		}
	}
	if _, err := io.WriteString(sheet, `</sheetData></worksheet>`); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func excelColumn(index int) string {
	column := ""
	for index >= 0 {
		column = string(rune('A'+index%26)) + column
		index = index/26 - 1
	}
	return column
}

func cleanXMLText(value string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) && r != '\n' && r != '\r' && r != '\t' {
			return -1
		}
		return r
	}, value)
}

func renderPDF(data reportData, summary []summaryRow, grouped bool) ([]byte, error) {
	var document gopdf.GoPdf
	document.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := document.AddTTFFontByReader("GoRegular", bytes.NewReader(goregular.TTF)); err != nil {
		return nil, err
	}
	document.AddPage()
	if err := document.SetFont("GoRegular", "", 11); err != nil {
		return nil, err
	}
	y := 44.0
	mode := "Detailed"
	if grouped {
		mode = "Summary"
	}
	for _, line := range []string{
		"Time report - " + mode,
		data.Request.Start.Format("2006-01-02") + " to " + data.Request.End.Format("2006-01-02") + " | " + data.Request.Timezone,
		"Total: " + formatDuration(data.Total),
		"",
	} {
		if err := writePDFLine(&document, line, &y); err != nil {
			return nil, err
		}
	}
	if grouped {
		for _, row := range summary {
			labels := make([]string, len(row.Values))
			for index, value := range row.Values {
				labels[index] = value.Label
			}
			if err := writePDFLine(&document, strings.Join(labels, " / ")+"  -  "+formatDuration(row.DurationSeconds), &y); err != nil {
				return nil, err
			}
		}
	} else {
		for _, entry := range data.Entries {
			if err := writePDFLine(&document, entry.Description+"  -  "+formatDuration(data.Duration[entry.ID]), &y); err != nil {
				return nil, err
			}
			start, end := reportEntryTimes(entry, data.Request.Location)
			metadataParts := []string{entry.UserName, entry.ProjectName, entry.SourceType, "Date: " + reportEntryDate(entry, data.Request.Location)}
			if start != "" {
				metadataParts = append(metadataParts, start)
			}
			if end != "" {
				metadataParts = append(metadataParts, end)
			}
			metadata := strings.Join(metadataParts, " | ")
			if err := writePDFLine(&document, metadata, &y); err != nil {
				return nil, err
			}
			for index, reference := range entry.TicketReferences {
				ticket := reference
				if index < len(entry.TicketTitles) && entry.TicketTitles[index] != "" {
					ticket += ": " + entry.TicketTitles[index]
				}
				if err := writePDFLine(&document, "Ticket: "+ticket, &y); err != nil {
					return nil, err
				}
			}
			if len(entry.TagNames) > 0 {
				if err := writePDFLine(&document, "Tags: "+strings.Join(entry.TagNames, ", "), &y); err != nil {
					return nil, err
				}
			}
			y += 5
		}
	}
	var output bytes.Buffer
	_, err := document.WriteTo(&output)
	return output.Bytes(), err
}

func writePDFLine(document *gopdf.GoPdf, text string, y *float64) error {
	if text == "" {
		*y += 12
		return nil
	}
	lines, err := document.SplitTextWithWordWrap(text, 515)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if *y > 800 {
			document.AddPage()
			*y = 44
		}
		document.SetXY(40, *y)
		if err := document.Text(line); err != nil {
			return err
		}
		*y += 15
	}
	return nil
}
