# 日常利用までの移行範囲と完了判定

[全工程の進捗基準 v1](progress-v1.md) に従い、報告前に `python3 -B scripts/progress.py` でProjectから再集計する。全計画、初期版、移行、工程別の重み・達成率・寄与、日常利用可否、残作業と本人判断待ちを示す。

2026-12-17 14:26:18 JST、[main e83e2e6](https://github.com/shuichiro-hayafuji/kavalan/tree/e83e2e6a090c72a06f89bd05393c62dfc99fd52f) を基準とする。[Project #4](https://github.com/users/shuichiro-hayafuji/projects/4) が現在の進捗の正本。本書は基準時点の対応表で、完了に応じて分母を書き換えない。初回調査の管理カード S0 は集計外。

## 何が終わると使えるか

|判定単位|総数|基準時の完了|残り|
|---|---:|---:|---:|
|従来の M01〜186|186|179|7|
|今回初めて明示した必須作業 S01〜22|22|0|22|
|固定範囲の合計|208|179|29|
|うちローカル完了を求めるもの|199|179|20|
|うち実環境・本人確認を求めるもの|9|0|9|
|基準確定後の追加分|0|0|0|

機能要件は別集計で18/28。件数は作業量や利用可能性の割合を表さない。**ローカル合格**は M185・186、S01〜18 と既存ローカル分の全条件を満たし、S18 の通し試験を通した時点。**日常利用可**は加えて M14・16・19・20、S19〜22 が合格し、M21 の日常操作と週次確認で利用を阻む問題が残らない時点。実環境の代替案は本人決定と再検証が必要。実際の使用から生じた一般改善は後続とする。

- 判定単位は各親ID。一つの親に複数のPR、子作業、再試験があっても全条件を満たした時だけ1件。重複する試験は同じ証跡を参照する。既存成果で条件を満たす場合は根拠を記録し、不必要な再実装を避ける。回帰時は親を再開する。
- 基準後は S0 の変更履歴に日付、対象、親、理由、必須か、依存、完了への影響、検証、承認要否を記録。分割は親に紐付けて分母に加えない。独立の追加は別集計し、必須なら該当段階の完了を保留する。対象外への変更は根拠と決定者を残し、未検証をDoneにしない。
- 各親に実装箇所、条件ごとの期待値と実測、ローカル・実環境別の合否、未確認、PR、main SHA、次の操作を残す。コード変更は差分レビュー、変更前後の比較、依存検査、対象別試験、`python3 -B scripts/verify.py --swift --prs`、GitHubの必須条件、検証した先端のマージとmain照合まで行う。失敗時は修正後に再検証。既定のビルドだけでは実機操作や全UI試験を通したことにならない。

## 調査範囲と証跡

再開時の作業差分は cmd/kavalan の postgres_test.go と payday_handoff_test.go。#476 を検証・統合して基準に含めた。基準時に未統合PR 0、作業差分 0。git ls-tree -r --name-only e83e2e6 で得た893ファイルを対象に、パス、内容、依存、経路と試験を棚卸し。全ビルドタグの実行や全行の手作業レビューは未実施。追跡外の生成物、依存キャッシュ、秘密、個人データ、稼働先はソース集計外。

ProjectのD1〜4、E全28件、M全186件の本文・状態と、設計、移行表、[機能別検証記録](review.md)、mainの履歴を照合。Mのチェック欄404行中390行が完了印付き（証跡行も含む）。Done 179件すべてで本文のPR番号とmainの統合履歴が対応し、参照した187コミットの第一親との差分に現在も追跡する558ファイルがある。旧PRごとの再実行はしていない。M86 は試験ファイルの変更を含まず、#378 の未署名ビルド・模擬端末試験記録を参照。実機はM20。基準時の #476 ではGo、PostgreSQL、Web、Compose、Swift、iOSビルド、PR照合に合格。GitHub側のチェック報告は0件。

|調査対象|ファイル数|現状と残件|
|---|---:|---|
|ルート・docs|6+14|AGENTS、ROADMAP、設計・検証記録を照合。planning.html は構想資料。依存固定ファイルはビルド対象。S01・16|
|cmd/demo、graphcheck、kavalan、pgbackup、pgmigrate、recovery、statement、verification|62+2+18+9+1+2+10+1|本人用起動と模擬接続は別。検証・移行CLIの存在は自動接続の証明にならない。S02・11・13〜17|
|consult、forecast|339+2|consult の非テストGo 133件のうち net/http 参照8件、os 参照3件。予測計算本体は独立。残る判断を M185〜186、S02〜10 に集約|
|internal/finance、consultation、health、dayplan、weekly|109+13+11+21+15|既存の純粋層で禁止依存は検出せず。finance/input/httpapi と weekly の外側は consult を参照。HTTPアダプターから内側への参照は許容し、逆向きと判断の重複を S01・03〜10 で検査|
|internal/identity、msgraph、plan、onboarding、unixhttp|17+22+17+1+1|Google署名・セッション、スキルと通信アダプターあり。本人用 protected は空の connections を渡す。模擬接続の成功を実接続に算入しない。S07・09・11・13・14|
|internal/postgres、recovery、statement、transfer|21+11+8+1|001〜004 の所有者、記録、写真、相談と再生、競合制御、復元試験あり。DB構成の全面変更は不要。S02・15〜17・19〜21|
|web、ios|64+56|Reactのowner経路、SwiftUI、Xcode設定、ChecksとUITestsを対象。動的パスはURL文字列の有無だけで判定しない。S11〜14・17・18|
|scripts|39|local、owner、sizing、検証・証跡を含む。Caddy、DB権限、復旧、端末の実設定と費用は別途検証。S01・15・16・18|

### 機能との対応

- E1-01〜03 は保存、訂正、方針をローカル確認。E1-04 は S15・19、E1-05 は S14・22。
- E2-01〜06・09・10・12 はローカル確認。E2-07 は S17・20、E2-11 は S07・13・M16。E2-08 はP2。
- E3-02〜04 はローカル確認、E3-01 は S08・17・21。Visionを維持し、実画像を無断送信しない。
- E4-01〜03 は S09・14・22。E5-01〜03 はローカル確認し S10 で判断の共通化を点検。E5-04 はP2。
- 既存の機能達成と設計移行を別々に判定する。本人の判断条件を直接入力できることを確認し、AIは同じ業務処理を使う。全操作の専用画面化、ファイル移動自体、Excel直接入出力、大阪同期、独立したデモの拡張、新機能と表示調整は必須範囲外。

## 残る判定単位

先に依存検査 S01、期間照会 M185→M186、台帳・家計 S02〜05、相談 S06〜07、健康・予定・週次 S08〜10、本人用と復旧 S11〜17、最後に S18。依存が満たされていて承認待ちでないものを先行する。表の検証例に加え、同じ入力に対する変更前後の差を確認し、意図した不具合修正は再現条件を残す。S01〜18 は既存処理の検証も含む。表の所在は基準時点のもので、各行のファイル以外に同じ判断を持つ呼出元も当該親で扱う。

|親と対象|依存・既存カード|所在と根拠|合格条件|検証|
|---|---|---|---|---|
| [M185](https://github.com/users/shuichiro-hayafuji/projects/4?query=M185) 家計期間ごとの収支と本人向け内訳を家計側で集計する | M182・M183 | consult/period_balance.go。大きな入出金の合算、見込みの区別と費目別明細の集計が相談側に残る。 | 全期間と部分期間で期首、期末、収支、見込み、予算の内訳を移行前後で比較する。 | 円の整数精度と費目別の並びを維持し、相談には個別の費目や明細を渡さない。 |
| [M186](https://github.com/users/shuichiro-hayafuji/projects/4?query=M186) 期間照会の引落リスクと対象期間を家計側で判定する | M185 | consult/period_risk.go・balance_dates.go。残高照会で期間を区切り直し引落時の最大不足を調べる処理が相談に残る。 | 期間の途中からの照会と途中で終わる照会を対象日だけで集計する。 | 必須分と予算込みの引落リスク、初回不足と対象日の差を移行前後で比較する。 |
| [S01](https://github.com/users/shuichiro-hayafuji/projects/4?query=S01) 依存方向の検査 | M01・M06・M85 | scripts/verify.py の check_domains は指定したパッケージを検査。未分類の新規領域を見逃す | Go全層の所属を定義し業務からHTTP・DB・推論・旧層への依存を拒否 | scripts/test_verify.py で未分類、逆依存、標準と配布構成の正常例 |
| [S02](https://github.com/users/shuichiro-hayafuji/projects/4?query=S02) 台帳と永続化の境界 | S01・M07〜11・M116 | consult/journal.go・legacy.go・recovery.go にファイル操作と再生が同居。internal/transfer.Copy は試験経路 | ファイル操作を外側に置き本人用の保存先はPostgreSQLに限定。旧形式移行の手順と適用条件を記録 | records_test.go、internal/postgres/transfer_test.go で不一致時の全件取消、旧版、写真、再送 |
| [S03](https://github.com/users/shuichiro-hayafuji/projects/4?query=S03) 取込と照合の確定 | S01・M73〜78・E2-01・06・09 | consult/import.go の inspect、reconcile.go、rematch.go、monthly.go に差分と照合の規則 | CSV・手入力・AIで同じ家計の確認処理を使う | csv_test.go、import_test.go、monthly_card_test.go とDBで破棄、再送、旧版、同日同額 |
| [S04](https://github.com/users/shuichiro-hayafuji/projects/4?query=S04) 購入とカード請求 | S03・M167〜169・E2-02・03 | consult/purchase.go の Ledger、preparePayment、schedule.go、postpone.go、cash_invoice.go、payment_mix.go に決済の判断 | 利用月、支払月、延期、合算請求、定期支出の包含を家計側で共有 | purchase_test.go、schedule_test.go、invoice_handoff_test.go で二重計上、差額、取消 |
| [S05](https://github.com/users/shuichiro-hayafuji/projects/4?query=S05) 予算試算と採用 | M185・M186・M159〜166・E2-05・10・12 | consult/room.go、funding.go、preview_funding.go、new_budget.go、adopt.go に試算条件の組合せ | 食費、確保、延期、収入除外、新設・変更で画面とAIの試算を一致させ未採用案は保存しない | room_test.go、funding_test.go、internal/postgres/adoption_test.go で期限、再送、競合、権限 |
| [S06](https://github.com/users/shuichiro-hayafuji/projects/4?query=S06) 相談の再開と一時条件 | S05・M171〜172・E2-10 | consult/thread.go、session_store.go、topic.go、recheck*.go に版や話題別の復元処理 | 同じ相談の期限維持、家計更新時の再計算、別相談の分離を共通化。曖昧な切替条件を記録 | cmd/kavalan/*handoff_test.go で再起動、端末変更、別相談、失効、旧版 |
| [S07](https://github.com/users/shuichiro-hayafuji/projects/4?query=S07) AI回答の根拠と権限 | M113〜115・M138〜143・E2-11 | consult/dialogue.go、inference_scope.go、sources.go と internal/plan/skills に未照会と種別別の自由回答 | 全Query種別と未照会を列挙し、見込み・未取得の断定を防ぐ | cmd/kavalan/queries_test.go と画面で模擬誤答、追加照会、上限、再表示、無断確定・UI変更拒否 |
| [S08](https://github.com/users/shuichiro-hayafuji/projects/4?query=S08) 食事・体重・写真の確定 | M04・M50・E3-01〜04 | consult/day.go、meal.go、health.go、photo.go にHTTPと訂正、購入との紐付けが同居 | 日付、量、未測定、在庫、写真の関連、競合を通信なしで判定 | meal_test.go、health_test.go、internal/postgres/photos_test.go で取込順、訂正、再起動、画像非送信 |
| [S09](https://github.com/users/shuichiro-hayafuji/projects/4?query=S09) 予定とタスクの実行判断 | M17・M132〜149・E4-01〜03 | internal/msgraph/queue.go、day.go、httpapi/day.go に再送・取消と通信が混在 | internal/dayplan/application 側で確定範囲、開始時刻、削除保留、取消を判断 | queue_test.go、reconcile_edits_test.go、day_recovery_test.go で応答消失、並行操作、部分成功 |
| [S10](https://github.com/users/shuichiro-hayafuji/projects/4?query=S10) 週次と日別の判断理由 | S08・S09・M118〜137・E5-01〜03 | consult/weekly.go、internal/weekly/handler.go、choices.go の読取と選択処理 | 週の範囲、欠落、本人の選択と理由の再利用、取消を通信処理から分離 | weekly_review_parity_test.go と weekly_handoff_test.go で両端末、再起動、古い案の拒否 |
| [S11](https://github.com/users/shuichiro-hayafuji/projects/4?query=S11) 本人用APIとデモの境界 | S01・M22〜25・M85〜87 | cmd/kavalan/main.go の records・protected、consult/app.go、cmd/demo と internal/onboarding は経路が異なる | 本人経路ごとに認証、初期設定、接続有無、読書き権限を固定し模擬経路を配布物から除外 | 本人APIと scripts/owner/check.sh で未認証、他人、失効、未接続と正常系 |
| [S12](https://github.com/users/shuichiro-hayafuji/projects/4?query=S12) PCとiPhoneの判断材料 | M185・M186・S11・M84〜87 | web/cashflow.tsx と ios/Kavalan/Cash.swift の periodReviews、Meals.swift、web/meals.tsx に未確認や予算の絞り込み | 業務判断をAPIで共有し、表示用の絞り込みと区別。本人が調整する条件を両端末で照合 | 同一データで期間、未入力、予算、不足と訂正後の表示をWeb・Swift・シミュレータで比較 |
| [S13](https://github.com/users/shuichiro-hayafuji/projects/4?query=S13) 本人用推論と再認可の模擬接続 | S07・S11・M15・M16の模擬試験 | cmd/kavalan/main.go の connections{}、internal/plan/session.go、web/plan.tsx、ios/Kavalan/BudgetChat.swift は実機用認可が未接続 | 方式確定までは既定で無効。本人用経路でGoogleと別の初回認可、失効、再認可を模擬 | 両端末で401・403・429、再起動、手入力継続、秘密非表示、自動課金なし |
| [S14](https://github.com/users/shuichiro-hayafuji/projects/4?query=S14) 予定・タスクの本人用模擬接続 | S09・S11・M17 | cmd/kavalan/main.go は graph 未設定。web/main.tsx、dayplanner.tsx、ios/Kavalan/DayTrialScreen.swift は本人とデモで分岐 | 登録先と委任権限を検証し本人が確認した内容だけを模擬Graphへ送る。未接続時は送信禁止 | 模擬端末とDBで登録、期限なし、応答消失後の再開、取消、権限不足 |
| [S15](https://github.com/users/shuichiro-hayafuji/projects/4?query=S15) 復元点と写真の保護 | M41〜49・M79〜81・M150〜158・E1-04 | internal/recovery/retention.go、cmd/pgbackup、scripts/owner/runtime.sh の世代保護と暗号化移送は実保管未確認 | 保持期限、現用と復元点の画像参照、鍵分離、失敗時の保護を架空世代で確認 | 24時間超、破損、容量不足、鍵不一致の拒否と別DBでの件数、訂正、写真ハッシュ、未確認操作 |
| [S16](https://github.com/users/shuichiro-hayafuji/projects/4?query=S16) 配布と復旧の準備 | S11・S15・M18・M67〜69 | scripts/owner/runtime.yaml、Caddyfile、release.py、ios/Owner.plist、docs/lightsail.md はローカル構成と配布条件が異なる | ホスト、証明書、署名設定、秘密分離、DB権限、マイグレーション、監視と費用前提を点検 | runtime-check.sh と scripts/local/ios-release.sh で更新、切戻し、未署名ビルド |
| [S17](https://github.com/users/shuichiro-hayafuji/projects/4?query=S17) 取込・レシートの本人用入力 | S03・S08・S11・E2-07・E3-01 | cmd/statement、internal/statement、consult/statement_receipt.go、ios/Kavalan/Receipt.swift は取得・読取と本体の受渡しに検証余地 | 架空CSVの中断、古いファイル、重複と架空画像の判読不能、修正、手入力を確認 | 認証情報や写真を送らず取得時点、件数、誤読と実行失敗、費用不明を区別 |
| [S18](https://github.com/users/shuichiro-hayafuji/projects/4?query=S18) 日常利用のローカル通し試験 | M185〜186・S01〜17 | scripts/verify.py のiOSビルドとSwift試験だけでは同一DBを通した全操作が未確認 | 空DBから本人用WebとiOSシミュレータで家計・食事・体重・予定・相談・週次を相互訂正 | ログアウト、再起動、復元、旧版拒否、外部未接続の制限と全ローカル対象の証跡 |
| [S19](https://github.com/users/shuichiro-hayafuji/projects/4?query=S19) 実環境のバックアップ復旧 | S15・M19・E1-04 | cmd/pgbackup、internal/recovery と実保管先の権限・世代が未検証 | 承認後に日次成功、保持、鍵と削除権限の分離、保管費を確認 | 別環境で24時間以内の復元点、件数、写真、復旧後の操作を照合 |
| [S20](https://github.com/users/shuichiro-hayafuji/projects/4?query=S20) 実サービスの取得と移行 | S17・E2-07 | cmd/statement と対象サービスの本人操作、期間、現行形式が未確認 | 承認範囲で取得・停止・本人確認・受渡しをサービス別に記録 | 取得期間、件数、入出金別総額、重複と再発行をローカル照合し明細は公開しない |
| [S21](https://github.com/users/shuichiro-hayafuji/projects/4?query=S21) 実機の撮影と読取 | S17・M20・E3-01 | ios/Kavalan/Receipt.swift のVisionと契約枠比較は実機未確認 | 架空画像で日付、品目、金額、読取失敗、時間、費用を比較。契約枠非対応時は制約を記録 | 撮影、手修正、原本参照、未確認表示を確認。実画像送信は別途判断 |
| [S22](https://github.com/users/shuichiro-hayafuji/projects/4?query=S22) 実予定表とタスクの照合 | S14・M20・E1-05・E4-01〜03 | internal/msgraph と本人の保存先・権限は未接続 | 承認された予定表と専用リストで登録、読戻し、期限の有無、編集、完了を照合 | 再送時の重複防止と結果不明時の保留を確認。登録や削除は個別の許可範囲のみ |
| [M14](https://github.com/users/shuichiro-hayafuji/projects/4?query=M14) Google本人認証 | S11・16 | internal/identity、web/google.ts、ios/Kavalan/LocalAPI.swift | 同じ本人、別人拒否、失効、再ログイン | 承認後に実GoogleでPCとiPhoneを照合 |
| [M16](https://github.com/users/shuichiro-hayafuji/projects/4?query=M16) 契約枠の初回・再連携 | S13 | internal/plan、BudgetChat.swift | 利用条件とiPhoneだけでの再接続を確認。非対応時は本人が代案決定 | 架空データで実推論と枠切れ、課金切替なし |
| [M19](https://github.com/users/shuichiro-hayafuji/projects/4?query=M19) AWS | S16・18 | docs/lightsail.md、scripts/owner | 本人承認後にHTTPS、本人限定、監視、更新、費用、復旧 | 実測と切戻し記録。Lightsailとサイズは候補 |
| [M20](https://github.com/users/shuichiro-hayafuji/projects/4?query=M20) 内部配布 | M19・M14・S18 | ios/Owner.plist・Xcode設定、web/owner-google.tsx | 配布承認後に署名と内部配布、相互登録・訂正・再ログイン | 実機とPCで同じ記録を照合。外部接続の試験は各親に紐付ける |
| [M21](https://github.com/users/shuichiro-hayafuji/projects/4?query=M21) 日常利用 | M14・16・19・20・S19〜22 | 両端末の利用結果 | 日常の記録、判断、相談、週次を実行し阻害要因を解消 | 実測と仮説を分離し改善は後続へ |
