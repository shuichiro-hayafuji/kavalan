package recovery

import (
	"crypto/sha256"
	"io"
	"strings"
	"testing"
	"time"
)

func digest(s string) Digest { return sha256.Sum256([]byte(s)) }
func sample() Point {
	start := time.Date(2032, 4, 1, 2, 0, 0, 0, time.FixedZone("JST", 9*3600))
	return Point{start, start.Add(time.Minute), digest("dump"), Inventory{1, digest("row"), map[string]Digest{"photo": digest("original")}}}
}

func TestArchive(t *testing.T) {
	p := sample()
	for _, tc := range []struct {
		age  time.Duration
		body string
		want error
	}{
		{0, "dump", ErrIncomplete}, {time.Hour, "dump", nil}, {24 * time.Hour, "dump", nil}, {24*time.Hour + time.Second, "dump", ErrExpired}, {time.Hour, "", ErrDump}, {time.Hour, "altered", ErrDump},
	} {
		if got := p.CheckArchive(p.Captured.Add(tc.age).UTC(), strings.NewReader(tc.body)); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	for _, bad := range []time.Time{{}, p.Captured.Add(-time.Second), p.Captured.Add(2 * time.Hour)} {
		p.Completed = bad
		if p.CheckArchive(p.Captured.Add(time.Hour), strings.NewReader("dump")) != ErrIncomplete {
			t.Fatal(bad)
		}
	}
}

func TestRestored(t *testing.T) {
	p := sample()
	for _, got := range []Inventory{
		{0, p.Inventory.Rows, p.Inventory.Photos}, {1, digest("other"), p.Inventory.Photos},
		{1, p.Inventory.Rows, map[string]Digest{}}, {1, p.Inventory.Rows, map[string]Digest{"other": digest("original")}},
		{1, p.Inventory.Rows, map[string]Digest{"photo": digest("changed")}},
	} {
		if p.CheckRestored(got, nil) != ErrRecords {
			t.Fatal(got)
		}
	}
	for _, v := range []string{"missing", "", "replacement", "original"} {
		err := p.CheckRestored(p.Inventory, func(id string) (io.ReadCloser, error) {
			if id != "photo" {
				t.Fatal(id)
			}
			if v == "missing" {
				return nil, io.EOF
			}
			return io.NopCloser(strings.NewReader(v)), nil
		})
		if v == "original" && err != nil || v != "original" && err != ErrPhoto {
			t.Fatal(v, err)
		}
	}
	p.Inventory.Photos = map[string]Digest{}
	if err := p.CheckRestored(p.Inventory, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPhotoRetention(t *testing.T) {
	now := sample().Captured
	point := func(age time.Duration, name string) Point {
		p := sample()
		p.Captured = now.Add(-age)
		p.Completed = p.Captured.Add(time.Minute)
		p.Inventory.Photos = map[string]Digest{"photo": digest(name)}
		return p
	}
	const day = 24 * time.Hour
	current := map[string]Digest{"photo": digest("current")}
	recent, week, month := point(day, "recent"), point(7*day, "week"), point(30*day, "month")
	for _, days := range []int{7, 30} {
		keep := time.Duration(days) * day
		got, err := ProtectedPhotos(now, keep, current, []Point{week, month, recent, point(keep+time.Second, "old")})
		if err != nil || !got[digest("current")] || !got[digest("recent")] || !got[digest("week")] || got[digest("month")] != (days == 30) || got[digest("old")] {
			t.Fatal(days, err)
		}
	}
	for _, bad := range [][]Point{nil, {month}, {point(day+time.Second, "late")}, {recent, {}}, {point(0, "future")}} {
		if got, err := ProtectedPhotos(now, 7*day, current, bad); err == nil || got != nil {
			t.Fatal("incomplete retention plan")
		}
	}
}
