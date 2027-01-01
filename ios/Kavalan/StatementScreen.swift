import CryptoKit
import SwiftUI
import UniformTypeIdentifiers

struct StatementScreen: View {
  let basis: FactInput.Basis
  @Environment(\.dismiss) private var dismiss
  @State private var picking = false
  @State private var acquisition: WeeklyStatement.Acquisition?
  @State private var statement: Statement?
  @State private var invoice: WeeklyStatement.CardInvoice?
  @State private var basisChoices = [Int: String]()
  @State private var selected = Set<Int>()
  @State private var distinct = Set<Int>()
  @State private var pairs = [FactInput.Pair]()
  @State private var choices = [Int: String]()
  @State private var review: FactInput.Review?
  @State private var pending: FactInput.Token?
  @State private var saved: FactInput.Result?
  @State private var warning = ""
  @State private var busy = false
  @State private var stale = false

  var body: some View {
    if let invoice { BillingScreen(basis: basis, invoice: invoice) } else { intake }
  }
  private var intake: some View {
    NavigationStack {
      VStack(spacing: 0) {
        Form {
          if let acquisition {
            Section(acquisition.serviceName + "の取得結果") {
              VStack(alignment: .leading, spacing: 5) {
                Text(acquisition.From + " 〜 " + acquisition.Through)
                Text("起動　" + acquisition.startedInJapan + "（日本時間）").font(.footnote)
                if let time = acquisition.savedInJapan {
                  Text("保存　" + time + "（日本時間）").font(.footnote)
                }
                Text("終了　" + acquisition.finishedInJapan + "（日本時間）").font(.footnote)
                Text(acquisition.status).font(.footnote).foregroundStyle(.secondary)
                if saved == nil, let last = statement?.LastImport {
                  Text(last.summary).font(.footnote)
                }
                if acquisition.Outcome != "saved" {
                  Text("未取得のため明細は反映していません。この期間に支出があったかは確認できません。")
                    .foregroundStyle(.orange)
                } else if saved != nil, let statement {
                  Text("全\(statement.Rows.count)件のうち、今回選んだのは\(selected.count)件です。")
                } else if pending != nil {
                  Text("反映結果を確認中です。")
                } else {
                  Text("本人の確認待ち（未反映）")
                }
              }
            }
          }
          if let saved {
            Text(String(saved.Count) + "件を反映しました")
            SavedForecast(current: saved.Current)
          } else if let review {
            Impact(review: review, balanceMode: false, date: "")
          } else if !pairs.isEmpty {
            PaymentMatching(pairs: pairs, choices: $choices)
          } else if let statement {
            selection(statement)
          } else {
            Section("明細ファイル") {
              Button("CSV・週次の取得結果を選択") { picking = true }
              Text("共通CSVまたは週次の取得結果（.statement、512 KiB以内）を選んでください。検証中は架空データだけを選んでください。").font(
                .footnote)
              #if DEBUG && targetEnvironment(simulator)
                Button("追加認証で停止した例") { sample(false) }
                Button("週次取得に成功した例") { sample(true) }
                Button("確定請求の照合例") { sample(true, service: "amex") }
                Button("MyJCBのスキップ払いの例") { sample(true, service: "myjcb") }
              #endif
            }
            Section("共通形式の明細") {
              #if DEBUG && targetEnvironment(simulator)
                Button("架空のCSVで試す") {
                  run {
                    acquisition = nil
                    statement = try await Statement.parse(basis.Version, Statement.example)
                  }
                }
                Button("給与の照合を試す") {
                  run {
                    acquisition = nil
                    statement = try await Statement.parse(
                      basis.Version,
                      "kind,source,id,date,yen,category,confidence,included\nbank,sample,pay,2032-04-16,82000,給与,confirmed,false"
                    )
                  }
                }
                Button("固定費の照合を試す") {
                  run {
                    acquisition = nil
                    statement = try await Statement.parse(
                      basis.Version,
                      "kind,source,id,date,yen,category,confidence,included\nbank,sample,debit,2032-05-27,-13800,口座振替,confirmed,false"
                    )
                  }
                }
              #endif
              Text("UTF-8、256 KiB・1,000件まで。銀行入出金とカード引落が対象です。各社の元データは次の列に変換してください。購入明細は対象外です。").font(
                .footnote)
              #if DEBUG && targetEnvironment(simulator)
                Text(Statement.example).font(.caption.monospaced()).textSelection(.enabled)
                Text("選んだ内容はMacのデモに送ります。外部AIには送りません。").font(.footnote)
              #else
                Text("kind,source,id,date,yen,category,confidence,included").font(.caption.monospaced()).textSelection(.enabled)
                Text("選んだ内容は本人用サーバーに送ります。外部AIには送りません。").font(.footnote)
              #endif
            }
          }
        }.disabled(busy || stale || pending != nil)
          .navigationTitle("明細の取り込み").navigationBarTitleDisplayMode(.inline)
          .fileImporter(
            isPresented: $picking,
            allowedContentTypes: [
              .commaSeparatedText, UTType(filenameExtension: "statement") ?? .data,
            ]
          ) { result in
            switch result {
            case .success(let url): read(url)
            case .failure: warning = "ファイルを開けませんでした。"
            }
          }
          .toolbar {
            ToolbarItem(placement: .cancellationAction) {
              Button(saved != nil ? "完了" : review == nil ? "閉じる" : "破棄") {
                if let review { discard(review, close: true) } else { dismiss() }
              }.disabled(busy || pending != nil)
            }
          }
          .interactiveDismissDisabled(busy || review != nil || pending != nil)
        VStack {
          if busy { ProgressView() }
          if !warning.isEmpty { Text(warning).font(.footnote).foregroundStyle(.red) }
          if !busy && saved == nil {
            if stale {
              Button("閉じて最新の記録を取得") { dismiss() }
            } else if let review {
              if pending == nil { Button("選び直す") { discard(review, close: false) } }
              Button(pending == nil ? "選んだ明細を反映" : "反映結果を確認") { confirm(review) }.buttonStyle(
                .borderedProminent)
            } else if let statement {
              if !pairs.isEmpty {
                Button("明細に戻る") {
                  pairs = []
                  choices = [:]
                }
              }
              Button("残高の変化を確認（" + String(selected.count) + "件）") { preview(statement) }
                .accessibilityIdentifier("csvPreview").buttonStyle(.borderedProminent)
                .disabled(
                  selected.isEmpty || choices.count != pairs.count
                    || selected.contains { statement.needsChoice($0) && basisChoices[$0] == nil })
            }
          }
        }.frame(maxWidth: .infinity).padding(10).background(.regularMaterial)
      }
    }
  }
  @ViewBuilder private func selection(_ file: Statement) -> some View {
    Section("ファイル全体 ・ 登録済みを含む") {
      VStack(alignment: .leading, spacing: 6) {
        Text("入金 " + yen(file.Income) + "　出金 " + yen(file.Expense))
        Text(
          Statement.statuses.map { status in
            (Statement.labels[status] ?? "")
              + String(file.Rows.filter { $0.Status == status }.count)
              + "件"
          }.joined(separator: "　")
        ).font(.footnote)
        Text("未確認 " + String(file.Unknown) + "件。重複する行は選択を外してください。").font(.footnote)
      }
    }
    ForEach(file.Rows.indices, id: \.self) { i in
      let row = file.Rows[i]
      let c = row.Candidate
      Section(String(file.Lines[i]) + "行目 ・ " + (Statement.labels[row.Status] ?? "不明")) {
        if let before = row.Before, row.Status != "registered" {
          Text("変更前　" + before.label).foregroundStyle(.secondary)
        }
        Text(c.Fact.label)
        if file.needsChoice(i) {
          VStack(alignment: .leading, spacing: 6) {
            Text(c.Evidence.Source + " ・ 基準日時 " + file.AsOf).font(.caption)
            Picker(
              "基準残高への反映",
              selection: Binding(
                get: { basisChoices[i] ?? "" }, set: { basisChoices[i] = $0.isEmpty ? nil : $0 })
            ) {
              Text("未選択").tag("")
              Text("残高に含む").tag("included")
              Text("これから反映").tag("pending")
            }.pickerStyle(.segmented)
          }
        } else {
          Text(c.Evidence.Source + (c.Evidence.Included ? " ・ 基準残高に含む" : " ・ 基準残高に含まない")).font(
            .caption)
        }
        if c.Fact.ID.isEmpty {
          Text("取引IDがありません。元のCSVを修正してください。")
        } else if file.available(i) {
          if row.Status == "review" {
            Text("同日同額の取引があります。").foregroundStyle(.orange)
            ForEach(row.Matches ?? [], id: \.self) { match in
              Text(reference(match)).font(.caption)
            }
            Button(distinct.contains(i) ? "別取引の確認を取り消す" : "別の取引と確認") {
              if distinct.remove(i) == nil { distinct.insert(i) } else { selected.remove(i) }
            }
          }
          Button(selected.contains(i) ? "選択から外す" : "反映する") {
            if selected.remove(i) == nil { selected.insert(i) }
          }.accessibilityIdentifier("csvSelect" + String(file.Lines[i]))
            .disabled(row.Status == "review" && !distinct.contains(i))
        }
      }.buttonStyle(.borderless)
    }
  }
  private func reference(_ id: String) -> String {
    if id.hasPrefix("line/") { return "ファイルの" + String(id.dropFirst(5)) + "行目" }
    if let item = basis.Items?.first(where: { $0.ID == id }) {
      return "登録済み　" + item.Category + " ・ " + item.Evidence.Source
    }
    return "登録済み　識別子末尾 " + String(id.suffix(8))
  }

  private func run(_ action: @escaping @MainActor () async throws -> Void) {
    guard !busy else { return }
    busy = true
    warning = ""
    Task {
      defer { busy = false }
      do { try await action() } catch let e as API.Issue {
        warning = e.localizedDescription
        stale = e.conflict
        pending = nil
      } catch {
        warning = pending == nil ? "読み込めませんでした。接続とファイルを確認してください。" : "結果を確認できません。同じ操作を再試行してください。"
      }
    }
  }
  private func read(_ url: URL) {
    run {
      acquisition = nil
      if url.pathExtension.lowercased() == "statement" {
        let result = try await WeeklyStatement.open(url, version: basis.Version)
        acquisition = result.Report
        invoice = result.Invoice
        statement = result.Batch
        return
      }
      if url.pathExtension.lowercased() != "csv" {
        throw API.Issue("CSVか週次の取得結果を選んでください。")
      }
      let csv = try await Statement.read(url)
      statement = try await Statement.parse(basis.Version, csv)
    }
  }
  #if DEBUG && targetEnvironment(simulator)
    private func sample(_ success: Bool, service: String = "smbc") {
      run {
        acquisition = nil
        let card = service != "smbc"
        let alias = service == "myjcb" ? "demo-jcb" : "demo-card"
        let csv =
          service == "myjcb"
          ? "invoice,card,payment,amount,count,refunds,missing_use,missing_amount,verified,skip_count,skip_yen,changed,pending_payment\nmyjcb,demo-jcb,2032-08-10,144,3,0,1,1,true,1,40,1,1\n"
          : card
            ? "invoice,card,payment,amount,count,refunds,prior_payments\namex,demo-card,2032-08-10,127,4,1,1\n"
            : success
              ? "kind,source,id,date,yen,category,confidence,included\nbank,weekly,trial,\(basis.Start),83,見本入金,confirmed,false\nbank,weekly,other,\(basis.Start),-37,見本出金,confirmed,false"
              : ""
        let hash = SHA256.hash(data: Data(csv.utf8)).map { String(format: "%02x", $0) }.joined()
        let report = WeeklyStatement.Acquisition(
          ID: String(hash.prefix(32)),
          Service: service, Alias: card ? alias : "weekly",
          From: card ? "2032-08-01" : basis.Start, Through: card ? "2032-08-31" : basis.Start,
          Started: "2020-01-01T00:00:00Z", Finished: "2020-01-01T00:01:00Z",
          Outcome: success ? "saved" : "auth_required", Digest: success ? hash : "",
          Saved: success ? "2020-01-01T00:00:30Z" : nil)
        let result = try await WeeklyStatement.preview(
          .init(Report: report, CSV: csv), version: basis.Version)
        acquisition = result.Report
        invoice = result.Invoice
        statement = result.Batch
      }
    }
  #endif
  private func preview(_ file: Statement) {
    run {
      let decisions = pairs.indices.compactMap { i in choices[i].map { pairs[i].decision($0) } }
      let result = try await file.preview(
        selected, distinct: distinct, basisChoices: basisChoices, decisions: decisions)
      if let matches = result.Pairs, !matches.isEmpty {
        pairs = matches
        choices = [:]
      } else if result.ID.isEmpty {
        warning = "反映できる変更がありません。選択内容を確認してください。"
      } else {
        review = result
      }
    }
  }
  private func discard(_ r: FactInput.Review, close: Bool) {
    run {
      try await FactInput.discard(r)
      review = nil
      pairs = []
      choices = [:]
      if close { dismiss() }
    }
  }
  private func confirm(_ r: FactInput.Review) {
    run {
      let token =
        pending ?? FactInput.Token(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString)
      pending = token
      saved = try await FactInput.confirm(token)
      pending = nil
      review = nil
    }
  }
}

struct PaymentMatching: View {
  let pairs: [FactInput.Pair]
  @Binding var choices: [Int: String]
  var body: some View {
    ForEach(pairs.indices, id: \.self) { i in
      let p = pairs[i]
      Section("予定との照合") {
        Text(p.CSVSource + "　" + p.CSV.label)
        Text("予定　" + p.Scheduled.label)
        let incoming = (p.CSV.Yen ?? 0) > 0
        if incoming, let actual = p.CSV.Yen, let estimate = p.Scheduled.Yen, estimate > 0 {
          Text("予定との差 " + (actual > estimate ? "+" : "") + yen(actual - estimate))
        }
        let used = pairs.indices.contains { j in
          j != i && choices[j] == "same"
            && (pairs[j].CSV.ID == p.CSV.ID || pairs[j].Scheduled.ID == p.Scheduled.ID)
        }
        if !p.CanLink { Text("別の明細との照合状況や日付・金額・確度を確認してください。別々に計上するか、入力に戻ってください。") }
        Picker(
          "計上方法",
          selection: Binding(get: { choices[i] ?? "" }, set: { choices[i] = $0.isEmpty ? nil : $0 })
        ) {
          Text("未選択").tag("")
          if p.CanLink && !used { Text(incoming ? "同じ入金（明細のみ計上）" : "同じ支払い（明細のみ計上）").tag("same") }
          Text("別々に計上").tag("distinct")
        }.pickerStyle(.inline)
      }
    }
  }
}

struct MatchedPayments: View {
  let pairs: [FactInput.Pair]?
  var body: some View {
    ForEach(pairs ?? [], id: \.CSV.ID) { pair in
      let income = (pair.CSV.Yen ?? 0) > 0
      Section(income ? "入金は明細だけを計上" : "出金は明細だけを計上") {
        Text("計算から外す予定　" + pair.Scheduled.label)
        Text((income ? "銀行明細　" : "取引明細　") + pair.CSV.label)
      }
    }
  }
}
