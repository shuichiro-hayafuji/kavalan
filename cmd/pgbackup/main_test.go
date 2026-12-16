package main

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func TestAlerts(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	defer log.SetOutput(old)
	log.SetOutput(&buf)
	report(recovery.BackupStatus{}, nil)
	if buf.Len() != 0 {
		t.Fatal("normal")
	}
	report(recovery.BackupStatus{Expired: true}, nil)
	report(recovery.BackupStatus{Gap: true}, nil)
	report(recovery.BackupStatus{Warning: true}, errors.New("sensitive"))
	if strings.Count(buf.String(), "バックアップ要確認") != 3 || strings.Contains(buf.String(), "sensitive") {
		t.Fatal("alerts")
	}
}
