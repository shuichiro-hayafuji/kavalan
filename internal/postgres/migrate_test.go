package postgres

import (
	"testing"
	"testing/fstest"
)

func TestMigrationOrder(t *testing.T) {
	steps, err := load(files)
	if err != nil || len(steps) < 2 {
		t.Fatal(err)
	}
	for _, names := range [][]string{nil, {"002_gap"}, {"001_one", "001_duplicate"}, {"001_one", "003_gap"}} {
		m := fstest.MapFS{}
		for _, name := range names {
			m["migrations/"+name+".sql"] = &fstest.MapFile{Data: []byte("SELECT 1")}
		}
		if _, err := load(m); err != ErrHistory {
			t.Fatal(names, err)
		}
	}
}
