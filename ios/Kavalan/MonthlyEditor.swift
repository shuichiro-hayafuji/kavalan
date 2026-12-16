import SwiftUI
import UniformTypeIdentifiers

struct MonthlyEditor: View {
  @Binding var session: Monthly.Session
  let analyze: (URL?, String) -> Void
  let analyzeCards: ([URL], String, String, Int?) -> Void
  @State private var service = "myjcb"
  @State private var source = ""
  @State private var replacing: Int?
  private var invalidSource: Bool { source.range(of: "^[A-Za-z0-9_-]{1,48}$", options: .regularExpression) == nil }
  @State private var pickingCards = false
  let leave: () -> Void
  @State private var picking = false
  @State private var error = ""
  var body: some View {
    if let report = session.report {
      Section("基準日 " + report.Start + " より前の利用") {
        if session.files.isEmpty {
          Text("確認 " + String(report.Inspected) + "件 ・ 除外 " + String(report.Ignored) + "件 ・ 候補 "
            + String(session.drafts.count) + "件")
        } else {
          Text("登録済みの銀行出金を含めて照合 " + String(report.Inspected) + "件 ・ 候補 " + String(session.drafts.count) + "件")
          Text(session.cardNote).font(.footnote)
          ForEach(session.files.indices, id: \.self) { i in
            MonthlyFileDetail(file: session.files[i], number: i + 1)
          }
          Text("同じ明細は先に選んだファイルで数えます。照合した全件が月額候補になるとは限りません。").font(.caption)
        }
        Text("継続だけを見込みに加えます。単発・解約済みは判断を記録します。契約の解約や既存予定の停止は行いません。").font(.footnote)
        if session.drafts.isEmpty && (report.NeedsReview ?? []).isEmpty { Text("条件に合う月額支出は見つかりませんでした。") }
        Button("選択を破棄して明細を選び直す") { session = Monthly.Session() }
      }
      if let groups = report.NeedsReview, !groups.isEmpty {
        Section("要確認　" + String(groups.count) + "件") {
          Text("同じ月に同額の支払いが複数あり、どれが月額か判断できません。契約先の利用履歴と照合してください。予定には追加しません。").font(.footnote)
          ForEach(groups, id: \.Key) { item in MonthlyUnresolved(item: item, files: session.files) }
        }
      }
      ForEach($session.drafts) { $draft in MonthlyRow(draft: $draft, files: session.files) }
    } else {
      Section("月額支出を探す") {
        Button("登録済みの銀行出金を調べる") { analyze(nil, "") }
        Button("利用明細CSVを追加して調べる") { picking = true }
        #if DEBUG && targetEnvironment(simulator)
          Button("架空の月額明細で試す") { analyze(nil, Monthly.sample) }
        #endif
        if !error.isEmpty { Text(error).foregroundStyle(.red) }
        Text("基準日より前の履歴から、同じ支払元・利用先で直近2か月以上、24〜38日間隔で続く支出を探します。合算請求のサービス名は推測しません。").font(.footnote)
      }.fileImporter(isPresented: $picking, allowedContentTypes: [.commaSeparatedText]) { result in
        switch result {
        case .success(let url):
          error = ""
          analyze(url, "")
        case .failure: error = "ファイルを読み込めませんでした。"
        }
      }
      Section("銀行・カードの公式明細から探す") {
        Picker("明細の種類", selection: $service) {
          Text("MyJCB").tag("myjcb")
          Text("アメックス").tag("amex")
          Text("三井住友銀行").tag("smbc")
        }
        TextField(service == "smbc" ? "口座の識別名" : "カードの識別名", text: $source).textInputAutocapitalization(.never).autocorrectionDisabled()
        Text("登録時と同じ識別名を半角英数字・ハイフン・下線で入力してください。口座番号やカード番号は不要です。").font(.caption)
        Button(service == "smbc" ? "同じ口座の公式CSVを選択" : "同じカードの公式CSVを選択") { replacing = nil; pickingCards = true }
          .disabled(invalidSource)
        if !session.pending.isEmpty {
          Text("照合は完了していません。差し替えると全件を再照合します。").font(.footnote)
          ForEach(session.pending.indices, id: \.self) { i in
            Button("ファイル" + String(i + 1) + "を差し替える　" + session.pending[i].name) {
              replacing = i
              pickingCards = true
            }.disabled(invalidSource)
          }
          Button("選択中の明細で再照合") { analyzeCards([], service, source, nil) }.disabled(invalidSource)
          Button("明細の選択を解除") { session.pending = [] }
        }
        Text(service == "smbc" ? "7列のCSVから出金の摘要をMacで照合し、入金とカード代金らしい行を除きます。外部AIに送りません。" : "複数月分を選べます。Macで照合し、外部AIに送りません。返金やMyJCBのスキップ払いは対象外です。").font(.footnote)
      }.fileImporter(isPresented: $pickingCards, allowedContentTypes: [.commaSeparatedText], allowsMultipleSelection: replacing == nil) { result in
        switch result {
        case .success(let urls):
          error = ""
          if !urls.isEmpty { analyzeCards(urls, service, source, replacing) }
        case .failure: error = "明細を読み込めませんでした。"
        }
      }
      Section("分析用CSVの例") {
        Text(
          "銀行・カード・電子マネーの個別利用を正の円整数で入力します。UTF-8、256 KiB・1,000件まで。ファイルはMacで分析し、外部AIには送りません。各行は入出金に登録されません。"
        ).font(.footnote)
        #if DEBUG && targetEnvironment(simulator)
          Text(Monthly.sample).font(.caption.monospaced()).textSelection(.enabled)
        #else
          Text("kind,source,id,date,merchant,amount").font(.caption.monospaced()).textSelection(.enabled)
        #endif
      }
    }
    Button("継続予定の一覧に戻る", action: leave)
  }
}
private struct MonthlyFileDetail: View {
  let file: Monthly.FileAudit
  let number: Int
  var body: some View {
    DisclosureGroup {
      if let reasons = file.Omissions, !reasons.isEmpty {
        ForEach(reasons, id: \.Reason) { reason in
          VStack(alignment: .leading) {
            Text(reason.Reason + "　" + String(reason.Lines.count) + "件")
            Text("元のCSVの行番号　" + reason.lineNumbers).font(.caption).textSelection(.enabled)
          }
        }
      } else {
        Text("すべて照合しました。")
      }
    } label: {
      VStack(alignment: .leading) {
        Text("ファイル" + String(number) + "　" + file.name)
        Text(file.summary).font(.caption)
      }
    }
  }
}

private struct MonthlyRelated: View {
  let item: Monthly.Candidate
  var body: some View {
    if let related = item.Related, !related.isEmpty {
      Text("同じ請求名での別の判断").font(.subheadline.bold())
      ForEach(related, id: \.Amount) { row in Text(row.description) }
      Text("請求回数が異なります。同じ契約かどうかを確認してください。").font(.caption)
    }
  }
}

private struct MonthlyHistory: View {
  let rows: [Monthly.Evidence]
  let files: [Monthly.FileAudit]
  var body: some View {
    ForEach(rows.indices, id: \.self) { i in
      let row = rows[i]
      VStack(alignment: .leading) {
        LabeledContent(row.Date, value: yen(row.Amount))
        if let origins = row.Origins {
          ForEach(origins.indices, id: \.self) { j in
            Text((j == 0 ? "" : "重複　") + origins[j].label(files))
              .font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
          }
        }
      }
    }
  }
}

private struct MonthlyUnresolved: View {
  let item: Monthly.Candidate
  let files: [Monthly.FileAudit]
  var body: some View {
    let kind = ["bank": "銀行", "card": "カード", "wallet": "電子マネー"][item.Kind] ?? item.Kind
    DisclosureGroup {
      MonthlyHistory(rows: item.History, files: files)
      if let label = Monthly.labels[item.Previous], !item.Previous.isEmpty {
        Text("前回の判断　" + label)
      }
      MonthlyRelated(item: item)
      if let matches = item.Matches, !matches.isEmpty {
        Text("登録済みの予定と似ています")
        ForEach(matches.indices, id: \.self) { i in Text(matches[i]).font(.caption) }
      }
    } label: {
      Text(kind + " ・ " + item.Source + " ・ " + item.Merchant + "（" + String(item.History.count) + "回）")
    }.accessibilityIdentifier("monthly-review-" + item.Merchant)
  }
}

private struct MonthlyPattern: View {
  @Binding var draft: Monthly.Draft
  var body: some View {
    if let h = draft.candidate.Hint {
      Text("通常月は\(yen(h.Regular))、\(h.Month)月と\(h.Month + 6)月は総額\(yen(h.Total))とする候補です。増額の記録は\(h.Count)回です。周期は未確認です。")
    }
    Picker("支払いパターン", selection: $draft.pattern) {
      if draft.candidate.Hint != nil { Text("履歴を確認して選択").tag("") }
      Text("毎月同額").tag("fixed")
      if draft.parts.isEmpty { Text("半年ごとに増額").tag("semiannual") }
    }.accessibilityIdentifier("payment-pattern").onChange(of: draft.pattern) {
      draft.distinct = false
      if draft.pattern == "semiannual", let h = draft.candidate.Hint { draft.amount = String(h.Regular) }
    }
    if draft.pattern == "semiannual" {
      Picker("増額する利用月", selection: $draft.highMonth) {
        ForEach(1...6, id: \.self) { m in Text("\(m)月と\(m + 6)月").tag(m) }
      }
      LabeledContent("増額月の総額") {
        TextField("円", text: $draft.highTotal).keyboardType(.numberPad)
      }
      Text("通常月の金額は加算しません。").font(.caption)
    }
  }
}

private struct MonthlyRow: View {
  @Binding var draft: Monthly.Draft
  let files: [Monthly.FileAudit]
  var body: some View {
    let c = draft.candidate
    Section(c.Source + " ・ " + c.Merchant) {
      MonthlyHistory(rows: c.History, files: files)
      if !c.Previous.isEmpty { Text("前回の判断　" + (Monthly.labels[c.Previous] ?? c.Previous)) }
      MonthlyRelated(item: c)
      if let matches = c.Matches, !matches.isEmpty {
        Text("登録済みの予定と重なる可能性があります。").foregroundStyle(.orange)
        ForEach(matches.indices, id: \.self) { i in Text(matches[i]).font(.caption) }
      }
      if c.Previous == "continue" {
        Text("登録済みです。変更は継続予定の一覧で行えます。").font(.footnote)
      } else {
        Picker("判断", selection: $draft.selection) {
          ForEach(["", "continue", "once", "cancelled"], id: \.self) { k in
            Text(Monthly.labels[k] ?? k).tag(k)
          }
        }.pickerStyle(.segmented).accessibilityIdentifier("monthly-" + c.Merchant)
        if draft.selection == "continue" {
          LabeledContent("費目") { TextField("費目名", text: $draft.category) }
          LabeledContent("次の利用日") {
            TextField("YYYY-MM-DD", text: $draft.first).keyboardType(.numbersAndPunctuation)
          }
          MonthlyPattern(draft: $draft)
          LabeledContent(draft.pattern == "semiannual" ? "通常月" : "月額") { TextField("円", text: $draft.amount).keyboardType(.numberPad) }
          Text("次の利用日と直近の金額は仮置きです。").font(.caption)
          if c.Kind == "card" {
            Stepper(
              draft.later == 0 ? "利用月に引落" : String(draft.later) + "か月後に引落", value: $draft.later,
              in: 0...12)
            LabeledContent("引落日") { TextField("1〜31", text: $draft.day).keyboardType(.numberPad) }
          }
          if draft.pattern != "semiannual" { MonthlyParts(draft: $draft) }
          if c.Kind == "bank" {
            Toggle("カード代金の引落や登録済みの予定とは別の支払いです", isOn: $draft.distinct).accessibilityIdentifier("bank-distinct")
          } else if draft.parts.isEmpty && !(c.Matches ?? []).isEmpty { Toggle("既存の予定とは別に計上する", isOn: $draft.distinct) }
        }
      }
    }
  }
}

struct MonthlyImpact: View {
  let selected: [Monthly.Draft]
  let review: Billing.Review
  var body: some View {
    Section("今回の判断") {
      ForEach(review.Reused ?? [], id: \.Part) { link in Text("追加なし　" + link.Label) }
      ForEach(selected) { d in
        Text(
          d.candidate.Source + " ・ " + d.candidate.Merchant + "　"
            + (Monthly.labels[d.selection] ?? ""))
        if d.selection == "continue" {
          if d.pattern == "semiannual" {
            Text("\(d.category)　通常月 \(d.amount)円 ・ \(d.highMonth)月と\(d.highMonth + 6)月は総額 \(d.highTotal)円（見込み）")
          } else {
            Text(d.category + "　月額 " + d.amount + "円（見込み）").font(.footnote)
          }
          ForEach(d.parts) { p in Text(p.name + "　" + yen(p.value)) }
          let key = "monthly-" + d.id + (d.parts.isEmpty ? "/" : "-part-")
          ForEach((review.Schedule.Lines ?? []).filter { $0.Key.hasPrefix(key) }, id: \.Key) {
            line in
            if !d.parts.isEmpty { Text(line.Category) }
            if line.Review { Text("請求内訳の確認まで残高に含めません。").foregroundStyle(.orange) }
            Text("利用 " + line.Use + " → 決済 " + line.Payment).font(.caption)
            Text("支払額 " + yen(-line.Yen)).font(.caption)
          }
        }
      }
    }
    if !selected.contains(where: { $0.selection == "continue" }) {
      Text("判断だけを記録します。入出金の変更はありません。")
    }
  }
}

private struct MonthlyParts: View {
  @Binding var draft: Monthly.Draft
  var body: some View {
    Group {
      if draft.parts.isEmpty {
        Button("合算請求を分ける") { draft.parts = [.init(), .init()] }
      } else {
        Text("利用日と決済日は共通です。各サービスを個別に登録し、合算額は加算しません。").font(.caption)
        ForEach($draft.parts) { $part in
          TextField("サービス名", text: $part.name)
          TextField("内訳（円）", text: $part.amount).keyboardType(.numberPad)
          if draft.parts.count > 2 {
            Button("この内訳を削除") {
              let id = part.id
              draft.parts.removeAll { $0.id == id }
            }
          }
        }
        LabeledContent("内訳合計", value: yen(draft.total))
        if draft.total != Int(draft.amount) { Text("内訳の合計を月額に合わせてください。").foregroundStyle(.orange) }
        if draft.parts.count < 20 { Button("内訳を追加") { draft.parts.append(.init()) } }
        Button("内訳を消して一括で登録する形式に戻す") { draft.parts = [] }
        if !(draft.candidate.Matches ?? []).isEmpty {
          Text("合算額の予定がすでにある場合は保留にしてください。照合で選べるのは内訳と条件が一致した予定だけです。").foregroundStyle(.orange)
          if draft.candidate.Kind != "bank" { Toggle("合算額は登録済みの予定とは別の支払いです", isOn: $draft.distinct) }
        }
      }
    }.onChange(of: draft.parts) { draft.distinct = false }
  }
}
