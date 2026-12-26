package timetracking

import "time"

const maximumSplitMinutes = 10 * 366 * 24 * 60

const (
	splitPointInvalid = "Choose one way to split: the first task's duration, its end time and/or the new task's start time, or the new task's duration."
	splitOutsideEntry = "The split must fall inside the original entry."
	splitEmptyPart    = "Both parts need some tracked time. Choose a different split point."
	splitWrongOrder   = "The new task cannot start before the first task ends."
	splitManualMinute = "Manual entries can only be split on a whole minute."
	splitInvalidEvent = "The timer event history is invalid."
)

// splitPoint holds exactly one of the three ways to say where a split falls.
type splitPoint struct {
	FirstDurationMinutes  *int64     `json:"firstDurationMinutes"`
	FirstEndedAt          *time.Time `json:"firstEndedAt"`
	SecondStartedAt       *time.Time `json:"secondStartedAt"`
	SecondDurationMinutes *int64     `json:"secondDurationMinutes"`
	// AsOf is the moment an earlier preview counted back from, so that saving a
	// running timer's split gives the times the user confirmed.
	AsOf *time.Time `json:"asOf"`
}

type splitSource struct {
	SourceType string
	Status     string
	StartedAt  time.Time
	EndedAt    *time.Time
	Events     []timerEvent
}

// splitPart is one resulting entry. EndedAt is nil while a timer is active.
type splitPart struct {
	Status          string
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds int64
	Events          []timerEvent
}

type workInterval struct{ from, to time.Time }

// planSplit works out both parts without touching the database. Durations count
// tracked time only, so pauses are skipped. A boundary inside a pause is trimmed
// to the work on either side of it. The returned text explains a rejection.
func planSplit(source splitSource, point splitPoint, now time.Time) (splitPart, splitPart, string) {
	end := now
	if source.EndedAt != nil {
		end = *source.EndedAt
	}
	firstEnd, secondStart, problem := splitBoundaries(source, point, end)
	if problem != "" {
		return splitPart{}, splitPart{}, problem
	}
	if firstEnd.After(secondStart) {
		return splitPart{}, splitPart{}, splitWrongOrder
	}
	if firstEnd.Before(source.StartedAt) || secondStart.After(end) {
		return splitPart{}, splitPart{}, splitOutsideEntry
	}
	if !firstEnd.After(source.StartedAt) || !secondStart.Before(end) {
		return splitPart{}, splitPart{}, splitEmptyPart
	}

	first := splitPart{Status: "STOPPED", StartedAt: source.StartedAt, EndedAt: &firstEnd}
	second := splitPart{Status: source.Status, StartedAt: secondStart, EndedAt: source.EndedAt}
	if source.SourceType == "MANUAL" {
		if !validManualTimestamp(firstEnd) || !validManualTimestamp(secondStart) {
			return splitPart{}, splitPart{}, splitManualMinute
		}
		first.DurationSeconds = int64(firstEnd.Sub(source.StartedAt).Seconds())
		second.DurationSeconds = int64(end.Sub(secondStart).Seconds())
		return first, second, ""
	}

	first.Events = eventsBefore(source.Events, firstEnd)
	second.Events = eventsFrom(source.Events, secondStart)
	if len(second.Events) == 0 {
		return splitPart{}, splitPart{}, splitEmptyPart
	}
	first.EndedAt = &first.Events[len(first.Events)-1].At
	second.StartedAt = second.Events[0].At
	var firstValid, secondValid bool
	first.DurationSeconds, firstValid = duration(first.Events, *first.EndedAt)
	second.DurationSeconds, secondValid = duration(second.Events, end)
	if !firstValid || !secondValid {
		return splitPart{}, splitPart{}, splitInvalidEvent
	}
	if first.DurationSeconds <= 0 || second.DurationSeconds <= 0 {
		return splitPart{}, splitPart{}, splitEmptyPart
	}
	return first, second, ""
}

func splitBoundaries(source splitSource, point splitPoint, end time.Time) (time.Time, time.Time, string) {
	byTime := point.FirstEndedAt != nil || point.SecondStartedAt != nil
	choices := 0
	for _, chosen := range []bool{point.FirstDurationMinutes != nil, byTime, point.SecondDurationMinutes != nil} {
		if chosen {
			choices++
		}
	}
	if choices != 1 {
		return time.Time{}, time.Time{}, splitPointInvalid
	}
	if byTime {
		firstEnd, secondStart := point.FirstEndedAt, point.SecondStartedAt
		if firstEnd == nil {
			firstEnd = secondStart
		}
		if secondStart == nil {
			secondStart = firstEnd
		}
		return firstEnd.UTC(), secondStart.UTC(), ""
	}

	minutes := point.FirstDurationMinutes
	if minutes == nil {
		minutes = point.SecondDurationMinutes
	}
	if *minutes <= 0 {
		return time.Time{}, time.Time{}, splitEmptyPart
	}
	if *minutes > maximumSplitMinutes {
		return time.Time{}, time.Time{}, splitOutsideEntry
	}
	remaining := time.Duration(*minutes) * time.Minute
	if point.SecondDurationMinutes != nil && point.AsOf != nil && source.Status == "RUNNING" {
		if point.AsOf.After(end) || point.AsOf.Before(source.StartedAt) {
			return time.Time{}, time.Time{}, splitOutsideEntry
		}
		end = point.AsOf.UTC()
	}
	intervals := workIntervals(source, end)
	if point.FirstDurationMinutes != nil {
		for _, interval := range intervals {
			worked := interval.to.Sub(interval.from)
			if remaining <= worked {
				at := interval.from.Add(remaining)
				return at, at, ""
			}
			remaining -= worked
		}
		return time.Time{}, time.Time{}, splitOutsideEntry
	}
	for index := len(intervals) - 1; index >= 0; index-- {
		interval := intervals[index]
		worked := interval.to.Sub(interval.from)
		if remaining <= worked {
			at := interval.to.Add(-remaining)
			return at, at, ""
		}
		remaining -= worked
	}
	return time.Time{}, time.Time{}, splitOutsideEntry
}

// workIntervals lists the stretches of tracked time, leaving out pauses.
func workIntervals(source splitSource, end time.Time) []workInterval {
	if source.SourceType == "MANUAL" {
		return []workInterval{{source.StartedAt, end}}
	}
	intervals := make([]workInterval, 0, len(source.Events)/2+1)
	var from *time.Time
	add := func(to time.Time) {
		if from != nil && to.After(*from) {
			intervals = append(intervals, workInterval{*from, to})
		}
		from = nil
	}
	for _, event := range source.Events {
		if event.Type == "START" || event.Type == "RESUME" {
			at := event.At
			from = &at
		} else {
			add(event.At)
		}
	}
	add(end)
	return intervals
}

// eventsBefore returns the history of the first part, always ending in STOP. If
// the boundary falls in a pause, the part stops where that pause began.
func eventsBefore(events []timerEvent, boundary time.Time) []timerEvent {
	kept := make([]timerEvent, 0, len(events)+1)
	for _, event := range events {
		if event.Type == "STOP" || !event.At.Before(boundary) {
			break
		}
		kept = append(kept, event)
	}
	if last := len(kept) - 1; last >= 0 && kept[last].Type == "PAUSE" {
		kept[last].Type = "STOP"
		return kept
	}
	return append(kept, timerEvent{Type: "STOP", At: boundary})
}

// eventsFrom returns the history of the second part, starting with START. If the
// boundary falls in a pause, the part starts at the next RESUME. It returns nil
// when no work follows the boundary.
func eventsFrom(events []timerEvent, boundary time.Time) []timerEvent {
	next, running := 0, false
	for next < len(events) && !events[next].At.After(boundary) {
		running = events[next].Type == "START" || events[next].Type == "RESUME"
		next++
	}
	if !running {
		if next >= len(events) || events[next].Type != "RESUME" {
			return nil
		}
		boundary = events[next].At
		next++
	}
	return append([]timerEvent{{Type: "START", At: boundary}}, events[next:]...)
}
