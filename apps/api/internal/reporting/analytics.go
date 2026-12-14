package reporting

import (
	"net/http"
	"sort"
	"time"
)

type analyticsGroup struct {
	Key             string `json:"key"`
	Label           string `json:"label"`
	DurationSeconds int64  `json:"durationSeconds"`
}

func (handler Handler) Analytics(writer http.ResponseWriter, request *http.Request) {
	data, ok := handler.buildReport(writer, request, false)
	if !ok {
		return
	}
	grouping, groups, err := buildAnalytics(data)
	if err != nil {
		respondError(writer, http.StatusUnprocessableEntity, "REPORT_COMPLEXITY_EXCEEDED", "Narrow the date range or filters to calculate analytics.")
		return
	}
	respond(writer, http.StatusOK, map[string]any{
		"totalDurationSeconds": data.Total,
		"timezone":             data.Request.Timezone,
		"startDate":            data.Request.Start.Format("2006-01-02"),
		"endDate":              data.Request.End.Format("2006-01-02"),
		"dateGrouping":         grouping,
		"dates":                groups["date"],
		"projects":             groups["project"],
		"members":              groups["member"],
		"tickets":              groups["ticket"],
		"tags":                 groups["tag"],
	})
}

func buildAnalytics(data reportData) (string, map[string][]analyticsGroup, error) {
	grouping := "day"
	startDay := time.Date(data.Request.Start.Year(), data.Request.Start.Month(), data.Request.Start.Day(), 0, 0, 0, 0, time.UTC)
	endDay := time.Date(data.Request.End.Year(), data.Request.End.Month(), data.Request.End.Day(), 0, 0, 0, 0, time.UTC)
	days := int(endDay.Sub(startDay).Hours()/24) + 1
	if days > 180 {
		grouping = "month"
	} else if days > 45 {
		grouping = "week"
	}

	groups := make(map[string][]analyticsGroup, 5)
	for _, dimension := range []string{"date", "project", "member", "ticket", "tag"} {
		grouped := data
		grouped.Request.GroupBy = []string{dimension}
		grouped.Request.DateGrouping = grouping
		rows, err := summarize(grouped)
		if err != nil {
			return "", nil, err
		}
		items := make([]analyticsGroup, 0, len(rows))
		for _, row := range rows {
			items = append(items, analyticsGroup{Key: row.Values[0].Key, Label: row.Values[0].Label, DurationSeconds: row.DurationSeconds})
		}
		if dimension != "date" {
			sort.Slice(items, func(i, j int) bool {
				if items[i].DurationSeconds == items[j].DurationSeconds {
					return items[i].Label < items[j].Label
				}
				return items[i].DurationSeconds > items[j].DurationSeconds
			})
		}
		groups[dimension] = items
	}
	return grouping, groups, nil
}
