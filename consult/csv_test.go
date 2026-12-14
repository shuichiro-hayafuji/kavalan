package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const header = "kind,source,id,date,yen,category,confidence,included\r\n"
const bank = "bank,alpha,1,2032-02-15,120,入金,confirmed,false\r\n"
const card = "card_payment,alpha,1,2032-02-16,-30,引落,estimated,false\r\n"

func TestCSVOverlap(t *testing.T) {
	b := testBook(t)
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	preview := func(data string) CSVReview {
		t.Helper()
		before := b.Snapshot()
		body, _ := json.Marshal(CSVInput{before.Version, "\ufeff" + header + data})
		w := request(h, "facts/csv", string(body))
		var r CSVReview
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal(w)
		}
		return r
	}
	apply := func(csv CSVReview, op string) Imported {
		t.Helper()
		in := Intake{Version: csv.Version}
		for _, r := range csv.Rows {
			if r.Candidate.Select || r.Status == "review" {
				t.Fatal(r)
			}
			c := r.Candidate
			c.Select = true
			in.Rows = append(in.Rows, c)
		}
		r, err := b.ReviewFacts(in)
		if err != nil || r.ID == "" {
			t.Fatal(r, err)
		}
		result, err := b.Import(ConfirmImport{r.ID, r.Version, op})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := preview(bank + card)
	if first.Income != 120 || first.Expense != 30 || first.Rows[0].Candidate.Fact.ID == first.Rows[1].Candidate.Fact.ID {
		t.Fatal(first)
	}
	if got := apply(first, "one"); got.Count != 2 || got.Current.Forecast.Days[3].Closing != 75 {
		t.Fatal(got)
	}
	repeated := preview(card + bank)
	if repeated.Rows[0].Status != "registered" || repeated.Rows[1].Status != "registered" {
		t.Fatal(repeated)
	}
	changed := strings.Replace(card, "-30", "-40", 1)
	added := "bank,alpha,2,2032-02-16,10,\"副収入,仮\",estimated,false\n"
	partial := preview(changed + added)
	if partial.Rows[0].Status != "updated" || partial.Rows[1].Status != "new" || partial.Rows[1].Candidate.Fact.Category != "副収入,仮" {
		t.Fatal(partial)
	}
	if got := apply(partial, "two"); got.Count != 2 || got.Current.Forecast.Days[3].Closing != 75 || len(b.Snapshot().Facts) != 6 {
		t.Fatal(got)
	}
}

func TestCSVAmbiguous(t *testing.T) {
	s := fixture()
	raw := header + card + "bank,beta,5,2032-02-16,-30,引落,confirmed,false\n" + "bank,alpha,,,,-,estimated,false\n"
	out, err := s.ParseCSV(CSVInput{"v1", raw})
	if err != nil || out.Unknown != 1 || len(out.Rows) != 3 || out.Rows[2].Candidate.Fact.ID != "" {
		t.Fatal(out, err)
	}
	for _, row := range out.Rows {
		if row.Status != "review" || row.Candidate.Select {
			t.Fatal(row)
		}
	}
	if out.Rows[0].Matches[0] != "line/3" || out.Rows[1].Matches[0] != "line/2" {
		t.Fatal(out)
	}
}

func TestCSVBadInput(t *testing.T) {
	s := fixture()
	for _, raw := range []string{header, header + bank + bank, header + strings.Replace(card, "-30", "30", 1), header + strings.Replace(bank, "120", "1.2", 1), header + strings.Replace(bank, "2032-02-15", "2032-02-31", 1), header + "\xff", header + strings.Replace(bank, "false", "true", 1), header + strings.Replace(bank, "bank", "purchase", 1), header + "a,b,c", header + strings.Replace(bank, "120", "9223372036854775807", 1) + strings.Replace(bank, ",1,", ",2,", 1)} {
		var p CSVProblem
		if _, err := s.ParseCSV(CSVInput{"v1", raw}); !errors.As(err, &p) || p.Line == 0 {
			t.Fatal(err)
		}
	}
	if _, err := s.ParseCSV(CSVInput{"v2", header + bank}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	b := testBook(t)
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	body, _ := json.Marshal(CSVInput{"v1", header + "private,values"})
	w := request(h, "facts/csv", string(body))
	if w.Code != 422 || strings.Contains(w.Body.String(), "private") || !strings.Contains(w.Body.String(), `"Line":2`) {
		t.Fatal(w)
	}
}
