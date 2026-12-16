package application

import (
	"errors"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestReflectionBoundaries(t *testing.T) {
	conflict := errors.New("conflict")
	for _, tc := range []struct {
		name          string
		err           error
		writes, reads int
	}{
		{"empty", nil, 1, 2}, {"bad date", ErrReview, 0, 1}, {"offline", ErrUnavailable, 0, 1}, {"malformed", ErrUnavailable, 0, 1}, {"conflict", conflict, 1, 1}, {"reload failed", ErrUnavailable, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := Records{Reflections: map[string]string{}}
			reads, writes := 0, 0
			reader := Reader{
				Week: func(date, detail string) (WeekReview, error) {
					reads++
					if tc.name == "bad date" || tc.name == "reload failed" && reads > 1 {
						return WeekReview{}, ErrReview
					}
					return records.Review(date, detail)
				},
				Plans: func() ([]dayplan.RecordedDay, error) {
					switch tc.name {
					case "offline":
						return nil, errors.New("offline")
					case "malformed":
						return []dayplan.RecordedDay{{Date: "bad"}}, nil
					}
					return nil, nil
				},
			}
			note := Reflection{OperationID: "one", Text: "メモ"}
			v, e := reader.Reflect("2032-02-15", "", note, func(start string, n Reflection) error {
				writes++
				if start != "2032-02-09" || n != note {
					t.Fatal(start, n)
				}
				if tc.name == "conflict" {
					return conflict
				}
				records.Reflections[start] = n.Text
				records.Revision++
				return nil
			})
			if e != tc.err || writes != tc.writes || reads != tc.reads {
				t.Fatal(e, writes, reads)
			}
			if e == nil && (v.Revision != 1 || v.Reflection != note.Text || v.Planned != 0) {
				t.Fatal(v)
			}
			if (tc.name == "conflict" || tc.writes == 0) && len(records.Reflections) != 0 {
				t.Fatal("unexpected save")
			}
		})
	}
}
