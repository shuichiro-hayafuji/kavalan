// Command graphcheck は接続先を読み取る。予定やタスクの登録は行わない。
package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type probe struct {
	msgraph.Destination
	Write, ReadBack msgraph.State
}

func report(out io.Writer, r msgraph.Check) int {
	results := []probe{{r.Calendar, msgraph.Unchecked, msgraph.Unchecked}, {r.ToDo, msgraph.Unchecked, msgraph.Unchecked}}
	if json.NewEncoder(out).Encode(results) != nil {
		return 2
	}
	for _, result := range results {
		if result.Read != msgraph.Ready || result.Eligibility != msgraph.Ready {
			return 1
		}
	}
	return 0
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	r := msgraph.New(os.Getenv("KAVALAN_GRAPH_TOKEN")).Inspect(ctx)
	cancel()
	os.Exit(report(os.Stdout, r))
}
