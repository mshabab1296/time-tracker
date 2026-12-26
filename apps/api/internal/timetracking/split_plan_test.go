package timetracking

import (
	"testing"
	"time"
)

func clock(value string) time.Time {
	at, err := time.Parse("2006-01-02 15:04:05", "2026-03-10 "+value)
	if err != nil {
		panic(err)
	}
	return at
}

func at(value string) *time.Time { result := clock(value); return &result }

func minutes(value int64) *int64 { return &value }

func describeEvents(events []timerEvent) string {
	text := ""
	for _, event := range events {
		text += event.Type + " " + event.At.Format("15:04:05") + ";"
	}
	return text
}

func TestPlanSplit(t *testing.T) {
	running := splitSource{SourceType: "TIMER", Status: "RUNNING", StartedAt: clock("11:00:00"), Events: []timerEvent{{"START", clock("11:00:00")}}}
	// 11:00-11:30 worked, paused to 11:45, then still running.
	resumed := splitSource{SourceType: "TIMER", Status: "RUNNING", StartedAt: clock("11:00:00"), Events: []timerEvent{{"START", clock("11:00:00")}, {"PAUSE", clock("11:30:00")}, {"RESUME", clock("11:45:00")}}}
	paused := splitSource{SourceType: "TIMER", Status: "PAUSED", StartedAt: clock("11:00:00"), Events: []timerEvent{{"START", clock("11:00:00")}, {"PAUSE", clock("12:30:00")}}}
	stopped := splitSource{SourceType: "TIMER", Status: "STOPPED", StartedAt: clock("11:00:00"), EndedAt: at("13:00:00"), Events: append(append([]timerEvent{}, resumed.Events...), timerEvent{"STOP", clock("13:00:00")})}
	stoppedPaused := splitSource{SourceType: "TIMER", Status: "STOPPED", StartedAt: clock("11:00:00"), EndedAt: at("13:00:00"), Events: append(append([]timerEvent{}, paused.Events...), timerEvent{"STOP", clock("13:00:00")})}
	manual := splitSource{SourceType: "MANUAL", Status: "STOPPED", StartedAt: clock("11:00:00"), EndedAt: at("13:00:00")}

	tests := []struct {
		name                      string
		source                    splitSource
		point                     splitPoint
		firstEnd, secondStart     string
		firstMinutes, secondMins  int64
		firstEvents, secondEvents string
		problem                   string
	}{
		{name: "running first duration", source: running, point: splitPoint{FirstDurationMinutes: minutes(60)}, firstEnd: "12:00:00", secondStart: "12:00:00", firstMinutes: 60, secondMins: 60, firstEvents: "START 11:00:00;STOP 12:00:00;", secondEvents: "START 12:00:00;"},
		{name: "running end only", source: running, point: splitPoint{FirstEndedAt: at("12:00:00")}, firstEnd: "12:00:00", secondStart: "12:00:00", firstMinutes: 60, secondMins: 60},
		{name: "running start only", source: running, point: splitPoint{SecondStartedAt: at("12:10:00")}, firstEnd: "12:10:00", secondStart: "12:10:00", firstMinutes: 70, secondMins: 50},
		{name: "running with gap", source: running, point: splitPoint{FirstEndedAt: at("12:00:00"), SecondStartedAt: at("12:15:00")}, firstEnd: "12:00:00", secondStart: "12:15:00", firstMinutes: 60, secondMins: 45},
		{name: "running second duration", source: running, point: splitPoint{SecondDurationMinutes: minutes(20)}, firstEnd: "12:40:00", secondStart: "12:40:00", firstMinutes: 100, secondMins: 20},
		{name: "running second duration from preview time", source: running, point: splitPoint{SecondDurationMinutes: minutes(20), AsOf: at("12:55:00")}, firstEnd: "12:35:00", secondStart: "12:35:00", firstMinutes: 95, secondMins: 25},
		{name: "first duration skips pause", source: resumed, point: splitPoint{FirstDurationMinutes: minutes(60)}, firstEnd: "12:15:00", secondStart: "12:15:00", firstMinutes: 60, secondMins: 45, firstEvents: "START 11:00:00;PAUSE 11:30:00;RESUME 11:45:00;STOP 12:15:00;", secondEvents: "START 12:15:00;"},
		{name: "second duration skips pause", source: resumed, point: splitPoint{SecondDurationMinutes: minutes(85)}, firstEnd: "11:20:00", secondStart: "11:20:00", firstMinutes: 20, secondMins: 85, secondEvents: "START 11:20:00;PAUSE 11:30:00;RESUME 11:45:00;"},
		{name: "split inside pause", source: resumed, point: splitPoint{FirstEndedAt: at("11:40:00")}, firstEnd: "11:30:00", secondStart: "11:45:00", firstMinutes: 30, secondMins: 75, firstEvents: "START 11:00:00;STOP 11:30:00;", secondEvents: "START 11:45:00;"},
		{name: "split at pause edge", source: resumed, point: splitPoint{FirstDurationMinutes: minutes(30)}, firstEnd: "11:30:00", secondStart: "11:45:00", firstMinutes: 30, secondMins: 75},
		{name: "paused stays paused", source: paused, point: splitPoint{FirstDurationMinutes: minutes(60)}, firstEnd: "12:00:00", secondStart: "12:00:00", firstMinutes: 60, secondMins: 30, secondEvents: "START 12:00:00;PAUSE 12:30:00;"},
		{name: "paused second duration", source: paused, point: splitPoint{SecondDurationMinutes: minutes(30)}, firstEnd: "12:00:00", secondStart: "12:00:00", firstMinutes: 60, secondMins: 30},
		{name: "stopped timer", source: stopped, point: splitPoint{SecondDurationMinutes: minutes(30)}, firstEnd: "12:30:00", secondStart: "12:30:00", firstMinutes: 75, secondMins: 30, secondEvents: "START 12:30:00;STOP 13:00:00;"},
		{name: "timer stopped while paused", source: stoppedPaused, point: splitPoint{FirstEndedAt: at("12:00:00")}, firstEnd: "12:00:00", secondStart: "12:00:00", firstMinutes: 60, secondMins: 30, secondEvents: "START 12:00:00;PAUSE 12:30:00;STOP 13:00:00;"},
		{name: "manual first duration", source: manual, point: splitPoint{FirstDurationMinutes: minutes(45)}, firstEnd: "11:45:00", secondStart: "11:45:00", firstMinutes: 45, secondMins: 75},
		{name: "manual gap", source: manual, point: splitPoint{FirstEndedAt: at("12:00:00"), SecondStartedAt: at("12:30:00")}, firstEnd: "12:00:00", secondStart: "12:30:00", firstMinutes: 60, secondMins: 30},
		{name: "manual second duration", source: manual, point: splitPoint{SecondDurationMinutes: minutes(45)}, firstEnd: "12:15:00", secondStart: "12:15:00", firstMinutes: 75, secondMins: 45},

		{name: "nothing chosen", source: manual, problem: splitPointInvalid},
		{name: "two choices", source: manual, point: splitPoint{FirstDurationMinutes: minutes(5), SecondDurationMinutes: minutes(5)}, problem: splitPointInvalid},
		{name: "time and duration", source: manual, point: splitPoint{FirstDurationMinutes: minutes(5), FirstEndedAt: at("12:00:00")}, problem: splitPointInvalid},
		{name: "zero duration", source: manual, point: splitPoint{FirstDurationMinutes: minutes(0)}, problem: splitEmptyPart},
		{name: "whole entry", source: manual, point: splitPoint{FirstDurationMinutes: minutes(120)}, problem: splitEmptyPart},
		{name: "whole entry for new task", source: manual, point: splitPoint{SecondDurationMinutes: minutes(120)}, problem: splitEmptyPart},
		{name: "longer than entry", source: manual, point: splitPoint{SecondDurationMinutes: minutes(121)}, problem: splitOutsideEntry},
		{name: "huge duration", source: manual, point: splitPoint{FirstDurationMinutes: minutes(1 << 62)}, problem: splitOutsideEntry},
		{name: "before entry", source: manual, point: splitPoint{FirstEndedAt: at("10:59:00")}, problem: splitOutsideEntry},
		{name: "after entry", source: manual, point: splitPoint{SecondStartedAt: at("13:01:00")}, problem: splitOutsideEntry},
		{name: "at entry start", source: manual, point: splitPoint{FirstEndedAt: at("11:00:00")}, problem: splitEmptyPart},
		{name: "in the future", source: running, point: splitPoint{SecondStartedAt: at("13:00:01")}, problem: splitOutsideEntry},
		{name: "preview time in the future", source: running, point: splitPoint{SecondDurationMinutes: minutes(5), AsOf: at("13:30:00")}, problem: splitOutsideEntry},
		{name: "wrong order", source: manual, point: splitPoint{FirstEndedAt: at("12:30:00"), SecondStartedAt: at("12:00:00")}, problem: splitWrongOrder},
		{name: "manual seconds", source: manual, point: splitPoint{FirstEndedAt: at("12:00:30")}, problem: splitManualMinute},
		{name: "inside final pause", source: paused, point: splitPoint{FirstEndedAt: at("12:45:00")}, problem: splitEmptyPart},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			first, second, problem := planSplit(test.source, test.point, clock("13:00:00"))
			if problem != test.problem {
				t.Fatalf("problem=%q want %q", problem, test.problem)
			}
			if problem != "" {
				return
			}
			if got := first.EndedAt.Format("15:04:05"); got != test.firstEnd {
				t.Errorf("first ends %s want %s", got, test.firstEnd)
			}
			if got := second.StartedAt.Format("15:04:05"); got != test.secondStart {
				t.Errorf("second starts %s want %s", got, test.secondStart)
			}
			if first.DurationSeconds != test.firstMinutes*60 || second.DurationSeconds != test.secondMins*60 {
				t.Errorf("durations=%d,%d seconds want %d,%d minutes", first.DurationSeconds, second.DurationSeconds, test.firstMinutes, test.secondMins)
			}
			if first.Status != "STOPPED" || second.Status != test.source.Status || second.EndedAt != test.source.EndedAt {
				t.Errorf("statuses=%s,%s end=%v", first.Status, second.Status, second.EndedAt)
			}
			if got := describeEvents(first.Events); test.firstEvents != "" && got != test.firstEvents {
				t.Errorf("first events %s want %s", got, test.firstEvents)
			}
			if got := describeEvents(second.Events); test.secondEvents != "" && got != test.secondEvents {
				t.Errorf("second events %s want %s", got, test.secondEvents)
			}
		})
	}
}
