package consult

import "strings"

const maxStopNames = 6

type StopTogether struct {
	Start, End string
	Categories []string
}

// 「と」は登録名にも現れる。「、」があればそれを明示的な区切りとし、
// それ以外は登録名との一致から分け方が一意に決まる場合だけ使う。
func (s Snapshot) stopNames(text string) ([]string, bool) {
	if strings.Contains(text, "、") {
		parts := strings.Split(text, "、")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts, false
	}
	if !strings.Contains(text, "と") {
		return nil, false
	}
	names := map[string]bool{}
	for _, r := range s.Schedule.Rules {
		if r.Yen < 0 && r.Category != "" {
			names[r.Category] = true
		}
	}
	type match struct {
		path      []string
		ambiguous bool
	}
	memo := map[string]match{}
	var parse func(string) match
	parse = func(rest string) match {
		if m, ok := memo[rest]; ok {
			return m
		}
		var found match
		for name := range names {
			if !strings.HasPrefix(rest, name) {
				continue
			}
			tail := strings.TrimSpace(rest[len(name):])
			var next match
			if tail != "" {
				if !strings.HasPrefix(tail, "と") {
					continue
				}
				next = parse(strings.TrimSpace(strings.TrimPrefix(tail, "と")))
				if next.path == nil && !next.ambiguous {
					continue
				}
			}
			if next.ambiguous || found.path != nil {
				found = match{ambiguous: true}
				break
			}
			found.path = append([]string{name}, next.path...)
		}
		memo[rest] = found
		return found
	}
	m := parse(text)
	return m.path, m.ambiguous || len(m.path) == 0
}

func (req StopTogether) source(result Selection) Source {
	label := strings.Join(req.Categories, "、")
	return source("複数の継続支出の終了試算", label+" ・ "+sourcePeriod(result.Start, result.End), req.description(result.Stop, false))
}

func (req StopTogether) description(stop *StopResult, exclude bool) string {
	detail := stop.describe(strings.Join(req.Categories, "、"), exclude)
	for i, day := range stop.FirstByCategory {
		if day == "" {
			day = "期間内に減らせる支払見込みを確認できません"
		} else {
			day += "から支出減"
		}
		detail += "\n" + req.Categories[i] + "　" + day
	}
	return detail
}

func (s Snapshot) groupStopReply(req StopTogether) (Reply, bool, error) {
	r := Reply{Version: s.Version, LocalPreview: true, groupStop: true}
	if s.End <= req.Start {
		r.Text = "終了日の翌日以降を試算できません。見通しの期間内で終了日を選んでください。"
		return r, true, nil
	}
	if len(req.Categories) > maxStopNames {
		r.Text = "一度に試算できるのは6件までです。"
		return r, true, nil
	}
	for _, name := range req.Categories {
		if name == "" {
			r.Text = "区切りの前後にサービス名を入力してください。"
			return r, true, nil
		}
	}
	result, e := s.stopCategories(req.Categories, req.Start, req.End)
	if e != nil {
		return Reply{}, true, e
	}
	src := req.source(result)
	r.Sources = []Source{src}
	r.Text = src.Detail
	r.stopCompared = result.Stop.Before != nil
	if r.stopCompared {
		r.stopView = &stopView{names: req.Categories, result: result.Stop}
	}
	if len(result.Stop.FirstByCategory) > 0 {
		for _, name := range req.Categories {
			r.SpendingChoices = append(r.SpendingChoices, name+"を今月末で解約したら？")
		}
	}
	return r, true, nil
}
