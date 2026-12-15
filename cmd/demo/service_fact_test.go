package main

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestServiceFactNames(t *testing.T) {
	for _, name := range []string{"Studio 365", "Cloud-2", "A&B Music", "Data+", "d動画 24", "Ｓｔｕｄｉｏ ３６５", "3D Video"} {
		line := "４月３日に" + name + "を１，２３０円支払い"
		v, e := parse(line, sample().Window())
		if e != nil || v.Category != name || v.Date != "2032-04-03" || v.Yen == nil || *v.Yen != -1230 {
			t.Fatal(name, v, e)
		}
		f := fields{Action: "add", Category: name, Date: "４月３日", Amount: "１，２３０円", Direction: "out"}
		ai, e := anchored(line, &f, sample().Window())
		if e != nil || !reflect.DeepEqual(ai, v) {
			t.Fatal(name, ai, e)
		}
		for _, tc := range []struct {
			q, want   string
			confirmed bool
		}{
			{"4月3日の" + name + "を4月11日に変更", "2032-04-11", false},
			{"4月3日の" + name + "の引落を翌月10日に変更", "2032-05-10", false},
			{"4月3日の" + name + "は4月15日に1200円支払いで確定", "2032-04-15", true},
		} {
			intent, e := parse(tc.q, sample().Window())
			if e != nil || !intent.Update || intent.Confirm != tc.confirmed || intent.Category != name || intent.OriginalDate != v.Date || intent.Date != tc.want {
				t.Fatal(tc.q, intent, e)
			}
		}
	}
}

func TestServiceFactBoundaries(t *testing.T) {
	window := sample().Window()
	for _, line := range []string{"Studio 365900円支払い", "Studio 365 900円支払い", "Studio 365を9 00円支払い", "Studio 365を0円支払い", "Studio 365を1,23円支払い", "4月31日にCloudを50円支払い", "Studio 365を900円と交通費を800円支払い", "Studio 365を900円支払わない", "Studio 365を900円支払いで確定", "3月27日のStudio 365を翌月31日に変更", "Studio 365の手取りは900円入金"} {
		if v, e := parse(line, window); e == nil {
			t.Fatal(line, v)
		}
	}
	for _, test := range []struct{ line, category, amount string }{
		{"Studio 365を900円支払い", "Studio", "900円"},
		{"Studio 365を900円支払い", "365", "900円"},
		{"Studio 365を900円支払い", "Studio 365", "365900円"},
		{"Studio 365を900円支払い", "Studio 365", "00円"},
		{"Studio 365900円支払い", "Studio", "365900円"},
		{"Studio 365 900円支払い", "Studio 365", "900円"},
		{"Studio 365を9 00円支払い", "Studio 365", "00円"},
	} {
		if v, e := anchored(test.line, &fields{Action: "add", Category: test.category, Amount: test.amount, Direction: "out"}, window); e == nil {
			t.Fatal(test, v)
		}
	}
}

func TestServiceFactUpdate(t *testing.T) {
	s := sample()
	n := int64(-900)
	for i, name := range []string{"Studio 365", "Studio", "Studio365", "Studio 36"} {
		s.Facts = append(s.Facts, consult.Fact{ID: fmt.Sprint("service/", i), Category: name, Date: "2032-04-03", Yen: &n, Confidence: "estimated"})
	}
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	badModel := func(context.Context, []string) (string, error) {
		return `[{"Action":"update","Category":"Studio","Date":"5月10日"}]`, nil
	}
	for _, model := range []extractFunc{nil, badModel} {
		g := monthOptions(t, b, "Studio 365を翌月10日に変更", model)
		if len(g.Choices) != 1 || g.Choices[0].Before.ID != "service/0" || g.Choices[0].Candidate.Fact.Date != "2032-05-10" || *g.Choices[0].Candidate.Fact.Yen != -900 {
			t.Fatal(g)
		}
	}
	short := monthOptions(t, b, "Studio 365を5月10日に変更", badModel)
	if len(short.Choices) != 0 || short.Problem == "" {
		t.Fatal(short)
	}
	ambiguous := monthOptions(t, b, "Studio 365900円支払い", nil)
	if len(ambiguous.Choices) > 0 || !strings.Contains(ambiguous.Problem, "区切って") {
		t.Fatal(ambiguous)
	}
	if !reflect.DeepEqual(b.Snapshot().Facts, s.Facts) {
		t.Fatal("unexpected write")
	}
}
