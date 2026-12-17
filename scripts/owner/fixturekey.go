//go:build ownerchecks

// 隔離した復元試験だけで使う鍵を毎回作る。鍵の値は出力しない。
package main

import (
	"os"
	"path/filepath"

	"filippo.io/age"
)

func main() {
	dir := os.Getenv("OWNER_BUILD")
	if dir == "" {
		os.Exit(1)
	}
	key, err := age.GenerateX25519Identity()
	if err != nil {
		os.Exit(1)
	}
	for name, line := range map[string]string{"recipient": key.Recipient().String(), "identity": key.String()} {
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			os.Exit(1)
		}
		_, e = f.WriteString(line + "\n")
		if f.Close() != nil || e != nil {
			os.Exit(1)
		}
	}
}
