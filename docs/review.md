# 初期版のレビュー手順

[受け入れ条件の検証例](acceptance.md)と照合するときの入口。進捗、合意、マージ権限は[Project #4](https://github.com/users/shuichiro-hayafuji/projects/4)を参照する。各行のテストは条件の一部を検証する。テストが通っても本人の承認や実環境での受け入れを意味しない。

## 変更をまとめて読む

[既存PRと受け入れ条件の対応](integration-index.md) に #2〜#251 の比較元、先端、関連カードを記載した。各PRの差分は `git diff 比較元 先端` で確認できる。統合候補の検証では #251 の後に加えた修正も含めて確認する。

### 統合レビューで確認した変更

- E1-04 の保存と復元では、主系と復元用のどちらかの直前の版が消えたときに保存成功を返していた。両方の末尾を照合し、不一致なら以後の書き込みも停止する。保存中断後の復元、再送、照合先を使う構成も検証した。大阪への複製は不要。日次の復元点と写真の検証範囲は[復旧試験](recovery-trial.md)に記載した。
- E1-05、E4-01〜03（#26〜#35）では、優先順位と時間枠、確定内容の照合、期限の有無、結果不明の再照合、送信失敗と開始時刻超過を確認した。登録失敗と結果不明が同じ表示になり、削除保留のタスクが入力欄から消える問題を修正した。Webの状態判定は `npm --prefix web test` で再検証できる。削除時の版競合は [模擬応答](graph.md) で検証した。実際の登録、削除、競合時の保護は未確認。
- E1-01・02、E3-01〜04 の日別記録では、写真の確認、体重の訂正、購入と食べた日の分離、明細との事後照合、未測定と熱量不明の扱いを確認した。Goの食事・体重関連テストでは、同額候補の保留、分割消費、欠食の取消、元写真の保持を確認する。実機での撮影と端末間の本人確認は未確認。
- E5-01〜03（#36、#37）はP2の試作。週の記録が一部欠けていても未入力を区別し、振り返りと翌週案を分離する。保存障害が入力ミスと同じ応答になっていたため、保存結果を確認できない場合に503を返してメモを残すよう修正した。模擬障害時のWeb表示と再送試験で確認した。
- E2-06・10 は `consult.TestBudgetAdoptionAcrossCSVOverlapAndRecovery` で、予算採用前の取り込み案を拒否すること、再確認した期間重複のある明細を一度だけ計上すること、再起動後に採用と取り込みを再送しても最新の明細と予算が変わらないことを確認した。
- E2-04・05・12 は日別残高、期間をまたぐ補填の累計、同日の引落順序、入金の延期・除外、カード払いへの振替、仮入金の重複保留を確認した。日付のある予算と確保額の合計が整数の範囲を超える場合を `forecast.TestCombinedBudgetRange` で再現し、日別予算の符号が反転する前にエラーを返すよう修正した。複数日の大きな合計は引き続き十進文字列で返す。

### #198 時点の履歴

2026-12-16 の [main から #198 までの差分](https://github.com/shuichiro-hayafuji/kavalan/compare/d574beacc02522b8a6c6f1f41d4ec622fbdef9f0...6feef00e076848a053eafe440a823aceda3eb77d) は217コミット、381ファイル。GitHubで一部が省略された場合はローカルで次の順に確認する。

```sh
git diff --stat d574bea...6feef00
git diff d574bea...6feef00 -- forecast consult
git diff d574bea...6feef00 -- internal cmd
git diff d574bea...6feef00 -- ios web
git diff d574bea...6feef00 -- scripts docs go.mod go.sum
```

- 家計と画面は #2 から #3 と #4 に分岐し、[7ef4287](https://github.com/shuichiro-hayafuji/kavalan/commit/7ef4287) で合流した。#4 の後は #25 まで順につながる。
- 予定の #26〜#29 は main から始まり、#25 と [f9c3f3b](https://github.com/shuichiro-hayafuji/kavalan/commit/f9c3f3b) で合流した。#30 は #25 が比較元で、その後は #198 まで順につながる。
- #198 単体で表示される差分は #197 からの増分。#3 と #29 は他のPRの比較元になっていないが、両方のコミットが #198 に含まれる。親のブランチを変更すると後続の比較範囲も変わる。承認時は対象のコミットを固定して再照合する。

## 検証の読み方

リポジトリ直下で `python3 -B scripts/verify.py --swift --prs` を実行する。[デモの準備](demo.md)とXcode、GitHub CLIの読み取り権限が必要。ローカル検証だけなら `--prs` を省く。履歴だけを確認する `--prs-only` はテストを実行しない。

- PR一覧の比較元から見た末端と、Gitの履歴で別のPRに含まれない先端を別々に表示する。GitHub上のチェック有無とローカル検証は独立している。
- 下表のテスト名はパッケージ相対パスとGoの関数名を組み合わせたもの。実行結果から一致を調べる。未実行、スキップ、失敗は成功に含めない。対象なしは「—」とし、理由を最終列に記載する。
- Swift結合とiOSビルドに画面操作や実機試験は含まれない。画面操作は[個別のシミュレータ試験](demo.md)で確認する。外部サービスのテストには模擬応答を使う。

## PBI別の検証範囲

| PBI | 確認する振る舞い | 代表テスト | 別途確認する条件 |
| --- | --- | --- | --- |
| E1-01 | 空の日の取得、日付別の保存 | consult.TestDayRecovery consult.TestDayHTTP | 実機とPCで日付を切り替え、撮影を中止して空の記録が残らないこと |
| E1-02 | 訂正の再取得、アクセス制御の境界 | consult.TestCorrectionAcrossDevices consult.TestCashflowAccess | デモに本人認証はない。再ログインと別端末での本人確認 |
| E1-03 | 方針の適用期間と復帰 | consult.TestConsultationParity consult.TestConsultationScope consult.TestPolicySelection consult.TestPolicyWindowRestore | M87で本人用DBの編集・期間指定・休止と、別相談への一時条件の非継承を模擬モデルで確認。推定の出所表示と実モデルによる提案の抑制は未検証 |
| E1-04 | 写真を含む復旧、末尾の記録欠損 | consult.TestLocalJournalRequiresPreviousRecord consult.TestRecoveryPointMixedRecords consult.TestRecoveryPointDetectsLostTail internal/recovery.TestArchive internal/recovery.TestSeal internal/recovery.TestManifest internal/recovery.TestManifestInvalid internal/recovery.TestRestored internal/recovery.TestPhotoRetention internal/recovery.TestWatchSchedule internal/recovery.TestWatchRetry internal/recovery.TestWatchRestart internal/recovery.TestWatchOutage | 本番の日次DBバックアップの復元点（24時間以内）、復元内容、写真の保護と費用 |
| E1-05 | 接続先探索と読み取り結果の表示 | internal/msgraph.TestDiscovery cmd/graphcheck.TestReadOnlyReport | 指定した予定表とリストで登録し、再取得できること |
| E2-01 | 基準残高、定期支出、最終給与、単発入金の延期 | consult.TestForecastInputNotice cmd/demo.TestOpeningBalance cmd/demo.TestOpeningBoundary cmd/demo.TestOpeningDamagedStorage consult.TestSeasonalInput consult.TestSemiannualCalendar consult.TestBasisRollAndHistory consult.TestSeriesDates consult.TestSixPeriodsIncomeTransition consult.TestFinalPay consult.TestDelayIncomeReview | 増額月と給与切替を含む半年間を実機から登録し、日別残高と照合 |
| E2-02 | 利用と請求の割当、請求変更、解約後の請求保護 | consult.TestPurchaseBillRematch consult.TestMealBill consult.TestMealSeparateBill consult.TestInvoiceComparisonFollowup consult.TestInvoiceComparisons cmd/demo.TestInvoiceComparisonQuestions consult.TestBillHistoryRecovery consult.TestBillHistoryPostponement consult.TestMultiMonthBillRevision consult.TestPostponeMixedBills consult.TestPostponeGuards consult.TestPostponeBankMatch consult.TestPostponeFeeRecovery consult.TestAssignCardPurchases consult.TestCycleDraftReview consult.TestStopProtectsBills | 実際の確定明細と延期手数料を突合 |
| E2-03 | 利用日の記帳と買い物後の不足 | consult.TestPurchaseBillRematch consult.TestMealTransfer consult.TestPurchaseCapacity consult.TestTransferCapacity consult.TestLedgerQuery consult.TestLedgerAfterRebase cmd/demo.TestLedgerQuestions consult.TestBudgetHold consult.TestTransferCoverage consult.TestPaymentMixReconcile consult.TestPaymentMixPair consult.TestPaymentMix consult.TestPostponeMixedBills consult.TestPurchaseLedger consult.TestAdviceCashflow cmd/demo.TestMonthlyPolicy cmd/demo.TestShoppingDemo | PostgreSQL専用の `TestOwnerPaymentPeriods` で架空CSVの照合後に複数期のチャージ利用と未割当分を再接続して確認。実明細と実AIの応答は未検証 |
| E2-04 | 月末と補填期限、同日順序、予測期間の更新 | consult.TestPeriodRiskRecovery consult.TestPeriodRiskCarry consult.TestPeriodSources consult.TestPeriodBalances consult.TestPeriodBalanceLargeTotals consult.TestBalanceDates cmd/demo.TestBalanceDateQuestions consult.TestAwaitingExpenses consult.TestAwaitingCash consult.TestCashPendingIdentity consult.TestHomePending consult.TestSixPeriodsIncomeTransition consult.TestCashflowDeadlinesAndMonthEnds forecast.TestOrderAndUnknowns consult.TestRollingBasis | 実機の起動時に半年分の不足理由と未確認分をたどる操作 |
| E2-05 | 予算込みの比較、日割りと未請求分 | consult.TestSixPeriodsAfterInvoice consult.TestProjectionParity consult.TestPeriodSources consult.TestPeriodBalances consult.TestPeriodBalanceLargeTotals consult.TestChatFactPeriods consult.TestChatFactWindow consult.TestChatFactWindowLinked consult.TestIncreaseFunding consult.TestForecastInputNotice consult.TestHoldSelection consult.TestHoldAmount consult.TestReviseScheduledBudget consult.TestRedistribute consult.TestExistingHold forecast.TestHoldAfterIncome consult.TestBudgetHold consult.TestBudgetHoldAdopt consult.TestTransferCoverage consult.TestPaymentMixReconcile consult.TestPaymentMixPair consult.TestPaymentMix consult.TestPostponeComparison consult.TestPostponeMixedBills consult.TestCompare consult.TestDailyPreviewBounds consult.TestCardRisk | 架空の6期間で請求確認前後の全日を比較済み。実利用は未検証 |
| E2-06 | 期間重複、曖昧な取引、破棄と再投入 | consult.TestIntakeParity consult.TestIntakeAuthority consult.TestCSVOverlap consult.TestCSVAmbiguous consult.TestAmbiguityCancelAndEdit | 各社の現行形式、確定後の再発行ファイルで差分確認 |
| E2-07 | 取得停止とCSV受け渡し | cmd/statement.TestStopped cmd/statement.TestHandoff cmd/statement.TestSMBCHandoff | 端末ロック・追加認証を伴う継続取得。保存済みファイルだけでは新規取得を証明できない |
| E2-08 | P2の決済履歴とカードの突合 | — | 対象期間・取得方法が未合意。銀行とカードが混在するPayPay履歴は未検証 |
| E2-09 | 残高候補、翌月への移動、月額候補、再送 | consult.TestCountingTransitions consult.TestPendingScope consult.TestCompletePendingByID consult.TestSeasonalOptions consult.TestSemiannualReview consult.TestMonthlyBankReview consult.TestBalanceQuotes cmd/demo.TestNextMonthOptions consult.TestMonthlyApprovedOnly consult.TestReviewImportAndRepeat | M75で本人用DBの選択反映、支払日訂正と破棄、別端末からの再送、支払元別の月額候補を検証。実モデルでの資料の読み取りは未確認 |
| E2-10 | 会話の続き、採用、旧版の再試算 | consult.TestRestoreBudgetQuestion cmd/demo.TestPeriodCashQuestions consult.TestStoredAdoption consult.TestPeriodCashMatchesOverview consult.TestChatFactPeriods consult.TestChatFactWindow consult.TestRetrieveAnswer cmd/demo.TestExpenseConsultation consult.TestRecheckPeriod cmd/demo.TestPeriodConversation cmd/demo.TestPeriodStart consult.TestRemainingConversation consult.TestRemainingRolling consult.TestBudgetUnit consult.TestBudgetUnitOffset consult.TestBudgetUnitScope consult.TestRetrieveAnswer consult.TestRetrieveExpiry cmd/demo.TestRetrieveFollowup consult.TestChatRecovery consult.TestChatDisclosure consult.TestChatDisclosureConcurrent internal/plan.TestModelIncreaseFunding consult.TestIncreaseStepScope consult.TestIncreaseStepHeld consult.TestIncreaseTrial consult.TestIncreaseAvailability consult.TestIncreaseFunding consult.TestIncreaseFundingDates consult.TestIncreaseChat consult.TestIncreaseFollowup consult.TestHoldSelection consult.TestHoldAmount consult.TestReviseScheduledBudget consult.TestRedistribute consult.TestExistingHoldWithLimit consult.TestExistingHoldRecheck cmd/demo.TestBudgetHoldChat cmd/demo.TestPaymentMixPairChat cmd/demo.TestPaymentMixChat consult.TestFollowUp consult.TestAdoptAndReplay consult.TestRecheckAfterIncomeChange consult.TestRecheckExpense consult.TestRecheckExpenseOverlap consult.TestExpenseOverlap consult.TestExpenseOverlapModel consult.TestExpenseOverlapRecheckChoice | 本人用DBのTestOwnerDatabaseで費目確認中の再開と採用を模擬検証。実モデルは未検証 |
| E2-11 | 連続照会、上限、参照範囲 | consult.TestPeriodRiskRecovery cmd/demo.TestPeriodCashQuestions consult.TestPeriodCash consult.TestPeriodCashMatchesOverview consult.TestLedgerModelQueries internal/plan.TestModelBalanceDates consult.TestInvoiceChoice internal/plan.TestModelInvoiceComparison internal/plan.TestModelAwaitingExpenses consult.TestExpenseEvidence internal/plan.TestModelPeriodPreview consult.TestPeriodPolicy consult.TestRetrieveAnswer consult.TestRetrieveExpiry cmd/demo.TestRetrieveFollowup consult.TestChatRecovery consult.TestChatDisclosure consult.TestChatDisclosureConcurrent internal/plan.TestModelIncreaseFunding consult.TestIncreaseStepScope consult.TestIncreaseStepHeld consult.TestIncreaseScope consult.TestIncreaseMatched consult.TestHoldSelectionPeriods consult.TestHoldAmountScope consult.TestReviseScheduledScope consult.TestRedistributeScope consult.TestExistingHoldScope consult.TestBudgetHoldAdopt consult.TestPaymentMixPair consult.TestPaymentMix consult.TestPaymentMixOverflow consult.TestModelLoop consult.TestModelLimits consult.TestSourcesScopeAndHistory | M74で模擬モデルによる予算から請求への追加照会、未確認の表示、画面変更・確定・書き込み要求の拒否を本人用DBで検証。実モデルの判断は未確認 |
| E2-12 | 不足の繰越、支払変更と副業の仮入金 | consult.TestFundingParity consult.TestExpenseFundingTiming consult.TestIncreaseTrial consult.TestIncreaseAvailability consult.TestIncreaseFunding consult.TestIncreaseFundingDates consult.TestHoldSelection consult.TestHoldAmount consult.TestReviseScheduledBudget consult.TestRedistribute consult.TestExistingHold consult.TestPostponeComparison consult.TestPostponePartialFeeImpact consult.TestPostponeNoFeeAgainstPriorGap consult.TestSixPeriodsIncomeTransition forecast.TestCarryAcrossPeriods consult.TestFundingMovesOnlyUnspent consult.TestFundingIncomeEndpoint | 入金が間に合わない場合の対応と次期の引落を実機で比較 |
| E3-01 | 写真の保存、読めない項目の扱い | consult.TestDayRecovery consult.TestMealsMissingAndCorrection | 実機のカメラと文字認識、送信前の確認 |
| E3-02 | 分割して食べた量、未入力分の訂正 | consult.TestMealsMissingAndCorrection consult.TestMoveServingIntoSkippedSlot | 複数日の実機入力と一件の購入記録を照合 |
| E3-03 | 両方の登録順、同額候補、照合訂正 | consult.TestHealthParity consult.TestMealBill consult.TestMealSeparateBill consult.TestMealTransfer consult.TestReceiptBothOrders consult.TestReceiptChoiceSameDaySameAmount consult.TestCorrectFoodLink | 照合をやり直した後も実機で元の写真を閲覧できること |
| E3-04 | 体重と食事の推移、測定履歴 | consult.TestTrendAndHistory consult.TestHealthHTTP | 未測定日と食事未入力の見分けやすさ |
| E4-01 | 入れ替え案の確認、予定の再送 | internal/dayplan.TestReviewSwap internal/msgraph.TestDayReplay cmd/demo.TestDayOptIn | Outlookで登録結果と編集可否を確認 |
| E4-02 | 期限あり・なしのタスク登録と再取得 | internal/msgraph.TestCreateAndReadBack | Microsoft To Doで編集・完了し、期限なしの状態を確認 |
| E4-03 | 応答消失、再試行と期限超過 | internal/msgraph.TestTwoDeviceReplay internal/msgraph.TestRemovalRevisionConflict internal/msgraph.TestRecoverLostWrite internal/msgraph.TestFailedRetryAndMixedCleanup internal/msgraph.TestDeadlineDuringDiscovery | 接続先で予定とタスクの重複・削除結果を照合 |
| E5-01 | P2の週別振り返りとメモ再送 | cmd/demo.TestWeeklySaveFailure cmd/demo.TestWeeklyIntegration consult.TestWeeklyNoteReplay | 予定・家計・食事・体重を実機で同時に確認 |
| E5-02 | P2の翌週案の制約と採否 | internal/dayplan.TestWeeklyBounds cmd/demo.TestWeeklyDecision | 見送り後の外部登録がないことを接続先で確認 |
| E5-03 | P2の希望の適用期間、保存と再取得 | internal/dayplan.TestPreferenceWindow internal/msgraph.TestPreferencePersistence | 今回限りの理由と継続希望の訂正を実機で区別 |
| E5-04 | P2の条件付き委譲 | — | 条件一致・条件外・解除後の外部登録履歴を通した検証がない。本人確認を省略する権限は付与しない |
