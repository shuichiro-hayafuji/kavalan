package main

import (
	"context"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
)

type demoStorage struct{ primary, backup, witness string }

func (d demoStorage) open(initial *consult.Snapshot) (*consult.Book, error) {
	if d == (demoStorage{}) {
		if initial == nil {
			return nil, nil
		}
		return consult.NewBook(*initial)
	}
	if d.primary == "" || d.backup == "" {
		return nil, consult.ErrRecovery
	}
	if initial == nil {
		return consult.ResumeLocalBook(d.primary, d.backup, d.witness)
	}
	if d.witness != "" {
		return consult.OpenWitnessedBook(d.primary, d.backup, d.witness, *initial)
	}
	return consult.OpenLocalBook(d.primary, d.backup, *initial)
}

type setupStatus = onboarding.Status
type openingRequest = onboarding.Request

func openingSnapshot(b consult.Balance) (consult.Snapshot, error) { return onboarding.Snapshot(b) }
func setupReply(w http.ResponseWriter, status setupStatus)        { onboarding.Reply(w, status) }

func startHandler(book *consult.Book, storage demoStorage, c *plan.Connection, addr string) http.Handler {
	active := func(b *consult.Book) http.Handler { return activeHandler(b, c, addr, storage.primary != "") }
	if book != nil {
		return active(book)
	}
	mux := http.NewServeMux()
	staticFiles(mux)
	return localOnly(onboarding.Handler(mux, storage.primary != "", func(_ context.Context, s *consult.Snapshot) (*consult.Book, error) { return storage.open(s) }, active), addr)
}
