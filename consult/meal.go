package consult

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

type Food domain.Food
type Lot struct {
	Prices                                 map[string]int64 `json:",omitempty"`
	ID, PhotoID, PurchaseID, Bought, Clock string
	Items                                  []Food
}
type Meal domain.Meal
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

type MealCoverage = domain.MealCoverage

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

func (s Snapshot) mealInputs() ([]domain.Lot, []domain.Meal, map[string]string) {
	purchases := make(map[string]string, len(s.Purchases))
	for _, p := range s.Purchases {
		purchases[p.ID] = p.Use
	}
	lots := make([]domain.Lot, len(s.Food.Lots))
	for i, l := range s.Food.Lots {
		items := make([]domain.Food, len(l.Items))
		for j, item := range l.Items {
			items[j] = domain.Food(item)
		}
		lots[i] = domain.Lot{Prices: l.Prices, ID: l.ID, PhotoID: l.PhotoID, PurchaseID: l.PurchaseID, Bought: l.Bought, Clock: l.Clock, Items: items}
	}
	meals := make([]domain.Meal, len(s.Food.Meals))
	for i, m := range s.Food.Meals {
		meals[i] = domain.Meal(m)
	}
	return lots, meals, purchases
}

func (s Snapshot) stock() (map[string]domain.Food, map[string]int64, error) {
	items, left, err := domain.Stock(s.mealInputs())
	if err != nil {
		return nil, nil, ErrCandidate
	}
	return items, left, nil
}

func (s *Snapshot) linkFood(in Intake) error {
	f := in.Food
	link := f.Link
	if f.Lot != nil || f.Reference != nil || len(f.Meals)+len(f.Remove) > 0 ||
		in.Balance != nil || in.Policy != nil || in.Purchase != nil || len(in.Decisions)+len(in.Rows) > 0 {
		return ErrCandidate
	}

	lots, meals, purchases := s.mealInputs()
	i, err := application.Link(lots, meals, purchases, link.LotID, link.PreviousID, link.PurchaseID, link.Unlink)
	if err != nil {
		return ErrCandidate
	}
	s.Food.Lots[i].PurchaseID = link.PurchaseID
	return nil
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

func (s Snapshot) weekInputs(at time.Time) (domain.Week, map[string]domain.Food, map[string]int64, error) {
	lots, meals, purchases := s.mealInputs()
	items, left, err := domain.Stock(lots, meals, purchases)
	if err != nil {
		return domain.Week{}, nil, nil, ErrCandidate
	}
	return domain.SummarizeWeek(at, meals, items), items, left, nil
}

func (s Snapshot) MealWeek(date string) (MealView, error) {
	var view MealView
	d, e := time.Parse(time.DateOnly, date)
	if e != nil || !validDay(date) {
		return view, ErrCandidate
	}
	week, _, left, e := s.weekInputs(d)
	if e != nil {
		return view, e
	}
	view.Version = s.Version
	view.Lots = s.Food.clone().Lots
	view.Remaining = left
	// 初期版の動作確認用。本人が修正できる概算で、商品固有の栄養表示ではない。
	view.Estimates = map[string]int64{"おにぎり": 180, "食パン": 160, "バナナ": 90, "ゆで卵": 75, "牛乳": 130, "カレーライス": 700, "ラーメン": 500, "サンドイッチ": 320}
	view.Start, view.End = week.Start, week.End
	for _, d := range week.Days {
		day := MealDay{MealCoverage: d.MealCoverage, Known: d.Known, Date: d.Date, Kcal: d.Kcal, Partial: d.Partial, Meals: make([]Meal, len(d.Meals))}
		for j, m := range d.Meals {
			day.Meals[j] = Meal(m)
		}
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
