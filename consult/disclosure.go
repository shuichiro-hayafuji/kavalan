package consult

import "context"

// ChatDisclosure は今回の回答の処理経路だけを示す。相談本文や送信した値は保存しない。
type ChatDisclosure struct {
	Route                    string
	Calls, Previous, Results int
}

type routeKey struct{}

// ReportChatRoute は応答を取得した接続部が呼ぶ。質問やモデル出力から経路を決めない。
func ReportChatRoute(ctx context.Context, route string) {
	if target, ok := ctx.Value(routeKey{}).(*string); ok {
		*target = route
	}
}

func (d *ChatDisclosure) observe(next Next) Next {
	d.Route = "local"
	return func(ctx context.Context, t Turn) (string, error) {
		route := ""
		raw, err := next(context.WithValue(ctx, routeKey{}, &route), t)
		if err != nil {
			return raw, err
		}
		if (route != "chatgpt" && route != "demo") || (d.Route != "local" && d.Route != route) {
			*d = ChatDisclosure{Route: "unknown"}
			return raw, nil
		}
		d.Route = route
		if route == "chatgpt" {
			d.Calls++
			// 各回に既出の履歴が含まれるため、同じ結果を重複して数えない。
			d.Previous = max(d.Previous, len(t.Previous))
			d.Results = max(d.Results, len(t.History))
		}
		return raw, nil
	}
}

type calculationKey struct{}

// LocalCalculation はデモの固定計算が生成した応答だけを、今回の呼び出し内で区別する。
// モデルの出力、リクエストのフィールド、接続先の表示名からは設定できない。
func LocalCalculation(ctx context.Context, raw string, err error) (string, error) {
	if target, ok := ctx.Value(calculationKey{}).(*string); ok && err == nil {
		*target = raw
	}
	return raw, err
}
