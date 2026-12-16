// Command verification は本人設定や台帳を開かず署名検証用の公開鍵を配信する。
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/keyfeed"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := unixhttp.Serve(ctx, keyfeed.Socket, keyfeed.Handler()); err != nil {
		log.Fatal("公開鍵の配信を開始または終了できませんでした")
	}
}
