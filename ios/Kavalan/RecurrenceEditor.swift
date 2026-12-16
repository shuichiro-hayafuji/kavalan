import SwiftUI

struct RecurrenceEditor: View {
  let desk: Billing.Desk
  let start: String
  @Binding var series: Billing.Recurrence?
  @Binding var explanation: String
  @Binding var clarification: FactInput.SuggestedRule?
  let choose: (FactInput.RuleOption) -> Void
  @Binding var sourceText: String
  let direct: Bool
  let suggest: () -> Void
  let suggestAI: (() -> Void)?
  let adjust: (String, String) -> Void
  @FocusState private var editingExplanation: Bool
  @State private var selected = ""
  @State private var instruction = ""
  let findMonthly: () -> Void
  var body: some View {
    if let draft = series {
      if !sourceText.isEmpty {
        let ending = draft.existing && draft.singleKey.isEmpty && draft.amount.hasPrefix("-")
        let title = ending ? "最終利用日の変更候補" : (draft.existing ? "最終入金日の変更候補" : "説明から作った新規候補")
        Section((draft.singleKey.isEmpty ? title : "1回だけの変更候補") + " ・ 見込み") {
          Text(sourceText)
          if ending {
            Text("終了日なし → " + (draft.last.isEmpty ? "終了日なし" : draft.last))
            Text("終了日までの利用分は、その後の引き落としも残ります。サービスの解約手続きは行いません。").font(.footnote)
          }
          if !draft.singleKey.isEmpty {
            Text("この回の入出金日と総額だけを訂正できます。").font(.footnote)
          } else if !draft.card.isEmpty {
            Text("初回は購入日です。カード名が登録済みの表記と一致するか確認してください。残高には引落日に反映します。").font(.footnote)
          } else {
            Text("初回と終了日を確認してください。終了日当日の予定も含みます。").font(.footnote)
          }
        }
      }
      if !draft.singleKey.isEmpty {
        Section(draft.category) {
          LabeledContent("入出金日") {
            TextField(
              "YYYY-MM-DD",
              text: Binding(
                get: { series?.singlePayment ?? "" }, set: { series?.singlePayment = $0 })
            ).keyboardType(.numbersAndPunctuation)
          }
          LabeledContent("総額（円）") {
            TextField(
              "正の整数",
              text: Binding(get: { series?.singleAmount ?? "" }, set: { series?.singleAmount = $0 })
            ).keyboardType(.numberPad).accessibilityIdentifier("singleAmount")
          }
          Text("入出金の向きは維持します。").font(.footnote)
        }
      } else {
        RuleForm(
          desk: desk,
          draft: Binding(
            get: { series ?? draft },
            set: { if series?.id == draft.id { series = $0 } }
          ))
      }
      if !direct {
        Button("一覧に戻る（編集を破棄）") {
          series = nil
          sourceText = ""
        }
      }
    } else {
      Section("継続する入出金") {
        Button("月額支出を探す", action: findMonthly)
        Button("継続予定を追加") { series = Billing.Recurrence(nil, start: start) }
        #if DEBUG && targetEnvironment(simulator)
          if start == "2032-03-15" && (desk.Rules ?? []).isEmpty {
            Button("架空の定期券で試す") {
              var sample = Billing.Recurrence(nil, start: "2032-03-31")
              sample.category = "見本定期券"
              sample.amount = "-5678"
              sample.every = 3
              sample.card = "見本カード"
              sample.byMonth = ["6": "-5790"]
              sample.last = "2032-06-30"
              series = sample
            }
          }
        #endif
        Text("既存の予定を選ぶと、金額・引落日・終了日を変更できます。すべて見込みとして登録します。").font(.footnote)
      }
      if let lines = desk.Lines, !lines.isEmpty {
        Section {
          DisclosureGroup("1回だけ入出金日や金額を変える") {
            Text("利用日 → 入出金日。翌月は現在の入出金日を基準にします。").font(.footnote)
            if let line = lines.first(where: { $0.Key == selected }) {
              Text(line.Category + "　" + line.Use + " → " + line.Payment + "　" + yen(line.Yen))
              TextField("例　翌月15日、5200円に変更", text: $instruction)
              Button("翌月15日を入力") { instruction = "翌月15日" }
              Button("この回の変更候補を作る") { adjust(selected, instruction) }.disabled(instruction.isEmpty)
              Button("選び直す") {
                selected = ""
                instruction = ""
              }
            } else {
              ForEach(lines, id: \.Key) { line in
                Button(line.Category + "　" + line.Use + " → " + line.Payment + "　" + yen(line.Yen))
                {
                  selected = line.Key
                }
              }
            }
          }
        }
      }
      ForEach(desk.Rules ?? [], id: \.ID) { rule in
        Section {
          Button(rule.label) { series = Billing.Recurrence(rule, start: start) }
          Text(rule.First + " 〜 " + (rule.Last.isEmpty ? "終了日なし" : rule.Last)).font(.caption)
          if !rule.Card.isEmpty {
            Text(
              rule.Card + " ・ " + String(rule.MonthsLater) + "か月後の" + String(rule.PaymentDay)
                + "日引落"
            ).font(.caption)
          }
        }
      }
      BundleHistoryView(items: desk.Bundles)
      Section("説明から継続予定を作る") {
        TextField("口座の入出金かカードの定期購入を1件入力", text: $explanation, axis: .vertical)
          .focused($editingExplanation)
          .onChange(of: explanation) { clarification = nil }
          .accessibilityIdentifier("monthlyExplanation")
        if let clarification {
          Text(clarification.Question)
          ForEach(clarification.Options ?? [], id: \.Label) { option in
            Button(option.Label) { choose(option) }
          }
        }
        Button("説明から候補を作る") { editingExplanation = false; suggest() }.disabled(explanation.isEmpty)
        #if DEBUG && targetEnvironment(simulator)
          Button("架空の教材費を入力") { clarification = nil; explanation = "教材費は毎月20日に2,400円を支払い、4月と8月は6,000円" }
          Button("架空の定期券を入力") {
            clarification = nil
            let first = start == "2032-03-15" ? "2032年3月31日" : start
            explanation = "見本定期券は" + first + "から3か月ごとに5,678円を見本カードで購入、翌月10日に引落"
          }
          if start == "2032-03-15" {
            Button("架空の給与を入力") {
              clarification = nil
              explanation = "給与は2032年4月15日から2032年5月15日まで毎月手取り82000円入金"
            }
            Button("架空の最終入金日を入力") { clarification = nil; explanation = "給与は2032年6月15日が最終入金日" }
          }
        #endif
        Text("勤務日と入金日は分けて、給与は初回入金日から毎月の手取りを指定します。登録済みなら「給与は2032年6月15日が最終入金日」と入力できます。").font(.caption)
        Text("登録済みの支出を終了するときは「動画は2032年3月31日が最終利用日」のように入力します。").font(.caption)
        Text("カードの定期購入は初回の年月日、周期、1回分の金額、カード名、翌月の引落日を入力します。").font(.caption)
        Text("半年ごとの例「会費は毎月22日に310円を支払い、7月から半年ごとに総額700円」。差額なら「390円追加」と書けます。").font(.caption)
        if let suggestAI {
          Text("AIを使う場合は、この説明文だけをOpenAIに送ります。ChatGPTの契約枠を使います。").font(.footnote)
          Button("説明文をAIに送信して候補を作る") { editingExplanation = false; suggestAI() }.disabled(explanation.isEmpty)
        }
      }
    }
  }
}

private struct RuleForm: View {
  let desk: Billing.Desk
  @Binding var draft: Billing.Recurrence
  var body: some View {
    Section("利用・入金の予定") {
      TextField("費目", text: $draft.category)
      LabeledContent("通常額") {
        TextField("円", text: $draft.amount).keyboardType(.numbersAndPunctuation)
      }
      Text("出金はマイナス、入金はプラスの整数で入力します。").font(.footnote)
      LabeledContent("初回") {
        TextField("YYYY-MM-DD", text: $draft.first).keyboardType(.numbersAndPunctuation)
      }
      LabeledContent("終了日") {
        TextField("空欄で継続", text: $draft.last).keyboardType(.numbersAndPunctuation)
      }
      Stepper(String(draft.every) + "か月ごと", value: $draft.every, in: 1...120)
      Text("終了日までの利用分には、終了後の決済も残ります。存在しない日はその月の末日に調整します。").font(.footnote)
      if draft.existing { Text("通常額や周期の編集は初回から適用されます。1回だけの変更は下の例外を使ってください。").font(.footnote) }
      if draft.overlaps(desk) { Toggle("同じ費目の予定とは別に登録する", isOn: $draft.separate) }
    }.onChange(of: draft.category) { _, _ in draft.separate = false }
    Section("決済") {
      TextField("カード名（口座なら空欄）", text: $draft.card)
      if !draft.source.isEmpty {
        Stepper(
          draft.later == 0 ? "利用月に引落" : String(draft.later) + "か月後に引落", value: $draft.later,
          in: 0...12)
        Stepper("毎月" + String(draft.day) + "日引落", value: $draft.day, in: 1...31)
      }
    }.onChange(of: draft.card) { _, _ in
      if draft.day == 0 {
        draft.day = 10
        draft.later = 1
      }
    }
    Section {
      DisclosureGroup("毎年、指定月だけ金額を変える") {
        Text("通常額を置き換える金額を、符号を付けて入力してください。").font(.footnote)
        ForEach(1...12, id: \.self) { m in
          LabeledContent(String(m) + "月") {
            TextField(
              "通常額",
              text: Binding(
                get: { draft.byMonth[String(m)] ?? "" }, set: { draft.byMonth[String(m)] = $0 })
            ).keyboardType(.numbersAndPunctuation)
          }
        }
      }
      ForEach(draft.byMonth.keys.sorted().filter { draft.byMonth[$0] != "" }, id: \.self) { key in
        Text("毎年" + key + "月　" + (draft.byMonth[key] ?? "") + "円")
      }
    }
    Section("今回だけ変更") {
      Text("支払いを先送りするときは決済日を指定します。金額を入力すると毎年の設定より優先されます。").font(.footnote)
      Button("例外を追加") { draft.changes.append(.init()) }
    }
    ForEach($draft.changes) { $change in
      Section {
        LabeledContent("利用年月") {
          TextField("YYYY-MM", text: $change.month).keyboardType(.numbersAndPunctuation)
        }
        Toggle("この回の利用・入金なし", isOn: $change.skip)
        if !change.skip {
          LabeledContent("金額") {
            TextField("変更なし", text: $change.amount).keyboardType(.numbersAndPunctuation)
          }
          LabeledContent("決済日") {
            TextField("YYYY-MM-DD", text: $change.payment).keyboardType(.numbersAndPunctuation)
          }
        }
        Button("この例外を外す", role: .destructive) {
          let key = change.id
          draft.changes.removeAll { $0.id == key }
        }
      }
    }
  }
}

struct RuleImpact: View {
  let rule: Billing.Rule
  let review: Billing.Review
  var body: some View {
    Section("反映後の継続予定") {
      Text(rule.label)
      if !rule.Card.isEmpty {
        Text(rule.Card + " ・ 利用月の" + String(rule.MonthsLater) + "か月後の" + String(rule.PaymentDay) + "日引落")
      }
      Text(rule.First + " 〜 " + (rule.Last.isEmpty ? "終了日なし" : rule.Last))
      ForEach((rule.ByMonth ?? [:]).keys.sorted(), id: \.self) { key in
        if let n = rule.ByMonth?[key] { Text("毎年" + key + "月　" + yen(n)) }
      }
      ForEach((rule.Exceptions ?? [:]).keys.sorted(), id: \.self) { key in
        if let e = rule.Exceptions?[key],
          !(review.IncomeOverlaps ?? []).contains(where: { $0.Month == key && $0.Choice == "skip" }) {
          Text(key + "　" + (e.Skip ? "発生なし" : (e.Yen.map(yen) ?? "") + "　" + e.Payment))
        }
      }
    }
    Section("利用日 → 決済日 ・ 見込み") {
      let lines = (review.Schedule.Lines ?? []).filter { String($0.Key.dropLast(8)) == rule.ID }
      if lines.isEmpty { Text("対象期間に予定はありません。") }
      ForEach(lines, id: \.Key) { line in
        Text(line.Use + " → " + line.Payment + "　" + yen(line.Yen))
      }
    }
  }
}

struct BundleHistoryView: View {
  let items: [Billing.Bundle]?
  var body: some View {
    ForEach(items ?? [], id: \.ID) { group in
      Section {
        DisclosureGroup("合算の内訳 ・ " + group.Name) {
          Text(group.Original.map { "登録時の月額 " + yen($0) } ?? "登録時の月額は記録なし")
          ForEach(group.Members, id: \.Rule) { m in
            VStack(alignment: .leading) {
              Text(m.Original.isEmpty || m.Original == m.Category ? m.Category : m.Original + " → " + m.Category)
              if let amount = m.Registered { Text("登録時 " + yen(amount)).font(.caption) }
              if m.Reused { Text("既存の予定を使用").font(.caption) }
              if !m.Last.isEmpty { Text(m.Last + "まで").font(.caption) }
            }
          }
          Text("利用月ごとの合計と登録時との差額です。カード請求に含まれる利用も表示します。残高には重ねて計上しません。").font(.footnote)
          ForEach(group.Months ?? [], id: \.Month) { month in
            DisclosureGroup(monthLabel(month)) {
              if (month.Lines ?? []).isEmpty { Text("利用予定なし") }
              ForEach(month.Lines ?? [], id: \.Key) { line in
                VStack(alignment: .leading) {
                  Text(line.Category + "　" + yen(-line.Yen))
                  Text(line.Use + " 利用").font(.caption)
                  ForEach(line.Invoices ?? [], id: \.Payment) { i in
                    Text(i.Payment + " 請求に含む " + yen(i.Amount) + (i.Confirmed ? "（確定）" : "（見込み）")).font(.caption)
                  }
                  if line.Remaining != 0 {
                    Text(line.Payment + (line.Review ? " 請求への包含を要確認 " : " 決済予定 ") + yen(-line.Remaining)).font(.caption)
                  }
                }
              }
            }
          }
        }
      }
    }
  }

  private func monthLabel(_ m: Billing.Bundle.Month) -> String {
    let title = m.Month + "　" + yen(m.Total)
    guard let d = m.Delta else { return title }
    return title + "（" + (d > 0 ? "+" : "") + yen(d) + "）"
  }
}
