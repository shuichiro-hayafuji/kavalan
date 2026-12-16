package main

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
	"net/http"
)

func newDayHandler(balances func(string) map[string]int64, q *msgraph.Queue, c *msgraph.Client, targets msgraph.Check) http.Handler {
	return httpapi.Handler(balances, q, c, targets, c.DemoTasks)
}
