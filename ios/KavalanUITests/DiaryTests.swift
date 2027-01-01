import XCTest

final class DiaryTests: XCTestCase {
  @MainActor private func waitForAction(
    _ button: XCUIElement, file: StaticString = #filePath, line: UInt = #line
  ) {
    let ready = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: "exists == true AND enabled == true"), object: button)
    XCTAssertEqual(XCTWaiter.wait(for: [ready], timeout: 10), .completed, file: file, line: line)
  }

  @MainActor func testOpeningBalance() throws {
    let app = XCUIApplication()
    app.launch()
    let amount = app.textFields["残高（円）"]
    XCTAssertTrue(amount.waitForExistence(timeout: 10))
    amount.tap()
    amount.typeText("523")
    let source = app.textFields["取得元"]
    source.tap()
    source.typeText("test")
    app.buttons["登録内容を確認"].tap()
    XCTAssertTrue(app.staticTexts["523円"].waitForExistence(timeout: 8))
    app.buttons["この残高で始める"].tap()
    XCTAssertTrue(app.buttons["体重を入力"].waitForExistence(timeout: 10))
    app.terminate()
    app.launch()
    XCTAssertTrue(app.buttons["体重を入力"].waitForExistence(timeout: 10))
    XCTAssertFalse(amount.exists)
    let facts = app.buttons["addForecastFacts"]
    waitForAction(facts)
    let notice = app.buttons["cashNotice"]
    waitForAction(notice)
    XCTAssertTrue(notice.label.contains("基準残高だけ"))
    XCTAssertFalse(notice.label.contains("不足なし"))
    facts.tap()
    XCTAssertTrue(app.navigationBars["入出金を入力"].waitForExistence(timeout: 8))
    waitForAction(app.buttons["閉じる"])
    app.buttons["閉じる"].tap()
    let chat = app.buttons["discussLivingCosts"]
    waitForAction(chat)
    chat.tap()
    XCTAssertTrue(app.navigationBars["予算を相談"].waitForExistence(timeout: 8))
  }

  @MainActor private func ownerApp() -> XCUIApplication {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-owner-demo"]
    app.launch()
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(app.buttons["体重を入力"].exists)
    return app
  }

  #if DEBUG && targetEnvironment(simulator) && DEVICE_TRIAL
    @MainActor func testDeviceResume() throws {
      continueAfterFailure = false
      let app = XCUIApplication()
      app.launchArguments = ["-local-integration"]
      app.launch()
      reach(app.buttons["本人として試す"], in: app)
      reach(app.buttons["予算を相談"], in: app)
      reach(app.buttons["前の相談を続ける"], in: app)
      let card = app.buttons["resumeConsultation"].firstMatch
      waitForAction(card)
      XCTAssertTrue(card.label.contains("食費の変更を試算"))
      reach(card, in: app)
      let field = app.descendants(matching: .any)["question"].firstMatch
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText("try again")
      reach(app.buttons["送信"], in: app)
      let summary = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "今回の照会と試算の結果です。")).firstMatch
      XCTAssertTrue(summary.waitForExistence(timeout: 15), app.staticTexts.allElementsBoundByIndex.map(\.label).description)
      XCTAssertFalse(app.staticTexts["食費の試算を確認しました"].exists)
      for label in ["食費　300円 → 400円", "600円 → 500円"] {
        XCTAssertTrue(app.staticTexts[label].firstMatch.waitForExistence(timeout: 15), label)
      }
      reach(app.buttons["閉じる"], in: app)
      reach(app.buttons["ログアウト"], in: app)
      waitForAction(app.buttons["本人として試す"])
    }
  #endif

  @MainActor func testOwnerResume() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["前の相談を続ける"], in: app)
    reach(app.buttons["resumeConsultation"].firstMatch, in: app)
    let field = app.descendants(matching: .any)["question"].firstMatch
    for index in 1...2 {
      if index == 2 { reach(app.buttons["新しい相談"], in: app) }
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText("hello")
      reach(app.buttons["送信"], in: app)
      XCTAssertTrue(app.staticTexts["回答" + String(index)].waitForExistence(timeout: 12))
    }
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(field.exists)
  }

  @MainActor func testOwnerStaleConsultation() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["前の相談を続ける"], in: app)
    reach(app.buttons["resumeConsultation"].firstMatch, in: app)
    let field = app.descendants(matching: .any)["question"].firstMatch
    reach(field, in: app)
    if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
    field.typeText("hello")
    reach(app.buttons["送信"], in: app)
    let notice = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "この質問は外部AIに送信していません")).firstMatch
    XCTAssertTrue(notice.waitForExistence(timeout: 8))
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
  }

  @MainActor func testOwnerCandidates() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["Microsoft To Do にタスクを登録"], in: app)
    reach(app.buttons["文章からタスクを入力"], in: app)
    let line = app.textFields["タスク1件の依頼"]
    reach(line, in: app)
    line.typeText("333")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["AIを使わず整理"], in: app)
    waitForAction(app.buttons["タスク候補を反映"])
    reach(line, in: app, back: true)
    line.typeText("3")
    XCTAssertTrue(app.buttons["タスク候補を反映"].waitForNonExistence(timeout: 5))
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["AIを使わず整理"], in: app)
    reach(app.buttons["タスク候補を反映"], in: app)
    XCTAssertEqual(app.textFields["件名"].value as? String, "3333")
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["予定を組む"], in: app)
    reach(app.buttons["文章から予定を入力"], in: app)
    let source = app.descendants(matching: .any)["calendarSource"].firstMatch
    reach(source, in: app)
    source.typeText("09:00-10:00\nwalk")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["AIを使わず行ごとに整理"], in: app)
    reach(app.buttons["候補を入力欄に反映"], in: app)
    XCTAssertEqual(app.textFields["開始時刻"].value as? String, "0900")
    XCTAssertEqual(app.textFields["終了時刻"].value as? String, "1000")
    XCTAssertEqual(app.textFields["活動名"].value as? String, "walk")
  }

  @MainActor func testOwnerSourceTask() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["Microsoft To Do にタスクを登録"], in: app)
    let title = app.textFields["件名"]
    reach(title, in: app)
    title.typeText("fixture")
    reach(app.buttons["タスクを登録"], in: app)
    XCTAssertTrue(app.staticTexts["「fixture」の登録を確認しました。"].waitForExistence(timeout: 8))
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["予定を組む"], in: app)
    let group = app.buttons["既存のタスクを予定に入れる"]
    reach(group, in: app)
    reach(app.buttons["候補を取得"], in: app)
    let source = app.buttons["sourceTask-0"]
    reach(source, in: app)
    XCTAssertFalse(source.isEnabled)
    reach(group, in: app, back: true)
    reach(app.buttons["候補から外す（元のタスクは残す）"], in: app)
    reach(group, in: app, back: true)
    reach(app.buttons["候補を取得"], in: app)
    waitForAction(source)
    XCTAssertTrue(source.label.contains("fixture"))
  }

  @MainActor func testOwnerRetainActivity() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["予定を組む"], in: app)
    reach(app.buttons["明日を選ぶ"], in: app)
    reach(app.buttons["文章から予定を入力"], in: app, back: true)
    let field = app.descendants(matching: .any)["calendarSource"].firstMatch
    reach(field, in: app)
    field.typeText("09:00-11:00\nread\nwalk")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["AIを使わず行ごとに整理"], in: app)
    reach(app.buttons["候補を入力欄に反映"], in: app)
    reach(app.buttons["予定案を作る"], in: app)
    reach(app.buttons["時間・採用を調整"], in: app)
    let toggle = app.switches["予定に入れる"].firstMatch
    waitForAction(toggle)
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    chooseReceipt(app, "To Do に残しますか", "専用リストに追加")
    reach(app.buttons["調整した案を確認"], in: app)
    XCTAssertTrue(app.staticTexts["To Do の専用リストに追加するタスク"].waitForExistence(timeout: 8))
    reach(app.buttons["予定とタスクの登録を確定"], in: app)
    let result = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'To Do ・' AND label ENDSWITH '登録確認済み'")).firstMatch
    XCTAssertTrue(result.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["登録結果を確認・再試行"].exists)
  }

  @MainActor func testOwnerMicrosoftDisconnect() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["予定とタスクの保存先"], in: app)
    let inspect = app.buttons["保存先と権限を確認"]
    reach(inspect, in: app)
    let disconnect = app.buttons["disconnectMicrosoft"]
    reach(disconnect, in: app)
    reach(app.buttons["cancelMicrosoftDisconnect"], in: app)
    reach(disconnect, in: app, back: true)
    reach(app.buttons["confirmMicrosoftDisconnect"], in: app)
    XCTAssertTrue(app.staticTexts["KAVALAN から切断しました。"].waitForExistence(timeout: 8))
    reach(inspect, in: app, back: true)
    XCTAssertTrue(app.staticTexts["Microsoft との接続は未設定です。"].waitForExistence(timeout: 8))
    XCTAssertFalse(disconnect.exists)
    XCTAssertFalse(app.buttons["予定を組む"].exists)
  }

  @MainActor func testOwnerStoredHistory() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    XCTAssertTrue(app.staticTexts["確定履歴で登録結果の確認が必要な予定案が1件あります。"].waitForExistence(timeout: 10))
    reach(app.buttons["予定の確定履歴"], in: app)
    XCTAssertTrue(app.staticTexts["確定した予定はありません。"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["予定案に戻る"].exists)
    XCTAssertFalse(app.buttons["登録結果を確認・再試行"].exists)
    XCTAssertFalse(app.buttons["予定案を作る"].exists)
  }

  @MainActor func testOwnerCalendar() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["予定を組む"], in: app)
    reach(app.buttons["明日を選ぶ"], in: app)
    for (field, value) in [("開始時刻", "0900"), ("終了時刻", "1000"), ("活動名", "fixture")] {
      let input = app.textFields[field]
      reach(input, in: app)
      input.typeText(value)
      reach(app.buttons["入力完了"], in: app)
    }
    reach(app.buttons["予定案を作る"], in: app)
    XCTAssertTrue(app.staticTexts["09:00 〜 09:30"].waitForExistence(timeout: 8))
    reach(app.buttons["Outlook に登録する"], in: app)
    XCTAssertTrue(app.staticTexts["登録結果を確認できません。確定履歴を確認してください。"].waitForExistence(timeout: 8))
    reach(app.buttons["確定履歴を確認"], in: app, back: true)
    reach(app.buttons["登録結果だけを照合"], in: app)
    XCTAssertTrue(app.staticTexts["登録確認済み"].waitForExistence(timeout: 8))
    reach(app.buttons["未実施として記録する"], in: app)
    XCTAssertTrue(app.staticTexts["未実施として記録済み"].waitForExistence(timeout: 8))
    reach(app.buttons["未実施の記録を取り消す"], in: app)
    XCTAssertTrue(app.buttons["未実施として記録する"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.staticTexts["未実施として記録済み"].exists)
    XCTAssertFalse(app.buttons["登録結果を確認・再試行"].exists)
  }

  @MainActor func testOwnerTaskHistory() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["Microsoft To Do にタスクを登録"], in: app)
    let title = app.textFields["件名"]
    reach(title, in: app)
    title.typeText("fixture")
    reach(app.buttons["タスクを登録"], in: app)
    waitForAction(app.buttons["同じ依頼で再試行"])
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["タスクの登録結果を確認"], in: app)
    reach(app.buttons["登録履歴を確認"], in: app)
    reach(app.buttons["この内容で登録を再試行"], in: app)
    XCTAssertTrue(app.staticTexts["「fixture」の登録を確認しました。"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["同じ依頼で再試行"].exists)
  }

  @MainActor func testOwnerLoginRetry() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    XCTAssertTrue(app.staticTexts["ownerNotice"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["ログアウト"].exists)
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を入力"])
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertEqual(app.staticTexts["ownerNotice"].label, "ログアウトしました。")
  }

  @MainActor func testOwnerSlowSession() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を入力"])
    XCTAssertTrue(app.buttons["本人として試す"].waitForExistence(timeout: 37))
    XCTAssertFalse(app.buttons["体重を入力"].exists)
    XCTAssertFalse(app.buttons["ログアウト"].exists)
    XCTAssertEqual(app.staticTexts["ownerNotice"].label, "ログインの有効期限が切れました。もう一度ログインしてください。")
  }

  @MainActor func testOwnerRelaunch() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を入力"])
    app.terminate()
    app.launch()
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(app.buttons["体重を入力"].exists)
    XCTAssertFalse(app.buttons["ログアウト"].exists)
  }

  @MainActor func testOwnerLogoutRetry() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を入力"])
    reach(app.buttons["ログアウト"], in: app)
    let retry = app.buttons["ログアウトを再試行"]
    waitForAction(retry)
    XCTAssertFalse(app.buttons["体重を入力"].exists)
    XCUIDevice.shared.press(.home)
    app.activate()
    waitForAction(retry)
    XCTAssertFalse(app.buttons["体重を入力"].exists)
    XCTAssertFalse(app.buttons["本人として試す"].exists)
    reach(retry, in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertEqual(app.staticTexts["ownerNotice"].label, "ログアウトしました。")
  }

  @MainActor func testOwnerLogout() throws {
    let app = ownerApp()
    reach(app.buttons["別のアカウントで試す"], in: app)
    XCTAssertTrue(app.staticTexts["ownerNotice"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["cashNotice"].exists)
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["体重を入力"], in: app)
    let field = app.textFields["kg"]
    reach(field, in: app)
    field.typeText("63.75")
    reach(app.buttons["入力完了"], in: app)
    XCTAssertTrue(app.buttons["入力完了"].waitForNonExistence(timeout: 5))
    reach(app.buttons["体重を保存"], in: app)
    waitForAction(app.buttons["体重を訂正"])
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertEqual(app.staticTexts["ownerNotice"].label, "ログアウトしました。")
    XCTAssertFalse(app.staticTexts["measurement"].exists)
    XCTAssertFalse(app.buttons["cashNotice"].exists)
  }

  @MainActor func testOwnerReadBack() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を訂正"])
    XCTAssertEqual(app.staticTexts["measurement"].label, "64.25 kg")
    XCTAssertFalse(app.buttons["予算を相談"].exists)
    reach(app.buttons["再読み込み"], in: app)
    waitForAction(app.buttons["体重を訂正"])
    XCTAssertEqual(app.staticTexts["measurement"].label, "64.25 kg")
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(app.staticTexts["measurement"].exists)
  }

  @MainActor func testOwnerInputExpiry() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["体重を入力"], in: app)
    let field = app.textFields["kg"]
    reach(field, in: app)
    field.typeText("63.75")
    reach(app.buttons["入力完了"], in: app)
    XCTAssertTrue(app.buttons["入力完了"].waitForNonExistence(timeout: 5))
    reach(app.buttons["体重を保存"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(field.exists)
    XCTAssertFalse(app.buttons["cashNotice"].exists)
    reach(app.buttons["本人として試す"], in: app)
    waitForAction(app.buttons["体重を入力"])
    XCTAssertFalse(field.exists)
  }

  @MainActor func testOwnerPhotoRetry() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["写真 1 から食事を入力"], in: app)
    let retry = app.buttons["原本を再読み込み"]
    waitForAction(retry)
    XCTAssertFalse(app.images["レシートの原本"].exists)
    let field = app.textFields["foodName"]
    reach(field, in: app)
    field.typeText("fruit")
    app.buttons["入力完了"].tap()
    reach(retry, in: app, back: true)
    XCTAssertTrue(app.images["レシートの原本"].waitForExistence(timeout: 8))
    XCTAssertFalse(retry.exists)
    reach(field, in: app)
    XCTAssertEqual(field.value as? String, "fruit")
  }

  @MainActor func testOwnerPhotoRecheck() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["レシート 1 を開く"], in: app)
    XCTAssertTrue(app.images["レシートの原本"].waitForExistence(timeout: 8))
    let retry = app.buttons["もう一度確認"]
    XCTAssertTrue(retry.waitForExistence(timeout: 36))
    XCTAssertFalse(app.images["レシートの原本"].exists)
    XCTAssertFalse(app.buttons["cashNotice"].exists)
    retry.tap()
    XCTAssertTrue(app.buttons["ログアウト"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.images["レシートの原本"].exists)
  }

  @MainActor func testOwnerPhotoExpiry() throws {
    let app = ownerApp()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["レシート 1 を開く"], in: app)
    XCTAssertTrue(app.images["レシートの原本"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.buttons["本人として試す"].waitForExistence(timeout: 24))
    XCTAssertFalse(app.images["レシートの原本"].exists)
    XCTAssertFalse(app.buttons["cashNotice"].exists)
  }

  @MainActor func testSaveAndReopen() throws {
    let app = XCUIApplication()
    app.launch()
    let start = app.buttons["体重を入力"]
    XCTAssertTrue(start.waitForExistence(timeout: 10))
    start.tap()
    app.buttons["キャンセル"].tap()
    XCTAssertTrue(start.exists)
    start.tap()
    let kg = app.textFields["kg"]
    kg.tap()
    kg.typeText("63.75")
    app.buttons["体重を保存"].tap()
    XCTAssertTrue(app.buttons["体重を訂正"].waitForExistence(timeout: 5))
    app.terminate()
    app.launch()
    XCTAssertTrue(app.staticTexts["63.75 kg"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.buttons["写真を選ぶ"].exists)
  }

  @MainActor func testCorrectWeightByText() throws {
    let app = XCUIApplication()
    app.launch()
    let add = app.buttons["体重を入力"]
    waitForAction(add)
    add.tap()
    let kg = app.textFields["kg"]
    kg.tap()
    kg.typeText("60.1")
    app.buttons["体重を保存"].tap()
    let correct = app.buttons["言葉で訂正"]
    waitForAction(correct)
    if !correct.isHittable { app.swipeUp() }
    correct.tap()
    let field = app.textFields["correctionText"]
    waitForAction(field)
    field.tap()
    field.typeText("体重を62.375kgに直して")
    app.buttons["訂正を反映"].tap()
    XCTAssertTrue(app.staticTexts["体重を60.1kgから62.375kgに訂正しました。"].waitForExistence(timeout: 10))
    app.buttons["閉じる"].tap()
    XCTAssertTrue(app.staticTexts["62.375 kg"].waitForExistence(timeout: 10))
  }

  @MainActor func testMealUnitFirst() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["食事と購入を記録"]
    waitForAction(open)
    if !open.isHittable { app.swipeUp() }
    open.tap()
    waitForAction(app.buttons["反映結果を確認"])
    let unit = app.textFields["foodUnit"]
    if !unit.isHittable { app.swipeUp() }
    unit.coordinate(withNormalizedOffset: CGVector(dx: 0.98, dy: 0.5)).doubleTap()
    unit.typeText("g")
    XCTAssertEqual(unit.value as? String, "g")
    let name = app.textFields["foodName"]
    name.tap()
    name.typeText("バナナ")
    XCTAssertEqual(name.value as? String, "バナナ")
    app.buttons["入力完了"].tap()
    let energy = app.textFields["kcal"]
    if !energy.isHittable { app.swipeUp(velocity: .slow) }
    XCTAssertEqual(energy.value as? String, "未確認")
    XCTAssertLessThan(energy.frame.maxY, app.buttons["反映結果を確認"].frame.minY)
    energy.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    energy.typeText("1")
    app.buttons["入力完了"].tap()
    XCTAssertTrue(app.staticTexts["今回の概算　1 kcal"].waitForExistence(timeout: 5))
  }

  @MainActor func testMeal() throws {
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["食事と購入を記録"]
    XCTAssertTrue(open.waitForExistence(timeout: 10))
    if !open.isHittable { app.swipeUp() }
    open.tap()
    let name = app.textFields["foodName"]
    XCTAssertTrue(app.buttons["反映結果を確認"].waitForExistence(timeout: 10))
    if !name.isHittable { app.swipeUp() }
    name.tap()
    name.typeText("demo")
    app.buttons["反映結果を確認"].tap()
    let save = app.buttons["記録を保存"]
    XCTAssertTrue(save.waitForExistence(timeout: 5))
    save.tap()
    XCTAssertTrue(app.buttons["完了"].waitForExistence(timeout: 5))
    app.buttons["完了"].tap()
    open.tap()
    XCTAssertTrue(app.staticTexts["昼 ・ demo"].waitForExistence(timeout: 5))
    let edit = app.buttons["概算kcalを入力"]
    waitForAction(edit)
    edit.tap()
    let kcal = app.textFields["revisedEnergy"]
    kcal.tap()
    kcal.typeText("241")
    app.buttons["入力完了"].tap()
    app.buttons["反映結果を確認"].tap()
    XCTAssertTrue(app.staticTexts["変更前　未確認"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["変更後　241 kcal"].exists)
    app.buttons["訂正する"].tap()
    XCTAssertTrue(kcal.waitForExistence(timeout: 5))
    XCTAssertEqual(kcal.value as? String, "241")
    app.buttons["反映結果を確認"].tap()
    waitForAction(save)
    save.tap()
    XCTAssertTrue(app.staticTexts["概算kcalを更新しました。"].waitForExistence(timeout: 8))
    app.buttons["閉じる"].tap()
    open.tap()
    XCTAssertTrue(app.buttons["概算kcalを訂正"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["1.0個　241 kcal（概算）"].exists)
    app.buttons["日付・区分・量を訂正"].tap()
    app.segmentedControls.buttons["間食"].tap()
    let amount = app.textFields["revisedAmount"]
    amount.coordinate(withNormalizedOffset: CGVector(dx: 0.98, dy: 0.5)).tap()
    amount.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 3) + "0.5")
    app.buttons["入力完了"].tap()
    app.buttons["反映結果を確認"].tap()
    let after = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "間食 0.5個 121 kcal")).firstMatch
    XCTAssertTrue(after.waitForExistence(timeout: 6))
    save.tap()
    XCTAssertTrue(app.staticTexts["間食 ・ demo"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.staticTexts["昼 ・ demo"].exists)
    XCTAssertTrue(app.staticTexts["0.5個　121 kcal（概算）"].exists)
    let remove = app.buttons["取り消しを確認"]
    waitForAction(remove)
    remove.tap()
    let cancel = app.buttons["取り消さずに戻る"]
    waitForAction(cancel)
    cancel.tap()
    waitForAction(remove)
    XCTAssertTrue(app.staticTexts["間食 ・ demo"].exists)
    remove.tap()
    let confirm = app.buttons["この記録を取り消す"]
    waitForAction(confirm)
    confirm.tap()
    XCTAssertTrue(app.staticTexts["記録を取り消しました。"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["食事は未記録"].exists)
    XCTAssertFalse(app.staticTexts["間食 ・ demo"].exists)
  }

  @MainActor private func fillReceipt(_ app: XCUIApplication, _ label: String, _ value: String) {
    let field = app.textFields[label]
    if !field.isHittable { app.swipeUp() }
    field.tap()
    field.typeText(value)
    app.buttons["入力完了"].tap()
  }

  @MainActor private func openReceipt() -> XCUIApplication {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["食事と購入を記録"]
    waitForAction(open)
    if !open.isHittable { app.swipeUp() }
    open.tap()
    waitForAction(app.buttons["反映結果を確認"])
    fillReceipt(app, "foodName", "fruit")
    fillReceipt(app, "支払合計（円・空欄なら食事のみ）", "427")
    return app
  }

  @MainActor private func chooseReceipt(_ app: XCUIApplication, _ name: String, _ option: String) {
    let picker = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", name)).firstMatch
    if !picker.isHittable { app.swipeUp(velocity: .slow) }
    waitForAction(picker)
    picker.tap()
    let item = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", option)).firstMatch
    waitForAction(item)
    item.tap()
  }

  @MainActor func testMealBill() throws {
    let app = openReceipt()
    chooseReceipt(app, "支払方法", "カード")
    chooseReceipt(app, "カード請求", "上限 900円")
    XCTAssertTrue(app.staticTexts["今回の上限 900円"].waitForExistence(timeout: 5))
    app.buttons["反映結果を確認"].tap()
    XCTAssertTrue(app.staticTexts["請求総額を変えずに食費を内訳に加えます。"].waitForExistence(timeout: 8))
    app.buttons["記録を保存"].tap()
    XCTAssertTrue(app.staticTexts["昼 ・ fruit"].waitForExistence(timeout: 8))
  }

  @MainActor func testMealTransfer() throws {
    let app = openReceipt()
    chooseReceipt(app, "支払方法", "チャージ残高")
    chooseReceipt(app, "登録済みの出金", "上限 900円")
    XCTAssertTrue(app.staticTexts["今回の上限 900円"].waitForExistence(timeout: 5))
    app.buttons["反映結果を確認"].tap()
    XCTAssertTrue(app.staticTexts["食費に計上し、口座から再度差し引きません。"].waitForExistence(timeout: 8))
    app.buttons["記録を保存"].tap()
    XCTAssertTrue(app.staticTexts["昼 ・ fruit"].waitForExistence(timeout: 8))
  }

  @MainActor func testReceiptPairs() throws {
    let app = openReceipt()
    let review = app.buttons["反映結果を確認"]
    review.tap()
    let a = app.segmentedControls["receiptPair0"]
    let b = app.segmentedControls["receiptPair1"]
    waitForAction(a.buttons["同じ支払い"])
    a.buttons["同じ支払い"].tap()
    XCTAssertFalse(b.buttons["同じ支払い"].exists)
    XCTAssertTrue(b.buttons["別の支払い"].exists)
    a.buttons["未確認"].tap()
    waitForAction(b.buttons["同じ支払い"])
    b.buttons["同じ支払い"].tap()
    XCTAssertFalse(a.buttons["同じ支払い"].exists)
    a.buttons["別の支払い"].tap()
    review.tap()
    let target = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "照合先　bank/other")).firstMatch
    XCTAssertTrue(target.waitForExistence(timeout: 8))
    app.buttons["記録を保存"].tap()
    XCTAssertTrue(app.staticTexts["昼 ・ fruit"].waitForExistence(timeout: 8))
  }

  @MainActor func testReceiptReference() throws {
    let app = openReceipt()
    let toggle = app.switches["共通CSVの明細を指定"]
    if !toggle.isHittable { app.swipeUp() }
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    fillReceipt(app, "取得元", "demo")
    fillReceipt(app, "取引ID", "fruit")
    app.buttons["反映結果を確認"].tap()
    XCTAssertTrue(app.staticTexts["明細と照合しました。出金は1回だけ計上します。"].waitForExistence(timeout: 8))
    app.buttons["記録を保存"].tap()
    XCTAssertTrue(app.staticTexts["昼 ・ fruit"].waitForExistence(timeout: 8))
  }

  @MainActor func testSkippedRemoval() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["食事と購入を記録"]
    waitForAction(open)
    if !open.isHittable { app.swipeUp() }
    open.tap()
    let source = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "入力方法")).firstMatch
    waitForAction(source)
    if !source.isHittable { app.swipeUp(velocity: .slow) }
    source.tap()
    app.buttons["食べなかった"].tap()
    app.buttons["反映結果を確認"].tap()
    let save = app.buttons["記録を保存"]
    waitForAction(save)
    save.tap()
    let done = app.buttons["完了"]
    waitForAction(done)
    done.tap()
    open.tap()
    let skip = app.staticTexts["昼 ・ 食べなかった"]
    XCTAssertTrue(skip.waitForExistence(timeout: 8))
    app.buttons["取り消しを確認"].tap()
    let confirm = app.buttons["この記録を取り消す"]
    waitForAction(confirm)
    XCTAssertTrue(app.staticTexts["この区分は未記録に戻ります。食事を入力し直せます。"].exists)
    confirm.tap()
    XCTAssertTrue(app.staticTexts["記録を取り消しました。"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["食事は未記録"].exists)
    XCTAssertFalse(skip.exists)
  }

  @MainActor func testWeeklyNote() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["週の振り返り"], in: app)
    reach(app.buttons["週のまとめ"], in: app)
    let note = app.descendants(matching: .any)["weekNote"]
    reach(note, in: app)
    note.typeText("sample week")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["メモを保存"], in: app)
    XCTAssertTrue(app.staticTexts["メモを保存しました。"].waitForExistence(timeout: 10))
    func move(_ label: String) {
      app.navigationBars["週のまとめ"].buttons.element(boundBy: 0).tap()
      reach(app.buttons[label], in: app)
      reach(app.buttons["週のまとめ"], in: app)
      waitForAction(note)
    }
    move("前週")
    XCTAssertNotEqual(note.value as? String, "sample week")
    move("翌週")
    XCTAssertEqual(note.value as? String, "sample week")
  }

  @MainActor func testWeeklyDecision() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["週の振り返り"], in: app)
    reach(app.buttons["週のまとめ"], in: app)
    reach(app.buttons["翌週を考える"], in: app)
    let title = app.textFields["activityTitle"]
    reach(title, in: app)
    title.typeText("Reading")
    reach(app.buttons["入力完了"], in: app)
    let free = app.textFields["予定を除く空き時間"]
    reach(free, in: app)
    free.typeText(XCUIKeyboardKey.delete.rawValue + "90")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["翌週の案を作る"], in: app)
    reach(app.buttons["採用する"], in: app)
    let history = app.staticTexts["Reading ・ 追加2回を採用"]
    XCTAssertTrue(history.waitForExistence(timeout: 10))
    app.navigationBars["翌週を考える"].buttons.element(boundBy: 0).tap()
    reach(app.buttons["翌週を考える"], in: app)
    XCTAssertTrue(history.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["採用する"].exists)
    reach(app.buttons["1日分を試算"], in: app)
    for (name, value) in [("開始時刻", "0900"), ("終了時刻", "1000")] {
      let field = app.textFields[name]
      reach(field, in: app)
      field.typeText(value)
      reach(app.buttons["入力完了"], in: app)
    }
    reach(app.buttons["この日の予定を試算"], in: app)
    let result = app.staticTexts["09:00 〜 09:30　Reading"]
    if !result.waitForExistence(timeout: 3) { app.swipeUp() }
    XCTAssertTrue(result.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["確定"].exists)
  }

  @MainActor func testOwnerWeekConflict() throws {
    let app = ownerApp()
    func openWeek() {
      reach(app.buttons["本人として試す"], in: app)
      reach(app.buttons["週の振り返り"], in: app)
      reach(app.buttons["週のまとめ"], in: app)
    }
    openWeek()
    let note = app.descendants(matching: .any)["weekNote"]
    reach(note, in: app)
    note.typeText("draft")
    reach(app.buttons["入力完了"], in: app)
    reach(app.buttons["メモを保存"], in: app)
    XCTAssertTrue(app.staticTexts["shared"].waitForExistence(timeout: 10))
    XCTAssertEqual(note.value as? String, "draft")
    reach(app.buttons["入力中の内容で更新"], in: app)
    reach(app.buttons["保存結果を確認"], in: app)
    XCTAssertTrue(app.staticTexts["メモを保存しました。"].waitForExistence(timeout: 10))
    app.navigationBars["週のまとめ"].buttons.element(boundBy: 0).tap()
    reach(app.buttons["閉じる"], in: app)
    reach(app.buttons["ログアウト"], in: app)
    waitForAction(app.buttons["本人として試す"])
    XCTAssertFalse(note.exists)
    openWeek()
    waitForAction(note)
    XCTAssertEqual(note.value as? String, "draft")
    XCTAssertFalse(app.staticTexts["shared"].exists)
  }

  @MainActor func testWeeklyPause() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["週の振り返り"], in: app)
    reach(app.buttons["週のまとめ"], in: app)
    reach(app.buttons["翌週を考える"], in: app)
    let title = app.textFields["activityTitle"]
    reach(title, in: app)
    title.typeText("Reading")
    reach(app.buttons["入力完了"], in: app)
    let free = app.textFields["予定を除く空き時間"]
    reach(free, in: app)
    free.typeText(XCUIKeyboardKey.delete.rawValue + "90")
    reach(app.buttons["入力完了"], in: app)
    let policy = app.buttons["活動の優先期間・休止"]
    reach(policy, in: app)
    let toggle = app.switches["終了日を指定"].firstMatch
    waitForAction(toggle)
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    reach(app.buttons["方針を保存"], in: app)
    XCTAssertTrue(app.staticTexts["方針を更新しました。"].waitForExistence(timeout: 10))
    func propose() {
      app.navigationBars["活動の方針"].buttons.element(boundBy: 0).tap()
      reach(app.buttons["翌週の案を作る"], in: app)
    }
    propose()
    let paused = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "休止 7日")).firstMatch
    if !paused.waitForExistence(timeout: 3) { app.swipeUp() }
    XCTAssertTrue(paused.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["採用する"].exists)
    reach(policy, in: app, back: true)
    reach(app.buttons["この方針を解除"], in: app)
    XCTAssertTrue(app.staticTexts["方針を解除しました。"].waitForExistence(timeout: 10))
    let empty = app.staticTexts["保存した方針はありません。"]
    if !empty.waitForExistence(timeout: 2) { app.swipeUp() }
    XCTAssertTrue(empty.waitForExistence(timeout: 5))
    propose()
    reach(app.buttons["採用する"], in: app)
    XCTAssertTrue(app.staticTexts["Reading ・ 追加2回を採用"].waitForExistence(timeout: 10))
  }

  @MainActor func testOwnerDayCancel() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-owner-demo", "-fixture-camera"]
    app.launch()
    reach(app.buttons["本人として試す"], in: app)
    reach(app.buttons["週の振り返り"], in: app)
    reach(app.buttons["前週"], in: app)
    let empty = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "未測定")).firstMatch
    reach(empty, in: app)
    let target = app.buttons.matching(NSPredicate(format: "label ENDSWITH %@", "の記録へ")).firstMatch
    waitForAction(target)
    let date = String(target.label.prefix(10))
    target.tap()
    reach(app.buttons["体重を入力"], in: app)
    let field = app.textFields["kg"]
    reach(field, in: app)
    field.typeText("62")
    reach(app.buttons["キャンセル"], in: app)
    XCTAssertEqual(app.staticTexts["measurement"].label, "未測定")
    reach(app.buttons["レシートを撮影"], in: app)
    reach(app.buttons["撮影を中止"], in: app)
    waitForAction(app.buttons["レシートを撮影"])
    XCTAssertFalse(app.buttons["写真を保存"].exists)
    for action in ["キャンセル", "写真を保存"] {
      reach(app.buttons["レシートを撮影"], in: app)
      reach(app.buttons["架空画像で確認"], in: app)
      let day = app.staticTexts[date + " に保存します"]
      if !day.waitForExistence(timeout: 3) { app.swipeUp() }
      XCTAssertTrue(day.waitForExistence(timeout: 5))
      reach(app.buttons[action], in: app)
    }
    XCTAssertTrue(app.buttons["レシート 1 を開く"].waitForExistence(timeout: 8))
  }

  @MainActor func testWeeklyFoodCoverage() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["週の振り返り"]
    waitForAction(open)
    if !open.isHittable { app.swipeUp() }
    open.tap()
    XCTAssertTrue(app.staticTexts["食事の記録 1日 ・ 集計 0日"].waitForExistence(timeout: 10))
    let first = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "kcal不明")).firstMatch
    waitForAction(first)
    first.tap()
    for text in ["欠食　朝（0 kcal）", "kcal不明　昼", "未記録　夜"] {
      XCTAssertTrue(app.staticTexts[text].waitForExistence(timeout: 4))
    }
  }

  @MainActor func testWeeklyNavigation() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ title: String) {
      let button = app.buttons[title]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
    }
    press("週の振り返り")
    let monday = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "60.1 kg")).firstMatch
    press("前週")
    waitForAction(monday)
    press("翌週")
    XCTAssertTrue(monday.waitForNonExistence(timeout: 8))
    press("閉じる")
    XCTAssertTrue(app.buttons["体重を入力"].waitForExistence(timeout: 10))
    press("週の振り返り")
    press("前週")
    waitForAction(monday)
    monday.tap()
    let open = app.buttons.matching(NSPredicate(format: "label ENDSWITH %@", "の記録へ")).firstMatch
    waitForAction(open)
    open.tap()
    XCTAssertTrue(app.staticTexts["60.1 kg"].waitForExistence(timeout: 10))
    press("言葉で訂正")
    let field = app.textFields["correctionText"]
    waitForAction(field)
    field.tap()
    field.typeText("体重を62.4kgに直して")
    press("訂正を反映")
    XCTAssertTrue(app.staticTexts["体重を60.1kgから62.4kgに訂正しました。"].waitForExistence(timeout: 10))
    press("閉じる")
    XCTAssertTrue(app.staticTexts["62.4 kg"].waitForExistence(timeout: 10))
    press("週の振り返り")
    let average = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "63.2 kg")).firstMatch
    XCTAssertTrue(average.waitForExistence(timeout: 10))
  }

  @MainActor func testWeeklyGoal() throws {
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["週の振り返り"]
    XCTAssertTrue(open.waitForExistence(timeout: 10))
    if !open.isHittable { app.swipeUp() }
    open.tap()
    let start = app.buttons["目標を設定"]
    XCTAssertTrue(app.datePickers.firstMatch.waitForExistence(timeout: 10))
    if !start.isHittable { app.swipeUp() }
    start.tap()
    for (key, value) in [
      ("下限（kg）", "61"), ("上限（kg）", "66"), ("身長（cm）", "170"), ("推定消費量（kcal/日）", "2150"),
      ("摂取目標（kcal/日）", "2050"),
    ] {
      let field = app.textFields[key]
      if !field.isHittable { app.swipeUp() }
      field.tap()
      field.typeText(value)
      app.buttons["入力完了"].tap()
    }
    let save = app.buttons["目標を確定"]
    if !save.isHittable { app.swipeUp() }
    save.tap()
    XCTAssertTrue(app.buttons["目標を変更"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["推定消費 2150 ／ 摂取目標 2050 kcal"].exists)
  }

  @MainActor func testExcludeAllIncome() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let b = app.buttons[label]
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    press("cashNotice")
    press("副業と支払いを試算")
    let toggle = app.switches["見込み入金をすべて除く"].firstMatch
    XCTAssertTrue(toggle.waitForExistence(timeout: 8))
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["試算から外す入金（5件）"].waitForExistence(timeout: 5))
    press("追加手取りを試算")
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 395,700円"].waitForExistence(timeout: 10))
    press("条件を変更")
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["見込み入金を選ぶ"].waitForExistence(timeout: 5))
  }

  @MainActor func testIncomeDelay() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    let loaded = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: "label CONTAINS %@", "2032-04-10"), object: notice)
    XCTAssertEqual(XCTWaiter.wait(for: [loaded], timeout: 12), .completed)
    notice.tap()
    let trial = app.buttons["副業と支払いを試算"]
    waitForAction(trial)
    if !trial.isHittable { app.swipeUp() }
    trial.tap()
    let pick = app.buttons["見込み入金を選ぶ"]
    waitForAction(pick)
    pick.tap()
    let salary = app.buttons["estimate-income1"].firstMatch
    waitForAction(salary)
    salary.tap()
    let submit = app.buttons["追加手取りを試算"]
    if !submit.isHittable { app.swipeUp() }
    submit.tap()
    XCTAssertTrue(app.staticTexts["給与 2032-04-15 → 2032-04-16"].waitForExistence(timeout: 10))
  }

  @MainActor func testBalanceDates() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    waitForAction(notice)
    notice.tap()
    let compare = app.buttons["期末・月末・給与日前を比較"]
    waitForAction(compare)
    if !compare.isHittable { app.swipeUp() }
    compare.tap()
    XCTAssertTrue(app.staticTexts["2032-04-14"].waitForExistence(timeout: 8))
    app.buttons["月末"].tap()
    XCTAssertTrue(app.staticTexts["2032-03-31"].waitForExistence(timeout: 5))
    app.buttons["給与日前"].tap()
    XCTAssertTrue(app.staticTexts["給与 2032-04-15（見込みを含む）"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["2032-04-14"].exists)
  }

  @MainActor func testDeadlineBreakdown() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    waitForAction(notice)
    notice.tap()
    let disclosure = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "必要な手取り"))
      .firstMatch
    if !disclosure.isHittable { app.swipeUp() }
    waitForAction(disclosure)
    disclosure.tap()
    let deadline = app.buttons["deadline-2032-04-11"]
    waitForAction(deadline)
    if !deadline.isHittable { app.swipeUp() }
    deadline.tap()
    XCTAssertTrue(app.staticTexts["予算 ・ 日割り"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["食費"].exists)
    XCTAssertTrue(
      app.descendants(matching: .any)["日末残高　-1,900円"].firstMatch.waitForExistence(timeout: 5))
    if !app.descendants(matching: .any)["この日までの追加手取り　1,100円"].firstMatch.isHittable {
      app.swipeUp()
    }
    XCTAssertTrue(
      app.descendants(matching: .any)["前日までの必要額累計　800円"].firstMatch.waitForExistence(timeout: 5))
    XCTAssertTrue(
      app.descendants(matching: .any)["この日までの追加手取り　1,100円"].firstMatch.waitForExistence(timeout: 5))
  }

  @MainActor func testFundingToIncome() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for name in ["cashNotice", "副業と支払いを試算", "入金できる初日を指定"] {
      reach(app.buttons[name].firstMatch, in: app)
    }
    let input = app.textFields["trialNet"]
    reach(input, in: app)
    input.typeText("3000")
    reach(app.buttons["追加手取りを試算"], in: app)
    reach(app.buttons["副業の入金候補を確認"], in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["家計に反映"], in: app)
    reach(app.buttons["完了"], in: app)
    XCTAssertTrue(app.buttons["副業と支払いを試算"].waitForExistence(timeout: 10))
  }

  @MainActor func testExpenseFunding() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for name in ["cashNotice", "副業と支払いを試算"] {
      reach(app.buttons[name].firstMatch, in: app)
    }
    let toggle = app.switches["確認待ちの支出を含める"].firstMatch
    XCTAssertTrue(toggle.waitForExistence(timeout: 8))
    XCTAssertEqual(toggle.value as? String, "0")
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    reach(app.buttons["入金できる初日を指定"], in: app)
    let input = app.textFields["trialNet"]
    reach(input, in: app)
    input.typeText("3000")
    reach(app.buttons["追加手取りを試算"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 7,700円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["確認待ちの支出 1件 ・ 20,000円を仮に計上"].exists)
    reach(app.buttons["条件を変更"], in: app, back: true)
    XCTAssertTrue(toggle.waitForExistence(timeout: 8))
    XCTAssertEqual(toggle.value as? String, "1")
    if !toggle.isHittable { app.swipeUp(velocity: .slow) }
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    reach(app.buttons["追加手取りを試算"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 2,200円"].waitForExistence(timeout: 10))
  }

  @MainActor func testTrialNet() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ title: String) {
      let b = app.buttons[title].firstMatch
      waitForAction(b)
      if !b.isHittable { app.swipeUp(velocity: .slow) }
      b.tap()
    }
    press("cashNotice")
    press("副業と支払いを試算")
    press("入金できる初日を指定")
    let input = app.textFields["trialNet"]
    XCTAssertTrue(input.waitForExistence(timeout: 8))
    input.tap()
    input.typeText("3000")
    press("追加手取りを試算")
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 2,200円"].waitForExistence(timeout: 10))
    press("条件を変更")
    press("日付を外す")
    press("追加手取りを試算")
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 5,200円"].waitForExistence(timeout: 10))
  }

  @MainActor func testTrialOverlap() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let field = app.descendants(matching: .any)["question"].firstMatch
    waitForAction(field)
    field.tap()
    field.typeText("4月15日に副業の手取り81000円が入ったら足りる？")
    app.buttons["送信"].tap()
    let confirm = app.buttons["別の収入として再試算"].firstMatch
    waitForAction(confirm)
    XCTAssertFalse(app.staticTexts["2032-04-15 に副業手取り 81,000円を別の収入として試算（未登録）"].exists)
    if !confirm.isHittable { app.swipeDown() }
    confirm.tap()
    XCTAssertTrue(
      app.staticTexts["2032-04-15 に副業手取り 81,000円を別の収入として試算（未登録）"].waitForExistence(timeout: 10))
    XCTAssertFalse(confirm.exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["副業の入金候補を確認"], in: app, back: true)
    XCTAssertTrue(app.staticTexts["同日同額の入金があります。別の入金か確認してください。"].waitForExistence(timeout: 10))
    reach(app.buttons["反映前の残高を確認"], in: app)
    XCTAssertFalse(app.buttons["家計に反映"].exists)
  }

  @MainActor func testDelayIncome() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"].firstMatch
    waitForAction(field)
    field.tap()
    field.typeText("4月15日の給与が4月18日に遅れたら副業はいくら必要？")
    app.buttons["送信"].tap()
    let open = app.buttons["入金日の訂正候補を確認"]
    reach(open, in: app, back: true)
    XCTAssertTrue(app.staticTexts["給与　2032-04-15 → 2032-04-18"].waitForExistence(timeout: 10))
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 10))
    reach(app.buttons["完了"], in: app)
    XCTAssertTrue(open.waitForNonExistence(timeout: 10))
  }

  @MainActor func testTrialToIncome() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["4月12日に副業の手取り3,000円が入ったらあといくら必要？"], in: app)
    let open = app.buttons["副業の入金候補を確認"]
    reach(open, in: app)
    XCTAssertTrue(app.textFields["factAmount"].waitForExistence(timeout: 10))
    XCTAssertEqual(app.textFields["factAmount"].value as? String, "3000")
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["破棄"], in: app)
    reach(open, in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 10))
    reach(app.buttons["完了"], in: app)
    XCTAssertTrue(open.waitForNonExistence(timeout: 10))
  }

  @MainActor func testTrialNetChat() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let q = app.buttons["4月12日に副業の手取り3,000円が入ったらあといくら必要？"]
    waitForAction(q)
    if !q.isHittable { app.swipeUp() }
    q.tap()
    XCTAssertTrue(app.staticTexts["入金日前 1,900円 ・ 当日以降に追加 300円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 2,200円"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testScopedCardFunding() throws {
    let app = XCUIApplication()
    app.launch()
    continueAfterFailure = false
    func press(_ name: String) {
      reach(app.buttons[name].firstMatch, in: app)
    }
    press("cashNotice")
    press("副業と支払いを試算")
    let toggle = app.switches["未確認分を別払いにする"].firstMatch
    waitForAction(toggle)
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    press("pendingScope")
    press("デモ ・ 2032-04引落")
    press("追加手取りを試算")
    XCTAssertTrue(
      app.staticTexts["デモ ・ 2032-04引落のみ ・ 未確認分 1件 ・ 6,100円を各引落予定日に別払いと仮定"].waitForExistence(
        timeout: 10))
    XCTAssertTrue(app.staticTexts["変更後のみ別払い 1件 ・ 対象外 1件"].exists)
    press("未確認の内訳を見る")
    XCTAssertTrue(app.staticTexts["変更後のみ別払いとして計上"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["対象外 ・ 確認待ち"].exists)
    press("内訳を閉じる")
  }

  @MainActor func testCardRiskFunding() throws {
    let app = XCUIApplication()
    app.launch()
    continueAfterFailure = false
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["副業と支払いを試算"], in: app)
    for title in ["未確認分を別払いにする", "見込み入金をすべて除く"] {
      let toggle = app.switches[title].firstMatch
      XCTAssertTrue(toggle.waitForExistence(timeout: 8))
      XCTAssertEqual(toggle.value as? String, "0")
      if !toggle.isHittable { app.swipeUp(velocity: .slow) }
      toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    }
    reach(app.buttons["追加手取りを試算"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　9,500円 → 409,000円"].waitForExistence(timeout: 10))
    reach(app.buttons["条件を変更"], in: app, back: true)
    let toggle = app.switches["未確認分を別払いにする"].firstMatch
    XCTAssertTrue(toggle.waitForExistence(timeout: 8))
    XCTAssertEqual(toggle.value as? String, "1")
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    reach(app.buttons["追加手取りを試算"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　9,500円 → 402,900円"].waitForExistence(timeout: 10))
  }

  @MainActor func testBalanceExpenseQuestion() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("4月14日までに未確認の出金も含めると副業はいくら必要？")
    reach(app.buttons["送信"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 5,900円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-14 までの資金繰り"].exists)
    XCTAssertTrue(app.buttons["照会と試算（2件）"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testBalanceExpenseFunding() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("3月15日から4月14日までの家計期間末の残高は？")
    reach(app.buttons["送信"], in: app)
    reach(app.buttons["未確認の内訳は？"], in: app)
    reach(app.buttons["未確認の出金を含めると副業はいくら必要？"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 5,900円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-14 までの資金繰り"].exists)
    reach(app.buttons["未確認の内訳を見る"], in: app, back: true)
    XCTAssertTrue(app.staticTexts["変更後のみ支出として計上"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["出金　2032-04-14　期限当日　-700円　未確認"].exists)
    XCTAssertFalse(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "期限後")).firstMatch.exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testExpenseConsultation() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["確認待ちの支出を含めると副業はいつまでにいくら必要？"], in: app)
    XCTAssertTrue(app.staticTexts["確認待ちの支出 1件 ・ 20,000円を仮に計上"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["必要な手取り　5,200円 → 10,700円"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["未確認の内訳を見る"], in: app, back: true)
    XCTAssertTrue(app.staticTexts["変更後のみ支出として計上"].waitForExistence(timeout: 8))
  }

  @MainActor func testCardRiskConsultation() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let question = app.buttons["未確認分を別払いにして見込み入金も除くと副業はいくら必要？"]
    waitForAction(question)
    question.tap()
    XCTAssertTrue(app.staticTexts["未確認分 1件 ・ 6,100円を各引落予定日に別払いと仮定"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["必要な手取り　9,500円 → 409,000円"].exists)
    XCTAssertTrue(app.staticTexts["変更後のみ別払い 1件 ・ 対象外 1件"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testCardRiskComparison() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    let ready = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: "label CONTAINS %@", "未確認分を別払いにすると"), object: notice)
    XCTAssertEqual(
      XCTWaiter.wait(for: [ready], timeout: 15), .completed,
      "先に BillingCheck --demo --risk で未確認の請求を登録してください。")
    notice.tap()
    let button = app.buttons["cardComparison"]
    waitForAction(button)
    if !button.isHittable { app.swipeUp() }
    button.tap()
    XCTAssertTrue(
      app.descendants(matching: .any)["cardTotal"].firstMatch.waitForExistence(timeout: 8))
    let total = app.descendants(matching: .any)["cardTotal"].firstMatch
    XCTAssertTrue(
      total.label.contains("15,600円") || String(describing: total.value).contains("15,600円"))
    let item = app.descendants(matching: .any)["pendingCharge-0"].firstMatch
    if !item.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(item.waitForExistence(timeout: 5))
    XCTAssertEqual(item.label, "デモ 見本定期 6,100円 2032-03-21 利用 2032-04-17 引落予定")
  }

  @MainActor func testIncomeComparison() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    let loaded = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: "label CONTAINS %@", "見込み入金を除くと"), object: notice)
    XCTAssertEqual(XCTWaiter.wait(for: [loaded], timeout: 15), .completed)
    notice.tap()
    func compare(_ expected: String) {
      let button = app.buttons["incomeComparison"]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
      let total = app.descendants(matching: .any)["incomeTotal"].firstMatch
      XCTAssertTrue(total.waitForExistence(timeout: 8))
      XCTAssertTrue(
        total.label.contains(expected) || String(describing: total.value).contains(expected))
      app.navigationBars.buttons["BackButton"].tap()
    }
    compare("395,700円")
    app.buttons["必須支出のみ"].tap()
    compare("9,900円")
  }

  @MainActor private func askPeriodBalance(_ field: XCUIElement, in app: XCUIApplication) {
    reach(field, in: app)
    if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
    field.typeText("3月15日から4月14日までの家計期間末の残高は？")
    reach(app.buttons["送信"], in: app)
  }

  @MainActor func testExpenseToFact() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    func ask(_ text: String) {
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText(text)
      reach(app.buttons["送信"], in: app)
    }
    func answer(_ text: String) -> XCUIElement {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }
    ask("4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？")
    XCTAssertTrue(answer("50000円の支出　残高-55200円、手取り55200円").waitForExistence(timeout: 12))
    XCTAssertTrue(answer("30000円の支出　残高-35200円、手取り35200円").exists)
    XCTAssertTrue(app.buttons["照会と試算（2件）"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    let option = app.buttons["30,000円の支出　必要な手取り 35,200円"]
    reach(option, in: app)
    let open = app.buttons["30,000円の出金候補を確認"]
    reach(open, in: app)
    XCTAssertEqual(app.buttons.matching(identifier: "includeFact").count, 1)
    XCTAssertTrue(app.textFields["factAmount"].waitForExistence(timeout: 10))
    XCTAssertEqual(app.textFields["factAmount"].value as? String, "30000")
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["破棄"], in: app)
    if !open.exists { reach(option, in: app) }
    reach(open, in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 10))
    reach(app.buttons["完了"], in: app)
    XCTAssertTrue(open.waitForNonExistence(timeout: 10))
  }

  @MainActor func testCompareExpense() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    func ask(_ text: String) {
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText(text)
      reach(app.buttons["送信"], in: app)
    }
    func answer(_ text: String) -> XCUIElement {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }
    ask("4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？")
    XCTAssertTrue(answer("50000円の支出　残高-55200円、手取り55200円").waitForExistence(timeout: 12))
    XCTAssertTrue(answer("30000円の支出　残高-35200円、手取り35200円").exists)
    XCTAssertTrue(app.buttons["照会と試算（2件）"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    let option = app.buttons["30,000円の支出　必要な手取り 35,200円"]
    reach(option, in: app)
    XCTAssertTrue(answer("累計 25,300円").waitForExistence(timeout: 10))
    reach(app.buttons["2032-03-15 〜 04-14"], in: app)
    XCTAssertTrue(answer("最大不足額").waitForExistence(timeout: 10))
    XCTAssertTrue(answer("最大不足日").exists)
    XCTAssertTrue(answer("2032-04-14").exists)
    ask("2万円なら？")
    XCTAssertTrue(answer("2032-04-14の日末残高は-5200円から-25200円").waitForExistence(timeout: 12))
  }

  @MainActor func testExpenseFollowup() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    func answer(_ text: String) -> XCUIElement {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }
    func ask(_ text: String, _ expected: String) {
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText(text)
      reach(app.buttons["送信"], in: app)
      XCTAssertTrue(answer(expected).waitForExistence(timeout: 12), expected)
    }
    askPeriodBalance(field, in: app)
    XCTAssertTrue(answer("予算込み -5200円").waitForExistence(timeout: 12))
    ask("4月5日に旅行費5万円払ったら？", "2032-04-14の日末残高は-5200円から-55200円")
    ask("3万円なら？", "2032-04-14の日末残高は-5200円から-35200円")
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["新しい相談"], in: app)
    askPeriodBalance(field, in: app)
    XCTAssertTrue(answer("予算込み -5200円").waitForExistence(timeout: 12))
    XCTAssertFalse(answer("この支出は保存していません").exists)
  }

  @MainActor func testReaskThrough() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    askPeriodBalance(field, in: app)
    reach(app.buttons["未確認の内訳は？"], in: app)
    let groups = app.buttons.matching(identifier: "照会と試算（1件）")
    reach(groups.element(boundBy: 1), in: app)
    reach(app.buttons["未確認の内訳を見る"], in: app)
    reach(app.buttons.matching(identifier: "追加収入の予定を補う").element(boundBy: 1), in: app)
    try completeIncome(app)
    XCTAssertTrue(app.staticTexts["restoredQuestion"].waitForExistence(timeout: 12))
    waitForAction(field)
    XCTAssertEqual(field.value as? String, "2032-04-14までの未確認の内訳は？")
    XCTAssertFalse(groups.firstMatch.exists)
    reach(app.buttons["送信"], in: app)
    reach(groups.firstMatch, in: app)
    XCTAssertTrue(app.staticTexts["2032-03-15〜2032-04-14"].exists)
    reach(app.buttons["未確認の内訳を見る"], in: app)
    XCTAssertTrue(app.staticTexts["入金　日付未定　追加収入　6,000円　未確認"].waitForExistence(timeout: 8))
    XCTAssertEqual(app.buttons.matching(identifier: "追加収入の予定を補う").count, 1)
  }

  @MainActor func testPendingConflict() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    askPeriodBalance(field, in: app)
    let group = app.buttons["照会と試算（1件）"]
    reach(group, in: app)
    reach(app.buttons["未確認の内訳を見る"], in: app)
    reach(app.buttons.matching(identifier: "追加収入の予定を補う").element(boundBy: 1), in: app)
    reach(app.buttons["最新の家計で相談する"], in: app)
    XCTAssertTrue(app.staticTexts["restoredQuestion"].waitForExistence(timeout: 12))
    waitForAction(field)
    XCTAssertEqual(field.value as? String, "3月15日から4月14日までの家計期間末の残高は？")
    XCTAssertFalse(group.exists)
    reach(app.buttons["送信"], in: app)
    XCTAssertTrue(group.waitForExistence(timeout: 12))
  }

  @MainActor func testChatPendingEdit() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    askPeriodBalance(field, in: app)
    reach(app.buttons["照会と試算（1件）"], in: app)
    reach(app.buttons["未確認の内訳を見る"], in: app)
    let choices = app.buttons.matching(identifier: "追加収入の予定を補う")
    reach(choices.element(boundBy: 1), in: app)
    try completeIncome(app)
    XCTAssertTrue(app.staticTexts["restoredQuestion"].waitForExistence(timeout: 12))
    waitForAction(field)
    XCTAssertEqual(field.value as? String, "3月15日から4月14日までの家計期間末の残高は？")
    XCTAssertFalse(app.buttons["照会と試算（1件）"].exists)
    reach(app.buttons["送信"], in: app)
    let balance = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "予算込み 1800円")).firstMatch
    XCTAssertTrue(balance.waitForExistence(timeout: 10))
    XCTAssertFalse(app.staticTexts["restoredQuestion"].exists)
  }

  @MainActor private func completeIncome(_ app: XCUIApplication) throws {
    let include = app.buttons["includeFact"]
    waitForAction(include)
    XCTAssertEqual(app.buttons.matching(identifier: "includeFact").count, 1)
    XCTAssertEqual(include.value as? String, "未選択")
    include.tap()
    reach(app.buttons["入金"], in: app)
    reach(app.buttons["見込み"], in: app)
    let amount = app.textFields["factAmount"]
    reach(amount, in: app)
    amount.typeText("7000")
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["家計に反映"], in: app)
    reach(app.buttons["完了"], in: app)
  }

  @MainActor func testCashPending() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["cash-2032-04-10"].firstMatch, in: app)
    reach(app.buttons["追加収入の予定を補う"], in: app)
    try completeIncome(app)
    XCTAssertTrue(app.navigationBars["資金繰り"].waitForExistence(timeout: 12))
    let day = app.buttons["cash-2032-04-10"].firstMatch
    reach(day, in: app)
    XCTAssertTrue(app.descendants(matching: .any)["当日の入金　7,000円"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertTrue(app.descendants(matching: .any)["日末残高　6,200円"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["追加収入の予定を補う"].exists)
  }

  @MainActor func testExpenseComparison() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["expenseComparison"], in: app)
    let total = app.descendants(matching: .any)["expenseTotal"].firstMatch
    XCTAssertTrue(total.waitForExistence(timeout: 8))
    XCTAssertTrue(total.label.contains("10,700円") || String(describing: total.value).contains("10,700円"))
    XCTAssertTrue(app.staticTexts["2032-09-14 までにさらに5,500円必要"].exists)
  }

  @MainActor func testAwaitingPeriod() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["cashPeriods"], in: app)
    let predicate = NSPredicate(format: "label CONTAINS %@", "2032-08-15 〜 09-14")
    let period = app.buttons.matching(predicate).firstMatch
    reach(period, in: app)
    XCTAssertTrue(period.label.contains("確認待ち 1件"))
    let day = app.buttons["periodDay-2032-09-14"]
    reach(day, in: app)
    XCTAssertTrue(app.descendants(matching: .any)["日末残高　9,300円"].firstMatch.waitForExistence(timeout: 8))
    reach(app.buttons["更新料の予定を補う"], in: app)
    reach(app.buttons["includeFact"], in: app)
    reach(app.buttons["見込み"], in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["登録額の差 0円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["残高に新たに含める額 -12,000円"].exists)
    reach(app.buttons["家計に反映"], in: app)
    reach(app.buttons["完了"], in: app)
    reach(app.buttons["cashPeriods"], in: app)
    reach(period, in: app)
    XCTAssertFalse(period.label.contains("確認待ち"))
    reach(day, in: app)
    XCTAssertTrue(app.descendants(matching: .any)["日末残高　-2,700円"].firstMatch.waitForExistence(timeout: 8))
  }

  @MainActor func testPeriodSources() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["cashPeriods"], in: app)
    func find(_ label: String) -> XCUIElement {
      app.buttons.matching(NSPredicate(format: "label CONTAINS %@", label)).firstMatch
    }
    reach(find("2032-03-15 〜 04-14"), in: app)
    reach(app.buttons["periodSources-2032-03-15"], in: app)
    XCTAssertTrue(find("出金 ・ 固定費、-13,800円").waitForExistence(timeout: 6))
    reach(find("予算 ・ 食費、-34,100円"), in: app)
    reach(find("2032-03-15、日割り、-1,100円"), in: app)
    XCTAssertTrue(app.staticTexts["日用品"].firstMatch.waitForExistence(timeout: 6))
  }

  @MainActor func testCashPeriods() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["cashNotice"], in: app)
    reach(app.buttons["cashPeriods"], in: app)
    func expand(_ id: String) {
      if id == "periodUndated" {
        reach(app.descendants(matching: .any)[id].firstMatch, in: app)
      } else {
        let predicate = NSPredicate(format: "label CONTAINS %@", id)
        reach(app.buttons.matching(predicate).firstMatch, in: app)
      }
    }
    expand("periodUndated")
    XCTAssertTrue(app.staticTexts["追加収入"].waitForExistence(timeout: 6))
    expand("periodUndated")
    expand("2032-03-15 〜 04-14")
    XCTAssertTrue(app.staticTexts["生活費などの予算、-64,300円"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["補填前の期末残高、-5,200円"].firstMatch.exists)
    reach(app.buttons["periodDay-2032-04-10"], in: app)
    XCTAssertTrue(app.staticTexts["食費"].waitForExistence(timeout: 6))
    app.navigationBars.buttons["BackButton"].tap()
    expand("2032-03-15 〜 04-14")
    expand("2032-04-15 〜 05-14")
    let risk = app.buttons["periodDay-2032-04-15"]
    if !risk.waitForExistence(timeout: 2) { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(risk.waitForExistence(timeout: 6))
    XCTAssertTrue(risk.label.contains("出金が先なら"))
    expand("2032-08-15 〜 09-14")
    let last = app.buttons["periodDay-2032-09-14"]
    reach(last, in: app)
    XCTAssertTrue(app.staticTexts["更新料"].waitForExistence(timeout: 6))
    XCTAssertTrue(app.staticTexts["金額未確認"].firstMatch.exists)
  }

  @MainActor func testCashflow() throws {
    let app = XCUIApplication()
    app.launch()
    let notice = app.buttons["cashNotice"]
    XCTAssertTrue(notice.waitForExistence(timeout: 10))
    let risk = NSPredicate(format: "label CONTAINS %@", "2032-04-10")
    let loaded = XCTNSPredicateExpectation(predicate: risk, object: notice)
    XCTAssertEqual(XCTWaiter.wait(for: [loaded], timeout: 10), .completed)
    XCTAssertTrue(notice.label.contains("手取り"))
    XCTAssertTrue(notice.label.contains("2032-04-15"))
    XCTAssertTrue(notice.label.contains("出金が先なら"))
    notice.tap()
    let first = app.buttons["cash-2032-04-10"].firstMatch
    waitForAction(app.buttons["incomeComparison"])
    if !first.exists || !first.isHittable { app.swipeUp() }
    waitForAction(first)
    first.tap()
    XCTAssertTrue(app.staticTexts["食費"].waitForExistence(timeout: 6))
    let back = app.navigationBars.buttons["BackButton"]
    XCTAssertTrue(back.waitForExistence(timeout: 5))
    back.tap()
    let tryIt = app.buttons["副業と支払いを試算"]
    XCTAssertTrue(tryIt.waitForExistence(timeout: 6))
    if !tryIt.isHittable { app.swipeDown() }
    tryIt.tap()
    app.buttons["追加手取りを試算"].tap()
    XCTAssertTrue(app.buttons["条件を変更"].waitForExistence(timeout: 8))
  }

  @MainActor func testFutureShopping() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let example = app.buttons["4月14日に食費で1200円買う。カード引落は5月10日"]
    waitForAction(example)
    if !example.isHittable { app.swipeUp() }
    example.tap()
    XCTAssertTrue(app.staticTexts["購入前日までの日割り分 33,000円 を確保しています。"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["予算残 1,100円 → -100円"].exists)
    XCTAssertTrue(app.staticTexts["利用 2032-04-14　支払い 2032-05-10"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testFactEvidence() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let b = app.buttons[name]
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    press("予算を相談")
    press("4月15日から4月16日までの給与の照合結果は？")
    press("照会と試算（1件）")
    press("計算の内訳を見る")
    XCTAssertTrue(app.staticTexts["残高計算に含む"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    press("内訳を閉じる")
    XCTAssertFalse(app.staticTexts["残高計算に含む"].exists)
  }

  @MainActor func testPeriodPreview() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let field = app.descendants(matching: .any)["question"].firstMatch
    for (question, expected) in [
      ("食費は残り31002円、足りなければ交際費で調整", "交際費の未使用分から2102円減らす案です。"),
      ("31003円", "残り31003円で試算しました。")
    ] {
      waitForAction(field)
      field.tap()
      field.typeText(question)
      app.buttons["送信"].tap()
      let result = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", expected)).firstMatch
      XCTAssertTrue(result.waitForExistence(timeout: 12), expected)
    }
    XCTAssertEqual(app.buttons.matching(identifier: "予算に反映").count, 1)
  }

  @MainActor func testDailyOffset() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "食費を1日1,200円にして交際費で調整"] {
      let button = app.buttons[label]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
    }
    XCTAssertTrue(app.staticTexts["交際費の減額　8,300円"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["必要な手取りは5,200円減ります"].exists)
    let field = app.descendants(matching: .any)["question"]
    for (question, expected) in [
      ("では期間総額31001円なら？", "交際費の未使用分から2101円減らす案です。"),
      ("32000円", "期間総額32000円で試算しました。"),
      ("残り31002円", "2032-03-15〜2032-03-16は1日1001円、2032-03-17〜2032-04-14は1日1000円"),
      ("31003円", "残り31003円で試算しました。"),
      ("日額1000円", "交際費の減額　2,100円")
    ] {
      waitForAction(field)
      field.tap()
      field.typeText(question)
      app.buttons["送信"].tap()
      let answer = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", expected)).firstMatch
      XCTAssertTrue(answer.waitForExistence(timeout: 12), expected)
    }
    XCTAssertEqual(app.buttons.matching(identifier: "予算に反映").count, 1)
  }

  @MainActor func testOrdinaryDraftRoom() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を1日1,200円にしたい"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取りは3,100円増えます"].waitForExistence(timeout: 12))
    reach(app.buttons["この案で食費の日額は？"], in: app)
    XCTAssertTrue(app.staticTexts["見込み入金を含む場合"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["見込み入金を除いた場合"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["この案で2032-03-15の交際費の上限は？"], in: app)
    XCTAssertTrue(app.buttons["見込み入金を含む上限で試算して"].waitForExistence(timeout: 12))
    XCTAssertFalse(app.buttons["見込み入金を除いた上限で試算して"].exists)
    reach(app.buttons["見込み入金を含む上限で試算して"], in: app)
    XCTAssertTrue(app.buttons["予算に反映"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,200円 × 31日 ＝ 37,200円"].exists)
  }

  @MainActor func testRoomIncomeTiming() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を1日1,200円にしたい"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取りは3,100円増えます"].waitForExistence(timeout: 12))
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("4月15日の給与を除外")
    app.buttons["送信"].tap()
    reach(app.buttons["この案で交際費の上限は？"], in: app)
    XCTAssertTrue(app.staticTexts["この上限に使った入金条件"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["残りを使わなくても必要な手取り　64,700円"].exists)
    XCTAssertFalse(app.buttons["この上限で試算して"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["入金の仮定を解除"], in: app)
    XCTAssertTrue(app.buttons["予算に反映"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,200円 × 31日 ＝ 37,200円"].exists)
  }

  @MainActor func testBudgetIncomeTiming() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を1日1,200円にしたい"], in: app)
    XCTAssertTrue(app.staticTexts["必要な手取りは3,100円増えます"].waitForExistence(timeout: 12))
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("この案で4月15日の給与を除くと副業はいくら必要？")
    app.buttons["送信"].tap()
    XCTAssertTrue(app.staticTexts["給与 2032-04-15 → 期間内の入金なし"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["入金の除外・延期は試算だけに使います。"].exists)
    reach(app.buttons["入金の仮定を解除"], in: app)
    XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "見込み入金5件を含む場合")).firstMatch.waitForExistence(timeout: 12))
    XCTAssertFalse(app.buttons["入金の仮定を解除"].exists)
  }

  @MainActor func testDailyPreview() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "食費を1日1,200円にしたい"] {
      let button = app.buttons[label]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
    }
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,200円 × 31日 ＝ 37,200円"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["必要な手取りは3,100円増えます"].exists)
    XCTAssertTrue(app.staticTexts["見込み入金がすべて入らない場合"].exists)
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("1000")
    app.buttons["送信"].tap()
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,000円 × 31日 ＝ 31,000円"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["必要な手取りは3,100円減ります"].exists)
    XCTAssertEqual(app.buttons.matching(identifier: "予算に反映").count, 1)
  }

  @MainActor func testDailyFoodRoom() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "食費は1日いくら使える？"] {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    XCTAssertTrue(app.staticTexts["1日 932円"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["1日 933円"].exists)
    XCTAssertTrue(app.staticTexts["1日 1,100円"].exists)
    XCTAssertTrue(app.staticTexts["2032-03-15 〜 2032-03-22（8日間）"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testRoomExclusions() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "食費を維持して、交際費は副業なしでいくら使える？"] {
      waitForAction(app.buttons[label])
      app.buttons[label].tap()
    }
    let open = app.buttons["未確認の内訳を見る"]
    waitForAction(open)
    XCTAssertTrue(app.staticTexts["入金 1件 ・ 出金 1件 ・ 金額不明 1件"].exists)
    XCTAssertTrue(app.staticTexts["うち日付未定 2件"].exists)
    let detail = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "見本利用料")).firstMatch
    XCTAssertFalse(detail.exists)
    if !open.isHittable { app.swipeDown() }
    open.tap()
    XCTAssertTrue(detail.waitForExistence(timeout: 10))
    XCTAssertTrue(detail.label.contains("金額未確認"))
    let close = app.buttons["内訳を閉じる"]
    if !close.isHittable { app.swipeDown() }
    close.tap()
    XCTAssertTrue(detail.waitForNonExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["予算内であと使える額　16,500円"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testSpendingRoom() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "食費を維持して、交際費は副業なしでいくら使える？"] {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    XCTAssertTrue(app.staticTexts["予算内であと使える額　16,500円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["上限を1円超えると 2032-04-14 に不足します。"].exists)
    XCTAssertTrue(app.staticTexts["現行予算で必要な手取り　5,200円"].exists)
    XCTAssertTrue(app.staticTexts["見込み入金を除いた場合"].exists)
    XCTAssertTrue(app.staticTexts["残りを使わなくても必要な手取り　374,000円"].exists)
    XCTAssertFalse(app.buttons["見込み入金を除いた上限で試算して"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    let compare = app.buttons["見込み入金を含む上限で試算して"]
    if !compare.isHittable { app.swipeUp() }
    waitForAction(compare)
    compare.tap()
    XCTAssertTrue(app.buttons["予算に反映"].waitForExistence(timeout: 10))
    XCTAssertFalse(compare.exists)
    XCTAssertTrue(app.staticTexts["5,200円 → 0円"].exists)
    XCTAssertTrue(app.staticTexts["最初の期限　2032-04-10 → なし"].exists)
    let detail = app.buttons["全期間の残高と補填期限"]
    if !detail.isHittable { app.swipeUp() }
    detail.tap()
    XCTAssertTrue(app.staticTexts["現行　2032-04-10 までに追加 800円"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["現行の累計　800円"].exists)
    XCTAssertTrue(app.staticTexts["2032-08-15 〜 2032-09-14"].exists)
  }

  @MainActor func testAllocationAdoption() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("日用品に6000円確保したら交際費はいくら？")
    reach(app.buttons["送信"], in: app)
    let compare = app.buttons["この配分で予算を比較"]
    XCTAssertTrue(compare.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(compare, in: app)
    let apply = app.buttons["予算に反映"]
    reach(apply, in: app)
    for phrase in ["日用品を6,000円に反映しました", "交際費を19,000円に反映しました"] {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), phrase)
    }
    XCTAssertFalse(apply.exists)
  }

  @MainActor func testReservedAllocation() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    func ask(_ text: String, _ expected: String) {
      let field = app.descendants(matching: .any)["question"]
      reach(field, in: app)
      field.typeText(text)
      reach(app.buttons["送信"], in: app)
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", expected)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), expected)
    }
    ask("日用品に6000円確保したら交際費はいくら？", "交際費はあと19000円")
    ask("26000円なら？", "確保できる上限は25000円")
    reach(app.buttons["指定額を外して配分"].firstMatch, in: app)
    let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "交際費はあと16500円")).firstMatch
    XCTAssertTrue(row.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testHouseholdAllocation() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func shows(_ phrase: String) {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), phrase)
    }
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を維持して日用品と交際費にいくら使える？"], in: app)
    shows("交際費はあと16500円")
    reach(app.buttons["交際費を優先して配分"].firstMatch, in: app)
    shows("日用品はあと3300円")
    reach(app.buttons["見込み入金を除くと？"].firstMatch, in: app)
    shows("両方を使わなくても追加の手取りが必要です")
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testStopRoom() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func shows(_ phrase: String) {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), phrase)
    }
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("Videoを今月末で解約したら？")
    reach(app.buttons["送信"], in: app)
    reach(app.buttons["解約後の食費の日額は？"].firstMatch, in: app)
    shows("食費を維持すると、2032-03-15〜2032-04-14は1日1100円")
    reach(app.buttons["解約後の日用品の上限は？"].firstMatch, in: app)
    shows("日用品を調整し、食費とほかの予算を維持します。")
    reach(app.buttons["見込み入金を除くと？"].firstMatch, in: app)
    shows("Videoを2032-03-31まで利用する試算（見込み入金を除外）")
    reach(app.buttons["解約後の交際費の上限は？"].firstMatch, in: app)
    shows("交際費を調整し、食費とほかの予算を維持します。残りを使わなくても")
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    XCTAssertFalse(app.buttons["この上限で試算して"].exists)
  }

  @MainActor func testStopIncome() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("VideoとAudioを今月末で解約したら？")
    reach(app.buttons["送信"], in: app)
    reach(app.buttons["見込み入金を除くと？"].firstMatch, in: app)
    let excluded = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@ AND label CONTAINS %@ AND label CONTAINS %@",
        "見込み入金5件を除外", "Video　2032-05-12", "Audio　2032-04-28")
    ).firstMatch
    XCTAssertTrue(excluded.waitForExistence(timeout: 10))
    reach(app.buttons["見込み入金を含めると？"].firstMatch, in: app)
    let restored = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@ AND label CONTAINS %@",
        "解約後に必要な手取りは", "登録済みの見込みを含み")
    ).firstMatch
    XCTAssertTrue(restored.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testCombinedStop() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("VideoとAudioを今月末でまとめて解約したら？")
    reach(app.buttons["送信"], in: app)
    for text in ["2032-04-12の445円", "Video　2032-05-12から支出減", "Audio　2032-04-28から支出減"] {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), text)
    }
    reach(app.buttons["Videoを今月末で解約したら？"].firstMatch, in: app)
    let single = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "Videoを2032-03-31まで利用した場合")
    ).firstMatch
    XCTAssertTrue(single.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testNamedStop() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("Videoを今月末で解約したら？")
    reach(app.buttons["送信"], in: app)
    for text in ["2032-04-12の445円", "2032-05-12の引き落としから", "契約や予定は変更していません"] {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 10), text)
    }
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["その次の月は？"].firstMatch, in: app)
    let next = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Videoの継続支出を確認しました。2032-04-15〜2032-05-14")).firstMatch
    XCTAssertTrue(next.waitForExistence(timeout: 10))
  }

  @MainActor func testNextIncrease() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["次に増額する支出は？"], in: app)
    for text in ["Video　2032-04-30", "通常445円 → 総額780円（+335円）", "2032-05-12に780円引落（見込み）"] {
      let answer = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
      XCTAssertTrue(answer.waitForExistence(timeout: 10), text)
    }
    reach(app.buttons["照会と試算（1件）"].firstMatch, in: app)
    XCTAssertTrue(app.staticTexts["今回はアプリ内で処理しました。外部AIへの送信はありません。"].waitForExistence(timeout: 5))
    reach(app.buttons["照会と試算（1件）"].firstMatch, in: app)
    reach(app.buttons["Videoの次の増額はいつ？"], in: app)
    XCTAssertTrue(app.buttons["次に増額する支出は？"].firstMatch.waitForExistence(timeout: 10))
    reach(app.buttons["増額の支払日までに副業はいくら必要？"].firstMatch, in: app)
    XCTAssertTrue(app.staticTexts["2032-05-12 の引落までの資金繰り"].waitForExistence(timeout: 10))
    reach(app.buttons["この日で比較"].firstMatch, in: app)
    XCTAssertTrue(app.staticTexts["最短入金日　2032-03-15"].waitForExistence(timeout: 10))
    let field = app.descendants(matching: .any)["question"]
    waitForAction(field)
    field.tap()
    field.typeText("副業手取り1234円")
    app.buttons["送信"].tap()
    XCTAssertTrue(app.staticTexts["2032-03-15 に副業手取り 1,234円を仮定（未登録）"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.buttons["仮の副業入金を解除"].firstMatch.exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testRecurringFollowup() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label].firstMatch
      waitForAction(button)
      if !button.isHittable { app.swipeUp(velocity: .slow) }
      button.tap()
    }
    func shows(_ text: String) {
      let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
      XCTAssertTrue(row.waitForExistence(timeout: 8), text)
    }
    press("予算を相談")
    press("今月と翌月の継続支出を比べて")
    press("Videoだけなら？")
    shows("Videoの継続支出を確認しました。2032-04-15〜2032-05-14")
    press("このサービスを今月でやめたら？")
    shows("Videoを2032-03-31まで利用した場合、2032-05-12")
    press("その次の月は？")
    shows("Videoの継続支出を確認しました。2032-05-15〜2032-06-14")
    press("全費目で比較")
    shows("全費目の継続支出を確認しました。2032-05-15〜2032-06-14")
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    press("新しい相談")
    XCTAssertFalse(app.buttons["その次の月は？"].exists)
  }

  @MainActor func testPaymentMixPair() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "今月と翌月の購入実績と資金移動を比べて"] {
      waitForAction(app.buttons[label])
      app.buttons[label].tap()
    }
    XCTAssertTrue(app.staticTexts["範囲内の購入 950円　差額 50円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["範囲内の購入 300円　差額 200円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["この期間に移したうち、後の期間に使った分 350円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["うち期間前に移した分 350円"].waitForExistence(timeout: 10))
    waitForAction(app.buttons["食費だけなら？"])
    app.buttons["食費だけなら？"].tap()
    XCTAssertTrue(app.staticTexts["予算残 33,750円"].waitForExistence(timeout: 10))
  }

  @MainActor func testPaymentMix() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "今月の購入実績と資金移動を比べて"] {
      waitForAction(app.buttons[label])
      app.buttons[label].tap()
    }
    XCTAssertTrue(app.staticTexts["範囲内の購入 600円　差額 400円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["口座から差し引く分 1,500円"].waitForExistence(timeout: 10))
    waitForAction(app.buttons["食費だけなら？"])
    app.buttons["食費だけなら？"].tap()
    XCTAssertTrue(app.staticTexts["予算残 32,800円"].waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testSpendingFollowup() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    press("予算を相談")
    press("今月と翌月の購入実績とカード引落を比べて")
    press("食費だけなら？")
    let reply = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "直前と同じ期間で食費")).firstMatch
    XCTAssertTrue(reply.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    press("全費目で比較")
    XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "直前と同じ期間で全費目")).firstMatch.waitForExistence(timeout: 8))
    press("新しい相談")
    XCTAssertFalse(app.buttons["食費だけなら？"].exists)
  }

  @MainActor func testBudgetPair() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let compare = app.buttons["今月と翌月の食費を比べて"]
    waitForAction(compare)
    compare.tap()
    let periods = app.buttons["利用期間と方針"]
    waitForAction(periods)
    XCTAssertTrue(app.staticTexts["差額"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    periods.tap()
    XCTAssertTrue(app.staticTexts["翌月　2032-04-15〜2032-05-14"].waitForExistence(timeout: 5))
  }

  @MainActor func testBudgetPairFollowup() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let compare = app.buttons["今月と翌月の食費を比べて"]
    waitForAction(compare)
    compare.tap()
    let next = app.buttons["翌月だけ変更して"]
    waitForAction(next)
    next.tap()
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "変更後の予算総額")).firstMatch
        .waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("35000")
    app.buttons["送信"].tap()
    XCTAssertTrue(
      app.staticTexts.matching(
        NSPredicate(format: "label CONTAINS %@", "翌月（2032-04-15〜2032-05-14）の食費だけ")
      ).firstMatch.waitForExistence(timeout: 10))
    XCTAssertTrue(app.buttons["予算に反映"].waitForExistence(timeout: 10))
  }

  @MainActor func testGroupCard() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    func ask(_ question: String) {
      let field = app.descendants(matching: .any)["question"]
      waitForAction(field)
      field.tap()
      field.typeText(question)
      let send = app.buttons["送信"]
      waitForAction(send)
      send.tap()
    }
    func contains(_ phrase: String) -> Bool {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
        .waitForExistence(timeout: 10)
    }
    ask("食費は維持して、交際費を22000円に")
    XCTAssertTrue(contains("2032-04-10 までに現行より 300円 多く必要です。"))
    ask("この案で日用品のうち500円を4月17日のカード引落に回すと、交際費のうち200円を4月18日のカード引落に回すと")
    XCTAssertTrue(contains("今期の2費目"))
    XCTAssertTrue(contains("2032-04-17 引落　500円"))
    XCTAssertTrue(contains("2032-04-18 引落　200円"))
    ask("300円")
    XCTAssertTrue(contains("どの費目の条件を変更しますか"))
    ask("交際費の金額は300円")
    XCTAssertTrue(contains("2032-04-18 引落　300円"))
    XCTAssertTrue(contains("予算案を採用しても引落は登録されません"))
  }

  @MainActor func testFoodDailyRoom() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    func ask(_ question: String) {
      let field = app.descendants(matching: .any)["question"]
      waitForAction(field)
      field.tap()
      field.typeText(question)
      let send = app.buttons["送信"]
      waitForAction(send)
      send.tap()
    }
    func contains(_ phrase: String) -> Bool {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
        .waitForExistence(timeout: 10)
    }
    ask("交際費を22000円にして、日用品のうち500円を4月17日のカード引落に回すと、手数料10円")
    XCTAssertTrue(contains("5500円から5000円"))
    ask("2032-04-09に副業手取り3000円")
    XCTAssertTrue(contains("3000円"))
    reach(app.buttons["この案で食費の日額は？"], in: app)
    XCTAssertTrue(contains("食費の予算は変更していません"))
    XCTAssertTrue(contains("予算内で使える日額"))
    XCTAssertTrue(contains("2032-04-17 引落 510円"))
    XCTAssertTrue(contains("2032-04-09 副業手取り 3,000円"))
    XCTAssertFalse(app.buttons["この上限で試算して"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["この案で2032-03-15の交際費の上限は？"], in: app)
    XCTAssertTrue(contains("交際費だけを変え"))
    XCTAssertTrue(contains("2032-04-17 引落 510円"))
  }

  @MainActor func testRoomCardTrial() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    func ask(_ question: String) {
      let field = app.descendants(matching: .any)["question"]
      waitForAction(field)
      field.tap()
      field.typeText(question)
      let send = app.buttons["送信"]
      waitForAction(send)
      send.tap()
    }
    func contains(_ phrase: String) -> Bool {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
        .waitForExistence(timeout: 10)
    }
    ask("交際費を22000円にして、日用品のうち500円を4月17日のカード引落に回すと、手数料10円")
    XCTAssertTrue(contains("5500円から5000円"))
    ask("2032-04-09に副業手取り3000円")
    XCTAssertTrue(contains("3000円"))
    reach(app.buttons["この案で日用品の上限は？"], in: app)
    XCTAssertTrue(contains("この上限に使った試算条件"))
    XCTAssertTrue(contains("2032-04-17 引落 510円"))
    XCTAssertTrue(contains("2032-04-09 副業手取り 3,000円"))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["仮の副業入金を解除"], in: app)
    XCTAssertTrue(contains("5500円から5000円"))
  }

  @MainActor func testTrialAdoption() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    func ask(_ question: String) {
      let field = app.descendants(matching: .any)["question"]
      waitForAction(field)
      field.tap()
      field.typeText(question)
      let send = app.buttons["送信"]
      waitForAction(send)
      send.tap()
    }
    func contains(_ phrase: String) -> Bool {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", phrase)).firstMatch
        .waitForExistence(timeout: 10)
    }
    ask("交際費を22000円にして、日用品のうち500円を4月17日のカード引落に回すと、手数料10円")
    XCTAssertTrue(contains("5500円から5000円"))
    XCTAssertTrue(contains("2032-04-10 時点で必要な手取りの累計が 500円 減ります。"))
    XCTAssertTrue(contains("予測期間の末日まで振替前を下回ります。"))
    XCTAssertTrue(contains("2032-04-10 までに現行より 300円 多く必要です。"))
    ask("2032-04-15に副業手取り81000円")
    XCTAssertTrue(contains("両案とも加算を保留"))
    let distinct = app.buttons["別の収入として再試算"]
    waitForAction(distinct)
    distinct.tap()
    XCTAssertTrue(contains("一度受け取ると仮定"))
    XCTAssertFalse(distinct.exists)
    XCTAssertTrue(contains("入金日前 5,000円"))
    XCTAssertTrue(contains("反映するのは予算だけです"))
    let save = app.buttons["予算に反映"]
    waitForAction(save)
    save.tap()
    XCTAssertTrue(contains("交際費を22,000円に反映しました"))
    XCTAssertTrue(app.staticTexts["2032-09-14 までの追加手取り　5,500円"].exists)
    XCTAssertTrue(app.staticTexts["2032-09-14 の残高見込み　9,000円"].exists)
    XCTAssertFalse(save.exists)
  }

  @MainActor func testProposalDeadlines() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let example = app.buttons["食費は維持して、交際費を14800円に"]
    waitForAction(example)
    example.tap()
    let deadlines = app.buttons["この案の入金期限を確認"]
    waitForAction(deadlines)
    deadlines.tap()
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "副業の入金は登録していません"))
        .firstMatch.waitForExistence(timeout: 10))
    XCTAssertTrue(app.buttons["予算に反映"].waitForExistence(timeout: 10))
    let availability = app.buttons["この日で比較"]
    waitForAction(availability)
    availability.tap()
    XCTAssertTrue(app.staticTexts["最短入金日　2032-03-15"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts.matching(identifier: "当日以降の追加手取り").firstMatch.exists)
  }

  @MainActor func testBudgetPolicy() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    waitForAction(chat)
    chat.tap()
    let example = app.buttons["翌月の交際費の予算と方針は？"]
    waitForAction(example)
    example.tap()
    XCTAssertTrue(
      app.staticTexts.matching(
        NSPredicate(format: "label CONTAINS %@", "2032-04-15〜2032-05-14 の交際費")
      ).firstMatch.waitForExistence(timeout: 10))
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "AIの解釈"))
        .firstMatch.waitForExistence(timeout: 5))
    let sources = app.buttons["照会と試算（3件）"]
    XCTAssertTrue(sources.waitForExistence(timeout: 5))
    sources.tap()
    XCTAssertTrue(app.staticTexts["交際費 ・ 2032-04-15〜2032-05-14"].waitForExistence(timeout: 5))
    XCTAssertTrue(
      app.staticTexts.matching(
        NSPredicate(format: "label CONTAINS %@", "2032-04-15〜2032-05-14　本人の方針は未設定")
      ).firstMatch.waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testBudgetExclusions() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ title: String) {
      let b = app.buttons[title]
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    press("予算を相談")
    press("4月15日からの交際費を14800円に")
    press("未確認の内訳を見る")
    let row = app.staticTexts["対象外 ・ 確認待ち"]
    XCTAssertTrue(row.waitForExistence(timeout: 8))
    press("予算に反映")
    XCTAssertTrue(app.staticTexts["家計が更新されたため、当時の件数だけを表示しています。"].waitForExistence(timeout: 10))
    XCTAssertFalse(row.exists)
    XCTAssertTrue(app.staticTexts["見込み入金を除いた必要手取り　388,800円"].exists)
    XCTAssertTrue(app.staticTexts["除外時の最初の期限　2032-04-10"].exists)
    press("未確認の内訳を見る")
    XCTAssertTrue(row.waitForExistence(timeout: 8))
    press("内訳を閉じる")
  }

  @MainActor func testBalanceEvidenceFollowUp() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("月末と給料日前日の残高を比較して")
    reach(app.buttons["送信"], in: app)
    reach(app.buttons["未確認の内訳は？"], in: app)
    XCTAssertTrue(app.buttons["2032-08-31までの未確認の内訳"].waitForExistence(timeout: 10))
    reach(app.buttons["2032-08-15までの未確認の内訳"], in: app)
    reach(app.buttons["照会と試算（1件）"], in: app)
    XCTAssertTrue(app.staticTexts["2032-03-15〜2032-08-15"].waitForExistence(timeout: 8))
    reach(app.buttons["未確認の内訳を見る"], in: app)
    XCTAssertTrue(app.staticTexts["入金　日付未定　追加収入　6,000円　未確認"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["対象外 ・ 確認待ち"].exists)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testChatFactWindow() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を維持して、交際費は副業なしでいくら使える？"], in: app)
    let title = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "試算前の入出金")).firstMatch
    reach(title, in: app, back: true)
    XCTAssertTrue(app.staticTexts["入金　確定 0件 ・ 見込み 0件"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["出金　確定 0件 ・ 見込み 0件"].exists)
    XCTAssertTrue(app.staticTexts["試算前の入出金はどちらも0件です。使える額と必要な手取りは暫定です。"].exists)
  }

  @MainActor func testChatFactPeriods() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を維持して、交際費は副業なしでいくら使える？"], in: app)
    let title = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "試算前の入出金")).firstMatch
    reach(title, in: app, back: true)
    let periods = app.buttons["factPeriods"].firstMatch
    reach(periods, in: app)
    XCTAssertTrue(app.staticTexts["2032-03-15 〜 2032-04-14"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["入金0件"].firstMatch.exists)
    XCTAssertTrue(app.staticTexts["2032-08-15 〜 2032-09-14"].firstMatch.exists)
  }

  @MainActor func testBudgetChat() throws {
    let app = XCUIApplication()
    app.launch()
    let chat = app.buttons["予算を相談"]
    XCTAssertTrue(chat.waitForExistence(timeout: 10))
    waitForAction(chat)
    chat.tap()
    let example = app.buttons["4月15日からの交際費を14800円に"]
    XCTAssertTrue(example.waitForExistence(timeout: 10))
    example.tap()
    let save = app.buttons["予算に反映"]
    XCTAssertTrue(save.waitForExistence(timeout: 10))
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("15000")
    app.buttons["送信"].tap()
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "→ 15,000円")).firstMatch
        .waitForExistence(timeout: 10))
    if !save.isHittable { app.swipeUp() }
    save.tap()
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "15,000円に反映しました"))
        .firstMatch.waitForExistence(timeout: 10))
    XCTAssertFalse(save.exists)
    XCTAssertTrue(app.staticTexts["2032-09-14 までの追加手取り　5,200円"].exists)
    XCTAssertTrue(app.staticTexts["最初の補填期限　2032-04-10"].exists)
    let receipt = app.buttons["反映後の期末残高と補填期限"]
    if !receipt.isHittable { app.swipeUp() }
    receipt.tap()
    XCTAssertTrue(app.staticTexts["2032-04-10 までに追加 800円"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["2032-09-14　16,000円"].exists)
  }

  @MainActor func testRemovedIncomeImpact() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["4月15日の給与は4月16日に82000円入金で確定"], in: app)
    reach(app.buttons["候補を作る"], in: app)
    reach(app.buttons["includeFact"].firstMatch, in: app)
    reach(app.buttons["未確認"], in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["登録額の差 +1,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["この予定を外した場合の残高の増減 -81,000円"].exists)
    XCTAssertTrue(app.staticTexts["計算対象外 ・ 確認待ち"].exists)
  }

  @MainActor func testConfirmEstimate() throws {
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["入出金を入力"]
    waitForAction(open)
    open.tap()
    XCTAssertTrue(app.buttons["3月27日の固定費を翌月10日に変更"].waitForExistence(timeout: 10))
    let example = app.buttons["4月15日の給与は4月16日に82000円入金で確定"]
    if !example.exists || !example.isHittable { app.swipeUp() }
    waitForAction(example)
    example.tap()
    app.buttons["候補を作る"].tap()
    let toggle = app.buttons["includeFact"].firstMatch
    waitForAction(toggle)
    toggle.tap()
    app.buttons["反映前の残高を確認"].tap()
    XCTAssertTrue(app.staticTexts["登録額の差 +1,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-16　給与　+82,000円 ・ 確定"].exists)
    let deadlines = app.buttons["期限ごとの追加手取り"]
    if !deadlines.isHittable || deadlines.frame.maxY >= app.buttons["訂正する"].frame.minY {
      app.swipeUp(velocity: .slow)
    }
    XCTAssertTrue(app.staticTexts["2032-09-14 まで　5,200円 → 36,537円"].exists)
    XCTAssertTrue(app.staticTexts["見込み入金　5件 → 4件"].exists)
    XCTAssertTrue(app.staticTexts["2032-04-15 までに反映前より 31,337円 多く必要です。"].exists)
    XCTAssertLessThan(deadlines.frame.maxY, app.buttons["訂正する"].frame.minY)
    deadlines.tap()
    let extra = app.staticTexts["2032-04-15　0円 → 31,337円"]
    if !extra.waitForExistence(timeout: 2) { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(extra.waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["累計　5,200円 → 36,537円"].exists)
    let alternative = app.staticTexts["必要な追加手取り　395,700円 → 313,700円"]
    if !alternative.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(alternative.waitForExistence(timeout: 5))
    app.buttons["家計に反映"].tap()
    let receipt = app.staticTexts["見込み入金を除いた必要手取り　313,700円"]
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 8))
    if !receipt.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(receipt.waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["除外時の最初の期限　2032-04-10"].exists)
    app.buttons["完了"].tap()
  }

  @MainActor func testSeparatePay() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "4月15日の給与は額面10万円、手取り82000円", "候補を作る"] {
      reach(app.buttons[label], in: app)
    }
    let option = app.descendants(matching: .any).matching(
      NSPredicate(format: "label BEGINSWITH %@", "別の予定として追加　2032-04-15")).firstMatch
    reach(option, in: app)
    reach(app.buttons["候補を編集"], in: app)
    reach(app.buttons["includeFact"].firstMatch, in: app)
    let distinct = app.switches["distinctFact"].firstMatch
    for _ in 0..<3 {
      if distinct.waitForExistence(timeout: 2) && distinct.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    waitForAction(distinct)
    distinct.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    XCTAssertEqual(distinct.value as? String, "1")
    XCTAssertTrue(app.staticTexts["入力額 − 継続額　+1,000円"].exists)
    reach(app.buttons["反映前の残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["同日の継続入金とは別に計上します。"].waitForExistence(timeout: 10))
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.buttons["完了"].waitForExistence(timeout: 10))
  }

  @MainActor func testRecurringNetPay() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["4月15日の給与は額面10万円、手取り82000円"], in: app)
    reach(app.buttons["副業で8000円入金"], in: app)
    reach(app.buttons["候補を作る"], in: app)
    let correction = app.buttons["この回だけ訂正　81,000円 → 82,000円"]
    XCTAssertTrue(correction.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["候補を編集"].isEnabled)
    correction.tap()
    let amount = app.textFields["singleAmount"].firstMatch
    XCTAssertTrue(amount.waitForExistence(timeout: 10))
    XCTAssertEqual(amount.value as? String, "82000")
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["変更後　2032-04-15　82,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-05-15 → 2032-05-15　81,000円"].exists)
    reach(app.buttons["予定を反映"], in: app)
    reach(app.buttons["完了"], in: app)
    let input = app.descendants(matching: .any)["explanation"]
    XCTAssertTrue(input.waitForExistence(timeout: 10))
    XCTAssertEqual(input.value as? String, "副業で8000円入金")
  }

  @MainActor func testNetIncome() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["4月15日の給与は額面10万円、手取り82000円"], in: app)
    reach(app.buttons["候補を作る"], in: app)
    let option = app.descendants(matching: .any).matching(
      NSPredicate(format: "label BEGINSWITH %@", "見込みを更新　2032-04-15")).firstMatch
    XCTAssertTrue(option.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["候補を編集"].isEnabled)
    option.tap()
    reach(app.buttons["候補を編集"], in: app)
    let amount = app.textFields["factAmount"].firstMatch
    XCTAssertTrue(amount.waitForExistence(timeout: 8))
    XCTAssertEqual(amount.value as? String, "82000")
    reach(app.buttons["includeFact"].firstMatch, in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["登録額の差 +1,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["根拠　本人の説明（手取り額）"].exists)
    reach(app.buttons["破棄"], in: app)
  }

  @MainActor func testPendingChoice() throws {
    checkPendingChoice(missingAmount: false)
  }

  @MainActor func testPendingAmountChoice() throws {
    checkPendingChoice(missingAmount: true)
  }

  @MainActor private func checkPendingChoice(missingAmount: Bool) {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let b = app.buttons[name].firstMatch
      waitForAction(b)
      if !b.isHittable { app.swipeUp(velocity: .slow) }
      b.tap()
    }
    press("入出金を入力")
    let example = "4月5日に追加収入で7000円入金"
    waitForAction(app.buttons["明細CSVを取り込む"])
    if !app.buttons[example].isHittable { app.swipeUp() }
    press(example)
    press("副業で8000円入金")
    press("候補を作る")
    let option = app.descendants(matching: .any).matching(
      NSPredicate(format: "label BEGINSWITH %@", missingAmount ? "金額未定の予定に補う" : "日付未定の予定に補う")).firstMatch
    XCTAssertTrue(option.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["候補を編集"].isEnabled)
    option.tap()
    press("候補を編集")
    XCTAssertTrue(app.textFields["factAmount"].firstMatch.waitForExistence(timeout: 8))
    XCTAssertEqual(app.textFields["factAmount"].firstMatch.value as? String, "7000")
    press("includeFact")
    press("反映前の残高を確認")
    waitForAction(app.buttons["家計に反映"])
    if missingAmount {
      XCTAssertTrue(app.staticTexts["変更前　2032-04-05　追加収入　金額未確認 ・ 未確認"].exists)
      XCTAssertTrue(app.staticTexts["2032-04-05　追加収入　+7,000円 ・ 見込み"].exists)
    } else {
      XCTAssertTrue(app.staticTexts["登録額の差 +1,000円"].exists)
    }
    press("家計に反映")
    let count = missingAmount ? "1件" : "0件"
    XCTAssertTrue(app.staticTexts["残高に含めていない入出金　" + count].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["必要な追加手取り　0円"].exists)
  }

  @MainActor func testHomePending() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let b = app.buttons[name].firstMatch
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    let notice = app.buttons["homePending"]
    waitForAction(notice)
    XCTAssertTrue(notice.label.contains("日付未定 1件"))
    notice.tap()
    press("includeFact")
    press("日付を指定（現在は未確認）")
    press("確定")
    press("反映前の残高を確認")
    waitForAction(app.buttons["家計に反映"])
    let change = app.staticTexts["残高に含めていない入出金　1件 → 0件"]
    if !change.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(change.waitForExistence(timeout: 8))
    press("家計に反映")
    XCTAssertTrue(app.staticTexts["残高に含めていない入出金　0件"].waitForExistence(timeout: 8))
    press("完了")
    XCTAssertTrue(notice.waitForNonExistence(timeout: 10))
  }

  @MainActor func testPendingFact() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let b = app.buttons[name].firstMatch
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    press("入出金を入力")
    press("未確認の予定を更新")
    press("includeFact")
    press("日付を指定（現在は未確認）")
    press("確定")
    press("反映前の残高を確認")
    waitForAction(app.buttons["家計に反映"])
    let change = app.staticTexts["残高に含めていない入出金　1件 → 0件"]
    if !change.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(change.waitForExistence(timeout: 8))
    press("家計に反映")
    XCTAssertTrue(app.staticTexts["残高に含めていない入出金　0件"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["必要な追加手取り　0円"].exists)
  }

  @MainActor func testChooseNextMonth() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "固定費を翌月10日に変更", "候補を作る"] {
      reach(app.buttons[label], in: app)
    }
    let option = app.descendants(matching: .any).matching(
      NSPredicate(format: "label CONTAINS %@", "→ 2032-04-10")).firstMatch
    XCTAssertTrue(option.waitForExistence(timeout: 12))
    XCTAssertTrue(option.label.contains("2032-03-27"))
    XCTAssertFalse(app.buttons["候補を編集"].isEnabled)
    reach(option, in: app)
    reach(app.buttons["候補を編集"], in: app)
    reach(app.buttons["includeFact"].firstMatch, in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    reach(app.buttons["破棄"], in: app)
    XCTAssertTrue(app.buttons["入出金を入力"].waitForExistence(timeout: 10))
  }

  @MainActor func testFactPreview() throws {
    let app = XCUIApplication()
    app.launch()
    waitForAction(app.buttons["入出金を入力"])
    let open = app.buttons["入出金を入力"]
    open.tap()
    let example = app.buttons["3月27日の固定費を翌月10日に変更"]
    XCTAssertTrue(example.waitForExistence(timeout: 10))
    example.tap()
    waitForAction(app.buttons["候補を作る"])
    app.buttons["候補を作る"].tap()
    let toggle = app.buttons["includeFact"].firstMatch
    XCTAssertTrue(toggle.waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["反映前の残高を確認"].isEnabled)
    toggle.tap()
    XCTAssertTrue(app.buttons["反映前の残高を確認"].isEnabled)
    app.buttons["反映前の残高を確認"].tap()
    let back = app.buttons["訂正する"]
    XCTAssertTrue(back.waitForExistence(timeout: 8))
    back.tap()
    let preview = app.buttons["反映前の残高を確認"]
    XCTAssertTrue(preview.waitForExistence(timeout: 8))
    preview.tap()
    let discard = app.buttons["破棄"]
    XCTAssertTrue(discard.waitForExistence(timeout: 8))
    discard.tap()
    XCTAssertTrue(open.waitForExistence(timeout: 8))
  }

  @MainActor func testServiceName() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "4月3日にStudio 365を900円支払い", "候補を作る"] {
      reach(app.buttons[label], in: app)
    }
    reach(app.buttons["includeFact"].firstMatch, in: app)
    reach(app.buttons["反映前の残高を確認"], in: app)
    let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Studio 365")).firstMatch
    XCTAssertTrue(row.waitForExistence(timeout: 10))
    XCTAssertTrue(row.label.contains("900円"))
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 10))
  }

  @MainActor func testFactSourceLines() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    let input = app.descendants(matching: .any)["explanation"]
    reach(input, in: app)
    input.typeText("\n副業で8000円入金\n\n4月3日に交通費を2400円支払い")
    reach(app.buttons["候補を作る"], in: app)
    XCTAssertTrue(app.staticTexts["2行目　「副業で8000円入金」"].waitForExistence(timeout: 10))
    let other = app.staticTexts["4行目　「4月3日に交通費を2400円支払い」"]
    if !other.exists { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(other.waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["反映前の残高を確認"].isEnabled)
  }

  @MainActor func testFactSave() throws {
    let app = XCUIApplication()
    app.launch()
    waitForAction(app.buttons["入出金を入力"])
    app.buttons["入出金を入力"].tap()
    XCTAssertTrue(app.buttons["3月27日の固定費を翌月10日に変更"].waitForExistence(timeout: 10))
    let example = app.buttons["4月3日に交通費を2400円支払い"]
    if !example.exists || !example.isHittable { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(example.waitForExistence(timeout: 10))
    example.tap()
    waitForAction(app.buttons["候補を作る"])
    app.buttons["候補を作る"].tap()
    let include = app.buttons["includeFact"].firstMatch
    XCTAssertTrue(include.waitForExistence(timeout: 8))
    include.tap()
    let amount = app.textFields["factAmount"]
    amount.tap()
    amount.typeText("0")
    let preview = app.buttons["反映前の残高を確認"]
    preview.tap()
    let confirm = app.buttons["家計に反映"]
    XCTAssertTrue(confirm.waitForExistence(timeout: 8))
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "24,000円")).firstMatch
        .exists)
    confirm.tap()
    XCTAssertTrue(app.staticTexts["1件の入出金予定を更新しました。"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["必要な追加手取り　29,200円"].exists)
    XCTAssertTrue(app.staticTexts["残高に含めていない入出金　1件"].exists)
    XCTAssertTrue(app.staticTexts["最初の補填期限　2032-04-03"].exists)
    app.buttons["期限ごとの追加手取り"].tap()
    XCTAssertTrue(app.staticTexts["2032-04-03 までに追加 17,100円"].waitForExistence(timeout: 5))
    app.buttons["完了"].tap()
  }

  @MainActor func testIncomeMatching() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "明細CSVを取り込む", "給与の照合を試す", "csvSelect2", "csvPreview"] {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    let same = app.descendants(matching: .any)["同じ入金（明細のみ計上）"].firstMatch
    XCTAssertTrue(same.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["csvPreview"].isEnabled)
    XCTAssertTrue(app.staticTexts["予定との差 +1,000円"].exists)
    same.tap()
    app.buttons["csvPreview"].tap()
    waitForAction(app.buttons["選んだ明細を反映"])
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "計算から外す予定")).firstMatch
        .waitForExistence(timeout: 6))
    app.buttons["破棄"].tap()
  }

  @MainActor func testDebitMatching() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "明細CSVを取り込む", "固定費の照合を試す", "csvSelect2", "csvPreview"] {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    let same = app.descendants(matching: .any)["同じ支払い（明細のみ計上）"].firstMatch
    XCTAssertTrue(same.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["csvPreview"].isEnabled)
    same.tap()
    app.buttons["csvPreview"].tap()
    waitForAction(app.buttons["選んだ明細を反映"])
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "計算から外す予定　2032-05-27　固定費"))
        .firstMatch
        .waitForExistence(timeout: 6))
    app.buttons["破棄"].tap()
  }

  @MainActor func testReviseMatch() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let button = app.buttons[name]
      waitForAction(button)
      button.tap()
    }
    for name in ["入出金を入力", "明細CSVを取り込む", "固定費の照合を試す", "csvSelect2", "csvPreview"] { press(name) }
    let same = app.descendants(matching: .any)["同じ支払い（明細のみ計上）"].firstMatch
    XCTAssertTrue(same.waitForExistence(timeout: 10))
    same.tap()
    for name in ["csvPreview", "選んだ明細を反映", "完了", "照合結果を見直す", "別々に計上して試算"] { press(name) }
    XCTAssertTrue(app.staticTexts["変更後　別の取引（両方を計上）"].waitForExistence(timeout: 8))
    press("破棄")
    press("別々に計上して試算")
    press("照合の訂正を反映")
    XCTAssertTrue(app.staticTexts["照合結果を訂正しました。"].waitForExistence(timeout: 8))
    press("完了")
    press("照合結果を見直す")
    press("明細だけで試算")
    XCTAssertTrue(app.staticTexts["変更後　同じ取引（明細のみ計上）"].waitForExistence(timeout: 8))
    press("照合の訂正を反映")
    press("完了")
  }

  @MainActor func testWeeklyStatement() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ name: String) {
      let button = app.buttons[name]
      waitForAction(button)
      button.tap()
    }
    press("入出金を入力")
    press("明細CSVを取り込む")
    press("追加認証で停止した例")
    XCTAssertTrue(app.staticTexts["追加認証が必要です。"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["未取得のため明細は反映していません。この期間に支出があったかは確認できません。"].exists)
    XCTAssertFalse(app.buttons["csvPreview"].exists)
    press("週次取得に成功した例")
    XCTAssertTrue(app.staticTexts["本人の確認待ち（未反映）"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.staticTexts["追加認証が必要です。"].exists)
    XCTAssertFalse(app.buttons["csvPreview"].isEnabled)
    press("csvSelect2")
    XCTAssertFalse(app.buttons["csvPreview"].isEnabled)
    press("残高に含む")
    press("csvPreview")
    XCTAssertTrue(app.staticTexts["基準残高に反映済み"].waitForExistence(timeout: 8))
    press("選び直す")
    press("csvPreview")
    press("選んだ明細を反映")
    XCTAssertTrue(app.staticTexts["全2件のうち、今回選んだのは1件です。"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["1件を反映しました"].exists)
    XCTAssertFalse(app.staticTexts["本人の確認待ち（未反映）"].exists)
  }

  @MainActor func testStatementImport() throws {
    let app = XCUIApplication()
    app.launch()
    waitForAction(app.buttons["入出金を入力"])
    app.buttons["入出金を入力"].tap()
    waitForAction(app.buttons["明細CSVを取り込む"])
    app.buttons["明細CSVを取り込む"].tap()
    waitForAction(app.buttons["架空のCSVで試す"])
    app.buttons["架空のCSVで試す"].tap()
    let select = app.buttons["csvSelect2"]
    waitForAction(select)
    XCTAssertFalse(app.buttons["csvPreview"].isEnabled)
    select.tap()
    app.buttons["csvPreview"].tap()
    waitForAction(app.buttons["選び直す"])
    app.buttons["選び直す"].tap()
    waitForAction(app.buttons["csvPreview"])
    app.buttons["csvPreview"].tap()
    waitForAction(app.buttons["選んだ明細を反映"])
    app.buttons["選んだ明細を反映"].tap()
    XCTAssertTrue(app.staticTexts["1件を反映しました"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["反映時点の見通し　2032-03-15 〜 2032-09-14"].exists)
  }

  @MainActor func testInvoiceCardLink() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let b = app.buttons[label]
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    for label in [
      "入出金を入力", "カード請求を更新", "架空の2か月分を入力", "請求の差額と残高を確認", "請求を反映", "完了", "明細CSVを取り込む", "確定請求の照合例",
    ] { press(label) }
    waitForAction(app.buttons["デモカード（登録済み）"])
    XCTAssertFalse(app.buttons["請求の差額と残高を確認"].isEnabled)
    press("デモカード（登録済み）")
    press("請求の差額と残高を確認")
    XCTAssertTrue(app.staticTexts["demo-card → デモカード"].waitForExistence(timeout: 10))
    press("請求を反映")
    press("完了")
    press("明細CSVを取り込む")
    press("確定請求の照合例")
    XCTAssertTrue(app.staticTexts["previousImport"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["demo-card → デモカード"].waitForExistence(timeout: 10))
    press("請求の差額と残高を確認")
    XCTAssertTrue(app.staticTexts["変更はありません。"].waitForExistence(timeout: 10))
  }
  @MainActor func testPostponePurchase() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["カード請求を更新"], in: app)
    reach(app.buttons["支払月を延期　石けん　300円"], in: app)
    let fee = app.textFields["postponeFee"]
    waitForAction(fee)
    fee.tap()
    fee.typeText("10")
    reach(app.buttons["見本　2032-05-18への延期を確認"], in: app)
    XCTAssertTrue(app.staticTexts["2032-04-18 → 2032-05-18"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["最初の不足日は 2032-04-10 のままです。"].waitForExistence(timeout: 10))
    reach(app.buttons["必須支出のみ"], in: app)
    XCTAssertTrue(app.staticTexts["期間内の不足なし"].waitForExistence(timeout: 10))
    reach(app.buttons["予算込み"], in: app)
    XCTAssertTrue(app.staticTexts["最初の不足日は 2032-04-10 のままです。"].waitForExistence(timeout: 10))
    reach(app.buttons["請求を反映"], in: app)
    reach(app.buttons["完了"], in: app)
  }

  @MainActor private func reopenImportedBills(_ app: XCUIApplication) {
    let done = app.buttons["完了"]
    waitForAction(done)
    done.tap()
    XCTAssertTrue(done.waitForNonExistence(timeout: 10))
    let update = app.buttons["カード請求を更新"]
    waitForAction(update)
    XCTAssertTrue(update.wait(for: \.isHittable, toEqual: true, timeout: 10))
    update.tap()
  }

  @MainActor func testMyJCBInvoice() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let b = app.buttons[label]
      waitForAction(b)
      b.tap()
    }
    press("入出金を入力")
    press("明細CSVを取り込む")
    press("MyJCBのスキップ払いの例")
    XCTAssertTrue(app.staticTexts["スキップ払い 1件 ・ 今回支払分 40円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["支払方法変更 1件は今回の請求額に含めていません。変更先の支払月を確認してください。"].exists)
    XCTAssertTrue(app.staticTexts["支払明細 3件 ・ 利用日なし 1件 ・ 利用額なし 1件"].exists)
    press("請求の差額と残高を確認")
    let pending = app.staticTexts["要確認　Ｃリ 1件は今回の支払額が空欄です。今回の請求には加算していません。今後の支払日と金額を確認してください。"]
    XCTAssertTrue(pending.waitForExistence(timeout: 10))
    press("請求を反映")
    waitForAction(app.buttons["完了"])
    XCTAssertTrue(pending.exists)
    reopenImportedBills(app)
    XCTAssertTrue(app.buttons["demo-jcb ・ 2032-08-10　144円（確定）"].waitForExistence(timeout: 10))
  }

  @MainActor func testVerifiedInvoice() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let b = app.buttons[label]
      waitForAction(b)
      b.tap()
    }
    press("入出金を入力")
    press("明細CSVを取り込む")
    press("確定請求の照合例")
    XCTAssertTrue(app.staticTexts["照合した明細 4件（返金 1件、前回分の入金 1件）"].waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["csvPreview"].exists)
    press("請求の差額と残高を確認")
    press("請求を反映")
    reopenImportedBills(app)
    XCTAssertTrue(app.buttons["demo-card ・ 2032-08-10　127円（確定）"].waitForExistence(timeout: 10))
  }

  @MainActor func testUpdateBills() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label].firstMatch
      waitForAction(button)
      button.tap()
    }
    press("入出金を入力")
    press("カード請求を更新")
    press("架空の2か月分を入力")
    press("請求の差額と残高を確認")
    press("請求を訂正")
    press("請求の差額と残高を確認")
    press("請求を反映")
    press("完了")
    press("カード請求を更新")
    XCTAssertTrue(app.buttons["デモカード ・ 2032-06-18　6,100円（確定）"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.buttons["デモカード ・ 2032-07-18　4,321円（見込み）"].exists)
    press("閉じる")
    press("閉じる")
    press("cashNotice")
    press("cashPeriod")
    press("2032-06-15 〜 07-14")
    let day = app.buttons["cash-2032-06-18"].firstMatch
    for _ in 0..<4 {
      if day.exists && day.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    press("cash-2032-06-18")
    press("デモカードの請求内訳")
    XCTAssertTrue(app.staticTexts["うち内訳未登録 6,100円"].waitForExistence(timeout: 5))
    press("デモカードの請求を訂正")
    let amount = app.textFields["billAmount"]
    XCTAssertTrue(amount.waitForExistence(timeout: 10))
    XCTAssertEqual(amount.value as? String, "6100")
    XCTAssertFalse(app.buttons["請求を追加"].exists)
    amount.tap()
    amount.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4) + "6200")
    press("請求の差額と残高を確認")
    press("請求を反映")
    press("完了")
    XCTAssertTrue(app.navigationBars["資金繰り"].waitForExistence(timeout: 10))
    press("cash-2032-06-18")
    XCTAssertTrue(
      app.descendants(matching: .any)["当日の必須支出　-6,200円"].firstMatch.waitForExistence(timeout: 10))
    press("デモカードの請求内訳")
    XCTAssertTrue(app.staticTexts["うち内訳未登録 6,200円"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["前回 2032-06-18　6,100円（確定）\n前回比 +100円"].exists)
  }

  @MainActor func testCashCorrection() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let b = app.buttons[label].firstMatch
      waitForAction(b)
      if !b.isHittable { app.swipeUp() }
      b.tap()
    }
    for label in [
      "入出金を入力", "継続予定を管理", "架空の教材費を入力", "説明から候補を作る", "予定と残高を確認", "予定を反映", "完了", "閉じる", "cashNotice",
    ] {
      press(label)
    }
    waitForAction(app.buttons["incomeComparison"])
    let day = app.buttons["cash-2032-03-20"].firstMatch
    for _ in 0..<4 {
      if day.exists && day.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    press("cash-2032-03-20")
    press("教材費のこの回を訂正")
    let field = app.textFields["singleAmount"]
    XCTAssertTrue(field.waitForExistence(timeout: 10))
    field.tap()
    field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4) + "2500")
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["変更後　2032-03-20　-2,500円"].waitForExistence(timeout: 10))
    press("予定を反映")
    press("完了")
    XCTAssertTrue(app.navigationBars["資金繰り"].waitForExistence(timeout: 10))
    press("cash-2032-03-20")
    XCTAssertTrue(
      app.descendants(matching: .any)["当日の必須支出　-2,500円"].firstMatch.waitForExistence(timeout: 10))
    press("教材費のこの回を訂正")
    XCTAssertTrue(field.waitForExistence(timeout: 10))
    XCTAssertEqual(field.value as? String, "2500")
  }

  @MainActor func testIncomeOverlap() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "継続予定を管理", "架空の給与を入力", "説明から候補を作る", "予定と残高を確認"] {
      reach(app.buttons[label], in: app)
    }
    let skip = app.buttons["単発だけを残す"].firstMatch
    XCTAssertTrue(skip.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予定と残高を確認"].isEnabled)
    reach(skip, in: app)
    reach(app.buttons.matching(identifier: "別の入金として両方残す").element(boundBy: 1), in: app)
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["2032-04-15　給与　単発だけを残す"].waitForExistence(timeout: 10))
    reach(app.buttons["予定を反映"], in: app)
    reach(app.buttons["完了"], in: app)
  }

  @MainActor func testStopToInput() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    reach(field, in: app)
    field.typeText("Videoを今月末で解約したら？")
    reach(app.buttons["送信"], in: app)
    let open = app.buttons["Videoの最終利用日を確認"]
    reach(open, in: app)
    XCTAssertTrue(app.staticTexts["終了日なし → 2032-03-31"].waitForExistence(timeout: 10))
    reach(app.buttons["予定と残高を確認"], in: app)
    reach(app.buttons["破棄"], in: app)
    reach(open, in: app)
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["2032-03-31 → 2032-04-12　-445円"].waitForExistence(timeout: 10))
    reach(app.buttons["予定を反映"], in: app)
    reach(app.buttons["完了"], in: app)
    XCTAssertTrue(open.waitForNonExistence(timeout: 10))
  }

  @MainActor func testServiceEnd() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["継続予定を管理"], in: app)
    let field = app.descendants(matching: .any)["monthlyExplanation"]
    reach(field, in: app)
    field.typeText("Videoは2032年3月31日が最終利用日")
    reach(app.buttons["説明から候補を作る"], in: app)
    XCTAssertTrue(app.staticTexts["最終利用日の変更候補 ・ 見込み"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["終了日なし → 2032-03-31"].exists)
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["2032-03-31 → 2032-04-12　-445円"].waitForExistence(timeout: 10))
    XCTAssertFalse(app.staticTexts["2032-04-30 → 2032-05-12　-445円"].exists)
    reach(app.buttons["予定を反映"], in: app)
    reach(app.buttons["完了"], in: app)
  }

  @MainActor func testFinalPay() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "継続予定を管理", "架空の最終入金日を入力", "説明から候補を作る"] {
      reach(app.buttons[label], in: app)
    }
    XCTAssertTrue(app.staticTexts["最終入金日の変更候補 ・ 見込み"].waitForExistence(timeout: 10))
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["2032-04-15 〜 2032-06-15"].waitForExistence(timeout: 10))
    reach(app.buttons["予定を反映"], in: app)
    reach(app.buttons["完了"], in: app)
  }

  @MainActor func testCardCycleInput() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
    }
    press("入出金を入力")
    press("継続予定を管理")
    press("架空の定期券を入力")
    press("説明から候補を作る")
    XCTAssertTrue(app.staticTexts["説明から作った新規候補 ・ 見込み"].waitForExistence(timeout: 10), app.debugDescription)
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["2032-03-31 → 2032-04-10　-5,678円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-06-30 → 2032-07-10　-5,678円"].exists)
    press("破棄")
  }

  @MainActor func testMonthlyServiceName() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["継続予定を管理"], in: app)
    let field = app.descendants(matching: .any)["monthlyExplanation"]
    reach(field, in: app)
    field.typeText("Studio 365は毎月20日に900円を支払い")
    reach(app.buttons["説明から候補を作る"], in: app)
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["Studio 365　-900円 ・ 1か月ごと"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-20 → 2032-04-20　-900円"].exists)
    reach(app.buttons["破棄"], in: app)
  }

  @MainActor func testSeasonalInput() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["入出金を入力"], in: app)
    reach(app.buttons["継続予定を管理"], in: app)
    let field = app.descendants(matching: .any)["monthlyExplanation"]
    reach(field, in: app)
    let text = "会費は毎月22日に310円を支払い、半年ごとに700円"
    field.typeText(text)
    XCTAssertEqual(field.value as? String, text)
    reach(app.buttons["説明から候補を作る"], in: app)
    guard app.buttons["1月と7月"].waitForExistence(timeout: 8) else {
      XCTFail(app.staticTexts.allElementsBoundByIndex.map { $0.label }.suffix(12).joined(separator: " / "))
      return
    }
    reach(app.buttons["1月と7月"], in: app)
    reach(app.buttons["700円を加算（総額1010円）"], in: app)
    reach(app.buttons["予定と残高を確認"], in: app)
    XCTAssertTrue(app.staticTexts["毎年7月　-1,010円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["毎年1月　-1,010円"].exists)
    reach(app.buttons["破棄"], in: app)
  }

  @MainActor func testRecurringInput() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      if !button.isHittable { app.swipeUp() }
      button.tap()
    }
    press("入出金を入力")
    press("継続予定を管理")
    press("架空の教材費を入力")
    press("説明から候補を作る")
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["毎年4月　-6,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-20 → 2032-04-20　-6,000円"].exists)
    press("破棄")
  }

  @MainActor func testRecurringPayments() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    press("入出金を入力")
    press("継続予定を管理")
    press("架空の定期券で試す")
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["2032-06-30 → 2032-07-10　-5,790円"].waitForExistence(timeout: 8))
    press("予定を訂正")
    press("予定と残高を確認")
    press("予定を反映")
    press("完了")
    press("継続予定を管理")
    press("1回だけ入出金日や金額を変える")
    press("見本定期券　2032-06-30 → 2032-07-10　-5,790円")
    press("翌月15日を入力")
    press("この回の変更候補を作る")
    XCTAssertTrue(app.textFields["singleAmount"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.textFields["費目"].exists)
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["変更前　2032-07-10　-5,790円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["変更後　2032-08-15　-5,790円"].exists)
    XCTAssertTrue(app.staticTexts["2032-06-30 → 2032-08-15　-5,790円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-03-31 → 2032-04-10　-5,678円"].exists)
    press("破棄")
    press("継続予定を管理")
    press("見本定期券　-5,678円 ・ 3か月ごと")
    XCTAssertTrue(app.textFields["費目"].waitForExistence(timeout: 8))
  }

  @MainActor func testMonthlyBundleLifecycle() throws { runBundle(reuse: false) }

  @MainActor func testReuseBundle() throws { runBundle(reuse: true) }

  @MainActor private func runBundle(reuse: Bool) {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    func reveal(_ item: XCUIElement) {
      for _ in 0..<4 {
        if item.exists && item.isHittable { return }
        app.swipeUp(velocity: .slow)
      }
    }
    func press(_ label: String) {
      let b = app.buttons[label]
      if label == "合算請求を分ける" { reveal(b) }
      if label.hasPrefix("合算の内訳") || label.hasPrefix("2032-04　") {
        reveal(b)
        if b.frame.maxY > app.frame.maxY - 110 { app.swipeUp(velocity: .slow) }
      }
      waitForAction(b)
      b.tap()
    }
    func enter(_ label: String, _ value: String, _ index: Int = 0) {
      let field = app.textFields.matching(identifier: label).element(boundBy: index)
      reveal(field)
      XCTAssertTrue(field.waitForExistence(timeout: 5), label)
      let footer = app.buttons[label == "空欄で継続" ? "予定と残高を確認" : "判断と残高を確認"]
      for _ in 0..<3 {
        if field.frame.maxY < footer.frame.minY { break }
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.41))
        start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -145)))
      }
      field.tap()
      field.typeText(value)
    }
    press("入出金を入力")
    press("継続予定を管理")
    press("月額支出を探す")
    press("架空の月額明細で試す")
    let choice = app.segmentedControls["monthly-配信A"].buttons["継続"]
    waitForAction(app.segmentedControls["monthly-会費B"].buttons["継続"])
    reveal(choice)
    waitForAction(choice)
    choice.tap()
    enter("1〜31", "12")
    press("合算請求を分ける")
    enter("サービス名", "Music")
    enter("内訳（円）", "500")
    enter("サービス名", "Video", 1)
    enter("内訳（円）", "44", 1)
    XCTAssertTrue(app.staticTexts["内訳の合計を月額に合わせてください。"].exists)
    app.textFields.matching(identifier: "内訳（円）").element(boundBy: 1).typeText("5")
    XCTAssertFalse(app.staticTexts["内訳の合計を月額に合わせてください。"].exists)
    func checkBundle() {
      press("判断と残高を確認")
      if reuse {
        let label = "Video（445円）に「Video」を使う（2032-03-31から毎月）"
        let link = app.switches[label].firstMatch
        XCTAssertTrue(link.waitForExistence(timeout: 8))
        XCTAssertFalse(app.buttons["判断を保存"].exists)
        link.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        press("選んだ予定を使って試算する")
        XCTAssertTrue(app.staticTexts["追加なし　" + label].waitForExistence(timeout: 8))
      }
      XCTAssertTrue(app.staticTexts["Video　445円"].waitForExistence(timeout: 8))
    }
    checkBundle()
    press("判断を訂正")
    checkBundle()
    press("判断を保存")
    press("完了")
    press("継続予定を管理")
    press("Music　-500円 ・ 1か月ごと")
    XCTAssertTrue(app.textFields["費目"].waitForExistence(timeout: 8))
    enter("空欄で継続", "2032-03-31")
    press("予定と残高を確認")
    XCTAssertTrue(app.staticTexts["2032-03-31 → 2032-04-12　-500円"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.staticTexts["2032-04-30 → 2032-05-12　-500円"].exists)
    press("予定を反映")
    press("完了")
    press("継続予定を管理")
    XCTAssertTrue(app.staticTexts["2032-03-31 〜 2032-03-31"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.buttons["Video　-445円 ・ 1か月ごと"].exists)
    press("合算の内訳 ・ 配信A")
    XCTAssertTrue(app.staticTexts["登録時の月額 945円"].waitForExistence(timeout: 8))
    if reuse { XCTAssertTrue(app.staticTexts["既存の予定を使用"].exists) }
    press("2032-04　445円（-500円）")
    XCTAssertTrue(app.staticTexts["2032-05-12 決済予定 445円"].waitForExistence(timeout: 8))
  }

  @MainActor func testMonthlySeasonal() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["入出金を入力", "継続予定を管理", "月額支出を探す", "登録済みの銀行出金を調べる"] {
      reach(app.buttons[label], in: app)
    }
    reach(app.segmentedControls["monthly-見本会費"].buttons["継続"], in: app)
    let hint = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "周期は未確認です")).firstMatch
    XCTAssertTrue(hint.waitForExistence(timeout: 10))
    reach(app.buttons["payment-pattern"].firstMatch, in: app)
    reach(app.buttons["半年ごとに増額"].firstMatch, in: app)
    let distinct = app.switches["bank-distinct"].firstMatch
    for _ in 0..<3 {
      if distinct.waitForExistence(timeout: 2) && distinct.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    waitForAction(distinct)
    distinct.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    reach(app.buttons["判断と残高を確認"], in: app)
    let summary = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "1月と7月は総額 700円")).firstMatch
    XCTAssertTrue(summary.waitForExistence(timeout: 10))
    reach(app.buttons["判断を保存"], in: app)
    reach(app.buttons["完了"], in: app)
    reach(app.buttons["継続予定を管理"], in: app)
    XCTAssertTrue(app.buttons["見本会費　-310円 ・ 1か月ごと"].waitForExistence(timeout: 10))
  }

  @MainActor func testReviewMonthly() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    press("入出金を入力")
    press("継続予定を管理")
    press("月額支出を探す")
    press("架空の月額明細で試す")
    let unresolved = app.buttons["monthly-review-まとめ請求"]
    waitForAction(unresolved)
    unresolved.tap()
    XCTAssertTrue(app.staticTexts.matching(identifier: "2032-02-10").firstMatch.waitForExistence(timeout: 5))
    XCTAssertFalse(app.segmentedControls["monthly-まとめ請求"].exists)
    unresolved.tap()
    let choice = app.segmentedControls["monthly-会費B"].buttons["継続"]
    waitForAction(choice)
    XCTAssertFalse(app.buttons["判断と残高を確認"].isEnabled)
    choice.tap()
    let distinct = app.switches["bank-distinct"].firstMatch
    for _ in 0..<3 {
      if distinct.waitForExistence(timeout: 2) && distinct.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    waitForAction(distinct)
    distinct.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    XCTAssertEqual(distinct.value as? String, "1")
    press("判断と残高を確認")
    XCTAssertTrue(app.staticTexts["会費B　月額 915円（見込み）"].waitForExistence(timeout: 8))
    press("判断を訂正")
    press("判断と残高を確認")
    press("判断を保存")
    press("完了")
    press("継続予定を管理")
    XCTAssertTrue(app.buttons["会費B　-915円 ・ 1か月ごと"].waitForExistence(timeout: 10))
  }

  @MainActor func testPurchaseCapacity() throws {
    let app = XCUIApplication()
    app.launch()
    waitForAction(app.buttons["購入実績と予算残"])
    app.buttons["購入実績と予算残"].tap()
    let entry = app.buttons.matching(identifier: "purchaseEntry")
      .matching(NSPredicate(format: "label CONTAINS %@", "400円")).firstMatch
    for _ in 0..<4 {
      if entry.exists { break }
      app.swipeUp()
    }
    waitForAction(entry)
    entry.tap()
    let limit = app.staticTexts["今回の上限 450円"]
    if !limit.waitForExistence(timeout: 3) { app.swipeUp() }
    XCTAssertTrue(limit.waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["ほかの割当 550円"].exists)
  }

  @MainActor func testPurchaseBook() throws {
    let app = XCUIApplication()
    app.launch()
    func press(_ label: String) {
      let button = app.buttons[label]
      waitForAction(button)
      button.tap()
    }
    press("購入実績と予算残")
    XCTAssertTrue(app.staticTexts["購入の登録がないため、実際の支出額は分かりません。"].waitForExistence(timeout: 8))
    press("購入を記録する")
    press("一覧へ")
    press("購入を記録する")
    func changeDay(_ day: String) {
      let field = app.textFields["purchaseUse"]
      waitForAction(field)
      field.tap()
      field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 10) + day)
      XCTAssertEqual(field.value as? String, day)
    }
    press("架空のカード購入を入力")
    changeDay("2032-04-14")
    press("変更内容を確認")
    XCTAssertTrue(
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "6,730円")).firstMatch
        .waitForExistence(timeout: 8))
    press("入力を訂正")
    press("変更内容を確認")
    press("変更を反映")
    XCTAssertTrue(app.staticTexts["反映しました。"].waitForExistence(timeout: 8))
    if !app.buttons["利用日と引落日を確認"].exists { app.swipeUp() }
    press("利用日と引落日を確認")
    XCTAssertTrue(app.staticTexts["2032-04-14 利用 → 2032-04-21 引落（見込み）"].waitForExistence(timeout: 6))
    press("引落期間を見る")
    XCTAssertFalse(app.buttons["purchaseEntry"].exists)
    if !app.buttons["利用日と引落日を確認"].exists { app.swipeUp() }
    press("利用日と引落日を確認")
    press("利用期間を見る")
    if !app.buttons["purchaseEntry"].exists { app.swipeUp() }
    press("purchaseEntry")
    changeDay("2032-04-15")
    press("変更内容を確認")
    XCTAssertTrue(app.staticTexts["2032-03-15　日用品　6,730円 → 8,500円"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.staticTexts["2032-04-15　日用品　8,500円 → 6,730円"].exists)
    if !app.staticTexts["引落　1,770円 → 1,770円"].exists { app.swipeUp() }
    XCTAssertTrue(app.staticTexts["引落　1,770円 → 1,770円"].exists)
    press("変更を反映")
    XCTAssertTrue(app.staticTexts["反映しました。"].waitForExistence(timeout: 8))
    if !app.buttons["purchaseEntry"].exists { app.swipeUp() }
    press("purchaseEntry")
    press("購入の取消を確認")
    press("変更を反映")
    XCTAssertTrue(app.staticTexts["反映しました。"].waitForExistence(timeout: 8))
    XCTAssertFalse(app.buttons["purchaseEntry"].exists)
  }

  @MainActor private func reach(_ element: XCUIElement, in app: XCUIApplication, back: Bool = false) {
    for _ in 0..<3 {
      if element.waitForExistence(timeout: 2) && element.isHittable { break }
      if back { app.swipeDown(velocity: .slow) } else { app.swipeUp(velocity: .slow) }
    }
    waitForAction(element)
    element.tap()
  }

  @MainActor private func pair(_ app: XCUIApplication, input: Bool) {
    app.launch()
    let open = app.buttons[input ? "入出金を入力" : "予算を相談"]
    waitForAction(open)
    open.tap()
    let field = app.secureTextFields.firstMatch
    reach(field, in: app)
    field.typeText("01234567")
    reach(app.buttons[input ? "入力支援に接続" : "接続する"], in: app)
    XCTAssertTrue(field.waitForNonExistence(timeout: 8))
  }

  @MainActor func testRetrieveAnswer() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費は維持して、交際費を14800円に"], in: app)
    let check = app.buttons["作成済みの回答を確認"]
    XCTAssertTrue(check.waitForExistence(timeout: 12))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(check, in: app)
    XCTAssertTrue(app.buttons["予算に反映"].firstMatch.waitForExistence(timeout: 12))
    XCTAssertFalse(check.exists)
    XCTAssertFalse(app.buttons["送信"].isEnabled)
  }

  @MainActor func testExpenseVersionConflict() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    let send = app.buttons["送信"]
    func ask(_ text: String) {
      reach(field, in: app)
      if !app.keyboards.firstMatch.waitForExistence(timeout: 2) { field.tap() }
      field.typeText(text)
      reach(send, in: app)
    }
    func answer(_ text: String) -> XCUIElement {
      app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }
    ask("4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？")
    XCTAssertTrue(answer("30000円の支出　残高-35200円").waitForExistence(timeout: 12))
    ask("2万円なら？")
    let option = app.buttons["30,000円の支出を再試算"]
    XCTAssertTrue(option.waitForExistence(timeout: 12))
    XCTAssertTrue(option.isHittable)
    XCTAssertFalse(send.isEnabled)
    option.tap()
    XCTAssertTrue(answer("2032-04-14の日末残高は-5300円から-35300円").waitForExistence(timeout: 12))
    waitForAction(send)
    XCTAssertEqual(field.value as? String, "2万円なら？")
    send.tap()
    XCTAssertTrue(answer("2032-04-14の日末残高は-5300円から-25300円").waitForExistence(timeout: 12))
  }

  @MainActor func testChatVersionConflict() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"]
    askPeriodBalance(field, in: app)
    reach(app.buttons["質問を残して相談し直す"], in: app)
    let send = app.buttons["送信"]
    waitForAction(send)
    XCTAssertEqual(field.value as? String, "3月15日から4月14日までの家計期間末の残高は？")
    XCTAssertFalse(app.buttons["照会と試算（1件）"].exists)
    send.tap()
    let updated = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "予算込み -5300円")).firstMatch
    XCTAssertTrue(updated.waitForExistence(timeout: 12))
  }

  @MainActor func testQuestionRecovery() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let q = "食費は維持して、交際費を14800円に"
    reach(app.buttons[q], in: app)
    let restart = app.buttons["質問を残して相談し直す"]
    XCTAssertTrue(restart.waitForExistence(timeout: 12))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    XCTAssertFalse(app.buttons["送信"].isEnabled)
    reach(restart, in: app)
    let send = app.buttons["送信"]
    waitForAction(send)
    XCTAssertEqual(app.descendants(matching: .any)["question"].value as? String, q)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    send.tap()
    XCTAssertTrue(app.buttons["予算に反映"].firstMatch.waitForExistence(timeout: 12))
  }

  @MainActor func testConnectedBudget() throws {
    let app = XCUIApplication()
    pair(app, input: false)
    reach(app.buttons["食費は1日いくら使える？"], in: app, back: true)
    XCTAssertTrue(app.staticTexts["食費の確認を受け付けました。"].waitForExistence(timeout: 10))
    reach(app.buttons["照会と試算（0件）"], in: app)
    XCTAssertTrue(app.staticTexts["ローカルの模擬応答です。外部AIへの送信はありません。"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
  }

  @MainActor func testConnectedInput() throws {
    let app = XCUIApplication()
    pair(app, input: true)
    reach(app.buttons["4月3日に交通費を2400円支払い"], in: app)
    reach(app.buttons["説明文をAIに送信して候補を作る"], in: app, back: true)
    let include = app.buttons["includeFact"].firstMatch
    XCTAssertTrue(include.waitForExistence(timeout: 10))
    XCTAssertEqual(include.value as? String, "未選択")
    XCTAssertFalse(app.buttons["反映前の残高を確認"].isEnabled)
    XCTAssertEqual(app.textFields["factAmount"].value as? String, "2400")
  }

  @MainActor func testConnectedRecurrence() throws {
    let app = XCUIApplication()
    pair(app, input: true)
    reach(app.buttons["継続予定を管理"], in: app, back: true)
    reach(app.buttons["架空の教材費を入力"], in: app)
    reach(app.buttons["説明文をAIに送信して候補を作る"], in: app)
    let preview = app.buttons["予定と残高を確認"]
    waitForAction(preview)
    preview.tap()
    XCTAssertTrue(app.staticTexts["毎年4月　-6,000円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["2032-04-20 → 2032-04-20　-6,000円"].exists)
    app.buttons["破棄"].tap()
  }

  @MainActor private func previewBalance(_ app: XCUIApplication, connected: Bool, match: Bool = false) {
    if connected {
      pair(app, input: true)
    } else {
      app.launch()
      reach(app.buttons["入出金を入力"], in: app)
    }
    reach(app.buttons["基準残高"], in: app, back: true)
    reach(app.buttons["架空の残高例を入力"], in: app)
    let action = connected ? "説明文をAIに送信して残高の候補を作る" : "残高の候補を作る"
    reach(app.buttons[action], in: app)
    let copy = app.buttons["候補を入力欄に移す"]
    reach(copy, in: app, back: true)
    let preview = app.buttons["反映前の残高を確認"]
    XCTAssertFalse(preview.isEnabled)
    let choice = app.buttons[connected ? "これから" : "反映済み"].firstMatch
    reach(choice, in: app)
    XCTAssertTrue(choice.isSelected)
    XCTAssertEqual(app.textFields["balanceAmount"].value as? String, "12345")
    waitForAction(preview)
    preview.tap()
    if match {
      let same = app.descendants(matching: .any)["同じ入金（明細のみ計上）"].firstMatch
      XCTAssertTrue(same.waitForExistence(timeout: 10))
      XCTAssertFalse(preview.isEnabled)
      reach(same, in: app)
      reach(preview, in: app)
    }
    waitForAction(app.buttons["家計に反映"])
    XCTAssertTrue(
      app.staticTexts["変更後　2032-03-27T10:20:00+09:00　12,345円 ・ 銀行アプリ"].waitForExistence(timeout: 10)
    )
  }

  @MainActor func testBalanceCandidate() throws {
    let app = XCUIApplication()
    previewBalance(app, connected: false)
    XCTAssertTrue(app.staticTexts["反映済み・二重に計上しません"].exists)
    XCTAssertTrue(app.staticTexts["見込み・これからの入出金に含めます"].exists)
    XCTAssertTrue(app.staticTexts["未確認・試算対象外"].exists)
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["基準残高を更新しました。"].waitForExistence(timeout: 10))
  }

  @MainActor func testConnectedBalance() throws {
    let app = XCUIApplication()
    previewBalance(app, connected: true)
    XCTAssertTrue(app.staticTexts["確定・これからの入出金に含めます"].exists)
    reach(app.buttons["確定明細を確認（1件）"], in: app)
    XCTAssertTrue(app.staticTexts["2032-03-20　見本会費　-250円"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["根拠　見本の請求書"].exists)
    reach(app.buttons["破棄"], in: app)
    XCTAssertTrue(app.buttons["入出金を入力"].waitForExistence(timeout: 10))
  }

  @MainActor func testRollingBalance() throws {
    let app = XCUIApplication()
    previewBalance(app, connected: false)
    XCTAssertTrue(app.staticTexts["2032-04-15 〜 2032-09-14"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["予算が未設定の期間があります"].exists)
    let food = app.staticTexts["食費　2032-04-15 〜 2032-09-14"]
    if !food.isHittable { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(food.waitForExistence(timeout: 5))
    reach(app.buttons["追加期間の明細（10件）"], in: app)
    XCTAssertTrue(app.staticTexts["2032-04-15　給与　81,000円"].waitForExistence(timeout: 5))
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(
      app.staticTexts["反映時点の見通し　2032-03-27 〜 2032-09-14"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["予算が未設定の期間があります"].exists)
    XCTAssertTrue(food.exists)
  }

  @MainActor func testReviseScheduledBudget() throws {
    let app = XCUIApplication()
    app.launch()
    for label in ["予算を相談", "日割り・一括の予算を変更", "日用品の予算配分を変更",
                  "2032-03-15からの日用品の予算を変更", "2032-03-15からの日用品の予算を日割り"] {
      reach(app.buttons[label], in: app)
    }
    XCTAssertTrue(app.staticTexts["日用品　2032-03-15 に一括 → 日割り"].waitForExistence(timeout: 10))
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "2032-03-15 からの日用品の残り8,500円の配分を変更しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testHoldAmount() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["確保済みの予算を変更"], in: app)
    reach(app.buttons["2032-03-15からの確保済みの交通費を変更"], in: app)
    reach(app.buttons["2032-03-15からの確保済みの交通費を日割り"], in: app)
    XCTAssertTrue(app.staticTexts["交通費　確保済み → 日割り"].waitForExistence(timeout: 10))
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("5000")
    reach(app.buttons["送信"], in: app)
    reach(app.buttons["残額5000円"], in: app)
    XCTAssertTrue(app.staticTexts["総額 5,300円 → 5,400円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["使用済み 400円　残額 5,000円"].exists)
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交通費を総額5,400円に変更しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testRedistribute() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["確保済みの予算を変更"], in: app)
    reach(app.buttons["2032-03-15からの確保済みの交通費を変更"], in: app)
    reach(app.buttons["2032-03-15からの確保済みの交通費を日割り"], in: app)
    XCTAssertTrue(app.staticTexts["交通費　確保済み → 日割り"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["配分する残額　4,900円"].exists)
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交通費の残り4,900円の配分を変更しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testExistingHold() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未配分の予算を確認"], in: app)
    reach(app.buttons["2032-03-15からの交通費の未配分予算を確保"], in: app)
    XCTAssertTrue(app.staticTexts["2032-03-15 に確保　4,900円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["交通費　未配分 → 残額を確保"].exists)
    XCTAssertTrue(app.staticTexts["日末残高に含めない未配分予算　1件 → 0件"].exists)
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交通費の残り4,900円を確保しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testBudgetHold() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未設定の交通費を4,800円で試算"], in: app)
    reach(app.buttons["2032-03-15 〜 2032-04-14"], in: app)
    XCTAssertTrue(app.staticTexts["交通費を追加 ・ 初日に予算を確保（支払日未定）"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["未設定 → 4,800円"].exists)
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交通費を4,800円で追加しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testNewBudget() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未設定の食費を1日1,200円で試算"], in: app)
    XCTAssertTrue(app.staticTexts["未設定 → 37,200円"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["食費を追加 ・ 1日1,200円"].exists)
    let remaining = app.buttons["変更案の未設定区間（2件）"]
    reach(remaining, in: app, back: true)
    XCTAssertTrue(app.staticTexts["日用品　2032-08-15 〜 2032-09-14"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.staticTexts["食費　2032-08-15 〜 2032-09-14"].exists)
    reach(remaining, in: app, back: true)
    reach(app.buttons["予算に反映"], in: app)
    let message = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "食費を37,200円で追加しました")).firstMatch
    XCTAssertTrue(message.waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["日用品　2032-08-15 〜 2032-09-14"].exists)
    XCTAssertFalse(app.staticTexts["食費　2032-08-15 〜 2032-09-14"].exists)
  }

  @MainActor func testGroupBudget() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円"], in: app)
    waitForAction(app.buttons["予算に反映"])
    let field = app.descendants(matching: .any)["question"]
    field.tap()
    field.typeText("食費を維持して、日用品を6100円、交際費を12800円に")
    reach(app.buttons["送信"], in: app)
    let revised = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交際費は17000円から12800円")).firstMatch
    XCTAssertTrue(revised.waitForExistence(timeout: 10))
    reach(app.buttons["予算に反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交際費を12,800円で追加しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testDraftRoom() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円"], in: app)
    reach(app.buttons["この案で交際費の上限は？"], in: app)
    let note = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "未保存の案で交際費だけ")).firstMatch
    XCTAssertTrue(note.waitForExistence(timeout: 10))
    let choice = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "上限で試算して")).firstMatch
    reach(choice, in: app)
    let revised = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交際費は17000円から")).firstMatch
    XCTAssertTrue(revised.waitForExistence(timeout: 10))
    waitForAction(app.buttons["予算に反映"])
  }

  @MainActor func testExtensionMatch() throws {
    let app = XCUIApplication()
    previewBalance(app, connected: false, match: true)
    let skipped = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "計算から外す予定")).firstMatch
    XCTAssertTrue(skipped.waitForExistence(timeout: 5))
    reach(app.buttons["家計に反映"], in: app)
    XCTAssertTrue(app.staticTexts["基準残高を更新しました。"].waitForExistence(timeout: 10))
  }

  @MainActor func testPeriodChoices() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円"], in: app)
    let all = app.buttons["候補の全2期間で試算"]
    waitForAction(all)
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(all, in: app)
    let july = app.buttons["2032-07-15 〜 2032-08-14 ・ 追加予算 57,600円"]
    reach(july, in: app, back: true)
    XCTAssertTrue(app.staticTexts["一括支払日　2032-07-15"].firstMatch.waitForExistence(timeout: 5))
    reach(july, in: app, back: true)
    reach(app.buttons["予算に反映"], in: app)
    XCTAssertTrue(app.staticTexts["予算反映時点の見通し"].waitForExistence(timeout: 10))
  }

  @MainActor func testRecheckAllocation() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を維持して日用品と交際費にいくら使える？"], in: app)
    reach(app.buttons["この配分で予算を比較"], in: app)
    reach(app.buttons["予算に反映"], in: app)
    XCTAssertTrue(app.buttons["元の配分を反映"].waitForExistence(timeout: 12))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    let apply = app.buttons["最新の配分を反映"]
    for _ in 0..<5 {
      if apply.isHittable { break }
      app.swipeUp(velocity: .slow)
    }
    reach(apply, in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "交際費を14,500円に反映しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 12))
  }

  @MainActor func testRecheckPeriod() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    let field = app.descendants(matching: .any)["question"].firstMatch
    waitForAction(field)
    field.tap()
    field.typeText("食費は残り37200円、足りなければ交際費で調整")
    app.buttons["送信"].tap()
    reach(app.buttons["予算に反映"], in: app)
    reach(app.buttons["最新の不足額に合わせて減額を見直す"], in: app)
    let comparison = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "再調整案　減額300円")).firstMatch
    XCTAssertTrue(comparison.waitForExistence(timeout: 12))
    XCTAssertTrue(app.buttons["元の減額に戻して試算する"].exists)
    reach(app.buttons["再試算した案を反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "21,400円に反映しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 12))
  }

  @MainActor func testRecheckOffset() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を1日1,200円にして交際費で調整"], in: app)
    reach(app.buttons["予算に反映"], in: app)
    reach(app.buttons["最新の不足額に合わせて減額を見直す"], in: app)
    XCTAssertTrue(app.staticTexts["交際費の減額　300円"].waitForExistence(timeout: 12))
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,200円 × 31日 ＝ 37,200円"].exists)
    XCTAssertTrue(app.buttons["元の減額に戻して試算する"].exists)
    reach(app.buttons["再試算した案を反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "21,400円に反映しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 12))
  }

  @MainActor func testRecheckDaily() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["食費を1日1,200円にしたい"], in: app)
    reach(app.buttons["予算に反映"], in: app)
    let changed = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "2032-04-18 給与 78600円")).firstMatch
    XCTAssertTrue(changed.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    XCTAssertTrue(app.staticTexts["利用済み0円 ＋ 1,200円 × 31日 ＝ 37,200円"].exists)
    reach(app.buttons["再試算した案を反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "37,200円に反映しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }

  @MainActor func testRecheck() throws {
    let app = XCUIApplication()
    app.launch()
    reach(app.buttons["予算を相談"], in: app)
    reach(app.buttons["4月15日からの交際費を14800円に"], in: app)
    reach(app.buttons["予算に反映"], in: app)
    let changed = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "2032-04-18 給与 78600円")).firstMatch
    XCTAssertTrue(changed.waitForExistence(timeout: 10))
    XCTAssertFalse(app.buttons["予算に反映"].exists)
    reach(app.buttons["再試算した案を反映"], in: app)
    let saved = app.staticTexts.matching(
      NSPredicate(format: "label CONTAINS %@", "14,800円に反映しました")).firstMatch
    XCTAssertTrue(saved.waitForExistence(timeout: 10))
  }
}
