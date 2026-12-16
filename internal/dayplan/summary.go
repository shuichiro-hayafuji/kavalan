package dayplan

import (
	"slices"
	"sort"
)

// RecordedDay は本人が確定した計画。外部カレンダーへの登録成否とは区別する。
type RecordedDay struct {
	Date   string
	Events []Decision
	Missed []string
}
type PlanLine struct {
	Date, Title string
	Start, End  int
	Missed      bool
}
type WeekSummary struct {
	Planned, Missed int
	Plans           []PlanLine `json:",omitempty"`
}

// SummarizeWeek は詳細を開いたときだけ予定の件名と時間を返す。
func SummarizeWeek(days []RecordedDay, start, end string, detail bool) (WeekSummary, error) {
	var out WeekSummary
	for _, day := range days {
		if !dateOK(day.Date) {
			return WeekSummary{}, ErrSelection
		}
		if day.Date < start || day.Date > end {
			continue
		}
		for _, v := range day.Events {
			if v.When == nil {
				return WeekSummary{}, ErrSelection
			}
			missed := slices.Contains(day.Missed, v.ID)
			out.Planned++
			if missed {
				out.Missed++
			}
			if detail {
				out.Plans = append(out.Plans, PlanLine{day.Date, v.Title, v.When.Start, v.When.End, missed})
			}
		}
	}
	sort.Slice(out.Plans, func(i, j int) bool {
		a, b := out.Plans[i], out.Plans[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		if a.End != b.End {
			return a.End < b.End
		}
		return !a.Missed && b.Missed
	})
	return out, nil
}

// ScheduleSummary は相談用の件数だけを保持し、件名や外部IDを含めない。
type ScheduleSummary struct{ Plans, Placed, Unplaced int }

func (s *ScheduleSummary) Count(plan Plan) {
	s.Plans++
	for _, d := range plan.Decisions {
		if d.When == nil {
			s.Unplaced++
		} else {
			s.Placed++
		}
	}
}
