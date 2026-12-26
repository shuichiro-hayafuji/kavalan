package consult

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	session "github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	weekly "github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

// ScheduleSummary は登録済みの計画のみ。件名や外部サービスのIDを渡さない。
type ScheduleSummary = dayplan.ScheduleSummary
type ScheduleReader func(date string) (ScheduleSummary, error)

type agent struct {
	model     Next
	book      *Book
	plans     ScheduleReader
	revision  *int
	weekPlans func() ([]dayplan.RecordedDay, error)
}

func (a *agent) read(skill session.Skill, version string) (string, error) {
	if a.book == nil {
		return "", ErrStep
	}
	if skill.Kind == "予定" && a.plans != nil {
		plan, err := a.plans(skill.Date)
		if err != nil {
			return "", err
		}
		if plan.Plans == 0 {
			return "登録済みの計画はありません。外部カレンダーは未照会です。", nil
		}
		return fmt.Sprintf("登録済みの計画%d件で、時間を割り当てた活動は%d件、未割り当ては%d件です。", plan.Plans, plan.Placed, plan.Unplaced), nil
	}
	if skill.Kind == "食事" || skill.Kind == "体重" {
		health, err := a.book.Health(skill.Date)
		if err != nil {
			return "", err
		}
		if a.revision == nil {
			v := health.Revision
			a.revision = &v
		}
		if health.Revision != *a.revision || !a.current(version) {
			return "", ErrStale
		}
		for _, day := range health.Days {
			if day.Date != skill.Date {
				continue
			}
			if skill.Kind == "体重" {
				if day.Grams == 0 {
					return "体重の記録はありません。", nil
				}
				return fmt.Sprintf("体重は%.3f kgです。", float64(day.Grams)/1000), nil
			}
			if !day.Known {
				return fmt.Sprintf("食事の記録は%d件で、合計カロリーは不明です。", day.Entries), nil
			}
			if day.Partial {
				return fmt.Sprintf("食事の記録は%d件で、判明分は%d kcalです。", day.Entries, day.Kcal), nil
			}
			return fmt.Sprintf("食事の記録は%d件で、合計は%d kcalです。", day.Entries, day.Kcal), nil
		}
	}
	return "", ErrStep
}

func (a *agent) addRead(t *Turn, reply *Reply, skill session.Skill) error {
	if !slices.Contains(t.DaySkills, skill) {
		return ErrStep
	}
	request, _ := json.Marshal(struct{ DayRead session.Skill }{skill})
	for _, past := range t.History {
		if past.Request == string(request) {
			return ErrStep
		}
	}
	detail, err := a.read(skill, t.Version)
	if err != nil {
		return err
	}
	result, _ := json.Marshal(detail)
	t.History = append(t.History, Exchange{Request: string(request), Result: string(result)})
	reply.Sources = append(reply.Sources, source(skill.Kind, skill.Date, detail))
	reply.dayRead = true
	return nil
}

func (a agent) current(version string) bool {
	if a.book == nil {
		return false
	}
	a.book.mu.Lock()
	defer a.book.mu.Unlock()
	return a.book.state.Version == version && (a.revision == nil || *a.revision == a.book.daily.revision)
}

// 週次照会では指定された集計を本人だけに返す。モデルに結果を送る二度目の呼び出しは行わない。
func (a agent) weekReply(version string, skill session.Skill, detail string) (Reply, error) {
	if a.book == nil || a.weekPlans == nil {
		return Reply{}, ErrStep
	}
	if !a.current(version) {
		return Reply{}, ErrStale
	}
	reader := weekly.Reader{Week: a.book.Week, Plans: a.weekPlans}
	view, err := reader.Review(skill.Date, detail)
	if err != nil {
		return Reply{}, err
	}
	a.revision = &view.Revision
	if !a.current(version) {
		return Reply{}, ErrStale
	}
	text, err := view.Summary(detail)
	if err != nil {
		return Reply{}, err
	}
	return Reply{Version: version, weekRead: true, Text: text, Sources: []Source{source(skill.Kind, sourcePeriod(view.Start, view.End), "KAVALANに登録した記録を集計しました。")}}, nil
}

// 質問の対象と実際の照会結果を突き合わせる。未照会と記録なしを区別する。
func dailyAnswer(skills []session.Skill, sources []Source) string {
	lines := []string{skills[0].Date + "の記録です。"}
	for _, skill := range skills {
		detail := skill.Kind + "は未照会です。"
		for _, src := range sources {
			if src.Title == skill.Kind && src.Scope == skill.Date {
				detail = src.Detail
				break
			}
		}
		lines = append(lines, detail)
	}
	return strings.Join(lines, "\n")
}
