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
}
