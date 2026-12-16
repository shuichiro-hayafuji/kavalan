package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
	"net/http"
)

type weeklyView = weekly.View

func weeklyHandler(b *consult.Book, q *msgraph.Queue) http.HandlerFunc {
	return weekly.Handler(b, q.RecordedDays)
}
