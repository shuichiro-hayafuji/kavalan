package consult

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestTrendAndHistory(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	g := HealthGoal{Mode: "loss", HeightMM: 1700, Aim: 69000, Target: 2000, Burn: 2200}
	const date = "2032-01-31"
	save := func(d DayChange) {
		d.Revision = b.daily.revision
		if _, err := b.SaveDay(d); err != nil {
			t.Fatal(err)
		}
		if _, err := b.SaveDay(d); err != nil {
			t.Fatal("retry", err)
		}
	}
	save(DayChange{Date: "2032-01-21", OperationID: "a", Grams: 70500})
	save(DayChange{Date: "2032-01-26", OperationID: "b", Grams: 70250})
	save(DayChange{Date: date, OperationID: "goal", Goal: &g})
	h, _ := b.Health(date)
	if h.Pace.Next != "" {
		t.Fatal("sparse")
	}
	save(DayChange{Date: date, OperationID: "c", Grams: 70000})
	save(DayChange{Date: "2032-02-01", OperationID: "future", Grams: 73000})
	h, _ = b.Health(date)
	if h.Pace.Next != "2032-02-29" || h.Pace.NextGrams != 68550 || h.Pace.Arrival != "2032-02-20" || h.Pace.Samples != 3 || h.Days[4].Target != 0 || h.Days[5].Target != 2000 {
		t.Fatal(h)
	}
	q := estimateInput{date, "loss", 1700, 5}
	a, e := b.estimate(q)
	if e != nil || a.Burn <= a.Target || a.Grams != 70000 || b.daily.revision != 5 {
		t.Fatal("estimate", a, e)
	}
	q.Mode = "maintain"
	a, e = b.estimate(q)
	if e != nil || a.Burn != a.Target {
		t.Fatal("maintain")
	}
	save(DayChange{Date: date, OriginalDate: date, Grams: 71000, OperationID: "fix"})
	if _, e = b.estimate(q); e != ErrStale {
		t.Fatal(e)
	}
	h, _ = b.Health(date)
	if h.Pace.Arrival != "" || h.Days[5].Grams != 71000 {
		t.Fatal("correction")
	}
	g.Mode = "maintain"
	g.Aim = 0
	g.Low = 70000
	g.High = 73000
	g.Target = 2200
	save(DayChange{Date: "2032-02-01", Goal: &g, OperationID: "switch"})
	r := openTest(t, privateDir(t), z)
	restored, _ := r.Health(date)
	current, _ := b.Health(date)
	if !reflect.DeepEqual(current, restored) || !reflect.DeepEqual(h.Days[:6], restored.Days[:6]) || h.Goal != restored.Goal {
		t.Fatal("retroactive goal")
	}
	m, _ := r.Health("2032-02-01")
	if m.Range != "範囲内" || m.Average != 71417 || m.Count != 3 || m.Days[5].Target != 2000 || m.Days[6].Target != 2200 {
		t.Fatal(m)
	}
	stale, _ := r.Health("2032-02-12")
	if stale.Pace.Next != "" || stale.Range != "" {
		t.Fatal(stale)
	}
	g.Low = g.High + 1
	if _, e = b.SaveDay(DayChange{Date: date, Goal: &g, OperationID: "invalid", Revision: 7}); e != ErrCandidate {
		t.Fatal(e)
	}
}
func TestWeeklyFoodBalance(t *testing.T) {
	b := spendingBook(t)
	g := HealthGoal{Mode: "loss", HeightMM: 1700, Aim: 69000, Target: 2000, Burn: 2200}
	if _, e := b.SaveDay(DayChange{Date: "2032-02-09", OperationID: "goal", Goal: &g}); e != nil {
		t.Fatal(e)
	}
	food := lunch("")
	food.Food.Lot.Items[1].Kcal = yen(300)
	food.Food.Meals = append(food.Food.Meals, Meal{"other", "cake", "2032-02-13", "夜", 1000, false}, Meal{"bread2", "bread", "2032-02-14", "朝", 500, false}, Meal{"skip1", "", "2032-02-13", "朝", 0, true}, Meal{"skip2", "", "2032-02-13", "昼", 0, true})
	mealCommit(t, b, food)
	h, e := b.Health("2032-02-14")
	if e != nil || h.Summary.Days != 1 || h.Summary.Recorded != 2 || h.Summary.Kcal != 500 || h.Summary.VsTarget != -1600 || h.Summary.VsBurn != -1800 || h.Days[4].Partial || !h.Days[5].Partial || h.Days[3].Known {
		t.Fatal(h, e)
	}
	if len(h.Meals) != 2 || h.Meals[0].Kcal != 400 || len(h.Foods) != 1 || h.Foods[0].Share != 40 || h.Foods[0].Count != 2 {
		t.Fatal("ranking", h)
	}
}
func TestHealthHTTP(t *testing.T) {
	b := testBook(t)
	d := "2032-04-03"
	_, _ = b.SaveDay(DayChange{Date: d, OperationID: "w", Grams: 74000})
	h := App(func(r *http.Request, write bool) (*Book, error) {
		if write {
			t.Error("preview wrote")
		}
		return b, nil
	}, nil)
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"?date=" + d, "", 200}, {"?date=" + d + "&date=" + d, "", 400}, {"?date=2032-02-30", "", 422},
		{"/estimate", `{"Mode":"loss","Date":"2032-04-03","HeightMM":1730,"Revision":1}`, 200},
		{"/estimate", `{"Mode":"loss","Date":"2032-04-15","HeightMM":1730,"Revision":1}`, 422},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/v1/health"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "Photo") {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestWholeWeekUsesDatedTargets(t *testing.T) {
	b := spendingBook(t)
	g := HealthGoal{Mode: "maintain", HeightMM: 1650, Target: 2010, Burn: 2050, Low: 60000, High: 70000}
	for i, date := range []string{"2032-02-09", "2032-02-12"} {
		if _, err := b.SaveDay(DayChange{Date: date, OperationID: date, Revision: i, Goal: &g}); err != nil {
			t.Fatal(err)
		}
		g.Target += 100
		g.Burn += 200
	}
	dates := []string{"2032-02-09", "2032-02-10", "2032-02-11", "2032-02-12", "2032-02-13", "2032-02-14", "2032-02-15"}
	lot := &Lot{ID: "l", Bought: dates[0], Items: []Food{{"m", "例", "食", 21000, yen(700)}}}
	change := &FoodChange{Lot: lot}
	for _, date := range dates {
		for _, slot := range []string{"朝", "昼", "夜"} {
			change.Meals = append(change.Meals, Meal{date + slot, "m", date, slot, 1000, false})
		}
	}
	mealCommit(t, b, Intake{Food: change})
	h, e := b.Health(dates[6])
	if e != nil || h.Summary.Days != 7 || h.Summary.VsBurn != -450 || h.Summary.VsTarget != 230 || h.Summary.ComparedKcal != 14700 || len(h.Foods) != 1 || h.Foods[0].Count != 21 {
		t.Fatal(e, h.Summary)
	}
}

func TestHealthIdentityAndPreviewBoundary(t *testing.T) {
	b, other := testBook(t), testBook(t)
	handler := App(func(r *http.Request, write bool) (*Book, error) {
		switch r.Header.Get("X-Test-User") {
		case "writer":
			return b, nil
		case "reader":
			if !write {
				return b, nil
			}
		case "other":
			return other, nil
		}
		return nil, ErrUnauthorized
	}, nil)
	send := func(who, path, body string, code int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "/v1/"+path, strings.NewReader(body))
		r.Header.Set("X-Test-User", who)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(who, path, w.Code)
		}
		return w.Body.String()
	}
	const save = `{"OperationID":"test","Date":"2032-02-02","Revision":0,"Goal":{"Mode":"maintain","Target":2413,"Burn":2400,"Low":65000,"High":68000,"HeightMM":1740}}`
	const view = "health?date=2032-02-02"
	send("reader", "day", save, 401)
	send("writer", "day", save, 200)
	send("writer", "day", save, 200)
	send("", view, "", 401)
	if strings.Contains(send("other", view, "", 200), "2413") || !strings.Contains(send("reader", view, "", 200), "2413") {
		t.Fatal("owner")
	}
	send("writer", "health/estimate", save, 400)
	send("writer", "day", strings.Replace(save, "2413", "2313", 1), 409)
	send("writer", "health/estimate", `{"Revision":0,"Date":"2032-02-02","HeightMM":1740,"Mode":"maintain"}`, 409)
}

func TestWeeklyFoodCoverage(t *testing.T) {
	b := spendingBook(t)
	const fri, sat, sun = "2032-02-13", "2032-02-14", "2032-02-15"
	g := HealthGoal{Mode: "loss", HeightMM: 1700, Aim: 69000, Target: 2000, Burn: 2200}
	if _, err := b.SaveDay(DayChange{Date: fri, Goal: &g, OperationID: "goal"}); err != nil {
		t.Fatal(err)
	}
	in := lunch("")
	in.Food.Meals = []Meal{{"skip", "", "2032-02-13", "朝", 0, true}, {"unknown", "cake", fri, "昼", 500, false}}
	mealCommit(t, b, in)
	check := func(entries, known, complete int, total int64) Health {
		t.Helper()
		h, err := b.Health(sun)
		if err != nil || h.Summary.MealDays != entries || h.Summary.Recorded != known || h.Summary.Days != complete || h.Summary.Kcal != total {
			t.Fatal(err, h.Summary)
		}
		w, err := b.Week(fri, "meals")
		if err != nil || w.MealDays != entries || w.KnownDays != known || w.CompleteDays != complete || w.Kcal != total {
			t.Fatal(err, w)
		}
		for i, d := range h.Days {
			m := w.Meals[i]
			if !reflect.DeepEqual(d.MealCoverage, m.MealCoverage) || d.Known != m.Known || d.Partial != m.Partial || d.Kcal != m.Kcal {
				t.Fatal(i, d, m)
			}
		}
		return h
	}
	h := check(1, 0, 0, 0)
	d := h.Days[4]
	if d.Known || !d.Partial || d.Entries != 2 || strings.Join(d.SkippedSlots, "") != "朝" || strings.Join(d.UnknownSlots, "") != "昼" || strings.Join(d.Missing, "") != "夜" || h.Days[3].Entries != 0 {
		t.Fatal(h.Days)
	}
	mealCommit(t, b, Intake{Food: &FoodChange{Meals: []Meal{
		{"eat", "bread", fri, "夜", 500, false},
		{"skip2", "", sat, "昼", 0, true},
		{"eat2", "bread", sun, "朝", 500, false},
		{"skip3", "", sun, "昼", 0, true}, {"skip4", "", sun, "夜", 0, true},
	}}})
	h = check(3, 3, 1, 200)
	if !h.Days[4].Partial || !h.Days[5].Known || h.Days[5].Kcal != 0 || h.Summary.ComparedKcal != 100 || h.Summary.VsTarget != -1900 {
		t.Fatal(h)
	}
	lot := b.Snapshot().Food.Lots[0]
	lot.Items[1].Kcal = yen(0)
	mealCommit(t, b, Intake{Food: &FoodChange{Lot: &lot}})
	h = check(3, 3, 2, 200)
	if h.Days[4].Partial || len(h.Days[4].UnknownSlots) > 0 || h.Summary.ComparedKcal != 200 {
		t.Fatal(h)
	}
}
