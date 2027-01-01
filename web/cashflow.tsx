import { apiFetch } from "./transport";
import { BudgetGaps, type BudgetGap } from "./budget-gaps";
import {
  FundingComparison,
  type Comparison,
  type ExpenseComparison,
  type Risk,
} from "./income-comparison";
import { FundingEditor, type Budget, type Income } from "./funding";
import { Intake } from "./intake";
import { createContext, useContext, useEffect, useState } from "react";
import { date, yen, calendarRange, calendarDate } from "./api";
import "./cashflow.css";
import { ScheduleEditor, PreviousBill, type BillRevision, type Correction } from "./schedule";

const PendingAction = createContext<((id: string) => void) | null>(null);
type Entry = {
  PendingID?: string;
  PendingKind?: 'date' | 'amount' | 'both' | 'awaiting';
  Invoice?: {
    Card: string;
    Payment: string;
    Total: number;
    Unassigned: number;
    Previous?: BillRevision;
    Confirmed?: boolean;
    PostponementFee?: number;
    PendingPayment?: number;
    Items: {
      Label: string;
      Use: string;
      Payment: string;
      Reason: string;
      Included: number;
      OtherBills: number;
      Remaining: number;
    }[];
  };
  CorrectionKey?: string;
  Category: string;
  Confidence: string;
  Date: string;
  Source: string;
  Reason: string;
  Yen: number | null;
  Budget: boolean;
  Mode?: string;
};
type Day = {
  Date: string;
  Closing: number;
  DebitFirstGap: number;
  Additional: number;
};
type Period = {
  Start: string;
  End: string;
  FirstGap: string;
  MaxGap: number;
  WorstDate: string;
  Additional: number;
};
type Report = { Periods: Period[]; Days: Day[] };
type BalanceDay = {
  Date: string;
  Required: number;
  Planned: number;
  Payday?: string;
  Confidence?: string;
  RequiredRisk?: number;
  PlannedRisk?: number;
};
type Impact = {
  RequiredOpening: number;
  PlannedOpening: number;
  Income: number;
  Expense: number;
  Allocation: number;
  BeforeAllocation: number;
  RequiredPrior: number;
  PlannedPrior: number;
};
type PeriodSource = {
  Kind: "income" | "expense" | "budget";
  Category: string;
  Total: string;
  Lines: { Date: string; Yen: string; Confidence: string; Mode: string }[];
};
type PeriodBalance = {
  Sources?: PeriodSource[];
  End: string;
  RequiredOpening: string;
  PlannedOpening: string;
  Income: string;
  EstimatedIncome: string;
  Expense: string;
  EstimatedExpense: string;
  Allocation: string;
  RequiredClosing: string;
  PlannedClosing: string;
};
type Overview = {
  Warnings: Record<string, {
    Required: boolean;
    Planned: boolean;
    Missing?: string[];
    Awaiting?: string[];
  }>;
  PeriodBalances?: Record<string, PeriodBalance>;
  AwaitingExpenses?: ExpenseComparison;
  AwaitingUnavailable?: boolean;
  WithoutIncome?: Comparison;
  CardRisk?: Risk;
  Impact: Record<string, Impact>;
  Anchor: number;
  BudgetGaps?: BudgetGap[];
  EstimatedIncome: Income[] | null;
  MonthEnds: BalanceDay[] | null;
  PeriodEnds: BalanceDay[] | null;
  BeforePaydays: BalanceDay[] | null;
  Version: string;
  Budgets: Budget[] | null;
  Balance: { Yen: number; AsOf: string };
  Entries: Entry[];
  Required: Report;
  Planned: Report;
};
const signed = (n: number | null) =>
  n === null ? "未確認" : (n > 0 ? "+" : "") + yen(n);
const md = (s: string) => date(s).replace("月", "/").replace("日", "");
function Entries({
  rows,
  correct,
}: {
  rows: Entry[];
  correct?: (target: Correction) => void;
}) {
  const update = useContext(PendingAction);
  return (
    <>
      {rows.map((e, i) => (
        <div className="entry" key={i}>
          <div>
            {e.Category}
            <small>
              {e.Reason
                ? (e.Date ? calendarDate(e.Date) + "　" : "") + e.Reason
                : e.Budget
                  ? e.Mode === "daily"
                    ? "予算 ・ 日割り"
                    : e.Mode === "dated"
                      ? "予算 ・ 一括"
                      : e.Mode === "hold" ? "予算を確保 ・ 支払日未定" : "予算"
                  : e.Confidence === "confirmed"
                    ? "確定"
                    : "見込み"}
              {e.Source && " ・ " + e.Source}
            </small>
            {e.PendingID && update && (
              <button
                aria-label={e.Category + "の予定を補う"}
                onClick={() => update(e.PendingID!)}
              >
                この予定を補う
              </button>
            )}
            {e.Invoice && (
              <details className="invoice">
                <summary>
                  {e.Invoice.Card}の請求内訳
                  {!!e.Invoice.PendingPayment && "（要確認）"}
                </summary>
                {!!e.Invoice.PendingPayment && (
                  <p>MyJCBのＣリ{e.Invoice.PendingPayment}件は今回の支払額が空欄です。今後の支払日と金額は未確認です。</p>
                )}
                <small>請求総額 {yen(e.Invoice.Total)}</small>
                {e.Invoice.Confirmed !== undefined && (
                  <small>{e.Invoice.Payment} 引落（{e.Invoice.Confirmed ? "確定" : "見込み"}）</small>
                )}
                <PreviousBill previous={e.Invoice.Previous} total={e.Invoice.Total} />
                {correct && (
                  <button
                    aria-label={e.Invoice.Card + "の請求を訂正"}
                    onClick={() => correct({ Bill: e.Invoice! })}
                  >
                    この請求を訂正
                  </button>
                )}
                {e.Invoice.Items.map((item, j) => (
                  <p key={j}>
                    {calendarDate(item.Use)} {item.Label}
                    <small>今回の請求分 {yen(item.Included)}</small>
                    {item.OtherBills > 0 && (
                      <small>他の請求分 {yen(item.OtherBills)}</small>
                    )}
                    {item.Remaining > 0 && (
                      <small>
                        {calendarDate(item.Payment)} 残り {yen(item.Remaining)}{" "}
                        ・ {item.Reason || "別途計上"}
                      </small>
                    )}
                  </p>
                ))}
                {e.Invoice.PostponementFee != null && (
                  <small>うち延期手数料の見込み {yen(e.Invoice.PostponementFee)}</small>
                )}
                <small>うち内訳未登録 {yen(e.Invoice.Unassigned)}</small>
              </details>
            )}
            {e.CorrectionKey && correct && (
              <button
                aria-label={e.Category + "のこの回を訂正"}
                onClick={() => correct({ Key: e.CorrectionKey! })}
              >
                この回を訂正
              </button>
            )}
          </div>
          <b>{signed(e.Yen)}</b>
        </div>
      ))}
    </>
  );
}
function DayBreakdown({
  data,
  day,
  planned,
  entries,
  correct,
  excluded,
}: {
  data: Overview;
  day: Day;
  planned: boolean;
  correct: (target: Correction) => void;
  entries: Entry[];
  excluded: Entry[];
}) {
  const impact = data.Impact[day.Date];
  const prior = planned ? impact.PlannedPrior : impact.RequiredPrior;
  const row = (label: string, value: number) => (
    <div className="entry">
      {label}
      <b>{yen(value)}</b>
    </div>
  );
  return (
    <div className="day-impact">
      {row(
        day.Date === data.Required.Days[0].Date ? "基準残高" : "前日末残高",
        planned ? impact.PlannedOpening : impact.RequiredOpening,
      )}
      {row("当日の入金", impact.Income)}
      {row("当日の必須支出", impact.Expense)}
      <div className="lines">
        <Entries rows={entries.filter((e) => !e.Budget)} correct={correct} />
      </div>
      {planned && (
        <>
          {row("当日予算を引く前", impact.BeforeAllocation)}
          {row("当日の予算合計", impact.Allocation)}
          <div className="lines">
            <Entries rows={entries.filter((e) => e.Budget)} />
          </div>
        </>
      )}
      {row("日末残高", day.Closing)}
      {day.Closing < 0 && (
        <div className="shortfall">
          {row("日末の不足額", -day.Closing)}
          {row("前日までの必要額累計", prior)}
          {row("この日までの追加手取り", day.Additional)}
          <small>
            前日までの必要額をすべて補えたと仮定し、さらに必要な分を示しています。入金予定には加えていません。
          </small>
        </div>
      )}
      {day.DebitFirstGap > 0 && (
        <p className="loss">
          出金が先なら、補填前に一時的に{yen(day.DebitFirstGap)}
          不足する可能性があります。
        </p>
      )}
      {excluded.length > 0 && (
        <>
          <p>当日の計算対象外</p>
          <Entries rows={excluded} />
        </>
      )}
    </div>
  );
}
function WarningDay({
  day,
  names,
  waiting,
  breakdown,
}: {
  day: Day;
  names?: string[];
  waiting?: string[];
  breakdown: (day: Day) => React.ReactNode;
}) {
  const [expanded, setExpanded] = useState(false);
  return (
    <details
      className="alert-day"
      onToggle={(e) => setExpanded(e.currentTarget.open)}
    >
      <summary>
        <div>
          <div className="entry">
            {calendarDate(day.Date)}
            <b className={day.Closing < 0 ? "loss" : ""}>
              日末 {yen(day.Closing)}
            </b>
          </div>
          {day.DebitFirstGap > 0 && (
            <small className="loss">
              出金が先なら{yen(day.DebitFirstGap)}不足
            </small>
          )}
          {names && <small>金額未確認 ・ {names.join("、")}</small>}
          {waiting && <small>確認待ち ・ {waiting.join("、")}</small>}
        </div>
      </summary>
      {expanded && breakdown(day)}
    </details>
  );
}

function PeriodBalanceRows({ balance: b, planned }: { balance: PeriodBalance; planned: boolean }) {
  function row(label: string, amount: string, sub = false) {
    return (
      <div className={sub ? "entry subtotal" : "entry"}>
        {label}<b>{BigInt(amount).toLocaleString("ja-JP")}円</b>
      </div>
    );
  }
  return (
    <div className="period-balance">
      {row("期首残高", planned ? b.PlannedOpening : b.RequiredOpening)}
      {row("入金合計", b.Income)}
      {b.EstimatedIncome !== "0" && row("うち見込み入金", b.EstimatedIncome, true)}
      {row("出金合計", b.Expense)}
      {b.EstimatedExpense !== "0" && row("うち見込み出金", b.EstimatedExpense, true)}
      {planned && row("生活費などの予算", b.Allocation)}
      {row("補填前の期末残高", planned ? b.PlannedClosing : b.RequiredClosing)}
    </div>
  );
}

function PeriodSources({
  sources, days, planned, breakdown,
}: {
  sources: PeriodSource[];
  days: Day[];
  planned: boolean;
  breakdown: (day: Day) => React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [selected, select] = useState("");
  const visible = sources.filter((s) => planned || s.Kind !== "budget");
  if (!visible.length) return null;
  const titles = { income: "入金", expense: "出金", budget: "予算" };
  return (
    <details className="period-sources" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>費目別の内訳</summary>
      {open && <>
        <small>合計に反映した分です。費目を開いて日付を選ぶと、その日の残高と入出金を確認できます。</small>
        {visible.map((s, i) => (
          <details key={JSON.stringify([s.Kind, s.Category])}>
            <summary>
              <div>{titles[s.Kind]} ・ {s.Category}<br />
                <b>{BigInt(s.Total).toLocaleString("ja-JP")}円</b>
              </div>
            </summary>
            {s.Lines.map((line, j) => {
              const day = days.find((d) => d.Date === line.Date);
              if (!day) return null;
              const id = i + "-" + j;
              const label = line.Mode === "daily" ? "日割り" : line.Mode === "dated" ? "一括"
                : line.Mode === "hold" ? "確保分" : line.Confidence === "confirmed" ? "確定" : "見込み";
              return (
                <div key={id}>
                  <button aria-expanded={selected === id} onClick={() => select(selected === id ? "" : id)}>
                    {calendarDate(line.Date)} ・ {label}
                    <b>{BigInt(line.Yen).toLocaleString("ja-JP")}円</b>
                  </button>
                  {selected === id && breakdown(day)}
                </div>
              );
            })}
          </details>
        ))}
      </>}
    </details>
  );
}

export function PeriodWarnings({
  warnings,
  balances,
  planned,
  report,
  excluded,
  breakdown,
}: {
  warnings: Overview["Warnings"];
  balances: Overview["PeriodBalances"];
  planned: boolean;
  report: Report;
  excluded: Entry[];
  breakdown: (day: Day) => React.ReactNode;
}) {
  const undated = excluded.filter((e) => !e.Date);
  return (
    <details className="period-warnings">
      <summary>期間別の不足と未確認</summary>
      <p>
        見込み入金を含む補填前の残高です。金額未確認と確認待ちの予定は含みません。追加手取りは前の期間までに補った分を除きます。
      </p>
      {undated.length > 0 && (
        <details>
          <summary>日付未定 ・ 全期間の計算対象外　{undated.length}件</summary>
          <Entries rows={undated} />
        </details>
      )}
      {report.Periods.map((period) => {
        const days = report.Days.filter(
          (d) => period.Start <= d.Date && d.Date <= period.End,
        );
        const balance = balances?.[period.Start];
        const last = days.at(-1);
        if (!last) return null;
        const alerts = days.filter(
          (d) => warnings[d.Date]?.[planned ? "Planned" : "Required"],
        );
        const count = alerts.reduce(
          (sum, d) => sum + (warnings[d.Date].Missing?.length ?? 0), 0,
        );
        const waitingCount = alerts.reduce(
          (sum, d) => sum + (warnings[d.Date].Awaiting?.length ?? 0), 0,
        );
        const debit = days.filter((d) => d.DebitFirstGap > 0).length;
        const flags = [
          period.FirstGap && "最初の不足 " + calendarDate(period.FirstGap),
          debit > 0 && "出金順に注意 " + debit + "日",
          count > 0 && "金額未確認 " + count + "件",
          waitingCount > 0 && "確認待ち " + waitingCount + "件",
        ].filter(Boolean);
        return (
          <details key={period.Start} className="period-card">
            <summary>
              <div>
                <div className="entry">
                  {calendarRange(period.Start, period.End)}
                  <b className={last.Closing < 0 ? "loss" : ""}>
                    期末 {yen(last.Closing)}
                  </b>
                </div>
                <small>{flags.join(" ・ ") || "反映分では不足なし"}</small>
              </div>
            </summary>
            {balance?.End === period.End && <PeriodBalanceRows balance={balance} planned={planned} />}
            <div className="entry">
              追加で必要な手取り<b>{yen(period.Additional)}</b>
            </div>
            {period.MaxGap > 0 && (
              <div className="entry">
                最大不足額
                <b>{yen(period.MaxGap)}（{calendarDate(period.WorstDate)}）</b>
              </div>
            )}
            {balance?.End === period.End && balance.Sources && (
              <PeriodSources key={String(planned)} sources={balance.Sources} days={days}
                planned={planned} breakdown={breakdown} />
            )}
            {alerts.map((day) => (
              <WarningDay
                key={day.Date}
                day={day}
                names={warnings[day.Date].Missing}
                waiting={warnings[day.Date].Awaiting}
                breakdown={breakdown}
              />
            ))}
          </details>
        );
      })}
    </details>
  );
}

export function Cashflow({
  onIncomeSaved,
  close,
  initial,
  initialPlanned,
  compare = false,
  card = false,
}: {
  onIncomeSaved: () => void;
  initialPlanned: boolean;
  compare?: boolean;
  card?: boolean;
  close: () => void;
  initial: string;
}) {
  const [pending, editPending] = useState<{ id: string; version: string }>();
  const [target, setTarget] = useState<Correction & { Version: string }>();
  const [funding, setFunding] = useState(false);
  const [data, set] = useState<Overview>();
  const [error, fail] = useState(false);
  const [planned, toggle] = useState(initialPlanned);
  const [selected, select] = useState(initial);
  useEffect(() => {
    if (funding || target || pending) return;
    let ctrl: AbortController | undefined;
    const reload = () => {
      ctrl?.abort();
      const current = new AbortController();
      ctrl = current;
      apiFetch("/v1/cashflow", { signal: current.signal, cache: "no-store" })
        .then((r) => {
          if (!r.ok) throw new Error();
          return r.json();
        })
        .then((data) => {
          if (!data.Warnings) throw new Error();
          if (!current.signal.aborted) {
            set(data);
            fail(false);
          }
        })
        .catch(() => {
          if (!current.signal.aborted) fail(true);
        });
    };
    const resume = () => {
      if (document.visibilityState === "visible") reload();
    };
    reload();
    document.addEventListener("visibilitychange", resume);
    return () => {
      ctrl?.abort();
      document.removeEventListener("visibilitychange", resume);
    };
  }, [funding, target, pending]);
  const report = planned ? data?.Planned : data?.Required;
  const match = selected
    ? report?.Periods.findIndex(
        (period) => period.Start <= selected && selected <= period.End,
      )
    : 0;
  const index = Math.max(0, match ?? 0);
  const p = report?.Periods[index];
  const days =
    report && p
      ? report.Days.filter((d) => d.Date >= p.Start && d.Date <= p.End)
      : [];
  const all = data?.Entries.filter((e) => planned || !e.Budget) ?? [];
  const excluded = all.filter((e) => e.Reason);
  const byDate = new Map<string, Entry[]>();
  for (const e of all) {
    const list = byDate.get(e.Date) ?? [];
    list.push(e);
    byDate.set(e.Date, list);
  }
  const end = days.at(-1);
  const due = days.filter((d) => d.Additional > 0);
  const risks = days.filter((d) => d.DebitFirstGap > 0);
  const first = p ? data?.Impact[p.Start] : undefined;
  const opening = planned ? first?.PlannedOpening : first?.RequiredOpening;
  const breakdown = (day: Day) =>
    data && (
      <DayBreakdown
        data={data}
        day={day}
        correct={(target) => setTarget({ Version: data.Version, ...target })}
        planned={planned}
        entries={(byDate.get(day.Date) ?? []).filter((e) => !e.Reason)}
        excluded={(byDate.get(day.Date) ?? []).filter((e) => e.Reason)}
      />
    );
  if (pending && data)
    return (
      <Intake
        pendingTarget={pending}
        refreshConnection={async () => {}}
        start={data.Planned.Days[0].Date}
        end={data.Planned.Days.at(-1)!.Date}
        close={(changed) => {
          editPending(undefined);
          set(undefined);
          fail(false);
          if (changed) onIncomeSaved();
        }}
      />
    );
  if (target)
    return (
      <ScheduleEditor
        direct={target}
        close={() => {
          set(undefined);
          fail(false);
          setTarget(undefined);
        }}
      />
    );
  if (funding && data)
    return (
      <FundingEditor
        version={data.Version}
        budgets={data.Budgets ?? []}
        incomes={data.EstimatedIncome ?? []}
        risk={data.CardRisk}
        expenses={data.AwaitingExpenses}
        unavailable={data.AwaitingUnavailable}
        start={data.Planned.Days[0].Date}
        end={data.Planned.Days.at(-1)!.Date}
        close={changed => {
          if (changed) {
            set(undefined);
            onIncomeSaved();
          }
          setFunding(false);
        }}
      />
    );
  return (
    <main className="flow">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>資金繰り</h1>
        </div>
        <button onClick={close}>{KAVALAN_DEMO ? "相談に戻る" : "ホームに戻る"}</button>
      </header>
      <div className="context">
        <strong>{KAVALAN_DEMO ? "架空データ" : "本人用の記録"}</strong>
        <span>{data && `毎月${data.Anchor}日始まり`}</span>
      </div>
      {data && error && (
        <p role="alert">更新できませんでした。前回の値を表示しています。</p>
      )}
      {!data || !report || !p || !end ? (
        <section>
          {error ? "資金繰りを取得できませんでした。" : "読み込み中…"}
        </section>
      ) : (
        <PendingAction.Provider value={error ? null : id => editPending({ id, version: data.Version })}>
          <div className="mode">
            {[false, true].map((v) => (
              <button
                key={String(v)}
                aria-pressed={v === planned}
                onClick={() => toggle(v)}
              >
                {v ? "予算込み" : "必須支出のみ"}
              </button>
            ))}
          </div>
          {planned && <BudgetGaps gaps={data.BudgetGaps} />}
          <div className="period">
            <button
              aria-label="前の期間"
              disabled={!index}
              onClick={() => select(report.Periods[index - 1].Start)}
            >
              ‹
            </button>
            <strong aria-live="polite">{calendarRange(p.Start, p.End)}</strong>
            <button
              aria-label="次の期間"
              disabled={index + 1 === report.Periods.length}
              onClick={() => select(report.Periods[index + 1].Start)}
            >
              ›
            </button>
          </div>
          <section key={index + String(planned)}>
            {match === -1 && (
              <p role="status">
                警告の対象日（{calendarDate(selected)}
                ）は現在の予測期間外です。最初の期間を表示しています。
              </p>
            )}
            {data.CardRisk ? (
              <FundingComparison
                data={data.CardRisk}
                risk={data.CardRisk}
                planned={planned}
                expanded={card}
              />
            ) : (
              card && <p>現在の見通しに別払いの試算対象はありません。</p>
            )}
            {data.AwaitingExpenses && (
              <FundingComparison
                data={data.AwaitingExpenses}
                expenses={data.AwaitingExpenses}
                planned={planned}
                expanded={false}
              />
            )}
            {data.AwaitingUnavailable && (
              <p role="alert">確認待ちの支出を含めた場合の試算ができません。登録額を確認してください。</p>
            )}
            {data.WithoutIncome ? (
              <FundingComparison
                data={data.WithoutIncome}
                planned={planned}
                expanded={compare}
              />
            ) : (
              compare && <p>現在の見通しに見込み入金はありません。</p>
            )}
            <div className="overview">
              <small>期末の残高見込み</small>
              <h2 className={end.Closing < 0 ? "loss" : ""}>
                {yen(end.Closing)}
              </h2>
              <div className="entry">
                最初の不足日<b>{calendarDate(p.FirstGap)}</b>
              </div>
              <div className="entry">
                最大不足額
                <b>
                  {yen(p.MaxGap)}
                  {p.WorstDate && "（" + calendarDate(p.WorstDate) + "）"}
                </b>
              </div>
              <small>期首残高 {yen(opening!)} ・ 補填前の見通し</small>
            </div>
            <button
              className="primary"
              disabled={error}
              onClick={() => setFunding(true)}
            >
              副業と支払いを試算
            </button>
            {risks.length > 0 && (
              <div className="risk" role="status">
                <b>入出金の順序に注意</b>
                {risks.map((d) => (
                  <p key={d.Date}>
                    {calendarDate(d.Date)}は出金が先だと最大
                    {yen(d.DebitFirstGap)}
                    不足します。
                  </p>
                ))}
                <small>補填前の残高で計算しています。</small>
              </div>
            )}
            <PeriodWarnings
              key={data.Version}
              warnings={data.Warnings}
              balances={data.PeriodBalances}
              planned={planned}
              report={report}
              excluded={excluded}
              breakdown={breakdown}
            />
            <BalanceDates data={data} />
            <details className="due" open={due.length > 0}>
              <summary>追加で必要な手取り　{yen(p.Additional)}</summary>
              <p>
                各日までに追加で必要な金額です。すでに示した不足分は重ねて数えません。
              </p>
              {due.map((d) => (
                <details key={d.Date} className="deadline">
                  <summary>
                    <span>{calendarDate(d.Date)}までに</span>
                    <span>{yen(d.Additional)}</span>
                  </summary>
                  {breakdown(d)}
                </details>
              ))}
              {due.length > 0 && (
                <small>
                  同日の出金が先になる場合は、前もって入金してください。
                </small>
              )}
            </details>
            {excluded.length > 0 && (
              <details>
                <summary>
                  日別残高に含めていない項目（全期間 {excluded.length}件）
                </summary>
                <Entries rows={excluded} />
              </details>
            )}
            <h2>日ごとの残高</h2>
            {days.map((d) => {
              const entries = (byDate.get(d.Date) ?? []).filter(
                (e) => !e.Reason,
              );
              return (
                <details key={d.Date}>
                  <summary>
                    <span>
                      {p.Start.slice(0, 4) === p.End.slice(0, 4)
                        ? md(d.Date)
                        : calendarDate(d.Date)}
                      　<small>{entries.length}件</small>
                    </span>
                    <span className={d.Closing < 0 ? "loss" : ""}>
                      {yen(d.Closing)}
                    </span>
                  </summary>
                  {breakdown(d)}
                </details>
              );
            })}
            <small>
              基準日時　{data.Balance.AsOf}　{yen(data.Balance.Yen)}
            </small>
          </section>
        </PendingAction.Provider>
      )}
    </main>
  );
}

function BalanceDates({ data }: { data: Overview }) {
  const [mode, choose] = useState(0);
  const rows =
    [data.PeriodEnds, data.MonthEnds, data.BeforePaydays][mode] ?? [];
  return (
    <details className="balance-dates">
      <summary>期末・月末・給与日前を比較</summary>
      <div className="mode">
        {["期末", "月末", "給与日前"].map((name, i) => (
          <button
            key={name}
            aria-pressed={mode === i}
            onClick={() => choose(i)}
          >
            {name}
          </button>
        ))}
      </div>
      <p>全期間の補填前の残高です。見込みの入金を含みます。</p>
      {mode === 2 && (
        <p>
          給与とその前日が予測期間に入る場合に表示します。入金当日の不足額は、出金が先の場合です。
        </p>
      )}
      {!rows.length ? (
        <p>対象の日がありません。</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>日付</th>
              <th>必須支出のみ</th>
              <th>予算込み</th>
            </tr>
          </thead>
          {rows.map((row) => (
            <tbody key={row.Date}>
              <tr>
                <th scope="row">{row.Date}</th>
                <td className={row.Required < 0 ? "loss" : ""}>
                  {yen(row.Required)}
                </td>
                <td className={row.Planned < 0 ? "loss" : ""}>
                  {yen(row.Planned)}
                </td>
              </tr>
              {row.Payday && (
                <tr>
                  <td className="salary-info" colSpan={3}>
                    給与 {row.Payday}
                    {row.Confidence === "confirmed"
                      ? "（確定）"
                      : "（見込みを含む）"}
                    {!!row.RequiredRisk && (
                      <div className="loss">
                        入金前の不足（必須支出のみ） {yen(row.RequiredRisk)}
                      </div>
                    )}
                    {!!row.PlannedRisk && (
                      <div className="loss">
                        入金前の不足（予算込み） {yen(row.PlannedRisk)}
                      </div>
                    )}
                  </td>
                </tr>
              )}
            </tbody>
          ))}
        </table>
      )}
    </details>
  );
}
