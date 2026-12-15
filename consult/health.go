package consult

import (
	"encoding/json"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"time"
)

// HealthGoal は指定日から有効。本人が確定した値だけを保存する。
type HealthGoal struct {
	HeightMM, Target, Burn, Aim, Low, High int
	Mode                                   string
}

func (g HealthGoal) valid() bool {
	if g.HeightMM < 1 || g.HeightMM > 3000 || g.Target <= 0 || g.Target > 99999 || g.Burn <= 0 || g.Burn > 99999 {
		return false
	}
	return g.Mode == "loss" && g.Aim > 0 && g.Aim <= 999999 && g.Low == 0 && g.High == 0 || g.Mode == "maintain" && g.Low > 0 && g.Low <= g.High && g.High <= 999999 && g.Aim == 0
}

type Energy struct {
	MealCoverage
	Date           string
	Grams          int
	Kcal           int64
	Known, Partial bool
	Target, Burn   int
}
type Finding struct {
	Label string
	Count int
	Kcal  int64
	Share float64
}
type Pace struct {
	Samples, LastGrams, NextGrams int
	Last, Next, Arrival, Reason   string
}
type EnergySummary struct {
	Kcal, ComparedKcal, Burn, Target, VsBurn, VsTarget int64
	Days, Recorded, MealDays                           int
}
type Health struct {
	Summary                            EnergySummary
	Date, Start, End, Effective, Range string
	Revision, Average, Count           int
	Goal                               HealthGoal
	Days                               []Energy
	Pace                               Pace
	Meals, Foods                       []Finding
}

func (l *dayLog) goal(day string) (string, HealthGoal) {
	since := ""
	for k := range l.goals {
		if k <= day && k > since {
			since = k
		}
	}
	return since, l.goals[since]
}
func (l *dayLog) pace(at time.Time, aim int) Pace {
	var p Pace
	var x, y, xy, xx float64
	span, oldest := 0, 0
	for i := 0; i < 28; i++ {
		day := at.AddDate(0, 0, -i).Format(time.DateOnly)
		grams := l.weights[day]
		if grams == 0 {
			continue
		}
		if p.Samples == 0 {
			p.Last = day
			p.LastGrams = grams
			span = i
		}
		oldest = i
		dx, dy := float64(span-i), float64(grams)
		x += dx
		y += dy
		xy += dx * dy
		xx += dx * dx
		p.Samples++
	}
	if p.Samples < 3 || oldest-span < 7 || p.Last < at.AddDate(0, 0, -6).Format(time.DateOnly) {
		p.Reason = "直近28日で7日以上離れた測定を含む3件以上と、直近7日の測定が必要です。"
		return p
	}
	first, _ := time.Parse(time.DateOnly, p.Last)
	n := float64(p.Samples)
	slope := (n*xy - x*y) / (n*xx - x*x)
	last := float64(p.LastGrams)
	next := time.Date(at.Year(), at.Month()+2, 0, 0, 0, 0, 0, time.UTC)
	if at.Day() < next.Day() {
		next = at.AddDate(0, 1, 0)
	}
	predicted := int(math.Round(last + slope*next.Sub(first).Hours()/24))
	if predicted > 0 && predicted <= 999999 {
		p.Next = next.Format(time.DateOnly)
		p.NextGrams = predicted
	}
	if aim > 0 {
		switch {
		case aim >= p.LastGrams:
			p.Reason = "直近の測定で目標に到達"
		case slope >= 0:
			p.Reason = "現在の傾向では到達時期を推定できません。"
		default:
			days := math.Ceil((float64(aim) - last) / slope)
			if days <= float64(span) {
				p.Reason = "推定した到達日を過ぎています。再測定してください。"
			} else if days > 365 {
				p.Reason = "1年を超えるため到達時期は未表示です。"
			} else {
				p.Arrival = first.AddDate(0, 0, int(days)).Format(time.DateOnly)
			}
		}
	}
	return p
}
func (b *Book) Health(date string) (Health, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var h Health
	at, err := time.Parse(time.DateOnly, date)
	if err != nil || date < "0002-01-01" || date > "9998-12-31" {
		return h, ErrCandidate
	}
	week, err := b.state.MealWeek(date)
	if err != nil {
		return h, err
	}
	l := &b.daily
	h.Date, h.Start, h.End, h.Revision = date, week.Start, week.End, l.revision
	h.Effective, h.Goal = l.goal(date)
	h.Pace = l.pace(at, h.Goal.Aim)
	items := map[string]Food{}
	for _, lot := range week.Lots {
		for _, item := range lot.Items {
			items[item.ID] = item
		}
	}
	// 同じ日・区分に分かれている品目を一食にまとめる。
	portions := map[string]map[string]int64{}
	total := int64(0)
	for _, d := range week.Days {
		_, g := l.goal(d.Date)
		grams := l.weights[d.Date]
		if grams > 0 {
			h.Count++
			h.Average += grams
		}
		h.Days = append(h.Days, Energy{d.MealCoverage, d.Date, grams, d.Kcal, d.Known, d.Partial, g.Target, g.Burn})
		if d.Entries > 0 {
			h.Summary.MealDays++
		}
		if d.Known {
			h.Summary.Kcal += d.Kcal
			h.Summary.Recorded++
		}
		if d.Known && !d.Partial && g.Target > 0 {
			h.Summary.Days++
			h.Summary.ComparedKcal += d.Kcal
			h.Summary.Burn += int64(g.Burn)
			h.Summary.Target += int64(g.Target)
			h.Summary.VsBurn += d.Kcal - int64(g.Burn)
			h.Summary.VsTarget += d.Kcal - int64(g.Target)
		}
		for _, m := range d.Meals {
			item := items[m.ItemID]
			if m.Skipped || item.Kcal == nil {
				continue
			}
			key := m.Date + " " + m.Slot
			if portions[key] == nil {
				portions[key] = map[string]int64{}
			}
			v := m.Units * *item.Kcal
			portions[key][item.Name] += v
			total += v
		}
	}
	if h.Count > 0 {
		h.Average = (h.Average + h.Count/2) / h.Count
	}
	if h.Goal.Mode == "maintain" && h.Count > 0 {
		h.Range = "範囲内"
		if h.Average < h.Goal.Low {
			h.Range = "下限未満"
		} else if h.Average > h.Goal.High {
			h.Range = "上限超過"
		}
	}
	foods := map[string]Finding{}
	for label, lines := range portions {
		var amount int64
		for name, v := range lines {
			if v <= 0 {
				continue
			}
			amount += v
			f := foods[name]
			f.Label = name
			f.Count++
			f.Kcal += v
			foods[name] = f
		}
		if amount > 0 {
			h.Meals = append(h.Meals, Finding{Label: label, Count: 1, Kcal: amount})
		}
	}
	for _, f := range foods {
		if f.Count >= 2 {
			h.Foods = append(h.Foods, f)
		}
	}
	for _, list := range [][]Finding{h.Meals, h.Foods} {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Kcal == list[j].Kcal {
				return list[i].Label < list[j].Label
			}
			return list[i].Kcal > list[j].Kcal
		})
		for i, f := range list {
			list[i].Share = math.Round(1000*float64(f.Kcal)/float64(total)) / 10
			list[i].Kcal = (f.Kcal + 500) / 1000
		}
	}
	return h, nil
}
func (b *Book) healthHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(405)
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["date"]) != 1 {
		w.WriteHeader(400)
		return
	}
	h, e := b.Health(q.Get("date"))
	if e != nil {
		w.WriteHeader(422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h)
}

type estimateInput struct {
	Date, Mode         string
	HeightMM, Revision int
}
type suggestion struct {
	Burn, Target, Grams int
	Date                string
}

// 成人の架空データで操作を試すための仮定。年齢や活動量に合わせた個別評価には使わない。
func (b *Book) estimate(q estimateInput) (suggestion, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var s suggestion
	if b.daily.revision != q.Revision {
		return s, ErrStale
	}
	at, e := time.Parse(time.DateOnly, q.Date)
	if e != nil || at.Year() < 2 || at.Year() > 9998 || q.HeightMM < 1200 || q.HeightMM > 2300 || q.Mode != "loss" && q.Mode != "maintain" {
		return s, ErrCandidate
	}
	for i := 0; i < 7; i++ {
		s.Date = at.AddDate(0, 0, -i).Format(time.DateOnly)
		if s.Grams = b.daily.weights[s.Date]; s.Grams != 0 {
			break
		}
	}
	kg := float64(s.Grams) / 1000
	cm := float64(q.HeightMM) / 10
	bmi := kg * 10000 / (cm * cm)
	if bmi < 18.5 || bmi >= 35 || q.Mode == "loss" && bmi < 22 {
		return suggestion{}, ErrCandidate
	}
	area := math.Sqrt(cm * kg / 3600)
	s.Burn = int(math.Round(area*37*24*1.5/10)) * 10
	s.Target = s.Burn
	if q.Mode == "loss" {
		s.Target = int(math.Round(float64(s.Burn)*0.95/10)) * 10
	}
	return s, nil
}
func (b *Book) estimateHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		w.WriteHeader(415)
		return
	}
	var input estimateInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	dec.DisallowUnknownFields()
	if r.URL.RawQuery != "" || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	result, e := b.estimate(input)
	if e == ErrStale {
		w.WriteHeader(409)
		return
	}
	if e != nil {
		w.WriteHeader(422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
