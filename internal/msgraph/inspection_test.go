//go:build darwin || linux

package msgraph

import "testing"

func TestInspectDestinations(t *testing.T) {
	expected := Check{target(Event), target(Task)}
	off := Inspection{Unchecked, Unchecked, Unchecked}
	denied := Inspection{Denied, Unchecked, Denied}
	read := Inspection{Ready, Ready, Denied}
	ready := Inspection{Ready, Ready, Ready}
	for _, tc := range []struct {
		name           string
		scopes         []string
		steps          []step
		calendar, todo Inspection
	}{
		{"shared", []string{"Calendars.ReadWrite.Shared", "Tasks.ReadWrite.Shared"}, nil, denied, denied},
		{"calendar basic", []string{"Calendars.ReadBasic", "Tasks.ReadBasic"}, []step{calendarOK}, read, denied},
		{"read only", []string{"Calendars.Read", "Tasks.Read"}, []step{calendarOK, listOK}, read, read},
		{"tasks only", []string{"Tasks.ReadWrite"}, []step{listOK}, denied, ready},
		{"calendar only", []string{"Calendars.ReadWrite"}, []step{calendarOK}, ready, denied},
		{"unavailable", []string{"Calendars.ReadWrite", "Tasks.Read"}, []step{{"GET", calendars, 401, ""}, {"GET", lists, 200, `{"value":[]}`}}, Inspection{SignIn, Unchecked, Ready}, Inspection{Ready, Missing, Denied}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := mock(t, tc.steps...)
			a, b := c.InspectDestinations(t.Context(), expected, tc.scopes)
			if a != tc.calendar || b != tc.todo {
				t.Fatal(a, b)
			}
		})
	}
	var none *Client
	if a, b := none.InspectDestinations(t.Context(), expected, nil); a != off || b != off {
		t.Fatal(a, b)
	}
	expected.ToDo.ID = "other"
	expected.Calendar = Destination{}
	c, _ := mock(t, calendarOK, listOK)
	if a, b := c.InspectDestinations(t.Context(), expected, []string{"Calendars.ReadWrite", "Tasks.ReadWrite"}); a.Target != Unchecked || b.Target != Mismatch {
		t.Fatal(a, b)
	}
}
