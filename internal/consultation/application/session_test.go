package application

import (
	"reflect"
	"testing"
)

func TestAllowed(t *testing.T) {
	for _, raw := range []string{`{"Confirm":{}}`, `{"UI":{}}`, `{"Adopt":{}}`, `{"Policy":{}}`, `{"Query":{},"Query":{}}`, `{"Query":{},"Answer":"a"}`, `{"Answer":" "}`, `{"Answer":"a"}{}`, `{"Preview":null}`, `{"Answer":"a","Save":null}`} {
		if Allowed(raw) {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{`{"Query":{}}`, `{"Preview":{}}`, `{"Answer":"a"}`} {
		if !Allowed(raw) {
			t.Fatal(raw)
		}
	}
}
func TestRemember(t *testing.T) {
	h := []string{"first", "old", "a", "b", "c", "d", "e", "f"}
	h = Remember(h, "new", false)
	if !reflect.DeepEqual(h, []string{"first", "a", "b", "c", "d", "e", "f", "new"}) {
		t.Fatal(h)
	}
	if next := Remember(h, "another", true); !reflect.DeepEqual(next, []string{"another"}) {
		t.Fatal(next)
	}
}
