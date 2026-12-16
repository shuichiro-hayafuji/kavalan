# 日常利用に向けた移行設計

2026-12-16の本人決定と移行前の main 8afe787 を照合した記録。進捗の正本は[Project #4](https://github.com/users/shuichiro-hayafuji/projects/4)。既存28件は利用者の機能、M01〜21はその機能を両端末で日常利用するための移行作業を扱う。要件合意と実装、ローカル確認と実環境確認を分ける。

## 依存と分割

当面は一つのGoモジュールで運用する仮定。領域別に業務ルールとユースケースを分け、外側から呼ぶ。HTTP、DB、AI、画像、外部APIは境界で変換する。画面とAIは同じ計算を使う。保存と外部操作は本人の権限と版を確認してから実行する。インターフェースは差し替える必要が生じた箇所で定義する。

表の依存は技術的な前提。実施はM01〜06、M07〜11、M12〜13、M14〜17、M18〜20、M21の順を優先し、承認待ちなら独立して進められる検証を先に行う。

| Projectと作業 | 先行 | 移行前の状態 | 判定方法 |
|---|---|---|---|
| [M01](https://github.com/users/shuichiro-hayafuji/projects/4?query=M01) 家計の補填計算を業務層に分離 | なし | forecastは純粋な計算。consult/funding.goには補填と入出金操作が同居 | 日別の不足、期間繰越、出金先行と最初の差額が旧実装と一致する。画面と相談が同じ処理を通り、業務層からHTTP・DB・AI・旧consultへの依存をテストで検出する。 |
| [M02](https://github.com/users/shuichiro-hayafuji/projects/4?query=M02) 残高予測と予算試算を共通化 | M01 | consult/plan.go・cashflow.goが基準、予算配分、画面用の組立を兼ねる | 基準残高、反映済み、日割り、月跨ぎカード、未確認を含む半年分の日別出力が移行前と一致する。画面とAIで同じ入力の結果が一致し、試算で保存されない。 |
| [M03](https://github.com/users/shuichiro-hayafuji/projects/4?query=M03) 明細取込と確定操作を分離 | M02 | consult/app.go・import.go・journal.goにHTTP、照合、確定、保存が混在 | CSVと手入力の候補、訂正、破棄、重複を共通化し、同一操作の再送で件数不変。本人操作だけが確定でき、旧版の反映を拒否し、HTTPなしで試験できる。 |
| [M04](https://github.com/users/shuichiro-hayafuji/projects/4?query=M04) 食事・体重・写真の業務境界 | M03 | consult内の日別記録、食事、体重、購入、写真処理が同じBookに依存 | 測定日訂正、分割消費、未入力、撮影中止を旧版と比較する。購入と食事を結ぶ操作は支出を重ねず、画像IOなしで試験できる。 |
| [M05](https://github.com/users/shuichiro-hayafuji/projects/4?query=M05) 予定・タスクと外部操作の分離 | M01 | internal/dayplanは独立。internal/msgraph内で外部操作の判断とファイル保存を扱う | 候補、確定、結果不明、照合、削除保留をGraphなしで検証する。模擬Graphで両端末の再送時にも重複せず、未確認結果を成功扱いしない。 |
| [M06](https://github.com/users/shuichiro-hayafuji/projects/4?query=M06) 方針と相談の権限を共通化 | M02・M03・M04・M05 | consult/thread.go、dialogue.go、internal/planで対話・照会・採用の境界が分散 | 方針、推定、今回限りを分け、別相談に未採用案を渡さない。画面とAIが共通のユースケースを通り、AIからの確定やUI変更を拒否する。 |
| [M07](https://github.com/users/shuichiro-hayafuji/projects/4?query=M07) PostgreSQLとスキーマ履歴 | M03 | PostgreSQLは検証用。アプリ用SQL、スキーマ履歴、DB接続なし | 空DBと前版から同じスキーマになり、二重適用・途中失敗を検知する。所有者・版・操作IDをDB制約で保護し、実PostgreSQLで競合とロールバックを確認する。 |
| [M08](https://github.com/users/shuichiro-hayafuji/projects/4?query=M08) 家計をトランザクションで保存 | M07・M02・M03 | 家計はBookとローカル記録。プロセス間の競合制御がない | 残高、予定、予算、購入、照合及び再送結果が再起動後も一致する。並行訂正は一方だけ成功し、失敗時に一部だけ残らない。 |
| [M09](https://github.com/users/shuichiro-hayafuji/projects/4?query=M09) 生活記録と非公開写真を保存 | M07・M04・M08 | 日別記録と画像の試作あり。DB参照・非公開保管・整合性回復は未接続 | 食事、体重、目標、写真参照を再取得でき、支出と食事の同時保存が原子的に完了する。写真の所有者確認、欠落、差替え、中断を検証する。 |
| [M10](https://github.com/users/shuichiro-hayafuji/projects/4?query=M10) 方針・会話・外部操作の保存 | M06・M07 | 相談はメモリ、予定と希望は別管理。再起動をまたぐ所有者単位の管理が必要 | 再起動後に期限内の会話と長期方針を区別して取得する。外部操作は相談終了後も結果不明を保持し再送前に照合する。 |
| [M11](https://github.com/users/shuichiro-hayafuji/projects/4?query=M11) 既存記録を検証して移行 | M08・M09・M10 | 旧データの再生は可能。DB移行、突合と切戻しは未実証 | 架空の旧形式から全領域の件数、日別残高、写真ハッシュ、操作履歴を突合する。再実行で重複せず、不一致時は原本を保持して切り戻せる。 |
| [M12](https://github.com/users/shuichiro-hayafuji/projects/4?query=M12) ComposeとCaddyでローカル統合 | M08・M09・M10 | scripts/sizingのみ。cmd/demoと端末はローカル用でDBを使わない | 一つの手順でDB、マイグレーション、Go、Web、HTTPSを起動しDBは外部非公開。Webとシミュレータが同じAPIから再起動後の記録を取得し、デモと分離する。 |
| [M13](https://github.com/users/shuichiro-hayafuji/projects/4?query=M13) 日次バックアップと復旧運用 | M11・M12 | internal/recoveryで架空DB復元・写真照合・期限判定済み。実スキーマと定期実行は未接続 | 実スキーマで深夜退避、24時間期限、再試行、通知と独立した照合情報を検証する。別環境でDBと写真を復元し件数と内容を突合、保管期間・暗号化・費用と失敗時の手順を記録する。 |
| [M14](https://github.com/users/shuichiro-hayafuji/projects/4?query=M14) Googleログインと本人限定アクセス | M12 | internal/identityの検証と模擬ログインあり。本番相当の経路で両端末は未接続 | Web・iOSで本人のみ同じ記録へアクセスでき、別人・期限切れ・ログアウト後は拒否する。模擬認証と実接続を分け、再ログイン後も本人データが一致する。実設定変更は承認後。 |
| [M15](https://github.com/users/shuichiro-hayafuji/projects/4?query=M15) 単一エージェントと領域別スキル | M06・M12・M14 | 個別の操作と権限制限はある。共通のエージェントと領域別スキルは未統合 | 家計、食事・体重、予定の相談を一つのエージェントから許可された操作に振り分ける。模擬推論で追加照会、版更新、期限継承、相談の分離、機密の非送信と登録拒否を確認する。 |
| [M16](https://github.com/users/shuichiro-hayafuji/projects/4?query=M16) ChatGPT契約枠の接続と再連携 | M15 | Mac側の試作あり。iPhone単独での初回連携と再認可、利用条件が未確認 | Google認証と独立してiPhoneだけで初回・再認可を実証する。非対応なら制約と代案を本人が決定する。失効・枠切れで停止し従量課金へ切り替えない。架空データで確認し実画像を無断送信しない。 |
| [M17](https://github.com/users/shuichiro-hayafuji/projects/4?query=M17) Microsoft接続と実際の登録を検証 | M05・M10・M14 | 模擬Graphと照会用コマンドあり。指定先への登録・再取得と再送結果が未確認 | OutlookとTo Doで指定先、権限、期限有無を確認する。承認後のテスト登録・再取得・編集・重複防止を照合し、未承認なら模擬までとする。 |
| [M18](https://github.com/users/shuichiro-hayafuji/projects/4?query=M18) AWS構成と復旧・配布準備 | M12・M13・M14 | docs/lightsail.mdは費用・負荷試算。運用構成、署名、実測が残る | 構成と月額、秘密管理、TLS、監視、DB非公開、復旧と切戻し手順をローカルで検証する。端末向け設定と署名の前提を整理し、外部変更・課金は実行しない。 |
| [M19](https://github.com/users/shuichiro-hayafuji/projects/4?query=M19) 承認後にAWSへ展開 | M18・M15 | 実サービスは未変更。承認前はローカルの構成検証まで | 本人承認後に環境を作成し、HTTPS、本人限定、永続化、バックアップと復旧を実環境で確認する。費用とリソース使用量を確認し障害時の切戻しを記録する。 |
| [M20](https://github.com/users/shuichiro-hayafuji/projects/4?query=M20) 内部TestFlightとPCで同じ記録を確認 | M19・M16・M17 | シミュレータとWebで部分検証。内部配布と同じ本人による通し試験は未実施 | 承認後に内部配布しiPhoneとPCで相互に登録、訂正、再ログインを確認する。家計、食事、体重、予定、相談の実利用と復旧を照合し、残件を優先度付きで記録する。 |
| [M21](https://github.com/users/shuichiro-hayafuji/projects/4?query=M21) 実利用から改善を選ぶ | M20 | 週次の試作あり。実利用に基づく優先度は未評価 | 両端末で日常の記録と週の振り返りを行い、観測した問題と仮説を分ける。移行外の改善とP2を再評価し、必要な案に受け入れ条件を付ける。 |

## 移行時の検証

- 変更前の架空データで期待値を保存し、変更後の同じ操作を比較する。計算結果、未確認、配列の空値、重複、権限、エラー、再送を対象ごとに選ぶ。差分があれば理由を確認し、基準値を安易に更新しない。
- M01は既存の純粋な日別計算 `forecast` を使う。依存は `consult → internal/finance/application → internal/finance/domain → forecast`。外側の型名は互換性のため残す。画面の補填比較、予算変更の影響、一時支出と確認待ち支出から共通の比較処理を呼ぶ。日別計算への予算配分と入力変換はM02に残る。
- `consult.TestFundingParity` は移行前に生成した値と、期間別の不足、期限、入金可能日前の不足、出金先行、差額を比較する。`scripts/verify.py` で本体のGo依存を検査し、旧パッケージ、HTTP、DB、AIへの逆依存を拒否する。検証用コードはこの依存制限から除く。
- 実装と試験が済んでも、実際の登録、課金、デプロイ、配布は別途承認が必要。Lightsailの構成、DBと写真の保持期間、推論の接続手段、相談の自動切替は未決定。契約枠を使えない場合の自動課金と無断の写真送信は行わない。
- M02では入出金の確度、反映済みの判定、除外理由、予算の変更可否と配分を家計ドメインに移した。画面と相談は共通の Required と Project で予測する。互換用の Snapshot は版・在庫・購入・残高の整合性を確認してから入力を渡す。取込と確定、食事の分離は後続で扱う。
- consult.TestProjectionParity は 2bc57c7 の架空データで183日分の出力を照合し、相談の試算後も保存内容が変わらないことを確認する。TestAllocateRebased と TestProjectIsolated は配分と入力の独立性を直接検証する。
- M03の入出金は、CSVと手入力を同じ候補に変換してから家計ドメインで訂正・再取込・重複を判定する。本人権限は認証済みの経路から渡し、候補と操作ID、現在の版を照合する。再送は保存済みの応答を返す。候補の破棄と確定判断は application.Pending に集約した。候補の複製と記録の保存は引き続き Book が担当する。Google認証と永続化は後続で扱う。
- consult.TestIntakeParity は ef90082 と移行後の両方で同じ架空取引をCSVと手入力から登録・訂正し、破棄、旧版、再送、再取込を検証する。TestIntakeAuthority と TestPendingResolve は本人権限と候補の版をHTTPなしで検査する。
- M04では在庫、日別の食事、測定日の訂正、画像形式と寸法の検査を internal/health/domain に分けた。購入との関連付けは購入IDと利用日だけを受け取り、支出を作成しない。画像の復号、保管、HTTPは外側に残す。家計と健康の各層から相互の直接参照や画像処理、永続化への依存が生じた場合は必須チェックで拒否する。
- consult.TestHealthParity は 563b266 と移行後で測定日、分割消費、未入力と欠食、購入の関連付け前後の家計を比較する。撮影中止は移行前のコールバックを独立実行し、移行後は DiaryCheck で中止時に候補を作らないことを検証する。カメラ実機と写真の復元は未検証。
- M05は既存の internal/dayplan を予定の業務層として維持する。application は候補を作り、確定内容を照合し、登録・照合・削除の順番を制御する。internal/msgraph は通信、宛先の検査、保存、時刻を担当する。送信前に結果不明の状態を保存し、応答が失われた場合は照合を優先する。確定前や結果不明の間は元タスクを削除しない。
- TestPreviewAndConfirm と TestResume はGraphなしで確認と再送を検査する。TestTwoDeviceReplay は 9a0dadd と移行後で、同じ操作記録を開いた二つのクライアントを交互に使って照合する。実機間の同期や実際のGraphへの登録は未検証。
- M06は本人が保存した家計方針の編集、期間、休止と復帰を家計ドメインで扱う。画面と相談は同じ方針を照会し、同じ残高予測を使う。相談履歴の回答は未確認として扱い、今回の相談に限定する。モデルの操作は照会、試算、返答のうち一度に一つだけ許可する。同名の操作を重ねた応答、本人の確定や画面制御の要求は拒否する。
- TestConsultationParity は 8e634f1 と移行後で権限、別相談への切替、方針照会と保存内容を比較する。TestConsultationScope はモデルに渡す履歴の適用範囲を検査する。自動切替の基準は未決定のため明示的な切替を維持する。推定の出所を利用者に示す画面の検証と実際の推論接続は残る。

## PostgreSQLの移行手順

- M07では個人用の専用DBを前提に、所有者ごとの連番と操作IDを持つ追記形式を仮置きする。UUIDはアプリ内の所有者IDとして扱う。ログインとの対応は後続で決める。業務上の家計版とDBの連番は別に扱う。初版のみ操作IDを持たず、2版以降は同じ所有者の直前の版が必須。所有者ごとの一意性はアクセス権限の検査を代替しない。
- Goから専用の接続で internal/postgres.Migrate を呼ぶ。SQLは migrations にゼロ埋め3桁の連番で追加し、適用済みファイルは変更しない。トランザクション単位のロック取得後に版、ファイル名、SHA-256を照合し、未適用のSQLと履歴を一括で確定する。欠番、未知の版、履歴不一致は中断する。失敗時は未適用分をロールバックし、原因を直して再実行する。
- ローカルではDockerのUnixソケットと手元の postgres:16-alpine イメージを使う。単独の検証は `python3 -B scripts/postgres_check.py`。通常の verify.py にも含む。ネットワーク、ポート公開、ホストのDB設定、既存ボリュームは使わない。一時コンテナ内のPostgreSQLで新規作成と更新、再適用、改変検知、途中失敗、同時適用、別所有者の参照拒否、版と操作IDの衝突を検査する。
- 現在の家計からの保存経路、日別の記録、写真、復元時の整合性はM08以降で検証する。M07の時点では既存のデータを移さない。

## 家計の保存と復元

- M08の保存先は、認証済みの所有者に対応する postgres.NewLedger と consult.OpenStoredBook で接続する。初回だけ初期値を渡し、再開時に記録が見つからなければエラーにする。取込と採用の確定結果、購入、予定、予算、照合判断は同じ版のJSONBにまとめる。支出の再計上を避けるため、起動時は照合済みの組を含めて版の順に再構築する。未確定の提案は保存しない。
- 現時点では単一のアプリプロセスで家計を共有する想定。競合した書き込みは旧版として拒否し、別プロセスから変更された場合や確定結果が不明な場合は家計を読み直し、同じ操作IDで結果を照合する。DB待機は仮に10秒。全版を読むため、データ増加時の起動時間と容量は要検証。
- 一時PostgreSQLの TestLedgerRestart と TestLedgerRaceAndRollback は接続再作成後の残高・照合・予算・再送結果、別所有者の分離、並行訂正と保存失敗を検査する。TestStoredAdoption は予算案の採用と履歴不整合を検査する。既存のローカル保存は維持し、デモの既定保存先の切替や実データ移行は行わない。
