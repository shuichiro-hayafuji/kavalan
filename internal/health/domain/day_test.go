package domain

import "testing"

func TestMeasurement(t *testing.T) {
	weights := map[string]int{"2032-02-28": 45600, "2032-03-01": 45400}
	m := Measurement{OriginalDate: "2032-02-28", Date: "2032-03-01", Grams: 45500}
	if m.Check(weights) != ErrOccupied || weights[m.Date] != 45400 {
		t.Fatal(weights)
	}
	m.Date = "2032-02-29"
	if err := m.Check(weights); err != nil {
		t.Fatal(err)
	}
	m.Apply(weights)
	if weights[m.OriginalDate] != 0 || weights[m.Date] != 45500 || m.Check(weights) != ErrCandidate {
		t.Fatal(weights)
	}
}

func TestPhotoBounds(t *testing.T) {
	if !ValidPhoto("png", 4000, 5000) || !ValidPhoto("jpeg", 1, 1) || ValidPhoto("gif", 1, 1) || ValidPhoto("png", 4001, 5000) || ValidPhoto("jpeg", 1, 0) {
		t.Fatal("image dimensions")
	}
}
