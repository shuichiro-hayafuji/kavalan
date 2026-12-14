import PhotosUI
import SwiftUI

@main
struct KavalanApp: App {
  var body: some Scene {
    WindowGroup { Diary().environment(\.locale, Locale(identifier: "ja_JP")).tint(.teal) }
  }
}

struct Day: Decodable {
  struct Photo: Decodable { let ID: String }
  let Date: String
  let Revision, Grams: Int
  let Photos: [Photo]
}

struct Change: Encodable {
  let OperationID = UUID().uuidString
  let Date, OriginalDate: String
  let Revision, Grams: Int
  let Photo: Data?
}

enum API {
  static let origin = "http://127.0.0.1:18471"
  static let endpoint = origin + "/v1/day"
  struct Issue: LocalizedError {
    let errorDescription: String?
    init(_ text: String) { errorDescription = text }
  }
  static func read(_ date: String) async throws -> Day {
    let (data, response) = try await URLSession.shared.data(
      from: URL(string: endpoint + "?date=" + date)!)
    guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw Issue("記録を読み込めませんでした。") }
    return try JSONDecoder().decode(Day.self, from: data)
  }
  static func save(_ change: Change) async throws {
    var req = URLRequest(url: URL(string: endpoint)!)
    req.httpMethod = "POST"
    req.setValue(origin, forHTTPHeaderField: "Origin")
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    req.httpBody = try JSONEncoder().encode(change)
    let (_, response) = try await URLSession.shared.data(for: req)
    switch (response as? HTTPURLResponse)?.statusCode {
    case 200: return
    case 409: throw Issue("記録が更新されたか、登録済みです。最新の記録を確認してください。")
    case 422: throw Issue("入力値または写真の形式を確認してください。")
    default: throw URLError(.badServerResponse)
    }
  }
}

func stamp(_ date: Date) -> String {
  let f = DateFormatter()
  f.locale = Locale(identifier: "en_US_POSIX")
  f.timeZone = .current
  f.dateFormat = "yyyy-MM-dd"
  return f.string(from: date)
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
                    Button("レシート " + String(i + 1) + " を開く") {
                      viewing = URL(string: API.endpoint + "?photo=" + item.ID)
                    }
                  }
                }
              }.frame(maxWidth: .infinity, alignment: .leading)
            } label: {
              Label("レシート", systemImage: "receipt")
            }.disabled(editing)
            Text("ローカルデモ ・ 架空の記録専用").font(.footnote).foregroundStyle(.secondary)
          } else if loading {
            ProgressView()
          }
        }.padding()
      }.navigationTitle("日々の記録")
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
