# 残高・入出金予定の取り込み

E2-01・E2-06・E2-09の共通処理。本人用の App に接続し、相談モデルの操作には含めない。下記の例は架空の数値を使う。すべての経路で本人の操作権限を確認する。

## 1. 候補を確認する

POST /v1/facts/review に、照合の基準となる家計の版と候補を渡す。Balance は残高の変更を選んだ場合に限り含める。Rows の Select は本人が反映を希望する行だけ true にする。

```json
{
  "Version":"v1",
  "Balance":{"AsOf":"2032-02-13T12:00:00+09:00","Yen":40,"Source":"残高確認"},
  "Rows":[
    {"Fact":{"ID":"a","Category":"固定費","Date":"2032-02-13","Yen":-60,"Confidence":"confirmed"},"Evidence":{"Source":"口座履歴","Included":true},"Select":true},
    {"Fact":{"ID":"d","Category":"交通費","Date":"2032-02-15","Yen":-10,"Confidence":"estimated"},"Evidence":{"Source":"本人の説明"},"Select":true}
  ]
}
```

- 日付は日本の暦日。基準日時はオフセット付きのRFC3339。今回の実装では計算開始日と同じ日本日付の残高を更新できる。日を進める場合の過去分の照合は別途扱う。
- 入金は正、出金は負の円整数。確度は confirmed、estimated、unknown。未知の金額には null、日付には空文字を使う。unknown は残高に加算せず、理由を返す。
- 基準残高に含まれる確定取引だけに Included を指定する。同じ日に予定された未決済の支払いを日付だけで除かない。根拠の文言は本人の確認画面だけで扱う。
- ID は取得元を含めて一意で、訂正や再取得を通して変わらない識別子を想定する。更新は同じIDで行う。別のIDの同日同額取引は本人が別取引と確認して Distinct を指定するまで保留する。

応答の Rows に new（新規）、updated（更新）、registered（登録済み）、review（要確認）を返す。選んだ候補に要確認があるときは確定用のIDを発行しない。登録済みだけの場合も変更はない。Before と After は同じ予算を使った資金繰り。ID が空のときは反映操作を無効にする。

## 2. 訂正・破棄・反映

内容を訂正するときは、先に POST /v1/facts/discard へ ID を送り、訂正済みの候補を再度確認する。確定時は POST /v1/facts/confirm へ ID、Version、OperationID を送る。操作IDは送信を再試行する場合だけ再利用する。本人が選択した行と残高を一度に反映し、古い相談と候補を失効させる。登録済みの行は変更件数に含めない。

版や操作IDが衝突した場合は409。必要な情報が欠けている場合は422。仮定として候補は一度に千行、保留中の確認は32件までとし、上限に達した場合は不要な候補を破棄する。メモリ上のデモではプロセス終了時に消える。入力元の解析と本人別の認証は接続側が担当する。

## 共通形式のCSVから候補を作成する

POST /v1/facts/csv に Version と CSV（UTF-8の文字列）を送る。これは口座の入出金とカード引き落としを照合する共通形式。金融機関の公式ファイルは、取得元別の変換を経てこの形式にする。購入明細を引き落としとして渡さない。

```csv
kind,source,id,date,yen,category,confidence,included
bank,alpha,1,2032-02-15,120,入金,confirmed,false
card_payment,alpha,1,2032-02-16,-30,引落,estimated,false
```

- UTF-8のBOM、改行コードLF・CRLF、引用符で囲ったカンマを扱う。列順は固定。仮定としてCSV本文は256 KiB、1000行までとする。
- kind は bank（口座の入出金）または card_payment（カードの引き落とし）。source は口座やカードごとに固定した別名。取得日やファイル名は使わない。id は取得元で付けた取引識別子。3項目から内部IDを作り、行順や期間が変わっても同じ行を識別する。
- 同一ファイル内の同一IDはエラー。IDのない行は確認に回し、行番号で照合しない。既存行との関連付けまたは新しい安定したIDが必要になる。同日同額は別取引と確認できるまで保留する。口座の引き落としとカード請求を両方登録しない。
- 日付と金額が欠けた場合は未確認とする。金額は区切り記号を含まない符号付きの円整数。Income と Expense はファイルの金額が判明した行の単純合計で、要確認・登録済みを含む。取り込み後の残高はレビュー経路で確認する。
- すべての行は未選択で返る。本人が行を選択・訂正し、Rows の Candidate を取り出して /v1/facts/review に送る。形式エラーの場合は422と行番号・理由を返し、明細本文はエラーに含めない。

## 継続する予定とカード請求を照合する

POST /v1/facts/schedule は、指定したルールIDとカード別の支払月をまとめて置き換えた場合の試算を返す。未指定のルールと請求月を保持する。初回に使う家計の Version は端末で取得する。次の金額・日付はすべて説明用の架空値。

```json
{
  "Version":"demo",
  "Rules":[
    {"ID":"repay","Category":"返済","First":"2032-03-31","Every":1,"Yen":-700,"ByMonth":{"1":-4900,"7":-4900}},
    {"ID":"pass","Category":"定期券","First":"2032-03-20","Every":3,"Yen":-600,"Card":"A","MonthsLater":1,"PaymentDay":10},
    {"ID":"channel","Category":"配信サービス","First":"2032-03-17","Last":"2032-04-17","Every":1,"Yen":-200,"Card":"A","MonthsLater":1,"PaymentDay":10}
  ],
  "Bills":[
    {"Card":"A","Payment":"2032-04-10","Amount":1100,"Confirmed":true,"Included":{"pass/2032-03":600,"channel/2032-03":200}}
  ]
}
```

- First は最初の利用日、Last は最後に利用する日を含む。Every は月間隔。末日に収まらない日付はその月の末日とし、その次の月には元の日に戻す。解約前の利用分は解約後の引落日にも残す。
- ByMonth は毎年の該当月だけ通常額を置き換える。Exceptions は利用年月を指定し、その回だけ Yen、Payment を変更する。Skip はその回の発生自体を取りやめる。スキップ払いによる引落日の変更には Payment を指定する。
- 請求の Amount と Included は正の円額。内訳キーはルールIDと利用年月をスラッシュでつなぐ。合算請求に含めた分だけ個別の残額から除く。一部だけなら残りを個別の予定日に支払う。請求に含まれないことが分かっていれば 0 を指定する。同じカードの同月請求があるのに内訳の指定がなければ、該当する残りを要確認とし日別残高から外す。
- BillDifferences にはカード別・支払月別の旧請求と新請求、差額が入る。増額は正、減額は負。Schedule.Lines で利用日、支払日、包含額、個別の残額、要確認の有無を確認できる。Changes は出金予定そのものの増減。手入力で内部の bill/ と series/ の行を個別に変更しない。
- ID が発行された案は既存の /v1/facts/confirm でまとめて反映する。破棄は /v1/facts/discard。いずれも本人の操作が必要。

仮定として、1カードの請求は支払月につき1件。Rule はID単位、Bill はカードと支払月単位で全項目を送る。予定変更は最長10年前の利用まで扱う。

### CSVと予定の照合

銀行・カードの共通CSVと、繰り返し予定・請求の出金はどちらから登録してもよい。支払日と金額が一致した組を facts/review または facts/schedule の Pairs で返す。候補がある間は確認用IDを発行しない。本人が各組を確認したら、元のリクエストに次の形式の Decisions を付けて再試算する。

```json
{"Decisions":[{"CSV":"csv/example","Scheduled":"bill/A/2032-04","Choice":"same"}]}
```

- same はCSV側だけを計算に使い、予定側には除外理由を残す。CSVが基準残高に反映済みなら両方とも重ねて引かない。リンクは1対1。distinct は別の出金として扱う。
- CanLink が false の場合は、確定した請求を見込みのCSVで上書きしたり、未確認の行とまとめたりできない。誤記なら訂正する。別の支払いであれば distinct を選べる。
- 照合後に一方の支払日や金額を修正して不一致になった場合も再確認する。初回から異なる日付・金額の組、CSV同士の自動統合、保存済みの判定だけの取り消しは対象外。CSV同士は各行の選択と別取引の確認を使う。

### 購入と支払元

本人用の GET /v1/purchases は版、費目別予算、購入履歴、紐づけ可能な出金、購入専用の出金、対象期間ごとの確定入金・購入・差額を返す。購入の品名や支払元の一覧は相談モデルの照会対象外。相談では budgets の Spent に反映される。

POST /v1/facts/review で次の形の購入を指定できる。購入IDは訂正時も共通。確認後は通常の facts/confirm を使う。

```json
{
  "Version": "demo",
  "Purchase": {
    "Purchase": {
      "ID": "lunch-a",
      "BudgetID": "food",
      "Use": "2032-04-14",
      "Label": "昼食",
      "Amount": 840,
      "Method": "card",
      "PaymentID": "purchase/lunch-a"
    },
    "PaymentDate": "2032-05-10",
    "Distinct": false,
    "Remove": false
  }
}
```

PaymentID は登録済み出金のID、または購入専用の purchase/ と購入IDをつないだ値。debit は同日、card は利用日以降、charge と atm は利用日以前の出金に限る。購入専用の出金を作れるのは debit と card のみ。CSVとの照合は Pairs と Decisions を使う。購入の取消では現在の購入と同じ内容を指定し Remove を true にする。購入額が予算を超えた際は残りを負で表示し、残予算からの追加配分をゼロにする。

### 購入を請求にまとめる

GET /v1/schedule の CardPurchases に利用日、購入額、支払予定日、支払元ID、CSVとの照合有無を含める。POST /v1/facts/schedule の Assignments には PurchaseID と Target の組を渡す。Target は今回送る請求のID（例 bill/A/2032-05）または separate。個別に支払う判断は今回の確認だけに使う。請求月が同じで利用日が請求日以前なら、未選択の購入を Unresolved に返し、確認用IDを発行しない。Assigned にはまとめる対象の元の購入を返す。予算や購入日を維持し、出金と請求の変更は同じ版で反映する。請求登録後に同月の購入専用出金を追加するときは PurchaseChange の SeparateBill に明示的な選択を渡す。
