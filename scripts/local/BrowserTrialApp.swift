#if DEBUG && targetEnvironment(simulator) && APP_TRIAL
import UIKit

// シミュレータ内の架空ページだけを開く。追加のバックグラウンド実行時間は要求しない。
@main final class BrowserTrialApp: UIResponder, UIApplicationDelegate {
  var window: UIWindow?
  private var receiver: DeviceCallbackCheck.Trial?
  private var left = false
  private let folder = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]

  func application(_ application: UIApplication,
    didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]? = nil
  ) -> Bool {
    let screen = UIWindow(frame: UIScreen.main.bounds)
    screen.rootViewController = UIViewController()
    screen.makeKeyAndVisible()
    window = screen
    return true
  }

  func applicationDidBecomeActive(_ application: UIApplication) {
    guard receiver == nil else { return }
    do {
      let trial = try DeviceCallbackCheck.Trial()
      receiver = trial
      let base = try trial.start()
      let destination = base + "?state=" + trial.state + "&trial=local"
      try Data(destination.utf8).write(to: folder.appendingPathComponent("destination"), options: .atomic)
      let url = CommandLine.arguments.contains("--delayed")
        ? base.replacingOccurrences(of: "/auth/callback", with: "/trial") : destination
      application.open(URL(string: url)!, options: [:]) { success in
        if success { Self.record("opened") }
      }
    } catch { Self.record("failed") }
  }

  func applicationDidEnterBackground(_ application: UIApplication) {
    left = true
    Self.record("background")
  }

  func applicationWillEnterForeground(_ application: UIApplication) {
    if left { Self.record("returned") }
  }

  nonisolated static func record(_ event: String) {
    let folder = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
    do {
      try Data(String(ProcessInfo.processInfo.systemUptime).utf8)
        .write(to: folder.appendingPathComponent(event), options: .atomic)
    } catch { exit(1) }
  }
}
#endif
