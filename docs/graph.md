# Outlook・Microsoft To Do の接続と登録確認

E1-05、E4-01〜03の接続処理。Microsoft Graph v1.0 の委任権限で本人の保存先を扱う。現在はGoの接続処理と読み取り専用の確認コマンドを実装した。本人の認証画面と登録画面、通信復旧後も残る操作記録は別工程で扱う。

## 保存先と権限

|対象|接続先の確認|読み取りの権限|登録・再取得に使う権限|
|---|---|---|---|
|Outlook|GET /me/calendar で既定予定表のIDと canEdit を取得|Calendars.ReadBasic|Calendars.ReadWrite|
|Microsoft To Do|GET /me/todo/lists で専用リストを全ページから探す|Tasks.Read|Tasks.ReadWrite|

接続先は既定予定表を第一候補とする。タスクは本人が指定した専用リストに限る。仮定として、名前が KAVALAN と完全に一致するリストが一つで、本人所有かつ非共有の場合だけ使う。リストの自動作成や既定リストへの切り替えは行わない。予定表の編集可否やリストの所有情報だけでは、アプリの書き込み権限を確認できない。

## 読み取り専用の確認

本人の短期アクセストークンがプロセス環境の KAVALAN_GRAPH_TOKEN に供給される環境でのみ、次のコマンドが接続先を照会する。トークンを引数やファイル、チャット、ログに残さない。

```sh
go run ./cmd/graphcheck
```

出力には登録先の種類と状態だけを記録する。予定・タスク本体の取得、登録、変更、削除は行わない。Read は接続先の読み取り結果、Eligibility は選択条件の判定。両方の保存先で両項目が ready なら終了コード0。それ以外は非ゼロ。Write と ReadBack はこのコマンドでは常に unchecked となる。

- sign_in は認証が必要、denied は権限不足または選択条件外、missing は対象なし、ambiguous は複数候補。
- unavailable は通信・応答に問題があり確認できない状態。ページ途中で失敗したときは部分結果を使わない。次ページのリンクは同一ホスト、同一パスのみ許可する。
- トークンなしでは通信せず、両方の Read が sign_in となる。コマンドはログインやトークン更新を行わない。

## 本人が確定した1件を登録する場合

1. 本人が確認した保存先のIDを保持する。登録直前に保存先を再取得し、IDや選択条件が変わったときは書き込まない。
2. Outlookには件名、開始・終了をUTCに変換した日時、操作IDを transactionId として送る。終了が開始以前なら送らない。出席者は追加しない。To Doは件名と任意の期限日を送る。期限なしなら dueDateTime を送らない。仮定として期限日はUTCの午前0時を使い、タスク本文に照合用の短い操作IDを記載する。この表示と端末のタイムゾーンによる日付の見え方は実機で要確認。
3. 作成応答で外部IDを得たら Write を confirmed とし、同じ保存先のIDと外部IDで再取得する。操作ID・件名・日時または期限の一致を確認して初めて ReadBack を confirmed とする。両方が確認できるまで利用者に登録完了と案内しない。
4. 応答を失ったときは unknown とする。外部IDがあれば Verify、なければ Find で同じ操作IDを照合する。単一候補もIDで再取得する。見つからない、内容が違う、複数存在する場合は自動で再送しない。名前だけで同一と判定しない。

Create は1回の送信を担い、呼び出しをまたぐ冪等性は保証しない。二重操作を防ぐ永続的な操作記録を接続するまでアプリからの実登録を公開しない。本文の編集や検索反映の遅れで照合できない可能性がある。照合は1ページ2 MiB、最大100ページを上限とし、途中で打ち切った場合は結果未確認とする。

## 検証

```sh
go test -race ./...
go vet ./...
```

模擬通信で保存先変更、重複、権限拒否、期限の有無、時差、作成後の再取得、応答消失、不一致を確認する。実アカウントでは、アプリの委任権限と対象を確認したうえで、テスト用の予定・タスクがそれぞれ1件だけ表示されること、予定の編集、タスクの編集と完了、期限日の表示を個別に確かめる。外部IDとアカウント情報は公開記録に含めない。

## 参照先

- Microsoft Graph [既定の予定表の取得](https://learn.microsoft.com/graph/api/calendar-get?view=graph-rest-1.0)、[予定の登録](https://learn.microsoft.com/graph/api/calendar-post-events?view=graph-rest-1.0)、[予定の再取得](https://learn.microsoft.com/graph/api/event-get?view=graph-rest-1.0)
- Microsoft Graph [タスク一覧の取得](https://learn.microsoft.com/graph/api/todo-list-lists?view=graph-rest-1.0)、[タスクの登録](https://learn.microsoft.com/graph/api/todotasklist-post-tasks?view=graph-rest-1.0)、[タスクの再取得](https://learn.microsoft.com/graph/api/todotask-get?view=graph-rest-1.0)
