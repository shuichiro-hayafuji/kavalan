import PhotosUI
import SwiftUI

@main
struct KavalanApp: App {
  var body: some Scene {
    WindowGroup { OpeningBalance().environment(\.locale, Locale(identifier: "ja_JP")).tint(.teal) }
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
  @State private var picker: PhotosPickerItem?
  @State private var photo: Data?
  @State private var correcting = false
  @State private var purchases = false
  @State private var facts = false
  @State private var openPending = false
  @State private var chat = false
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
            mealsOpen: mealRoute != nil, chatOpen: chat || facts || purchases || correcting,
            updatePending: { openPending = true; facts = true },
            enterFacts: { openPending = false; facts = true }, consultBudget: { chat = true }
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
                    !UIImagePickerController.isSourceTypeAvailable(.camera))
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
            Button("週の振り返り") { health = true }.disabled(editing || photo != nil)
            Text("ローカルデモ ・ 架空の記録専用").font(.footnote).foregroundStyle(.secondary)
          } else if loading {
            ProgressView()
          }
        }.padding()
      }.navigationTitle("日々の記録")
        .toolbar {
          Button("入出金を入力") { facts = true }.disabled(
            editing || photo != nil || retry != nil || saving || loading)
          Button("予算を相談") { chat = true }.disabled(
            editing || photo != nil || retry != nil || saving || loading)
        }
        .sheet(isPresented: $correcting, onDismiss: { Task { await reload() } }) {
          if let day { CorrectionSheet(day: day) }
        }
        .sheet(isPresented: $purchases, onDismiss: { Task { await reload() } }) { PurchaseScreen() }
        .sheet(isPresented: $facts, onDismiss: {
          openPending = false
          Task { await reload() }
        }) { FactScreen(startPending: openPending) }
        .sheet(isPresented: $chat, onDismiss: { Task { await reload() } }) { ChatScreen() }
        .disabled(saving || loading)
        .task(id: key) { await reload() }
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
          Camera { data in
            camera = false
            if let data { accept(data) }
          }.ignoresSafeArea()
        }
        .sheet(isPresented: Binding(get: { viewing != nil }, set: { if !$0 { viewing = nil } })) {
          NavigationStack {
            AsyncImage(url: viewing) { phase in
              switch phase {
              case .success(let image): image.resizable().scaledToFit()
              case .failure: Text("写真を開けませんでした。")
              default: ProgressView()
              }
            }.toolbar { Button("閉じる") { viewing = nil } }
          }
        }
    }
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
      if !Task.isCancelled && requested == key { self.error = "ローカルデモに接続できません。再読み込みしてください。" }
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
              Text(status.Persistent ? "確定後はMacに保存します。" : "サーバーを停止すると記録は消えます。")
            } header: { Text("ローカルデモ ・ 架空の記録専用") }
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
      status = try await API.request("setup", body: body) as StateReply
      reload = false
    } catch {
      self.error = input?.ReviewID == nil ? "入力内容とMacのデモへの接続を確認してください。" : "登録結果を確認してください。"
      reload = true
    }
  }
}
