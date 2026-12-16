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

	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

type HealthGoal = domain.HealthGoal
type Pace = domain.Pace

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
	h.Effective, h.Goal = domain.EffectiveGoal(l.goals, date)
	h.Pace = domain.WeightPace(l.weights, at, h.Goal.Aim)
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
		_, g := domain.EffectiveGoal(l.goals, d.Date)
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
