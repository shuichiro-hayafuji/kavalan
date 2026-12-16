import { Intake, type TrialDraft } from "./intake";
import { UnknownDetails, type UnknownBreakdown } from "./room";
import { useState } from "react";
import type { Risk, ExpenseComparison } from "./income-comparison";
import { calendarDate, calendarRange, yen, post, increaseSummary, type FundingIncrease } from "./api";

export type Budget = {
  ID: string;
  Category: string;
  Start: string;
  End: string;
  Limit: number;
  Spent: number;
  Mode: string;
  Payment: string;
};
export type Income = {
  ID: string;
  Category: string;
  Date: string;
  Yen: number;
};
type Delay = { FactID: string; Date: string; Exclude: boolean };
type Move = { BudgetID: string; Payment: string; Amount: number; Fee: number };
type Due = { Date: string; Additional: number; Cumulative: number };
type Period = {
  Start: string;
  End: string;
  Closing: number;
  FirstGap: string;
  WorstDate: string;
  MaxGap: number;
  Additional: number;
  Cumulative: number;
};
type Plan = {
  Periods: Period[];
  Deadlines: Due[] | null;
  DebitRisks: Due[] | null;
  Total: number;
  BeforeAvailable: number;
};
type CardMonth = { Card: string; Month: string };
const scopeKey = (charge: Risk["Charges"][number]) =>
  JSON.stringify([charge.Card, charge.Payment.slice(0, 7)]);

export type Funding = UnknownBreakdown & {
  Through?: string;
  AvailableUntil?: string;
  DelayIncome?: TrialDraft;
  TrialIncome?: TrialDraft;
  CardRelief?: { Start: string; Ends: string; Initial: number; Peak: number; PeakDate: string }[];
  FirstIncrease?: FundingIncrease;
  CurrentUndated: number;
  ProposedUndated: number;
  BudgetPreview?: boolean;
  PendingScope?: CardMonth;
  TrialNet?: number;
  HeldTrial?: number;
  DistinctTrial?: boolean;
  IncludeAwaitingExpenses?: boolean;
  SeparatePendingCards: boolean;
  PendingCount: number;
  PendingAmount: number;
  ExcludeEstimatedIncome: boolean;
  ExcludedCount: number;
  Delays: (Delay & { Original: string; Category: string })[] | null;
  Version: string;
  AvailableFrom: string;
  MoveCategories?: Record<string, string>;
  Moves: Move[] | null;
  Current: Plan;
  Proposed: Plan;
};
function Schedule({ plan, title }: { plan: Plan; title?: string }) {
  return (
    <article>
      {title ? <h2>{title}の入金期限</h2> : <h3>入金期限と追加額</h3>}
      {!plan.Deadlines?.length ? (
        <p>日末残高を基準にすると、追加の入金は不要です。</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>期限</th>
              <th>追加手取り</th>
              <th>累計</th>
            </tr>
          </thead>
          <tbody>
            {plan.Deadlines.map((d) => (
              <tr key={d.Date}>
                <th>{calendarDate(d.Date)}</th>
                <td>{yen(d.Additional)}</td>
                <td>{yen(d.Cumulative)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {!!plan.DebitRisks?.length && (
        <details>
          <summary>入出金の順序に注意（{plan.DebitRisks.length}日）</summary>
          {plan.DebitRisks.map((d) => (
            <p key={d.Date}>
              {calendarDate(d.Date)}は出金が先だと補填前に最大
              {yen(d.Additional)}
              不足します。
            </p>
          ))}
        </details>
      )}
    </article>
  );
}
function PeriodDetails({ a, b = a, compare = false, original, changed }: {
  a: Plan; b?: Plan; compare?: boolean; original: string; changed?: string;
}) {
  return (
    <>
      {a.Periods.map((p, i) => {
        const q = b.Periods[i];
        const items = [
          ["期末残高", yen(p.Closing), yen(q.Closing)],
          ["最初の不足", calendarDate(p.FirstGap), calendarDate(q.FirstGap)],
          ["最大不足額", yen(p.MaxGap), yen(q.MaxGap)],
          [
            "最大不足日",
            calendarDate(p.WorstDate),
            calendarDate(q.WorstDate),
          ],
          ["追加手取り", yen(p.Additional), yen(q.Additional)],
          ["必要額の累計", yen(p.Cumulative), yen(q.Cumulative)],
        ];
        return (
          <details key={p.Start}>
            <summary>
              {calendarRange(p.Start, p.End)}　追加{" "}
              {yen(compare ? q.Additional : p.Additional)}
            </summary>
            <table>
              <thead>
                <tr>
                  <th>項目</th>
                  <th>{original}</th>
                  {compare && <th>{changed}</th>}
                </tr>
              </thead>
              <tbody>
                {items.map(([title, x, y]) => (
                  <tr key={title}>
                    <th>{title}</th>
                    <td>{x}</td>
                    {compare && <td>{y}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
          </details>
        );
      })}
    </>
  );
}

export type ExpensePlan = { Amount: number; Plan: Plan; Draft?: TrialDraft };

export function ExpenseSchedules({ rows, version, open }: {
  rows: ExpensePlan[]; version: string; open?: (draft: TrialDraft) => void;
}) {
  return (
    <article>
      <h2>不足日と補填期限</h2>
      <small>残高と不足額は補填前です。追加手取りは前の不足を補った後に必要な差額です。</small>
      {rows.map(({ Amount, Plan: plan, Draft }) => {
        const title = Amount ? yen(Amount) + "の支出" : "現行";
        return (
          <details key={Amount}>
            <summary>{title}　必要な手取り {yen(plan.Total)}</summary>
            {open && Draft && Draft.Version === version && Amount > 0 && (
              <button onClick={() => open(Draft)}>{yen(Amount)}の出金候補を確認</button>
            )}
            <h3>期間ごとの見通し</h3>
            <PeriodDetails a={plan} original={title} />
            <Schedule plan={plan} />
          </details>
        );
      })}
      <small>日末残高を基準にしています。入金が出金より遅い場合は前日までにご用意ください。</small>
    </article>
  );
}

export function FundingCard({
  data,
  onDistinct,
  openIncome,
  inEditor = false,
  allowCheck = true,
  sendTrial,
}: {
  data: Funding;
  onDistinct: (updated: Funding) => void;
  openIncome?: (draft: TrialDraft) => void;
  inEditor?: boolean;
  allowCheck?: boolean;
  sendTrial?: (message: string) => void;
}) {
  const [net, setNet] = useState("");
  const [availableDay, setAvailableDay] = useState(data.AvailableFrom);
  const [checking, setChecking] = useState(false);
  const [warning, setWarning] = useState("");
  async function confirmDistinct() {
    if (data.BudgetPreview || checking || !allowCheck || !data.HeldTrial) return;
    setChecking(true);
    setWarning("");
    try {
      const updated = await post<Funding>("consult/funding", {
        Version: data.Version,
        AvailableFrom: data.AvailableFrom,
        TrialNet: data.HeldTrial,
        DistinctTrial: true,
        Moves: data.Moves,
        Delays: data.Delays?.map(({ FactID, Date, Exclude }) => ({
          FactID,
          Date,
          Exclude,
        })),
        IncludeAwaitingExpenses: data.IncludeAwaitingExpenses,
        SeparatePendingCards: data.SeparatePendingCards,
        PendingScope: data.PendingScope,
        ExcludeEstimatedIncome: data.ExcludeEstimatedIncome,
      });
      if (
        !updated.DistinctTrial ||
        !!updated.IncludeAwaitingExpenses !== !!data.IncludeAwaitingExpenses ||
        updated.Version !== data.Version ||
        updated.PendingScope?.Card !== data.PendingScope?.Card ||
        updated.PendingScope?.Month !== data.PendingScope?.Month ||
        updated.AvailableFrom !== data.AvailableFrom ||
        updated.TrialNet !== data.HeldTrial
      )
        throw Error("409");
      onDistinct(updated);
    } catch (e) {
      setWarning(
        e instanceof Error && e.message === "409"
          ? "家計が更新されました。最新の記録で試算し直してください。"
          : "再試算できませんでした。条件を確認してください。",
      );
    } finally {
      setChecking(false);
    }
  }
  const a = data.Current,
    b = data.Proposed;
  const shifted = data.BudgetPreview && !!data.Moves?.length;
  const original = shifted ? "振替前" : data.Through && data.ExcludeEstimatedIncome ? "見込み含む" : data.Through && data.TrialNet ? "仮入金あり" : "現行";
  const changed = data.Through && data.IncludeAwaitingExpenses ? "未確認分を含む" : data.Through ? "見込み除外" : shifted ? "振替後" : data.BudgetPreview ? "変更案" : "変更後";
  const compare =
    data.BudgetPreview ||
    (!!data.TrialNet && !data.Through) ||
    data.IncludeAwaitingExpenses ||
    data.SeparatePendingCards ||
    data.ExcludeEstimatedIncome ||
    !!data.Moves?.length ||
    !!data.Delays?.length;
  return (
    <>
      <article>
        <h2>
          {shifted ? "変更案でカード払いに回す前後の必要手取り" : data.BudgetPreview
            ? "現行予算と変更案の必要手取り"
            : "追加で必要な手取り"}
        </h2>
        {!!data.Moves?.length && (
          <section>
            <h3>カード払いの効果（ほかの条件は同じ）</h3>
            {data.CardRelief?.length ? data.CardRelief.map(w => (
              <p key={w.Start}>
                {calendarDate(w.Start)}時点で必要な手取りの累計が<strong>{yen(w.Initial)}</strong>減ります。
                {w.Peak > w.Initial && <>差が最大になるのは{calendarDate(w.PeakDate)}で、{yen(w.Peak)}です。</>}
                {w.Ends ? calendarDate(w.Ends) + "に振替前と同額以上になります。" : "予測期間の末日まで振替前を下回ります。"}
              </p>
            )) : <p>必要な手取りの累計が減る日はありません。</p>}
          </section>
        )}
        {data.FirstIncrease && (
          <p><strong>{increaseSummary(data.FirstIncrease, shifted ? "カード振替前" : data.Through && data.ExcludeEstimatedIncome ? "見込み入金を含む場合" : original)}</strong></p>
        )}
        {sendTrial && a.Periods.length > 0 && (
          <div className="availability">
            <label>
              副業の最短入金日
              <input
                type="date"
                min={a.Periods[0].Start}
                max={data.AvailableUntil ?? a.Periods[a.Periods.length - 1].End}
                value={availableDay}
                onChange={(e) => setAvailableDay(e.target.value)}
              />
            </label>
            <button
              disabled={
                !availableDay ||
                availableDay === data.AvailableFrom ||
                availableDay < a.Periods[0].Start ||
                availableDay > (data.AvailableUntil ?? a.Periods[a.Periods.length - 1].End)
              }
              onClick={() => sendTrial("副業の最短入金日は" + availableDay)}
            >
              この日で比較
            </button>
            <label>
              仮の副業手取り（円・1回分）
              <input inputMode="numeric" value={net} maxLength={9}
                onChange={e => setNet(e.target.value)} />
            </label>
            <button disabled={!/^[1-9][0-9]{0,8}$/.test(net) || !availableDay ||
                availableDay < a.Periods[0].Start || availableDay > (data.AvailableUntil ?? a.Periods[a.Periods.length - 1].End)}
              onClick={() => sendTrial(availableDay + "に副業手取り" + net + "円")}>
              この日に入金して比較
            </button>
            {(data.TrialNet || data.HeldTrial) && (
              <button onClick={() => sendTrial("仮の副業入金を解除")}>仮の副業入金を解除</button>
            )}
            <small>
              当日の支払いに間に合うと仮定します。入金は登録しません。
            </small>
          </div>
        )}
        {data.HeldTrial != null && (
          <>
            <p role="alert">
              {calendarDate(data.AvailableFrom)}の{yen(data.HeldTrial)}
              は同日同額の入金と重なる可能性があり、加算していません。
            </p>
            {(data.BudgetPreview || data.Through) && sendTrial && (
              <button onClick={() => sendTrial("別の収入として再試算")}>別の収入として再試算</button>
            )}
            {!data.BudgetPreview && !data.Through && allowCheck && (
              <button disabled={checking} onClick={confirmDistinct}>
                別の収入として再試算
              </button>
            )}
            {warning && <p role="alert">{warning}</p>}
          </>
        )}
        {data.TrialNet != null && (
          <p>
            {calendarDate(data.AvailableFrom)}に副業手取り {yen(data.TrialNet)}
            {data.DistinctTrial
              ? "を別の収入として試算しました。"
              : "を一度だけ受け取る仮定です。"}
            入金は登録していません。
          </p>
        )}
        {data.DelayIncome && inEditor && allowCheck && openIncome && data.DelayIncome.Version === data.Version && (
          <button onClick={() => openIncome(data.DelayIncome!)}>
            入金日の訂正候補を確認
          </button>
        )}
        {data.TrialIncome && allowCheck && openIncome && data.TrialIncome.Version === data.Version && (
          <button onClick={() => openIncome(data.TrialIncome!)}>
            副業の入金候補を確認
          </button>
        )}
        {data.UnknownFacts > 0 && (
          <div>
            <strong>未確認の入出金　{data.UnknownFacts}件</strong>
            <p>
              {data.PendingCount > 0
                ? (data.IncludeAwaitingExpenses ? "変更後のみ計上 " : "変更後のみ別払い ") + data.PendingCount + "件 ・ 対象外 " + (data.UnknownFacts - data.PendingCount) + "件"
                : "試算に含めていません。"}
            </p>
            <UnknownDetails
              data={data}
              version={data.Version}
              through={data.Through}
              expenses={data.IncludeAwaitingExpenses}
              separate={data.SeparatePendingCards}
              scope={data.PendingScope}
            />
          </div>
        )}
        {(data.CurrentUndated > 0 || data.ProposedUndated > 0) && (
          <p>
            計算から除いた未配分予算　{data.CurrentUndated}件
            {compare && " → " + data.ProposedUndated + "件"}
          </p>
        )}
        {data.IncludeAwaitingExpenses && (
          <p>
            {data.PendingCount > 0
              ? "確認待ちの支出 " + data.PendingCount + "件 ・ " + yen(data.PendingAmount) + "を仮に計上"
              : "試算に加えられる確認待ちの支出はありません。"}
          </p>
        )}
        {data.SeparatePendingCards && (
          <p>
            {data.PendingScope &&
              data.PendingScope.Card +
                " ・ " +
                data.PendingScope.Month +
                "引落のみ ・ "}
            {data.PendingCount > 0
              ? "未確認分 " +
                data.PendingCount +
                "件 ・ " +
                yen(data.PendingAmount) +
                "を各引落予定日に別払いと仮定"
              : "別払いの試算対象はありません。"}
          </p>
        )}
        {data.ExcludeEstimatedIncome && (
          <p>
            {data.ExcludedCount > 0
              ? "見込み入金を全件除外（" +
                data.ExcludedCount +
                "件）。確定入金と生活費の予算を含めます。"
              : "除外する見込み入金はありません。"}
          </p>
        )}
        <table>
          <thead>
            <tr>
              <th>対象</th>
              <th>{original}</th>
              {compare && <th>{changed}</th>}
            </tr>
          </thead>
          <tbody>
            <tr>
              <th>最初の不足日</th>
              <td>{calendarDate(a.Deadlines?.[0]?.Date ?? "")}</td>
              {compare && <td>{calendarDate(b.Deadlines?.[0]?.Date ?? "")}</td>}
            </tr>
            {data.AvailableFrom && (
              <tr>
                <th>{calendarDate(data.AvailableFrom)}より前</th>
                <td>{yen(a.BeforeAvailable)}</td>
                {compare && <td>{yen(b.BeforeAvailable)}</td>}
              </tr>
            )}
            {data.AvailableFrom && (
              <tr>
                <th>最短入金日以降に追加で必要</th>
                <td>{yen(a.Total - a.BeforeAvailable)}</td>
                {compare && <td>{yen(b.Total - b.BeforeAvailable)}</td>}
              </tr>
            )}
            <tr>
              <th>{data.Through ? calendarDate(data.Through) + "までの累計" : "全期間の累計"}</th>
              <td>{yen(a.Total)}</td>
              {compare && <td>{yen(b.Total)}</td>}
            </tr>
          </tbody>
        </table>
        {data.AvailableFrom && (
          <p>
            最短入金日より前の不足は副業の入金が間に合いません。前後の合計が{data.Through ? "引落日まで" : "全期間"}の必要手取りです。
          </p>
        )}
        {data.BudgetPreview && sendTrial && !!data.Delays?.length && (
          <button onClick={() => sendTrial("入金の仮定を解除")}>入金の仮定を解除</button>
        )}
        {data.Delays?.map((d) => (
          <p key={d.FactID}>
            {d.Category} {d.Original} →{" "}
            {d.Exclude ? "期間内の入金なし" : d.Date}
          </p>
        ))}
        {data.Moves?.map((m) => (
          <p key={m.BudgetID}>
            {data.MoveCategories?.[m.BudgetID] && <strong>{data.MoveCategories[m.BudgetID]}　</strong>}
            {calendarDate(m.Payment)}に{yen(m.Amount + m.Fee)}引落（うち手数料
            {yen(m.Fee)}）
          </p>
        ))}
      </article>
      <Schedule plan={a} title={original} />
      {compare && <Schedule plan={b} title={data.Through && data.IncludeAwaitingExpenses ? "確認待ちの支出を含めた場合" : changed} />}
      <article>
        <h2>期間ごとの見通し</h2>
        <small>
          残高と不足額は補填前です。追加手取りはそれまでの不足を補った場合の差額です。
        </small>
        <PeriodDetails a={a} b={b} compare={compare} original={original} changed={changed} />
      </article>
      <small>
        日末残高で計算しています。入金が出金より遅い場合は前日までにご用意ください。試算だけで家計の登録や決済は行いません。
      </small>
    </>
  );
}
const empty = (): Move => ({ BudgetID: "", Amount: 0, Fee: 0, Payment: "" });
export function FundingEditor({
  version,
  budgets,
  incomes,
  risk,
  expenses,
  unavailable,
  start,
  end,
  close,
}: {
  version: string;
  budgets: Budget[];
  incomes: Income[];
  risk?: Risk;
  expenses?: ExpenseComparison;
  unavailable?: boolean;
  start: string;
  end: string;
  close: (changed?: boolean) => void;
}) {
  const [includeExpenses, setIncludeExpenses] = useState(false);
  const [separateCards, setSeparateCards] = useState(false);
  const [scope, setScope] = useState("");
  const cardOptions = new Map<string, CardMonth>();
  for (const c of risk?.Charges ?? [])
    cardOptions.set(scopeKey(c), {
      Card: c.Card,
      Month: c.Payment.slice(0, 7),
    });
  const charges = (risk?.Charges ?? []).filter(
    (c) => !separateCards || !scope || scopeKey(c) === scope,
  );
  const [excludeAll, setExcludeAll] = useState(false);
  const [delays, setDelays] = useState<Delay[]>([]);
  const remaining = incomes.filter(
    (f) => !delays.some((d) => d.FactID === f.ID),
  );
  const updateDelay = (value: Delay) => {
    setDelays(delays.map((d) => (d.FactID === value.FactID ? value : d)));
    setError("");
  };
  const [moves, setMoves] = useState<Move[]>([]);
  const [available, setAvailable] = useState("");
  const [trial, setTrial] = useState("");
  const [result, setResult] = useState<Funding>();
  const [trialDraft, openIncome] = useState<TrialDraft>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const last = (b: Budget) =>
    b.Mode === "dated" ? (b.Payment < start ? start : b.Payment) : b.End;
  const options = budgets.filter(
    (b) =>
      b.Mode !== "unknown" &&
      b.Spent < b.Limit &&
      last(b) >= start &&
      last(b) < end &&
      b.End >= start,
  );
  function update(i: number, m: Move) {
    setMoves(moves.map((old, j) => (j === i ? m : old)));
    setError("");
  }
  async function calculate() {
    if (busy) return;
    setError("");
    if (
      trial !== "" &&
      (!/^[0-9]+$/.test(trial) ||
        Number(trial) < 1 ||
        Number(trial) > 999999999 ||
        available < start ||
        available > end)
    ) {
      setError(
        "予測期間内の入金日と、1〜999,999,999円の手取り額を指定してください。",
      );
      return;
    }
    for (const d of excludeAll ? [] : delays) {
      const f = incomes.find((f) => f.ID === d.FactID);
      if (!f || (!d.Exclude && (d.Date <= f.Date || d.Date > end))) {
        setError("元の入金予定より後で、予測期間内の日を選んでください。");
        return;
      }
    }
    for (const m of moves) {
      const b = options.find((b) => b.ID === m.BudgetID);
      if (
        !b ||
        !Number.isSafeInteger(m.Amount) ||
        m.Amount <= 0 ||
        m.Amount > b.Limit - b.Spent ||
        !Number.isSafeInteger(m.Fee) ||
        m.Fee < 0 ||
        m.Payment <= last(b) ||
        m.Payment > end
      ) {
        setError(
          "未使用額の範囲で金額を入力し、元の支払いより後の引落日を選んでください。",
        );
        return;
      }
    }
    if (separateCards && scope && !cardOptions.has(scope)) {
      setError("対象のカードと引落月を選び直してください。");
      return;
    }
    setBusy(true);
    try {
      const r = await post<Funding>("consult/funding", {
        Version: version,
        AvailableFrom: available,
        TrialNet: trial ? Number(trial) : undefined,
        Moves: moves,
        Delays: excludeAll ? [] : delays,
        ExcludeEstimatedIncome: excludeAll,
        IncludeAwaitingExpenses: includeExpenses,
        SeparatePendingCards: separateCards,
        PendingScope: separateCards ? cardOptions.get(scope) : undefined,
      });
      if (r.Version !== version || !!r.IncludeAwaitingExpenses !== includeExpenses) {
        throw Error("409");
      }
      setResult(r);
    } catch (e) {
      setError(
        e instanceof Error && e.message === "409"
          ? "家計が更新されました。相談画面から開き直してください。"
          : "試算できませんでした。入力内容を確認してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  if (trialDraft)
    return (
      <Intake
        fromFunding
        trialDraft={trialDraft}
        start={start}
        end={end}
        refreshConnection={async () => {}}
        close={changed => {
          openIncome(undefined);
          if (changed) close(true);
        }}
      />
    );
  return (
    <main className="intake flow">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>副業と支払いの試算</h1>
        </div>
        <button onClick={() => close()}>資金繰りへ</button>
      </header>
      <div className="context">
        <strong>{calendarRange(start, end)}</strong>
        <span>予算込み ・ {KAVALAN_DEMO ? "架空データ専用" : "本人用の記録"}</span>
      </div>
      <section key={result ? "result" : "edit"}>
        {result ? (
          <FundingCard inEditor data={result} openIncome={openIncome} onDistinct={setResult} />
        ) : (
          <>
            <article>
              <h2>副業の入金時期</h2>
              <p>
                最短入金日当日は支払いより先に着金する想定です。手取り額を入力すると、登録済みの入金に加えて、この日に一度だけ受け取ると仮定します。
              </p>
              <fieldset disabled={busy}>
                <label>
                  最短入金日（任意）
                  <input
                    type="date"
                    value={available}
                    onChange={(e) => {
                      setAvailable(e.target.value);
                      if (!e.target.value) setTrial("");
                      setError("");
                    }}
                  />
                </label>
                {available && (
                  <label>
                    副業の手取り（円・任意）
                    <input
                      inputMode="numeric"
                      value={trial}
                      onChange={(e) => {
                        setTrial(e.target.value);
                        setError("");
                      }}
                      placeholder="空欄なら日付だけで比較"
                    />
                  </label>
                )}
              </fieldset>
            </article>
            {expenses && !separateCards && (
              <article>
                <h2>確認待ちの支出</h2>
                <label>
                  <input
                    type="checkbox"
                    disabled={busy}
                    checked={includeExpenses}
                    onChange={(e) => {
                      setIncludeExpenses(e.target.checked);
                      setError("");
                    }}
                  />
                  確認待ちの支出を含める
                </label>
                <details>
                  <summary>{expenses.Items.length}件 ・ 計{yen(expenses.Amount)}</summary>
                  {expenses.Items.map((item, i) => (
                    <div className="entry" key={i}>
                      <span>
                        {item.Category}
                        <small>{calendarDate(item.Date)}{item.Card && " ・ " + item.Card + " 別払い"}</small>
                      </span>
                      <b>{yen(item.Amount)}</b>
                    </div>
                  ))}
                </details>
                <p>日付と金額がそろった支出を試算に加えます。未確認の入金は含めません。</p>
                {risk && <p>カードの別払い分も含みます。カードだけを指定する場合はこの設定をオフにしてください。</p>}
              </article>
            )}
            {unavailable && <p role="alert">確認待ちの支出を加えられません。登録額を確認してください。</p>}
            {risk && !includeExpenses && (
              <article>
                <h2>カード請求への反映が未確認の利用分</h2>
                <label>
                  <input
                    type="checkbox"
                    disabled={busy}
                    checked={separateCards}
                    onChange={(e) => {
                      setSeparateCards(e.target.checked);
                      setError("");
                    }}
                  />
                  未確認分を別払いにする
                </label>
                {separateCards && (
                  <label>
                    別払いの対象
                    <select
                      disabled={busy}
                      value={scope}
                      onChange={(e) => {
                        setScope(e.target.value);
                        setError("");
                      }}
                    >
                      <option value="">すべてのカード・引落月</option>
                      {[...cardOptions].map(([key, item]) => (
                        <option key={key} value={key}>
                          {item.Card} ・ {item.Month}引落
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <details>
                  <summary>
                    {charges.length}件 ・ 計
                    {yen(charges.reduce((sum, c) => sum + c.Amount, 0))}
                  </summary>
                  {charges.map((c, i) => (
                    <div className="entry" key={i}>
                      <span>
                        {c.Card} ・ {c.Category}
                        <small>
                          {calendarDate(c.Use)} 利用 → {calendarDate(c.Payment)}{" "}
                          引落予定
                        </small>
                      </span>
                      <b>{yen(c.Amount)}</b>
                    </div>
                  ))}
                </details>
                <p>オンにすると各引落予定日に残額を一度ずつ加算します。</p>
                {separateCards && expenses && (
                  <p>単発の確認待ち支出も含める場合は、カードだけの別払いをオフにしてください。</p>
                )}
              </article>
            )}
            {!!incomes.length && (
              <article>
                <h2>見込み入金の扱い</h2>
                <label>
                  <input
                    type="checkbox"
                    checked={excludeAll}
                    disabled={busy}
                    onChange={(e) => {
                      setExcludeAll(e.target.checked);
                      setError("");
                    }}
                  />
                  見込み入金をすべて除く
                </label>
                {excludeAll ? (
                  <>
                    <p>
                      全期間の見込み入金を除きます。個別の変更はオフにすると戻ります。
                    </p>
                    <details>
                      <summary>試算から外す入金（{incomes.length}件）</summary>
                      {incomes.map((f) => (
                        <p key={f.ID}>
                          {f.Date} {f.Category} {yen(f.Yen)}
                        </p>
                      ))}
                    </details>
                  </>
                ) : (
                  <>
                    <p>
                      遅れる入金だけを選んでください。元の予定は変わりません。
                    </p>
                    {delays.map((d) => {
                      const f = incomes.find((f) => f.ID === d.FactID)!;
                      return (
                        <fieldset key={d.FactID} disabled={busy}>
                          <legend>
                            {f.Date} {f.Category} {yen(f.Yen)}
                          </legend>
                          <label>
                            入金の扱い
                            <select
                              value={d.Exclude ? "skip" : "date"}
                              onChange={(e) =>
                                updateDelay({
                                  ...d,
                                  Exclude: e.target.value === "skip",
                                  Date: "",
                                })
                              }
                            >
                              {f.Date < end && (
                                <option value="date">入金日を遅らせる</option>
                              )}
                              <option value="skip">期間内の入金なし</option>
                            </select>
                          </label>
                          {!d.Exclude && (
                            <label>
                              変更後の入金日
                              <input
                                type="date"
                                min={f.Date}
                                max={end}
                                value={d.Date}
                                onChange={(e) =>
                                  updateDelay({ ...d, Date: e.target.value })
                                }
                              />
                            </label>
                          )}
                          <button
                            onClick={() => {
                              setDelays(
                                delays.filter((x) => x.FactID !== d.FactID),
                              );
                              setError("");
                            }}
                          >
                            この仮定を外す
                          </button>
                        </fieldset>
                      );
                    })}
                    {!!remaining.length && (
                      <label>
                        見込み入金を選ぶ
                        <select
                          disabled={busy}
                          value=""
                          onChange={(e) => {
                            const f = remaining.find(
                              (f) => f.ID === e.target.value,
                            );
                            if (f)
                              setDelays([
                                ...delays,
                                {
                                  FactID: f.ID,
                                  Date: "",
                                  Exclude: f.Date === end,
                                },
                              ]);
                          }}
                        >
                          <option value="">選んでください</option>
                          {remaining.map((f) => (
                            <option key={f.ID} value={f.ID}>
                              {f.Date} {f.Category} {yen(f.Yen)}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}
                  </>
                )}
              </article>
            )}
            <article>
              <h2>カード払いに回す予算</h2>
              <p>
                未使用の予算の一部を、指定した引落日に移します。日割りの費目は残額を配分し直します。
              </p>
              {moves.map((m, i) => {
                const b = options.find((b) => b.ID === m.BudgetID);
                return (
                  <fieldset key={i} disabled={busy}>
                    <legend>変更 {i + 1}</legend>
                    <label>
                      費目と対象期間
                      <select
                        value={m.BudgetID}
                        onChange={(e) =>
                          update(i, { ...empty(), BudgetID: e.target.value })
                        }
                      >
                        <option value="">選んでください</option>
                        {options.map((o) => (
                          <option
                            key={o.ID}
                            value={o.ID}
                            disabled={moves.some(
                              (v, j) => i !== j && v.BudgetID === o.ID,
                            )}
                          >
                            {calendarDate(o.Start)}〜 {o.Category}　
                            {yen(o.Limit - o.Spent)}
                          </option>
                        ))}
                      </select>
                    </label>
                    {b && (
                      <small>
                        未使用 {yen(b.Limit - b.Spent)}　元の
                        {b.Mode === "dated" ? "支払日" : "配分最終日"}{" "}
                        {calendarDate(last(b))}
                      </small>
                    )}
                    <label>
                      カードに回す金額
                      <input
                        type="number"
                        inputMode="numeric"
                        min="1"
                        value={m.Amount || ""}
                        onChange={(e) =>
                          update(i, { ...m, Amount: Number(e.target.value) })
                        }
                      />
                    </label>
                    <label>
                      引落日
                      <input
                        type="date"
                        max={end}
                        value={m.Payment}
                        onChange={(e) =>
                          update(i, { ...m, Payment: e.target.value })
                        }
                      />
                    </label>
                    <label>
                      手数料（空欄は0円）
                      <input
                        type="number"
                        inputMode="numeric"
                        min="0"
                        value={m.Fee || ""}
                        onChange={(e) =>
                          update(i, { ...m, Fee: Number(e.target.value) })
                        }
                      />
                    </label>
                    <button
                      onClick={() => {
                        setMoves(moves.filter((_, j) => i !== j));
                        setError("");
                      }}
                    >
                      この変更を外す
                    </button>
                  </fieldset>
                );
              })}
              <button
                disabled={busy || moves.length >= options.length}
                onClick={() => setMoves([...moves, empty()])}
              >
                ＋ 支払いを変更
              </button>
            </article>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        {result ? (
          <button onClick={() => setResult(undefined)}>条件を変える</button>
        ) : (
          <button className="primary" disabled={busy} onClick={calculate}>
            {trial ||
            includeExpenses ||
            separateCards ||
            excludeAll ||
            moves.length ||
            delays.length
              ? "現行と比較する"
              : "必要な手取りを確認"}
          </button>
        )}
      </footer>
    </main>
  );
}
