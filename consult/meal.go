package consult

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Unitsは千分の一単位。Kcalは1単位当たりの概算値で、nilなら未確認。
type Food struct {
	ID, Name, Unit string
	Units          int64
	Kcal           *int64
}
type Lot struct {
	Prices                                 map[string]int64 `json:",omitempty"`
	ID, PhotoID, PurchaseID, Bought, Clock string
	Items                                  []Food
}
type Meal struct {
	ID, ItemID, Date, Slot string
	Units                  int64
	Skipped                bool
}
type PaymentRef struct{ Kind, Source, ID string }

// FoodLink は保存済みの食品と購入だけを参照する。写真や食べた量は再送しない。
type FoodLink struct {
	LotID, PreviousID, PurchaseID string
	Unlink                        bool
}
type FoodChange struct {
	Link      *FoodLink
	Reference *PaymentRef
	Lot       *Lot
	Meals     []Meal
	Remove    []string
}
type Pantry struct {
	Refs  map[string]string `json:",omitempty"`
	Lots  []Lot
	Meals []Meal
}

func (p Pantry) clone() Pantry {
	p.Refs = maps.Clone(p.Refs)
	p.Lots = slices.Clone(p.Lots)
	p.Meals = slices.Clone(p.Meals)
	for i, l := range p.Lots {
		p.Lots[i].Prices = maps.Clone(l.Prices)
		p.Lots[i].Items = slices.Clone(l.Items)
		for j, item := range l.Items {
			if item.Kcal != nil {
				n := *item.Kcal
				p.Lots[i].Items[j].Kcal = &n
			}
		}
	}
	return p
}

type MealCoverage struct {
	Entries                             int
	Missing, SkippedSlots, UnknownSlots []string
}

type MealDay struct {
	MealCoverage
	Known   bool
	Date    string
	Kcal    int64
	Partial bool
	Meals   []Meal
}
type MealView struct {
	Known               bool
	Version, Start, End string
	Lots                []Lot
	Remaining           map[string]int64
	Days                []MealDay
	Partial             bool
	Kcal                int64
	Estimates           map[string]int64
}

var slots = []string{"朝", "昼", "夜", "間食"}

func (s Snapshot) stock() (map[string]Food, map[string]int64, error) {
	items := map[string]Food{}
	remaining := map[string]int64{}
	seen, photos, linked := map[string]bool{}, map[string]bool{}, map[string]bool{}
	bought := map[string]string{}
	purchases := map[string]string{}
	for _, p := range s.Purchases {
		purchases[p.ID] = p.Use
	}
	for _, l := range s.Food.Lots {
		if l.ID == "" || seen[l.ID] || !validDay(l.Bought) || len(l.Items) == 0 || len(l.Items) > 100 {
			return nil, nil, ErrCandidate
		}
		seen[l.ID] = true
		if l.Clock != "" {
			if _, e := time.Parse("15:04", l.Clock); e != nil {
				return nil, nil, ErrCandidate
			}
		}
		if l.PhotoID != "" {
			if photos[l.PhotoID] {
				return nil, nil, ErrCandidate
			}
			photos[l.PhotoID] = true
		}
		if l.PurchaseID != "" {
			if linked[l.PurchaseID] || purchases[l.PurchaseID] != l.Bought {
				return nil, nil, ErrCandidate
			}
			linked[l.PurchaseID] = true
		}
		for key, price := range l.Prices {
			if price < 0 || price > 999999999 || !slices.ContainsFunc(l.Items, func(item Food) bool { return item.ID == key }) {
				return nil, nil, ErrCandidate
			}
		}
		for _, item := range l.Items {
			if item.ID == "" || items[item.ID].ID != "" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Unit) == "" || item.Units <= 0 || item.Units > 100000000 || item.Kcal != nil && (*item.Kcal < 0 || *item.Kcal > 100000) {
				return nil, nil, ErrCandidate
			}
			items[item.ID] = item
			remaining[item.ID] = item.Units
			bought[item.ID] = l.Bought
		}
	}
	skipped := map[string]bool{}
	ids := map[string]bool{}
	for _, m := range s.Food.Meals {
		key := m.Date + "/" + m.Slot
		if m.ID == "" || ids[m.ID] || !validDay(m.Date) || !slices.Contains(slots, m.Slot) {
			return nil, nil, ErrCandidate
		}
		ids[m.ID] = true
		if old, ok := skipped[key]; ok && (old || m.Skipped) {
			return nil, nil, ErrCandidate
		}
		skipped[key] = m.Skipped
		if m.Skipped {
			if m.Units != 0 || m.ItemID != "" {
				return nil, nil, ErrCandidate
			}
			continue
		}
		if m.Units <= 0 || m.Units > remaining[m.ItemID] || m.Date < bought[m.ItemID] {
			return nil, nil, ErrCandidate
		}
		remaining[m.ItemID] -= m.Units
	}
	return items, remaining, nil
}

func (s *Snapshot) linkFood(in Intake) error {
	f := in.Food
	link := f.Link
	// 変更前の購入と解除の意思を照合し、指定漏れによる解除を防ぐ。
	if link.LotID == "" || link.PreviousID == link.PurchaseID || link.Unlink != (link.PurchaseID == "") {
		return ErrCandidate
	}
	if f.Lot != nil || f.Reference != nil || len(f.Meals)+len(f.Remove) > 0 ||
		in.Balance != nil || in.Policy != nil || in.Purchase != nil || len(in.Decisions)+len(in.Rows) > 0 {
		return ErrCandidate
	}
	i := slices.IndexFunc(s.Food.Lots, func(l Lot) bool { return l.ID == link.LotID })
	if i < 0 || s.Food.Lots[i].PurchaseID != link.PreviousID {
		return ErrCandidate
	}
	s.Food.Lots[i].PurchaseID = link.PurchaseID
	// 購入日の一致と他の食品への二重の関連付けは通常の登録と同じ基準で確認する。
	_, _, err := s.stock()
	return err
}

func (s *Snapshot) applyFood(in FoodChange) (int, error) {
	before := s.Food.clone()
	if len(in.Meals)+len(in.Remove) > 200 {
		return 0, ErrCandidate
	}
	if l := in.Lot; l != nil {
		ix := slices.IndexFunc(s.Food.Lots, func(v Lot) bool { return v.ID == l.ID })
		if ix < 0 {
			s.Food.Lots = append(s.Food.Lots, *l)
		} else {
			old := s.Food.Lots[ix]
			if old.PhotoID != "" && old.PhotoID != l.PhotoID || old.PurchaseID != l.PurchaseID {
				return 0, ErrCandidate
			}
			s.Food.Lots[ix] = *l
		}
	}
	seen := map[string]bool{}
	for _, id := range in.Remove {
		ix := slices.IndexFunc(s.Food.Meals, func(m Meal) bool { return m.ID == id })
		if ix < 0 {
			return 0, ErrCandidate
		}
		s.Food.Meals = slices.Delete(s.Food.Meals, ix, ix+1)
		seen[id] = true
	}
	for _, m := range in.Meals {
		if seen[m.ID] {
			return 0, ErrCandidate
		}
		seen[m.ID] = true
		ix := slices.IndexFunc(s.Food.Meals, func(v Meal) bool { return v.ID == m.ID })
		if ix < 0 {
			s.Food.Meals = append(s.Food.Meals, m)
		} else {
			s.Food.Meals[ix] = m
		}
	}
	if reflect.DeepEqual(before, s.Food) {
		return 0, nil
	}
	if _, _, e := s.stock(); e != nil {
		return 0, e
	}
	return 1, nil
}

func (s Snapshot) MealWeek(date string) (MealView, error) {
	var view MealView
	d, e := time.Parse(time.DateOnly, date)
	if e != nil || !validDay(date) {
		return view, ErrCandidate
	}
	items, left, e := s.stock()
	if e != nil {
		return view, e
	}
	view.Version = s.Version
	view.Lots = s.Food.clone().Lots
	view.Remaining = left
	// 初期版の動作確認用。本人が修正できる概算で、商品固有の栄養表示ではない。
	view.Estimates = map[string]int64{"おにぎり": 180, "食パン": 160, "バナナ": 90, "ゆで卵": 75, "牛乳": 130, "カレーライス": 700, "ラーメン": 500, "サンドイッチ": 320}
	start := d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	view.Start = start.Format(time.DateOnly)
	view.End = start.AddDate(0, 0, 6).Format(time.DateOnly)
	for i := 0; i < 7; i++ {
		day := MealDay{Date: start.AddDate(0, 0, i).Format(time.DateOnly), Meals: []Meal{}}
		present := map[string]bool{}
		var total int64
		for _, m := range s.Food.Meals {
			if m.Date != day.Date {
				continue
			}
			day.Meals = append(day.Meals, m)
			present[m.Slot] = true
			if m.Skipped {
				day.SkippedSlots = append(day.SkippedSlots, m.Slot)
				continue
			}
			if kcal := items[m.ItemID].Kcal; kcal != nil {
				day.Known = true
				total += m.Units * *kcal
			} else {
				day.Partial = true
				if !slices.Contains(day.UnknownSlots, m.Slot) {
					day.UnknownSlots = append(day.UnknownSlots, m.Slot)
				}
			}
		}
		day.Entries = len(day.Meals)
		// 欠食の0 kcalだけで、熱量が分からない食品の摂取量を0としない。
		if day.Entries > 0 && day.Entries == len(day.SkippedSlots) {
			day.Known = true
		}
		for _, slot := range slots[:3] {
			if !present[slot] {
				day.Missing = append(day.Missing, slot)
				day.Partial = true
			}
		}
		day.Kcal = (total + 500) / 1000
		view.Days = append(view.Days, day)
		view.Known = view.Known || day.Known
		view.Kcal += day.Kcal
		view.Partial = view.Partial || day.Partial
	}
	return view, nil
}
func (b *Book) mealsHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["date"]) != 1 {
		w.WriteHeader(400)
		return
	}
	v, e := b.Snapshot().MealWeek(q.Get("date"))
	if e != nil {
		w.WriteHeader(422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
