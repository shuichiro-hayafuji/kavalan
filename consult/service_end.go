package consult

import (
	"regexp"
	"strings"
	"time"
)

var serviceEndIntent = regexp.MustCompile(`最終利用|利用終了|解約`)
var serviceEndLine = regexp.MustCompile(`^(.+?)[ 　]*(は|を|の最終利用日は)[ 　]*([0-9０-９]{4}年[0-9０-９]{1,2}月[0-9０-９]{1,2}日|[0-9０-９]{4}-[0-9０-９]{2}-[0-9０-９]{2}|今月末)[ 　]*(が最終利用日|で利用終了|で解約済み)?(?:です)?。?$`)

// 解約手続きをした日だけでは契約の最終利用日は分からない。
func (s Snapshot) serviceEnd(text string) recurringDraft {
	ask := recurringDraft{Question: "登録名と最終利用日を「動画は2032年3月31日が最終利用日」のように入力してください。解約手続きの日と利用終了日が異なる場合は利用終了日を指定します。"}
	m := serviceEndLine.FindStringSubmatch(strings.Trim(text, " 　"))
	if m == nil || (m[2] == "の最終利用日は") != (m[4] == "") || (m[2] == "を" && m[4] == "が最終利用日") {
		return ask
	}
	name := m[1]
	var date string
	if m[3] == "今月末" {
		d, err := time.Parse(time.DateOnly, s.since())
		if err != nil {
			return ask
		}
		date = month(d).AddDate(0, 1, -1).Format(time.DateOnly)
	} else {
		d, err := payDate(narrowNumbers(m[3]))
		if err != nil {
			return ask
		}
		date = d.Format(time.DateOnly)
	}
	if date < s.since() || date > s.End {
		return recurringDraft{Question: "予測期間内の最終利用日を指定してください。期間外の場合は継続予定から対象を確認してください。"}
	}
	return s.endCandidate(name, date)
}

// 予算相談と説明入力で、変更できる予定の判定を共有する。
func (s Snapshot) endCandidate(name, date string) recurringDraft {
	var target *Series
	for i := range s.Schedule.Rules {
		r := &s.Schedule.Rules[i]
		if r.Category != name || r.Yen >= 0 || r.First > date || r.Last != "" && r.Last < date {
			continue
		}
		if target != nil {
			return recurringDraft{Question: "同名の継続支出が複数あります。継続予定から対象を選んでください。"}
		}
		target = r
	}
	if target == nil || target.Last != "" {
		return recurringDraft{Question: "終了日が未設定の継続支出を特定できません。登録名と利用期間を確認してください。"}
	}
	check := recurringDraft{Question: "終了日より後の利用分に個別変更や請求、照合の記録があります。継続予定と請求の内訳を確認してください。"}
	// 利用済みの延期分を残し、終了後の例外や請求内訳を失う変更を保留する。
	proposed := s.Schedule.clone()
	for i := range proposed.Rules {
		if proposed.Rules[i].ID == target.ID {
			proposed.Rules[i].Last = date
		}
	}
	if _, err := s.scheduleFor(proposed); err != nil {
		return check
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return check
	}
	facts := make(map[string]Fact, len(s.Facts))
	for _, f := range s.Facts {
		facts[f.ID] = f
	}
	for _, l := range plan.Lines {
		if l.Use <= date || l.Key != target.ID+"/"+l.Use[:7] {
			continue
		}
		id := "series/" + l.Key
		if l.Review || l.Covered != 0 || l.Yen >= 0 || s.linked[id] != "" || s.Evidence[id].Included {
			return check
		}
		if f, ok := facts[id]; ok && (f.Confidence != "estimated" || f.Date != l.Payment || f.Yen == nil || *f.Yen != l.Yen || f.Category != target.Category) {
			return check
		}
	}
	return recurringDraft{ExistingID: target.ID, Category: name, First: target.First, Last: date, Every: target.Every, Card: target.Card, PaymentDay: target.PaymentDay, MonthsLater: target.MonthsLater, Yen: target.Yen, ByMonth: target.ByMonth}
}

// ServiceEnd は本人が予定編集を開くための候補。契約や予定の変更は行わない。
type ServiceEnd struct{ Version, Category, Last, RuleID, Question string }

func (r *Reply) serviceEndChoices(s Snapshot) {
	v := r.stopView
	if v == nil || v.result == nil || v.result.Before == nil || len(r.Proposals) != 0 || r.allocation != nil {
		return
	}
	date := v.result.Cutoff
	if date < s.since() || date > s.End {
		return
	}
	for _, name := range v.names {
		candidate := s.endCandidate(name, date)
		r.ServiceEnds = append(r.ServiceEnds, ServiceEnd{Version: s.Version, Category: name, Last: date, RuleID: candidate.ExistingID, Question: candidate.Question})
	}
}
