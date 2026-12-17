package consult

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// ResolveBook は認証した本人の家計を返す。書き込み時は本人操作の権限も確認する。
type ResolveBook func(r *http.Request, write bool) (*Book, error)

// App は端末用の経路。モデルには Next の入出力だけを渡す。
func App(resolve ResolveBook, next Next) http.Handler {
	return AppWithSchedule(resolve, next, nil)
}
func AppWithSchedule(resolve ResolveBook, next Next, plans ScheduleReader) http.Handler {
	return AppWithRecords(resolve, next, plans, nil)
}

func AppWithRecords(resolve ResolveBook, next Next, plans ScheduleReader, weekPlans func() ([]dayplan.RecordedDay, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		recheck := r.URL.Path == "/v1/recheck"
		expenseCheck := r.URL.Path == "/v1/recheck/expense"
		confirm := expenseCheck || recheck || r.URL.Path == "/v1/confirm"
		start := r.URL.Path == "/v1/threads"
		var intake any
		switch r.URL.Path {
		case "/v1/corrections":
			intake = &correction{}
		case "/v1/consult/evidence":
			intake = &EvidenceRequest{}
		case "/v1/facts/rematch":
			intake = &MatchChange{}
		case "/v1/facts/monthly/card":
			intake = &monthlyCardInput{}
		case "/v1/facts/monthly":
			intake = &MonthlyInput{}
		case "/v1/facts/monthly/review":
			intake = &MonthlyReview{}
		case "/v1/facts/balance-input":
			intake = &balanceInput{}
		case "/v1/facts/basis":
			intake = &basisRequest{}
		case "/v1/facts/adjustment-input":
			intake = &adjustmentInput{}
		case "/v1/facts/recurring-input":
			intake = &recurringInput{}
		case "/v1/facts/schedule":
			intake = &ScheduleInput{}
		case "/v1/facts/statement":
			intake = &statementInput{}
		case "/v1/facts/csv":
			intake = &CSVInput{}
		case "/v1/facts/review":
			intake = &Intake{}
		case "/v1/facts/confirm":
			intake = &ConfirmImport{}
		case "/v1/facts/discard":
			intake = &discardRequest{}
		}
		if resolve == nil {
			w.WriteHeader(503)
			return
		}
		writesIntake := intake != nil
		switch intake.(type) {
		case *EvidenceRequest, *balanceInput, *recurringInput, *adjustmentInput:
			writesIntake = false
		}
		b, err := resolve(r, confirm || start || writesIntake || r.URL.Path == "/v1/day" && r.Method == "POST")
		if errors.Is(err, ErrUnauthorized) {
			w.WriteHeader(401)
			return
		}
		if err != nil || b == nil {
			w.WriteHeader(503)
			return
		}
		if r.URL.Path == "/v1/health/estimate" {
			b.estimateHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/health" {
			b.healthHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/meals" {
			b.mealsHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/day" {
			b.dayHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/facts/pending" || r.URL.Path == "/v1/forecast-window" || r.URL.Path == "/v1/matches" || r.URL.Path == "/v1/basis" || r.URL.Path == "/v1/cashflow" || r.URL.Path == "/v1/schedule" || r.URL.Path == "/v1/purchases" {
			if r.Method != http.MethodGet {
				w.Header().Set("Allow", "GET")
				w.WriteHeader(405)
				return
			}
			if r.URL.RawQuery != "" {
				w.WriteHeader(400)
				return
			}
			s := b.Snapshot()
			if r.URL.Path == "/v1/facts/pending" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(s.pendingFacts())
				return
			}
			if r.URL.Path == "/v1/forecast-window" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(s.Window())
				return
			}
			if r.URL.Path == "/v1/matches" {
				list, e := s.savedMatches()
				if e != nil {
					w.WriteHeader(503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(list)
				return
			}
			if r.URL.Path == "/v1/basis" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(s.balanceView())
				return
			}
			if r.URL.Path == "/v1/purchases" {
				ledger, e := s.purchaseView()
				if e != nil {
					w.WriteHeader(503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(ledger)
				return
			}
			if r.URL.Path == "/v1/schedule" {
				plan, e := s.scheduleFor(s.Schedule)
				if e != nil {
					w.WriteHeader(503)
					return
				}
				bundles, e := s.bundleHistory(s.Schedule, plan.Lines, nil)
				if e != nil {
					w.WriteHeader(503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(struct {
					ForecastWindow
					ScheduleData
					Lines         []Allocation
					CardPurchases []CardPurchase
					MovableBills  []string
					Bundles       []BundleHistory `json:",omitempty"`
				}{s.Window(), s.Schedule, plan.Lines, s.cardPurchases(), s.movableBills(), bundles})
				return
			}
			overview, e := s.Cashflow()
			if e != nil {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(overview)
			return
		}
		if !confirm && !start && intake == nil {
			a := agent{model: next}
			if plans != nil || weekPlans != nil {
				a.weekPlans = weekPlans
				a.book = b
				a.plans = plans
			}
			withAgent(func(*http.Request) (Snapshot, error) { return b.Snapshot(), nil }, a,
				func(_ *http.Request, id string) (*Thread, error) { return b.thread(id) }).ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
			w.WriteHeader(415)
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		actor := application.ReadOnly
		if confirm || writesIntake {
			actor = application.Owner
		}
		if intake != nil {
			b.importHTTP(w, r, intake, actor)
			return
		}
		var c Choice
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if !decodeChoice(d, &c, start) {
			w.WriteHeader(400)
			return
		}
		var result any
		if start {
			id, e := b.StartThread()
			err = e
			result = map[string]string{"ThreadID": id}
		} else if expenseCheck {
			result, err = b.recheckExpense(c)
		} else if recheck {
			result, err = b.recheck(c)
		} else {
			result, err = b.adopt(actor, c)
		}
		switch {
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(404)
			return
		case errors.Is(err, ErrChange):
			w.WriteHeader(422)
			return
		case errors.Is(err, ErrStale), errors.Is(err, ErrConflict):
			w.WriteHeader(409)
			return
		case err != nil:
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}

// 採用操作の解釈が一意になるよう、重複・未知のキーと別の型を拒否する。
func decodeChoice(d *json.Decoder, c *Choice, start bool) bool {
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	fields := map[string]any{"ThreadID": &c.ThreadID, "Version": &c.Version, "OperationID": &c.OperationID, "Revision": &c.Revision, "Number": &c.Number}
	for d.More() {
		k, err := d.Token()
		name, ok := k.(string)
		if start || err != nil || !ok || fields[name] == nil || d.Decode(fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	last, err := d.Token()
	return err == nil && last == json.Delim('}') && d.Decode(new(any)) == io.EOF
}
