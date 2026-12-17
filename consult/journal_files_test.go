package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/localjournal"

func fileName(i int) string                    { return localjournal.Name(i) }
func records(dir string) (int, error)          { return localjournal.Count(dir) }
func put(dir string, i int, data []byte) error { return localjournal.Append(dir, i, data) }
