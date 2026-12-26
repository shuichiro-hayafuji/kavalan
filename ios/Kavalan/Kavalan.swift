import GoogleSignIn
import GoogleSignInSwift
import PhotosUI
import SwiftUI

@main
struct KavalanApp: App {
  var body: some Scene {
    WindowGroup {
      Group {
        #if DEBUG && targetEnvironment(simulator)
          if API.ownerDemo { OwnerAccess() } else { OpeningBalance() }
        #else
          if let config = API.configuration {
            OwnerAccess().onOpenURL { url in
              guard url.scheme == config.scheme else { return }
              _ = GIDSignIn.sharedInstance.handle(url)
            }
          } else {
            ContentUnavailableView("本人確認が必要です", systemImage: "person.badge.key",
              description: Text("本人用の接続設定がありません。"))
          }
        #endif
      }.environment(\.locale, Locale(identifier: "ja_JP")).tint(.teal)
    }
  }
}

struct Diary: View {
  @State private var date = Date()
  @State private var day: Day?
  @State private var text = ""
  @State private var measured = Date()
  @State private var error = ""
  @State private var editing = false
  @State private var camera = false
  private var fixtureCamera: Bool {
    #if DEBUG && targetEnvironment(simulator)
      return ProcessInfo.processInfo.arguments.contains("-owner-demo")
        && ProcessInfo.processInfo.arguments.contains("-fixture-camera")
        && !ProcessInfo.processInfo.arguments.contains("-local-integration")
    #else
      return false
    #endif
  }
  @State private var picker: PhotosPickerItem?
  @State private var photo: Data?
  @State private var correcting = false
  @State private var purchases = false
  @State private var facts = false
  @State private var openPending = false
  @State private var chat = false
  @State private var accessRevision = 0
  @State private var calendarAccess = false
  @Environment(\.scenePhase) private var scenePhase
  private struct Pending: Decodable { let Plans, Tasks: Int }
  @State private var pending: Pending?
  @State private var pendingError = false
  @State private var historyOnly = false
  @State private var calendarSheet = false
  @State private var taskAccess = false
  @State private var taskSheet = false
  @State private var pendingTask: OwnerTask.Request?
  @State private var consultation = !API.ownerSession
  @State private var health = false
  @State private var selectedDay: Date?
  @State private var mealRoute: MealRoute?
  @State private var viewing: URL?
  @State private var saving = false
  @State private var retry: Change?
  @State private var loading = false
  @FocusState private var focused: Bool
  var key: String { stamp(date) }
  var grams: Int? {
    let s = text.replacingOccurrences(of: ",", with: ".")
    guard s.wholeMatch(of: /[0-9]{1,3}(\.[0-9]{1,3})?/) != nil, let n = Double(s), n > 0 else {
      return nil
    }
    return Int((n * 1000).rounded())
  }
  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(alignment: .leading, spacing: 18) {
          CashNotice(
            mealsOpen: mealRoute != nil, chatOpen: chat || facts || purchases || correcting || taskSheet || calendarSheet,
            updatePending: { openPending = true; facts = true },
            enterFacts: { openPending = false; facts = true }, consultBudget: consultation ? { chat = true } : nil
          ).disabled(
            editing || photo != nil || retry != nil)
          Button {
            purchases = true
          } label: {
            Label("購入実績と予算残", systemImage: "basket").frame(maxWidth: .infinity)
          }.buttonStyle(.bordered).disabled(editing || photo != nil || retry != nil)
          HStack {
            DatePicker("記録日", selection: $date, displayedComponents: .date).labelsHidden()
              .accessibilityLabel("記録日")
            Spacer()
            Button("今日") { date = Date() }
            Button {
              Task { await reload() }
            } label: {
              Image(systemName: "arrow.clockwise")
            }.accessibilityLabel("再読み込み")
          }.disabled(saving || editing || photo != nil || retry != nil || loading)
          if !error.isEmpty { Text(error).foregroundStyle(.red) }
          if let retry { Button("保存結果を確認") { Task { await save(retry) } }.disabled(saving) }
          if let d = day, d.Date == key, retry == nil {
            GroupBox {
              VStack(alignment: .leading, spacing: 12) {
                Text(d.Grams == 0 ? "未測定" : String(Double(d.Grams) / 1000) + " kg").font(
                  .largeTitle.bold()
                ).monospacedDigit().accessibilityIdentifier("measurement")
                if editing {
                  DatePicker("測定日", selection: $measured, displayedComponents: .date)
                  HStack {
                    TextField("体重（kg）", text: $text).accessibilityIdentifier("kg").keyboardType(
                      .decimalPad
                    ).focused($focused).textFieldStyle(.roundedBorder)
                    Text("kg")
                  }
                  HStack {
                    Button("キャンセル") {
                      editing = false
                      error = ""
                    }
                    Spacer()
                    Button("体重を保存") {
                      guard let grams else { return }
                      let change = Change(
                        Date: stamp(measured), OriginalDate: d.Grams == 0 ? "" : key,
                        Revision: d.Revision, Grams: grams, Photo: nil)
                      Task { await save(change) }
                    }.buttonStyle(.borderedProminent).disabled(grams == nil)
                  }
                } else {
                  Button(d.Grams == 0 ? "体重を入力" : "体重を訂正") {
                    text = d.Grams == 0 ? "" : String(Double(d.Grams) / 1000)
                    measured = date
                    editing = true
                    focused = true
                  }.buttonStyle(.borderedProminent).disabled(photo != nil)
                }
              }.frame(maxWidth: .infinity, alignment: .leading)
            } label: {
              Label("体重", systemImage: "scalemass")
            }
            GroupBox {
              VStack(alignment: .leading, spacing: 14) {
                if let photo, let ui = UIImage(data: photo) {
                  Image(uiImage: ui).resizable().scaledToFit().frame(maxHeight: 260)
                  Text(key + " に保存します")
                  HStack {
                    Button("キャンセル") {
                      self.photo = nil
                      error = ""
                    }
                    Spacer()
                    Button("写真を保存") {
                      let change = Change(
                        Date: key, OriginalDate: "", Revision: d.Revision, Grams: 0, Photo: photo)
                      Task { await save(change) }
                    }.buttonStyle(.borderedProminent)
                  }
                } else {
                  Button {
                    camera = true
                  } label: {
                    Label("レシートを撮影", systemImage: "camera")
                  }.buttonStyle(.borderedProminent).disabled(
                    !fixtureCamera && !UIImagePickerController.isSourceTypeAvailable(.camera))
                  PhotosPicker(
                    selection: $picker, matching: .images, preferredItemEncoding: .compatible
                  ) { Label("写真を選ぶ", systemImage: "photo") }
                  if d.Photos.isEmpty { Text("写真はありません").foregroundStyle(.secondary) }
                  ForEach(Array(d.Photos.enumerated()), id: \.element.ID) { i, item in
                    Button("写真 " + String(i + 1) + " から食事を入力") {
                      mealRoute = MealRoute(date: date, photo: item.ID)
                    }
                    Button("レシート " + String(i + 1) + " を開く") {
                      viewing = URL(string: API.endpoint + "?photo=" + item.ID)
                    }
                  }
                }
              }.frame(maxWidth: .infinity, alignment: .leading)
            } label: {
              Label("レシート", systemImage: "receipt")
            }.disabled(editing)
            Button {
              mealRoute = MealRoute(date: date, photo: "")
            } label: {
              Label("食事と購入を記録", systemImage: "fork.knife").frame(maxWidth: .infinity)
            }.buttonStyle(.borderedProminent).disabled(editing || photo != nil)
            Button("言葉で訂正") { correcting = true }.buttonStyle(.bordered).disabled(
              editing || photo != nil)
            if API.ownerSession {
              if pendingError { Text("予定の登録状況を取得できません。確定履歴を確認してください。") }
              if let pending, pending.Plans > 0 {
                Text("確定履歴で登録結果の確認が必要な予定案が\(pending.Plans)件あります。")
              }
              if let pending, pending.Tasks > 0 {
                Text("To Do の登録履歴で確認が必要なタスクが\(pending.Tasks)件あります。")
              }
              DestinationPanel {
                accessRevision += 1
              }.disabled(editing || photo != nil || retry != nil)
            }
            if API.ownerSession {
              Button(calendarAccess ? "予定を組む" : "予定の確定履歴") {
                historyOnly = !calendarAccess
                calendarSheet = true
              }
                .disabled(editing || photo != nil || retry != nil)
            }
            if taskAccess {
              Button(pendingTask == nil ? "Microsoft To Do にタスクを登録" : "タスクの登録結果を確認") {
                taskSheet = true
              }.disabled(editing || photo != nil || retry != nil)
            }
            Button("週の振り返り") { health = true }.disabled(editing || photo != nil)
            Text(API.ownerBuild ? "本人用の記録" : "ローカルデモ ・ 架空の記録専用").font(.footnote).foregroundStyle(.secondary)
          } else if loading {
            ProgressView()
          }
        }.padding()
      }.navigationTitle("日々の記録")
        .toolbar {
          if focused {
            Button("入力完了") { focused = false }
          } else {
            Button("入出金を入力") { facts = true }.disabled(
              editing || photo != nil || retry != nil || saving || loading)
            if consultation {
              Button("予算を相談") { chat = true }.disabled(
                editing || photo != nil || retry != nil || saving || loading)
            }
          }
        }
        .sheet(isPresented: $correcting, onDismiss: { Task { await reload() } }) {
          if let day { CorrectionSheet(day: day) }
        }
        .sheet(isPresented: $purchases, onDismiss: { Task { await reload() } }) { PurchaseScreen() }
        .sheet(isPresented: $facts, onDismiss: {
          openPending = false
          Task { await reload() }
        }) { FactScreen(startPending: openPending) }
        .task(id: scenePhase == .active && !calendarSheet && !taskSheet) {
          guard API.ownerSession, scenePhase == .active, !calendarSheet, !taskSheet else { return }
          let result: Pending? = try? await API.request("day/pending", body: Data("{}".utf8))
          guard !Task.isCancelled else { return }
          pending = result
          pendingError = result == nil
        }
        .sheet(isPresented: $calendarSheet) { OwnerCalendarScreen(historyOnly: historyOnly) }
        .sheet(isPresented: $taskSheet) { OwnerTaskScreen(pending: $pendingTask) }
        .task(id: scenePhase == .active ? accessRevision : -1) {
          guard API.ownerSession, scenePhase == .active else { return }
          async let calendar = OwnerCalendar.available()
          async let tasks = OwnerTask.available()
          let access = await (calendar, tasks)
          guard !Task.isCancelled else { return }
          (calendarAccess, taskAccess) = access
        }
        .sheet(isPresented: $chat, onDismiss: { Task { await reload() } }) { ChatScreen() }
        .disabled(saving || loading)
        .task(id: key) { await reload() }
        .task {
          if API.ownerSession { consultation = (try? await BudgetChat.ownerReady()) == true }
        }
        .onChange(of: picker) { _, item in
          guard let item else { return }
          loading = true
          Task {
            defer {
              loading = false
              picker = nil
            }
            do {
              guard let data = try await item.loadTransferable(type: Data.self),
                let image = UIImage(data: data)
              else { throw URLError(.cannotDecodeContentData) }
              let encoded =
                data.starts(with: [0xff, 0xd8]) || data.starts(with: [137, 80, 78, 71])
                ? data : image.jpegData(compressionQuality: 0.9)
              accept(encoded)
            } catch { self.error = "写真を読み込めませんでした。" }
          }
        }
        .sheet(isPresented: $health, onDismiss: {
          defer { selectedDay = nil }
          if let selectedDay, stamp(selectedDay) != key {
            date = selectedDay
          } else {
            Task { await reload() }
          }
        }) {
          HealthScreen(date: date) { selectedDay = $0 }
        }
        .sheet(item: $mealRoute, onDismiss: { Task { await reload() } }) { route in
          MealScreen(route: route)
        }
        .fullScreenCover(isPresented: $camera) {
          #if DEBUG && targetEnvironment(simulator)
            if fixtureCamera {
              VStack {
                Button("撮影を中止") { captured(nil) }
                Button("架空画像で確認") {
                  let sample = UIGraphicsImageRenderer(size: CGSize(width: 40, height: 30)).pngData { context in
                    UIColor.white.setFill()
                    context.fill(CGRect(x: 0, y: 0, width: 40, height: 30))
                  }
                  captured(sample)
                }
              }
            } else { Camera(callback: captured).ignoresSafeArea() }
          #else
            Camera(callback: captured).ignoresSafeArea()
          #endif
        }
        .sheet(isPresented: Binding(get: { viewing != nil }, set: { if !$0 { viewing = nil } })) {
          NavigationStack {
            ReceiptPreview(url: viewing).toolbar { Button("閉じる") { viewing = nil } }
          }
        }
    }
  }
  private func captured(_ data: Data?) {
    camera = false
    finishCapture(data) { accept($0) }
  }

  func accept(_ data: Data?) {
    guard let data, data.count <= 6 * 1024 * 1024 else {
      error = "6 MiB以内の写真を選んでください。"
      return
    }
    photo = data
    error = ""
  }
  func reload() async {
    let requested = key
    loading = true
    error = ""
    defer { if requested == key { loading = false } }
    do {
      let loaded = try await API.read(requested)
      if requested == key && !Task.isCancelled { day = loaded }
    } catch {
      if !Task.isCancelled && requested == key { self.error = "記録を取得できません。再読み込みしてください。" }
    }
  }
  func save(_ change: Change) async {
    guard !saving else { return }
    saving = true
    defer { saving = false }
    do {
      try await API.save(change)
      retry = nil
      editing = false
      photo = nil
      if key != change.Date { date = measured } else { await reload() }
    } catch let issue as API.Issue {
      retry = nil
      self.error = issue.localizedDescription
    } catch {
      retry = change
      self.error = "保存結果が不明です。再送して確認してください。"
    }
  }
}

struct Camera: UIViewControllerRepresentable {
  let callback: (Data?) -> Void
  func makeCoordinator() -> Coordinator { Coordinator(callback) }
  func makeUIViewController(context: Context) -> UIImagePickerController {
    let vc = UIImagePickerController()
    vc.sourceType = .camera
    vc.delegate = context.coordinator
    return vc
  }
  func updateUIViewController(_ view: UIImagePickerController, context: Context) {}
  final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate
  {
    let callback: (Data?) -> Void
    init(_ callback: @escaping (Data?) -> Void) { self.callback = callback }
    func imagePickerControllerDidCancel(_ picker: UIImagePickerController) { callback(nil) }
    func imagePickerController(
      _ picker: UIImagePickerController,
      didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]
    ) { callback((info[.originalImage] as? UIImage)?.jpegData(compressionQuality: 0.9)) }
  }
}

private struct CorrectionSheet: View {
  let day: Day
  @Environment(\.dismiss) private var dismiss
  @State private var text = ""
  @State private var result: DiaryCorrection?
  @State private var busy = false
  @State private var message = ""
  @State private var stale = false
  @State private var retry: String?

  var body: some View {
    NavigationStack {
      Form {
        Section(day.Date + " の記録") {
          Text("体重、食べた量、購入額を一つずつ訂正します。対象が一つならその場で保存します。")
          TextField("体重を62.3kgに", text: $text).accessibilityIdentifier("correctionText")
            .disabled(retry != nil || stale || result?.Applied == true)
            .onChange(of: text) { _, _ in
              result = nil
              message = ""
            }
          if let retry {
            Button("保存結果を確認") { Task { await send(retry) } }
          } else if !stale && result?.Applied != true && result?.Options == nil {
            Button("訂正を反映") { Task { await send("") } }.disabled(
              text.trimmingCharacters(in: .whitespaces).isEmpty || text.count > 200)
          }
          if !message.isEmpty { Text(message).foregroundStyle(.red) }
          if let result {
            Text(result.Message)
            if let options = result.Options, retry == nil && !stale {
              ForEach(options, id: \.Key) { o in
                Button(o.Label + " を訂正") { Task { await send(o.Key) } }
              }
            }
          }
        }
        Section("入力例") {
          Text("体重を62.3kgに")
          Text("昼のパンを0.5個に")
          Text("パンの支出を350円に")
        }
      }.disabled(busy).navigationTitle("言葉で訂正")
        .toolbar { Button("閉じる") { dismiss() }.disabled(busy) }
        .interactiveDismissDisabled(busy)
    }
  }
  func send(_ key: String) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    message = ""
    do {
      result = try await DiaryCorrection.submit(day, text, target: key)
      retry = nil
    } catch let issue as API.Issue {
      stale = issue.conflict
      message = stale ? "記録が更新されました。閉じて最新の値を確認してください。" : issue.localizedDescription
      retry = nil
    } catch {
      retry = key
      message = "保存結果を確認できません。再送して確認できます。"
    }
  }
}

private struct OpeningBalance: View {
  struct StateReply: Decodable {
    let Ready, Persistent: Bool
    let Start, End, ReviewID: String
    let Balance: FactInput.Balance?
  }
  struct Input: Encodable {
    var Balance: FactInput.Balance?
    var ReviewID: String?
  }
  @State private var status: StateReply?
  @State private var date = Date()
  @State private var amount = ""
  @State private var source = ""
  @State private var busy = false
  @State private var error = ""
  @State private var reload = false
  var body: some View {
    Group {
      if status?.Ready == true {
        Diary()
      } else if let status {
        NavigationStack {
          Form {
            Section {
              Text(API.ownerBuild ? "確定後は同じアカウントの端末で残高を共有できます。" : status.Persistent ? "確定後はMacに保存します。" : "サーバーを停止すると記録は消えます。")
            } header: { Text(API.ownerBuild ? "本人用の記録" : "ローカルデモ ・ 架空の記録専用") }
            if let b = status.Balance {
              Section("登録内容") {
                Text(String(b.AsOf.prefix(16)).replacingOccurrences(of: "T", with: " ") + "（日本時間）")
                Text(yen(b.Yen)).font(.title2.bold())
                LabeledContent("取得元", value: b.Source)
              }
              Section("予測期間") {
                Text(status.Start + " 〜 " + status.End)
                Text("毎月15日を区切りに当期を含む6期間を表示します。入出金予定と予算はまだ含みません。")
              }
            } else {
              Section("残高を確認した日時（日本時間）") {
                DatePicker("確認日時", selection: $date).environment(\.timeZone, FactInput.jst)
                TextField("残高（円）", text: $amount)
                TextField("取得元", text: $source)
              }
            }
            if !error.isEmpty { Text(error).foregroundStyle(.red) }
            if reload {
              Button("開始状態を確認") { Task { await send(nil) } }
            } else if status.Balance != nil {
              Button("この残高で始める") { Task { await send(Input(ReviewID: status.ReviewID)) } }
              Button("訂正する") { Task { await send(nil) } }
            } else {
              Button("登録内容を確認") { Task { await review() } }
            }
          }
          .disabled(busy)
          .navigationTitle("基準残高から始める")
          .navigationBarTitleDisplayMode(.inline)
        }
      } else if !error.isEmpty {
        VStack {
          Text(error)
          Button("再読み込み") { Task { await send(nil) } }
        }
      } else {
        ProgressView("開始状態を確認中")
      }
    }.task { if status == nil { await send(nil) } }
  }
  func review() async {
    let label = source.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !label.isEmpty, label.count <= 60, amount.wholeMatch(of: /-?[0-9]{1,12}/) != nil,
      let n = Int(amount) else {
      error = "残高は整数で12桁以内、取得元は60文字以内で入力してください。"
      return
    }
    let stamp = String(FactInput.format(date).prefix(16)) + ":00+09:00"
    await send(Input(Balance: .init(AsOf: stamp, Source: label, Yen: n)))
  }
  func send(_ input: Input?) async {
    guard !busy else { return }
    busy = true
    error = ""
    defer { busy = false }
    do {
      let body = try input.map { try JSONEncoder().encode($0) }
      let reply: StateReply = try await API.request("setup", body: body)
      guard !API.ownerBuild || reply.Persistent else { throw URLError(.badServerResponse) }
      status = reply
      reload = false
    } catch {
      self.error = input?.ReviewID == nil ? "入力内容と接続を確認してください。" : "登録結果を確認してください。"
      reload = true
    }
  }
}

struct ReceiptPreview: View {
  let url: URL?
  @State private var image: UIImage?
  @State private var failed = false

  var body: some View {
    Group {
      if let image {
        Image(uiImage: image).resizable().scaledToFit().accessibilityLabel("レシートの原本")
      } else if failed {
        Text("写真を開けませんでした。")
      } else {
        ProgressView()
      }
    }.task(id: url) {
      image = nil
      failed = false
      guard let url, let data = try? await API.photo(url), let decoded = UIImage(data: data) else {
        if !Task.isCancelled { failed = true }
        return
      }
      if !Task.isCancelled { image = decoded }
    }
  }
}

private struct OwnerAccess: View {
  private struct Session: Decodable { let RemainingMS: Int }
  private enum Phase: Equatable { case checking, login, active(Date), retryLogout, retryCheck }
  @Environment(\.scenePhase) private var scene
  @State private var phase = Phase.checking
  @State private var notice = ""
  @State private var revision = UUID()

  var body: some View {
    VStack(spacing: 12) {
      if case .active = phase {
        HStack {
          Text(API.ownerBuild ? "本人用の記録" : "認証テスト用の架空データ").font(.caption)
          Spacer()
          Button("ログアウト") { Task { await logout() } }
        }.padding(.horizontal)
        OpeningBalance()
      } else if phase == .checking {
        ProgressView("確認しています…")
      } else {
        Text("KAVALAN").font(.caption).tracking(3).foregroundStyle(.teal)
        Text("自分の記録を開く").font(.title.bold())
        Text(API.ownerBuild ? "本人確認にはGoogleを使います。ChatGPTや予定の同期は別に設定します。" : "架空のアカウントで試します。Googleには接続しません。").font(.footnote)
        if !notice.isEmpty { Text(notice).accessibilityIdentifier("ownerNotice") }
        if phase == .login {
          #if DEBUG && targetEnvironment(simulator)
          Button("本人として試す") { Task { await login("owner") } }.buttonStyle(.borderedProminent)
          Button("別のアカウントで試す") { Task { await login("other") } }.buttonStyle(.bordered)
          #else
          GoogleSignInButton { Task { await login() } }.frame(maxWidth: 300)
          #endif
        } else if phase == .retryLogout {
          Button("ログアウトを再試行") { Task { await logout() } }
        } else {
          Button("もう一度確認") { Task { await check() } }
        }
      }
    }.multilineTextAlignment(.center)
      .task { if phase == .checking { await check() } }
      .task(id: phase) {
        guard case .active(let deadline) = phase else { return }
        // 再確認の応答を待っている間も、受け取った期限で記録を閉じる。
        try? await Task.sleep(for: .seconds(max(0, deadline.timeIntervalSinceNow)), tolerance: .zero)
        guard !Task.isCancelled, phase == .active(deadline) else { return }
        expire()
      }
      .task(id: phase) {
        guard case .active(let deadline) = phase else { return }
        while deadline.timeIntervalSinceNow > 30 {
          try? await Task.sleep(for: .seconds(30), tolerance: .zero)
          guard !Task.isCancelled, phase == .active(deadline) else { return }
          if deadline <= Date() { expire(); return }
          await check()
          guard !Task.isCancelled, phase == .active(deadline) else { return }
        }
      }
      .onReceive(NotificationCenter.default.publisher(for: API.sessionEnded)) { _ in expire() }
      .onChange(of: scene) { _, value in
        if value == .active, case .active(let deadline) = phase {
          if deadline <= Date() { expire() } else { Task { await check() } }
        }
      }
  }

  private func closeRecords() {
    revision = UUID()
    guard case .active = phase else { return }
    // シートは親画面とは別に表示されるため、本人確認の画面に戻る前に閉じる。
    for window in UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.keyWindow }) {
      if let root = window.rootViewController, root.presentedViewController != nil {
        root.dismiss(animated: false)
      }
    }
  }

  private func expire() {
    guard case .active = phase else { return }
    closeRecords()
    phase = .login
    notice = "ログインの有効期限が切れました。もう一度ログインしてください。"
  }

  private func check() async {
    let id = UUID()
    revision = id
    let start = Date()
    do {
      let (data, response) = try await API.data(for: URLRequest(url: URL(string: API.origin + "/v1/session")!))
      guard revision == id else { return }
      let status = (response as? HTTPURLResponse)?.statusCode
      if status == 401 {
        if case .active = phase { expire() } else { phase = .login }
        return
      }
      guard status == 200 else { throw URLError(.badServerResponse) }
      let session = try JSONDecoder().decode(Session.self, from: data)
      let deadline = start.addingTimeInterval(Double(session.RemainingMS) / 1000)
      guard deadline > Date() else {
        if case .active = phase { expire() } else { phase = .login }
        return
      }
      phase = .active(deadline)
    } catch {
      guard revision == id else { return }
      closeRecords()
      phase = .retryCheck
      notice = "ログイン状態を確認できません。"
    }
  }

  private func login(_ account: String = "") async {
    guard phase == .login else { return }
    phase = .checking
    do {
      #if DEBUG && targetEnvironment(simulator)
      try await OwnerLogin.login(account)
      #else
      guard let config = API.configuration else { throw URLError(.badURL) }
      try await OwnerLogin.begin { nonce in
        guard let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene })
          .first(where: { $0.activationState == .foregroundActive }),
          let presenter = scene.keyWindow?.rootViewController else { throw URLError(.cancelled) }
        let provider = GIDSignIn.sharedInstance
        provider.configuration = GIDConfiguration(clientID: config.iosClient, serverClientID: config.webClient)
        defer { provider.signOut() }
        let result = try await provider.signIn(
          withPresenting: presenter, hint: nil, additionalScopes: nil, nonce: nonce)
        guard let token = result.user.idToken?.tokenString else { throw URLError(.badServerResponse) }
        return token
      }
      #endif
      await check()
    } catch OwnerLogin.LoginError.sessionExists {
      // 完了応答を受け取れなかった場合も、本人確認が済むまで記録は開かない。
      await check()
    } catch {
      phase = .login
      notice = "本人を確認できませんでした。"
    }
  }

  private func logout() async {
    closeRecords()
    phase = .checking
    do {
      try await OwnerLogin.logout()
      phase = .login
      notice = "ログアウトしました。"
    } catch {
      phase = .retryLogout
      notice = "ログアウトを確認できません。"
    }
  }
}
