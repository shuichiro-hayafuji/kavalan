package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPolicyEvidence(t *testing.T) {
	s := fixture()
	s.DefaultPolicies = map[string]string{"food": "非公開の記述", "social": "別費目の記述"}
	s.PolicyWindows = []PolicyWindow{{Category: "food", Start: s.Start, End: s.Start, Pause: true}}
	before := clone(s)
	const day = `{"Query":{"Kind":"policies","Category":"food","Start":"2032-02-13","End":"2032-02-13"}}`
	const model = `{"Answer":"モデルによる提案"}`
	active := strings.ReplaceAll(day, "02-13", "02-14")
	for _, ops := range [][]string{
		{day}, {day, active}, {active, day},
		{strings.Replace(day, "policies", "policy_period", 1)},
		{strings.Replace(day, "policies", "budget_pair", 1)},
		{`{"Shopping":{"Version":"v1","BudgetID":"f","Use":"2032-02-13","Payment":"2032-02-14","Amount":2}}`},
	} {
		r, e := s.Discuss(t.Context(), "方針を確認", cardSteps(t, append(ops, model)...))
		if e != nil || !strings.Contains(r.Text, "休止") || strings.Contains(r.Text, "モデルによる提案") || len(r.Proposals) != 0 {
			t.Fatal(ops, r.Text, e)
		}
		raw, _ := json.Marshal(r.Sources)
		if !strings.Contains(string(raw), s.Start+"　方針を休止中") || strings.Contains(string(raw), "記述") {
			t.Fatal(r.Sources)
		}
	}
	for _, test := range []struct{ op, label string }{{active, "本人が設定した方針を参照"}, {strings.Replace(active, "food", "misc", 1), "対象の予算に該当する方針はありません"}, {strings.ReplaceAll(strings.Replace(active, "food", "misc", 1), "02-14", "02-15"), "本人の方針は未設定"}} {
		r, e := s.Discuss(t.Context(), "方針を確認", cardSteps(t, test.op, model))
		if e != nil || !strings.HasPrefix(r.Text, "AIの解釈") || !strings.Contains(r.Text, "モデルによる提案") || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, test.label) || strings.Contains(r.Sources[0].Detail, "記述") {
			t.Fatal(test, r.Text, r.Sources, e)
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("方針の変更")
	}
}

func TestMixedPolicyHistory(t *testing.T) {
	s := fixture()
	s.DefaultPolicies = map[string]string{"food": "有効な日の記述"}
	s.PolicyWindows = []PolicyWindow{{Category: "food", Start: s.Start, End: s.Start, Pause: true}}
	var thread Thread
	r, err := thread.Discuss(t.Context(), s, 0, "食費の方針は？", cardSteps(t, `{"Query":{"Kind":"policy_period","Category":"food","Start":"2032-02-13","End":"2032-02-13"}}`, `{"Answer":"推測の記述"}`))
	if err != nil || !strings.Contains(r.Text, "今月の方針「有効な日の記述」（2032-02-14〜2032-02-16）") || strings.Contains(r.Text, "推測の記述") || strings.Contains(strings.Join(thread.previous, ""), "記述") {
		t.Fatal(r.Text, err)
	}
}
