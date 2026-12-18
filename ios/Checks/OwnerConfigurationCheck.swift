import Foundation

@main struct OwnerConfigurationCheck {
  // 照合用の公開設定は、このリビジョンの実機向け成果物からだけ取り出す。
  private static func releaseConfiguration(_ info: [String: Any]) -> OwnerConfiguration? {
    guard info["CFBundleIdentifier"] as? String == "dev.kavalan.Kavalan",
      info["CFBundleSupportedPlatforms"] as? [String] == ["iPhoneOS"],
      info["CFBundlePackageType"] as? String == "APPL"
    else { return nil }
    if let transport = info["NSAppTransportSecurity"] {
      guard let settings = transport as? [String: Any],
        settings["NSAllowsArbitraryLoads"] == nil || settings["NSAllowsArbitraryLoads"] as? Bool == false
      else { return nil }
    }
    return OwnerConfiguration(info)
  }

  static func main() async throws {
    if CommandLine.arguments.count > 1 {
      guard CommandLine.arguments.count == 2,
        let data = try? Data(contentsOf: URL(fileURLWithPath: CommandLine.arguments[1])),
        let info = try? PropertyListSerialization.propertyList(from: data, format: nil) as? [String: Any],
        let config = releaseConfiguration(info)
      else { exit(1) }
      FileHandle.standardOutput.write(try JSONEncoder().encode([config.origin, config.webClient, config.iosClient]))
      return
    }
    let fixture: [String: Any] = [
      "CFBundleIdentifier": "dev.kavalan.Kavalan",
      "CFBundleSupportedPlatforms": ["iPhoneOS"],
      "CFBundlePackageType": "APPL",
      "KavalanHost": "owner.example.invalid",
      "GIDClientID": "123-ios.apps.googleusercontent.com",
      "GIDServerClientID": "123-web.apps.googleusercontent.com",
      "CFBundleURLTypes": [["CFBundleURLSchemes": ["com.googleusercontent.apps.123-ios"]]],
    ]
    guard let valid = releaseConfiguration(fixture) else { exit(1) }
    precondition(valid.origin == "https://owner.example.invalid")
    for key in fixture.keys {
      var missing = fixture
      missing.removeValue(forKey: key)
      precondition(releaseConfiguration(missing) == nil)
    }
    for value in ["", "http://example.invalid", "a.example.invalid:80", "localhost", "127.0.0.1",
      "a.local", "a.localhost", "a.example.invalid/", "a@b.example.invalid", "example.invalid\n",
      "example.invalid?host=other.invalid", "a..invalid", "-bad.example.invalid"] {
      var changed = fixture
      changed["KavalanHost"] = value
      precondition(OwnerConfiguration(changed) == nil)
    }
    for key in ["GIDClientID", "GIDServerClientID", "CFBundleURLTypes"] {
      var changed = fixture
      changed[key] = "invalid"
      precondition(OwnerConfiguration(changed) == nil)
    }
    for (key, value) in [
      ("CFBundleIdentifier", "dev.kavalan.demo.Kavalan" as Any),
      ("CFBundlePackageType", "BNDL"),
      ("CFBundleSupportedPlatforms", ["iPhoneSimulator"]),
      ("CFBundleSupportedPlatforms", ["iPhoneOS", "iPhoneSimulator"]),
      ("NSAppTransportSecurity", ["NSAllowsArbitraryLoads": true]),
      ("NSAppTransportSecurity", "invalid"),
    ] {
      var changed = fixture
      changed[key] = value
      precondition(releaseConfiguration(changed) == nil)
    }
    var duplicate = fixture
    duplicate["GIDServerClientID"] = fixture["GIDClientID"]
    precondition(OwnerConfiguration(duplicate) == nil)
    var wrongScheme = fixture
    wrongScheme["CFBundleURLTypes"] = [["CFBundleURLSchemes": ["com.googleusercontent.apps.123-other"]]]
    precondition(OwnerConfiguration(wrongScheme) == nil)
    precondition(API.ownerBuild && API.configuration == nil)
    precondition(!API.permits(URL(string: API.origin + "/v1/day")!))
    do {
      _ = try await API.read("2032-02-13")
      exit(1)
    } catch is API.Issue {}
    print("Unconfigured client refused before network access")
  }
}
