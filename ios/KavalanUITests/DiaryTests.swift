import XCTest

final class DiaryTests: XCTestCase {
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

  @MainActor func testMeal() throws {
    let app = XCUIApplication()
    app.launch()
    let open = app.buttons["食事と購入を記録"]
    XCTAssertTrue(open.waitForExistence(timeout: 10))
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
  }
}
