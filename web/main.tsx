// ビルド時に固定する。本人用の成果物には見本を入力する処理を含めない。
declare global {
  const KAVALAN_DEMO: boolean;
}
import { RecentConsultations } from "./recent";
import { verifySession } from "./sessions";
import { apiFetch } from "./transport";
import { ChatBudgetChecks, type BudgetCheck } from "./budget-gaps";
import {
  incomeNotices,
  type Comparison as IncomeComparison,
} from "./income-comparison";
import { BudgetReceipt, type Receipt } from "./budget-receipt";
import { BudgetImpact, type Impact } from "./impact";
import { RoomCard, roomChoices, type SpendingRoom } from "./room";
import { FactEvidence, PendingEdit, type FactQuery } from "./fact-evidence";
import type { Handoff } from "./weekchoice";
import { Weekly } from "./weekly";
import { DayTrial } from "./daytrial";
import { Destinations, useDayAccess } from "./destinations";
import { PendingRegistrations, useOwnerTask } from "./owner-task";
import { DayPlanner } from "./dayplanner";
import { Diary } from "./diary";
import { usePlan } from "./plan";
import { ExpenseSchedules, FundingCard, type ExpensePlan, type Funding } from "./funding";
import {
  ShoppingCard,
  type Advice,
  BudgetPairCard,
  type BudgetPair,
} from "./policy";
import { Purchases } from "./purchases";
import { Cashflow } from "./cashflow";
import { useEffect, useRef, useState } from "react";
import "./style.css";

import { ScheduleEditor, type ServiceEnd } from "./schedule";
import { Intake, type TrialDraft } from "./intake";
import {
  type Report,
  post,
  final,
  calendarRange,
  calendarDate,
  yen,
} from "./api";
type Diff = {
  Hold?: { Date: string; Remaining: number; Mode?: string; Payment?: string; PreviousMode?: string; PreviousPayment?: string };
  New?: { Mode: string; Yen: number };
  ID: string;
  Start: string;
  End: string;
  Category: string;
  Before: number;
  After: number;
  Delta: number;
};
function affectedPeriod(p: { Start: string; End: string }, d: Diff) {
  const payment = d.Hold?.Payment, before = d.Hold?.PreviousPayment;
  return (p.Start <= d.End && d.Start <= p.End) ||
    (!!before && p.Start <= before && before <= p.End) ||
    (!!payment && p.Start <= payment && payment <= p.End);
}

function previousAllocation(h: NonNullable<Diff["Hold"]>) {
  if (h.PreviousPayment) return h.PreviousPayment + " に一括";
  if (h.PreviousMode === "daily") return "日割り";
  return h.Mode ? "確保済み" : "未配分";
}

function allocation(h: NonNullable<Diff["Hold"]>) {
  switch (h.Mode) {
    case "hold": return "残額を確保";
    case "daily": return "日割り";
    case "dated": return (h.Payment ?? "") + " に一括";
    case "unknown": return "未配分（計算外）";
    default: return yen(h.Remaining) + "を確保";
  }
}

type Proposal = {
  Result: {
    Daily?: {
      Offset?: {
        Category: string;
        Payment: string;
        Reduction: number;
        BeforePayment: number;
        DailyOnly: Impact["Proposed"];
      };
      Start: string;
      End: string;
      Days: number;
      Yen: number;
      Spent: number;
      Limit: number;
    };
    Impact: Impact;
    Current: Report;
    Proposed: Report;
    Differences: Diff[];
  };
};
type Spending = {
  Mix?: {
    Debit: number; Charge: number; ATM: number; Prior: number;
    Transfers?: { ChargeAssigned?: number; ChargeUnmatched?: number; ATMAssigned?: number; ATMUnmatched?: number; Later?: number; Charge: number; ATM: number; Count: number; Excluded: number; Estimated: number };
    Budget?: { Limit: number; Spent: number; Remaining: number };
  };
  Start: string; End: string; Category: string;
  Purchases: number; Count: number; Used: number; Later: number;
  Due: number; Earlier: number; EstimatedDue: number; DueCount: number;
};
type FactPeriod = {
  Start: string;
  End: string;
  ConfirmedIncome: number;
  EstimatedIncome: number;
  ConfirmedExpense: number;
  EstimatedExpense: number;
  Missing?: string;
};

function PeriodCounts({ rows }: { rows: FactPeriod[] }) {
  const gaps = rows.filter(p => p.Missing).length;
  return (
    <details className="fact-periods">
      <summary>期間別の内訳（{rows.length}期間）{gaps > 0 && `　うち${gaps}期間で入金か出金が0件`}</summary>
      {rows.map(p => (
        <div key={p.Start}>
          <b>{calendarRange(p.Start, p.End)}</b>
          {p.Missing && <strong>{p.Missing}</strong>}
          <p>入金　確定 {p.ConfirmedIncome}件 ・ 見込み {p.EstimatedIncome}件</p>
          <p>出金　確定 {p.ConfirmedExpense}件 ・ 見込み {p.EstimatedExpense}件</p>
        </div>
      ))}
    </details>
  );
}

type Reply = {
  ExpenseHeld?: boolean;
  ExpensePlans?: ExpensePlan[];
  ReaskQuestion?: string;
  DelayIncome?: TrialDraft;
  TrialIncome?: TrialDraft;
  ServiceEnds?: ServiceEnd[];
  Rechecked?: boolean;
  Reallocated?: boolean;
  FactWindows?: (FactPeriod & { Periods?: FactPeriod[]; Warning?: string })[];
  BudgetChecks?: BudgetCheck[];
  Spending?: Spending[];
  DraftChoices?: string[];
  SpendingChoices?: string[];
  Disclosure?: { Route: string; Calls: number; Previous: number; Results: number };
  PairPrompt?: string;
  CardPrompt?: "date" | "yen";
  PreviousCount: number;
  Sources: {
    Title: string;
    Scope: string;
    Detail: string;
    FactQuery?: FactQuery;
  }[];
  Rooms?: SpendingRoom[];
  BudgetPairs?: BudgetPair[];
  Funding: Funding[] | null;
  Advice: Advice[] | null;
  Revision: number;
  Version: string;
  Text: string;
  Proposals: Proposal[] | null;
};
type Message = {
  saved?: Receipt;
  user?: boolean;
  text: string;
  reply?: Reply;
};
type Budget = { Category: string; Limit: number; Spent: number };
type Token = {
  ThreadID: string;
  Revision: number;
  Version: string;
  OperationID: string;
  Number: number;
};
function SpendingCard({ row }: { row: Spending }) {
  const m = row.Mix, t = m?.Transfers, b = m?.Budget;
  return (
    <article>
      <h2>{row.Category || "全費目"}</h2>
      <p>{calendarRange(row.Start, row.End)}</p>
      {!row.Count && !row.DueCount ? (
        <p>該当する購入・引落の記録はありません。</p>
      ) : (
        <>
          <p><b>購入実績（{row.Count}件）　{yen(row.Purchases)}</b><br />
            うちカード利用　{yen(row.Used)}<br />
            <small>そのうち期間後に引落　{yen(row.Later)}</small>
          </p>
          <p><b>カード引落　{yen(row.Due)}</b><br />
            うち期間前の利用　{yen(row.Earlier)}<br />
            うち見込み　{yen(row.EstimatedDue)}
          </p>
          <small>引落は登録した購入分のみです。期間前の利用と見込みは重なる場合があります。</small>
        </>
      )}
      {m && row.Count > 0 && <p>
        <b>購入実績の内訳（カード以外）</b><br />
        即時払い　{yen(m.Debit)}<br />
        チャージ残高で購入　{yen(m.Charge)}<br />
        ATMの現金で購入　{yen(m.ATM)}<br />
        {m.Prior > 0 && <>うち期間前に移した分　{yen(m.Prior)}<br />
          <small>この分は口座から再度差し引きません。</small></>}
      </p>}
      {t && <p>
        <b>対応する期間内の資金移動（{t.Count}件）</b><br />
        {t.Charge > 0 && <>チャージ　{yen(t.Charge)}<br />
          {t.ChargeAssigned != null && t.ChargeUnmatched != null && <>
            範囲内の購入 {yen(t.ChargeAssigned)}　差額 {yen(t.ChargeUnmatched)}<br /></>}</>}
        {t.ATM > 0 && <>ATM出金　{yen(t.ATM)}<br />
          {t.ATMAssigned != null && t.ATMUnmatched != null && <>
            範囲内の購入 {yen(t.ATMAssigned)}　差額 {yen(t.ATMUnmatched)}<br /></>}</>}
        <small>照会範囲外の利用もあり得るため、差額から手元の残高は分かりません。</small><br />
        基準日前・残高反映済み　{yen(t.Excluded)}<br />
        口座から差し引く分　{yen(t.Charge + t.ATM - t.Excluded)}<br />
        うち見込み　{yen(t.Estimated)}<br />
        {!!t.Later && <>この期間に移したうち、後の期間に使った分　{yen(t.Later)}<br />
          <small>照会範囲内で確認できた購入分です。</small><br /></>}
        <small>購入に使った資金移動を各1回集計します。購入実績には加えません。</small>
      </p>}
      {m && row.Category && <p><small>費目別の表示では資金移動の総額を省いています。</small></p>}
      {b && <p>予算　{yen(b.Limit)}<br />使用済み　{yen(b.Spent)}<br />
        <b>予算残　{yen(b.Remaining)}</b><br />
        {b.Spent !== row.Purchases && <small>予算の使用済み額と登録済みの購入実績に差があります。</small>}
      </p>}
    </article>
  );
}

function Card({
  version,
  latest,
  rechecked,
  allocationLabel,
  proposal,
  simulation,
  funding,
  apply,
  disabled,
}: {
  version: string;
  latest: string;
  rechecked?: boolean;
  allocationLabel?: string;
  proposal: Proposal;
  simulation?: boolean;
  funding?: { label: string; ask: () => void; disabled: boolean };
  apply: () => void;
  disabled: boolean;
}) {
  const { Current: a, Proposed: b, Differences: diffs } = proposal.Result;
  if (!diffs.length) return null;
  const { Daily: daily, Impact: impact } = proposal.Result;
  const delta = impact.Proposed.Total - impact.Current.Total;
  const periods = [...new Set(diffs.map(d => d.Start))].sort();
  const grouped = periods.length > 1 && diffs.every(d => !!d.New);
  const rows = (grouped ? [] : diffs).map((d) => [
    d.Category + "（" + calendarRange(d.Start, d.End) + "）",
    d.Hold ? previousAllocation(d.Hold) : d.New ? "未設定" : yen(d.Before),
    d.Hold ? allocation(d.Hold) : yen(d.After),
  ]);
  for (const [i, p] of a.Forecast.Periods.entries()) {
    const next = b.Forecast.Periods[i];
    if (!diffs.some((d) => affectedPeriod(p, d))) continue;
    rows.push(
      [calendarDate(p.End) + "残高", final(a, p.End), final(b, p.End)],
      ["最初の不足日", calendarDate(p.FirstGap), calendarDate(next.FirstGap)],
      ["最大不足額", yen(p.MaxGap), yen(next.MaxGap)],
    );
  }
  return (
    <article>
      <h2>{allocationLabel ?? "予算案の比較"}</h2>
      {simulation && <p>ここからは入出金を登録どおりに戻し、予算だけを変更した場合です。</p>}
      {diffs.map(d => d.Hold && <p key={d.ID}>
        {d.Delta !== 0 ? <>
          {d.Category}の総額 {yen(d.Before)} → {yen(d.After)}。使用済み {yen(d.After - d.Hold.Remaining)}、残額 {yen(d.Hold.Remaining)}。購入・引落の記録は変わりません。
        </> : d.Hold.Mode ? <>
          {d.Category}の残り{yen(d.Hold.Remaining)}の配分を変更します。
          予算額{yen(d.Before)}と購入・引落の記録は変わりません。
        </> : <>{calendarDate(d.Hold.Date)} に{d.Category}の残り{yen(d.Hold.Remaining)}を確保します。
        予算額{yen(d.Before)}と支払日未定の扱いは変わりません。</>}
      </p>)}
      {grouped && periods.map(start => {
        const additions = diffs.filter(d => d.Start === start);
        return (
          <details key={start}>
            <summary>
              {calendarRange(start, additions[0].End)} ・ 追加予算 {yen(additions.reduce((total, d) => total + d.After, 0))}
            </summary>
            {additions.map(d => (
              <p key={d.ID}>
                {d.Category}　{yen(d.After)}<br />
                {d.New?.Mode === "rate" ? "1日" + yen(d.New.Yen)
                   : d.New?.Mode === "hold" ? "初日に予算を確保（支払日未定）"
                  : d.New?.Mode === "dated" ? "一括支払日　" + impact.Payments?.find(p => p.ID === d.ID)?.Date
                  : "総額を日割り"}
              </p>
            ))}
          </details>
        );
      })}
      {!grouped && diffs.map(
        (d) =>
          d.New && (
            <p key={d.ID}>
              {d.Category}を追加 ・{" "}
              {d.New.Mode === "rate"
                ? "1日" + yen(d.New.Yen)
                : d.New.Mode === "hold" ? "初日に予算を確保（支払日未定）"
                : d.New.Mode === "dated"
                  ? "一括"
                  : "総額を日割り"}
            </p>
          ),
      )}
      {daily && (
        <>
          <p>
            日割りの対象　{calendarRange(daily.Start, daily.End)}
            <br />
            利用済み{yen(daily.Spent)} ＋ {yen(daily.Yen)} × {daily.Days}日 ＝{" "}
            {yen(daily.Limit)}
          </p>
          {daily.Offset && (
            <p>
              日額だけを変えた場合の追加手取り　
              {yen(daily.Offset.DailyOnly.Total)}
              <br />
              <strong>
                {daily.Offset.Category}の減額　{yen(daily.Offset.Reduction)}
              </strong>
              <br />
              {daily.Offset.Payment} の支払いより前に必要な手取り　
              {yen(daily.Offset.BeforePayment)}
            </p>
          )}
          <strong>
            {delta === 0
              ? "必要な手取りは変わりません"
              : "必要な手取りは" +
                yen(Math.abs(delta)) +
                (delta > 0 ? "増えます" : "減ります")}
          </strong>
        </>
      )}
      <table>
        <thead>
          <tr>
            <th>項目</th>
            <th>現行</th>
            <th>変更案</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, x, y], index) => (
            <tr key={index}>
              <th>{name}</th>
              <td>{x}</td>
              <td>{y}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {!grouped && proposal.Result.Impact.Payments?.map((p) => (
        <p key={p.ID}>
          {diffs.find((d) => d.ID === p.ID)?.Category}の一括支払日　{p.Date}
          {p.Outside && "（予測期間外のため対象外）"}
        </p>
      ))}
      <BudgetImpact version={version} latest={latest} impact={proposal.Result.Impact} current={a} proposed={b} />
      {funding && (
        <p>
          <button disabled={disabled || funding.disabled} onClick={funding.ask}>
            {funding.label}
          </button>
        </p>
      )}
      {simulation && (
        <p>反映するのは予算だけです。仮の副業入金とカードの引落は登録されません。入金予定も変わりません。</p>
      )}
      <button className="primary" disabled={disabled} onClick={apply}>
        {allocationLabel ? allocationLabel + "を反映" : rechecked ? "再試算した案を反映" : "予算に反映"}
      </button>
    </article>
  );
}

type AlertDay = { Date: string; Closing: number; DebitFirstGap: number };
type Alerts = { FirstClosing: AlertDay | null; FirstDebit: AlertDay | null };
type InputNotice = {
  Title: string;
  Detail: string;
  BalanceOnly: boolean;
  CheckFacts: boolean;
  CheckBudgets: boolean;
};
type Notice = {
  card?: boolean;
  comparison?: boolean;
  date: string;
  planned: boolean;
  text: string;
};
function notices(
  { FirstClosing: gap, FirstDebit: debit }: Alerts,
  planned: boolean,
): Notice[] {
  const rows: Notice[] = [];
  const label = planned ? "予算込み" : "必須支出のみ";
  if (gap)
    rows.push({
      date: gap.Date,
      planned,
      text:
        label +
        " ・ " +
        calendarDate(gap.Date) +
        "までに手取り" +
        yen(-gap.Closing) +
        "が必要",
    });
  if (debit)
    rows.push({
      date: debit.Date,
      planned,
      text:
        label +
        " ・ " +
        calendarDate(debit.Date) +
        "は出金が先なら" +
        yen(debit.DebitFirstGap) +
        "不足（補填前）",
    });
  return rows;
}

type PendingSummary = {
  MissingAmount: number;
  MissingDate: number;
  MissingBoth: number;
  Awaiting: number;
};

function pendingLabel(p: PendingSummary) {
  return [
    p.MissingAmount && "金額未確認 " + p.MissingAmount + "件",
    p.MissingDate && "日付未定 " + p.MissingDate + "件",
    p.MissingBoth && "日付・金額とも未定 " + p.MissingBoth + "件",
    p.Awaiting && "確認待ち " + p.Awaiting + "件",
  ].filter(Boolean).join(" ・ ");
}

export function App({ owner = false, trialChat }: {
  owner?: boolean;
  trialChat?: (requestID: string, signal: AbortSignal, send: (signal: AbortSignal) => Promise<Reply>) => Promise<Reply>;
} = {}) {
  const [handoff, transfer] = useState<Handoff>();
  const [weekly, setWeekly] = useState(false);
  const [planning, setPlanning] = useState(false);
  const [historyOnly, setHistoryOnly] = useState(false);
  const [linkRevision, setLinkRevision] = useState(0);
  const calendarAccess = useDayAccess(owner && !KAVALAN_DEMO, "calendar", linkRevision);
  const taskAccess = useDayAccess(owner, "task", linkRevision);
  const [groupExample, setGroupExample] = useState(false);
  const [pendingExpenses, setPendingExpenses] = useState(false);
  const [pendingCards, setPendingCards] = useState(false);
  const [inputNotice, setInputNotice] = useState<InputNotice>();
  const composer = useRef<HTMLInputElement>(null);
  const [warnings, setWarnings] = useState<Notice[]>([]);
  const [flow, setFlow] = useState<{
    comparison?: boolean;
    card?: boolean;
    date: string;
    planned: boolean;
  } | null>(null);
  const request = useRef(0);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const [purchases, setPurchases] = useState(false);
  const [diary, setDiary] = useState(false);
  const [serviceEnd, setServiceEnd] = useState<ServiceEnd>();
  const [chatPending, setChatPending] = useState<{ key: string; version: string; question?: string }>();
  const [restoredQuestion, setRestoredQuestion] = useState(false);
  const [trialDraft, setTrialDraft] = useState<TrialDraft>();
  const [importing, setImporting] = useState<"input" | "pending">();
  const [pendingInfo, setPendingInfo] = useState<PendingSummary>();
  const [period, setPeriod] = useState({
    Start: "",
    End: "",
    Through: "",
  });
  const [budgets, setBudgets] = useState<Budget[]>([]);
  const [version, setVersion] = useState("");
  const latestVersion = useRef("");
  const [messages, setMessages] = useState<Message[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [registrationRevision, bumpRegistration] = useState(0);
  const ownerTask = useOwnerTask(taskAccess, () => bumpRegistration(v => v + 1));
  const plan = usePlan(busy);
  const consultation = !owner || (plan.enabled === true && plan.ready);
  const lifetime = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    return () => controller.abort();
  }, []);
  const [error, setError] = useState("");
  const [lookup, setLookup] = useState<{ ThreadID: string; RequestID: string; Revision: number; Version: string; external: boolean }>();
  const [recoverQuestion, setRecoverQuestion] = useState(false);
  const [retry, setRetry] = useState<Token | null>(null);
  const [thread, setThread] = useState({ ThreadID: "", Revision: 0 });
  const lastReply = messages.at(-1)?.reply;
  const outdatedExpense = !!version && (lastReply?.ExpensePlans?.length ?? 0) > 1 && lastReply?.Version !== version;
  const bottom = useRef<HTMLDivElement>(null);

  async function refresh() {
    const id = ++request.current;
    try {
      const res = await apiFetch("/v1/cashflow", { cache: "no-store" });
      if (!res.ok) throw new Error();
      const info: {
        Version: string;
        Budgets: (Budget & { Start: string; End: string })[] | null;
        WithoutIncome?: IncomeComparison;
        AwaitingExpenses?: IncomeComparison;
        CardRisk?: IncomeComparison;
        Pending?: PendingSummary;
        InputNotice?: InputNotice;
        RequiredAlerts: Alerts;
        PlannedAlerts: Alerts;
        Planned: {
          Periods: { Start: string; End: string }[];
        };
      } = await res.json();
      if (id !== request.current) return;
      setGroupExample(info.Planned.Periods.some(p =>
        ["食費", "日用品", "交際費"].every(category =>
          !(info.Budgets ?? []).some(b => b.Category === category && b.Start <= p.End && b.End >= p.Start)
        )
      ));
      setInputNotice(info.InputNotice);
      setPendingInfo(info.Pending);
      setPendingExpenses(!!info.AwaitingExpenses);
      setPendingCards(!!info.CardRisk);
      setWarnings([
        ...notices(info.PlannedAlerts, true),
        ...notices(info.RequiredAlerts, false),
        ...incomeNotices(info.WithoutIncome),
        ...incomeNotices(info.CardRisk, true),
      ]);
      setRefreshFailed(false);
      latestVersion.current = info.Version;
      setVersion(info.Version);
      const current = info.Planned.Periods[0];
      setPeriod({ ...current, Through: info.Planned.Periods.at(-1)!.End });
      setBudgets(
        (info.Budgets ?? []).filter(
          (b) => b.Start <= current.Start && b.End >= current.Start,
        ),
      );
      return info.Version;
    } catch (e) {
      if (id !== request.current) return;
      setInputNotice(undefined);
      setWarnings([]);
      setGroupExample(false);
      setPendingInfo(undefined);
      setPendingExpenses(false);
      setPendingCards(false);
      setRefreshFailed(true);
      throw e;
    }
  }
  useEffect(() => {
    const load = () => void refresh().catch(() => {});
    const resume = () => {
      if (document.visibilityState === "visible") load();
    };
    const restore = (event: PageTransitionEvent) => {
      if (event.persisted) load();
    };
    load();
    document.addEventListener("visibilitychange", resume);
    window.addEventListener("pageshow", restore);
    return () => {
      request.current++;
      document.removeEventListener("visibilitychange", resume);
      window.removeEventListener("pageshow", restore);
    };
  }, []);
  useEffect(() => {
    if (messages.length || error) bottom.current?.scrollIntoView({ block: "end" });
    else if (!busy) bottom.current?.parentElement?.scrollTo({ top: 0 });
  }, [messages, busy, error, outdatedExpense]);
  function reset(keepQuestion = false) {
    setLookup(undefined);
    setVersion("");
    setThread({ ThreadID: "", Revision: 0 });
    setMessages([]);
    if (!keepQuestion) {
      setInput("");
      setRestoredQuestion(false);
    }
    setRecoverQuestion(keepQuestion);
    setError("");
    setRetry(null);
    setBusy(true);
    refresh().then(() => setRecoverQuestion(false))
      .catch(() => setError("予算を取得できませんでした。"))
      .finally(() => setBusy(false));
  }
  async function recheckExpense(number: number) {
    const amount = lastReply?.ExpensePlans?.[number]?.Amount;
    if (!lastReply || !amount || !outdatedExpense || busy || retry || error) return;
    setBusy(true);
    try {
      const { ThreadID, Reply: reply } = await post<{ ThreadID: string; Reply: Reply }>(
        "recheck/expense", { ...thread, Version: lastReply.Version, Number: number, OperationID: crypto.randomUUID() },
      );
      const rows = reply.ExpensePlans ?? [];
      const validResult = reply.ExpenseHeld
        ? !!ThreadID && rows.length === 0 && reply.DraftChoices?.length === 2
        : ThreadID ? rows.length === 2 && rows[0].Amount === 0 && rows[1].Amount === amount : rows.length === 0;
      if (!reply.Rechecked || !reply.Version || reply.Version === lastReply.Version ||
        !validResult || (ThreadID && reply.Revision !== 1) ||
        (await refresh()) !== reply.Version) throw new Error();
      setRecoverQuestion(false);
      setThread({ ThreadID, Revision: reply.Revision });
      setMessages(m => [...m, { text: reply.Text, reply }]);
      if (!ThreadID) setError("最新の家計で相談し直してください。");
    } catch {
      setError("再試算できませんでした。最新の家計で相談し直してください。");
    } finally {
      setBusy(false);
    }
  }
  async function send(q: string, keepInput = false) {
    if (outdatedExpense) return;
    if (!consultation || !plan.ready || busy || !q.trim() || retry || error) return;
    if (!version) {
      if (!keepInput) setInput(q);
      setRecoverQuestion(true);
      setError("家計を読み込めませんでした。質問は送信していません。");
      return;
    }
    setBusy(true);
    setRestoredQuestion(false);
    if (!keepInput) setInput("");
    setMessages((m) => [...m, { text: q, user: true }]);
    let attempted = false;
    try {
      const signal = lifetime.current?.signal;
      if (owner) {
        if (!signal || signal.aborted || refreshFailed) throw Error("409");
        if (thread.ThreadID) await verifySession(thread, version, signal);
        else {
          const res = await apiFetch("/v1/plan", { signal });
          const current = res.ok && await res.json();
          if (current?.Enabled !== true || current?.Connected !== true || current.Welcome) throw Error("409");
        }
      }
      const id =
        thread.ThreadID ||
        (await post<{ ThreadID: string }>("threads", {})).ThreadID;
      if (owner && (signal?.aborted || latestVersion.current !== version)) throw Error("409");
      const RequestID = crypto.randomUUID();
      if (version) setLookup({ ThreadID: id, RequestID, Revision: thread.Revision + 1, Version: version, external: !!plan.enabled });
      attempted = true;
      const ask = (active?: AbortSignal) => post<Reply>(
        "consult/chat",
        {
          ThreadID: id,
          Revision: thread.Revision,
          ExpectedVersion: version,
          Question: q,
          RequestID,
        },
        plan.enabled,
        active,
      );
      const reply = owner && trialChat && signal ? await trialChat(RequestID, signal, ask) : await ask();
      if (reply.Version !== version || latestVersion.current !== version || reply.Revision !== thread.Revision + 1)
        throw new Error("409");
      setLookup(undefined);
      setThread({ ThreadID: id, Revision: reply.Revision });
      setMessages((m) => [
        ...m,
        {
          text: reply.Text,
          reply,
        },
      ]);
    } catch (e) {
      if (!keepInput) setInput(q);
      setRecoverQuestion(true);
      const status = e instanceof Error ? e.message : "";
      if (status === "409") {
        setLookup(undefined);
        if ((lastReply?.ExpensePlans?.length ?? 0) > 1 && lastReply) {
          const current = await refresh().catch(() => undefined);
          if (current && current !== lastReply.Version) {
            setMessages(m => m.at(-1)?.user ? m.slice(0, -1) : m);
            return;
          }
        }
      }
      const reason = status === "429" ? "利用上限に達しました。時間をおいてお試しください。"
        : status === "401" ? "接続状態を確認してください。"
        : status === "409" ? "家計または相談が更新されました。"
        : status === "504" ? "回答が制限時間に間に合いませんでした。"
        : "回答を取得できませんでした。";
      const delivery = attempted && plan.enabled && !trialChat
        ? "外部AIが質問を受け取ったか確認できません。"
        : "この質問は外部AIに送信していません。";
      setError(reason + delivery + "今回の質問で家計は変更されていません。自動で再送しません。");
      if (plan.enabled && ["401", "429", "409"].includes(status)) await plan.refresh();
    } finally {
      setBusy(false);
    }
  }
  async function retrieve() {
    if (!lookup || busy || retry || !recoverQuestion) return;
    setBusy(true);
    try {
      const { external, ...key } = lookup;
      const reply = await post<Reply>("consult/reply", key, external);
      if (reply.Version !== key.Version || reply.Version !== latestVersion.current || reply.Revision !== key.Revision)
        throw new Error("409");
      setThread({ ThreadID: key.ThreadID, Revision: reply.Revision });
      setLookup(undefined);
      setInput("");
      setError("");
      setRecoverQuestion(false);
      setMessages(m => [...m, { text: reply.Text, reply }]);
    } catch {
      setError("回答を確認できませんでした。質問は再送していません。");
    } finally {
      setBusy(false);
    }
  }
  async function adopt(token: Token) {
    if (busy) return;
    setBusy(true);
    setRetry(null);
    setError("");
    try {
      const result = await post<Receipt & { Differences: Diff[] }>(
        "confirm",
        token,
      );
      setVersion("");
      setThread({ ThreadID: "", Revision: 0 });
      setMessages((m) => [
        ...m,
        {
          saved: result,
          text:
            result.Differences.map(
              (d) =>
                d.Hold && d.Delta !== 0 ? calendarDate(d.Start) + " からの" + d.Category + "を総額" + yen(d.After) + "に変更しました。残額は" + yen(d.Hold.Remaining) + "です（" + allocation(d.Hold) + "）。" :
                d.Hold?.Mode ? calendarDate(d.Start) + " からの" + d.Category + "の残り" + yen(d.Hold.Remaining) + "の配分を変更しました。変更後は" + allocation(d.Hold) + "です。" :
                d.Hold ? calendarDate(d.Hold.Date) + " に" + d.Category + "の残り" + yen(d.Hold.Remaining) + "を確保しました。" :
                calendarDate(d.Start) +
                "からの" +
                d.Category +
                "を" +
                yen(d.After) +
                (d.New ? "で追加しました。" : "に変更しました。"),
            ).join("") +
            result.Current.Forecast.Periods.filter((p) =>
              result.Differences.some(
                (d) => affectedPeriod(p, d),
              ),
            )
              .map(
                (p) =>
                  calendarDate(p.End) +
                  "の残高見込みは" +
                  final(result.Current, p.End) +
                  "です。",
              )
              .join(""),
        },
      ]);
      await refresh().catch(() =>
        setError("反映済みです。最新の予算を再読み込みしてください。"),
      );
    } catch (e) {
      if (e instanceof Error && e.message === "409") {
        try {
          const { ThreadID, Reply: reply } = await post<{ ThreadID: string; Reply: Reply }>("recheck", token);
          if (!reply.Rechecked || (await refresh()) !== reply.Version) throw new Error();
          setThread({ ThreadID, Revision: reply.Revision });
          setMessages(m => [...m, { text: reply.Text, reply }]);
          if (!ThreadID) setError("最新の内容で新しい相談を始めてください。");
        } catch {
          setError("最新の家計と照合できませんでした。再読み込みして相談し直してください。");
        }
      } else if (e instanceof Error && ["404", "422"].includes(e.message)) {
        setError("この案は反映できません。最新の予算で相談し直してください。");
      } else {
        setRetry(token);
        setError("通信が途切れました。同じ操作で結果を確認できます。");
      }
    } finally {
      setBusy(false);
    }
  }
  if (weekly)
    return (
      <Weekly
        open={(v) => {
          transfer(v);
          setWeekly(false);
          setPlanning(true);
        }}
        initial={period.Start}
        close={() => setWeekly(false)}
      />
    );
  if (planning && owner && handoff)
    return (
      <DayTrial activity={handoff} close={() => {
        transfer(undefined);
        setPlanning(false);
        setWeekly(true);
      }} />
    );
  if (planning)
    return (
      <DayPlanner
        historyOnly={historyOnly}
        handoff={handoff}
        ai={!!plan.enabled && plan.ready}
        close={() => {
          transfer(undefined);
          setPlanning(false);
        }}
      />
    );
  if (flow !== null)
    return (
      <Cashflow
        onIncomeSaved={reset}
        initial={flow.date}
        initialPlanned={flow.planned}
        compare={flow.comparison}
        card={flow.card}
        close={() => {
          setFlow(null);
          void refresh().catch(() => {});
        }}
      />
    );
  if (purchases)
    return (
      <Purchases
        close={(changed) => {
          setPurchases(false);
          if (changed) reset();
        }}
      />
    );
  if (diary)
    return (
      <Diary
        owner={owner}
        close={(changed) => {
          setDiary(false);
          if (changed) reset();
        }}
      />
    );
  if (serviceEnd)
    return (
      <ScheduleEditor
        serviceEnd={serviceEnd}
        close={changed => {
          setServiceEnd(undefined);
          if (changed) reset();
        }}
      />
    );
  if (importing || trialDraft || chatPending)
    return (
      <Intake
        pendingTarget={chatPending}
        startPending={importing === "pending"}
        trialDraft={trialDraft}
        ai={!owner && plan.enabled && plan.ready}
        refreshConnection={plan.refresh}
        start={period.Start}
        end={period.Through}
        close={(changed) => {
          setChatPending(undefined);
          setImporting(undefined);
          setTrialDraft(undefined);
          if (changed && chatPending?.question) {
            setInput(chatPending.question);
            setRestoredQuestion(true);
            reset(true);
          } else if (changed) reset();
          else if (importing === "pending") void refresh().catch(() => {});
        }}
      />
    );
  return (
    <main>
      <header>
        <div>
          <small>KAVALAN{!owner && "　/　DEMO"}</small>
          <h1>{owner ? "日々の記録と家計" : "予算を相談"}</h1>
        </div>
        {consultation && <button disabled={busy || !!retry} onClick={() => reset()}>
          ＋ 新しい相談
        </button>}
      </header>
      <div className="context">
        <strong>
          {period.Start
            ? calendarRange(period.Start, period.End)
            : "期間を取得中"}
        </strong>
        <span>
          {trialChat ? "端末での模擬相談" : owner ? (consultation ? "本人用・ChatGPT" : "本人用・外部AI未接続") : plan.enabled === undefined
            ? "接続を確認中"
            : plan.enabled
              ? "架空データ・ChatGPT"
              : "架空データ・模擬応答"}
        </span>
        <button disabled={busy || !!retry} onClick={() => setDiary(true)}>
          日々の記録
        </button>
        <button disabled={busy || !!retry || !version} onClick={() => setWeekly(true)}>
          週の振り返り
        </button>
        <button disabled={busy || !!retry} onClick={() => {
          setHistoryOnly(owner && !calendarAccess);
          setPlanning(true);
        }}>
          {owner && !calendarAccess ? "予定の確定履歴" : "予定を組む"}
        </button>
        <button
          disabled={busy || !!retry}
          onClick={() => setFlow({ date: "", planned: true })}
        >
          資金繰り
        </button>
        <button
          disabled={busy || !!retry || !version}
          onClick={() => setImporting("input")}
        >
          入出金を入力
        </button>
      </div>
      <section aria-live="polite">
        {owner && <PendingRegistrations revision={registrationRevision} />}
        {owner && <Destinations onChange={() => setLinkRevision(v => v + 1)} />}
        {ownerTask}
        {!owner && plan.controls}
        {refreshFailed && (
          <button
            className="home-warning"
            onClick={() => void refresh().catch(() => {})}
          >
            最新の資金繰りを取得できません。再読み込み
          </button>
        )}
        {warnings.map((w) => (
          <button
            key={w.text}
            className="home-warning"
            disabled={busy || !!retry}
            onClick={() => setFlow(w)}
          >
            {w.text}　詳細 ›
          </button>
        ))}
        {inputNotice && (
          <aside className="input-notice">
            <strong>{inputNotice.Title}</strong>
            <small>{calendarRange(period.Start, period.Through)}</small>
            <p>{inputNotice.Detail}</p>
            {inputNotice.CheckFacts && (
              <button disabled={busy || !!retry || !version} onClick={() => setImporting("input")}>
                入出金を追加
              </button>
            )}
            {!owner && inputNotice.CheckBudgets && (
              <button disabled={busy || !!retry || !plan.ready || recoverQuestion}
                onClick={() => composer.current?.focus()}>
                生活費を相談
              </button>
            )}
          </aside>
        )}
        {pendingInfo && (
          <button
            className="home-warning"
            disabled={busy || !!retry || !version}
            onClick={() => setImporting("pending")}
          >
            <strong>残高に含めていない予定を確認　›</strong>
            <br />
            {pendingLabel(pendingInfo)}
          </button>
        )}
        <div className="summary">
          {budgets.map((b) => (
            <div key={b.Category}>
              {b.Category}
              <b>{yen(b.Limit)}</b>
              <small>残り {yen(b.Limit - b.Spent)}</small>
            </div>
          ))}
          <button disabled={busy || !!retry} onClick={() => setPurchases(true)}>
            購入実績と予算残
          </button>
        </div>
        {consultation && <>
        {owner && !thread.ThreadID && !messages.length && version && (
          <RecentConsultations key={version} version={version}
            disabled={busy || refreshFailed || !!retry || !!error || !!input}
            select={card => {
              if (card.Version !== latestVersion.current) return;
              setThread({ ThreadID: card.ThreadID, Revision: card.Revision });
              setMessages([{ text: "「" + card.Title + "」の続きです。前の回答はここには表示されません。" }]);
              composer.current?.focus();
            }}
          />
        )}
        <p>
          予算の変更や買い物について相談できます。
          <br />
          支出方針は「購入実績と予算残」で編集できます。
        </p>
        {!owner && !restoredQuestion && <>
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() =>
              send("食費を維持して、交際費は副業なしでいくら使える？")
            }
          >
            食費を維持して、交際費は副業なしでいくら使える？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("食費は1日いくら使える？")}
          >
            食費は1日いくら使える？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("食費を維持して日用品と交際費にいくら使える？")}
          >
            食費を維持して日用品と交際費にいくら使える？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("食費を1日1,200円にしたい")}
          >
            食費を1日1,200円にしたい ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("未設定の食費を1日1,200円で試算")}
          >
            未設定の食費を1日1,200円で試算 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("未設定の交通費を4,800円で試算")}
          >
            未設定の交通費を4,800円で試算 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("未配分の予算を確認")}
          >
            未配分の予算を確認 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("確保済みの予算を変更")}
          >
            確保済みの予算を変更 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("日割り・一括の予算を変更")}
          >
            日割り・一括の予算を変更 ↗
          </button>
        )}
        {!messages.length && groupExample && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円")}
          >
            未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("食費を1日1,200円にして交際費で調整")}
          >
            食費を1日1,200円にして交際費で調整 ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("交際費を14,800円にしたら？")}
          >
            交際費を14,800円にしたら？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("翌月の交際費の予算と方針は？")}
          >
            翌月の交際費の予算と方針は？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("今月と翌月の食費を比べて")}
          >
            今月と翌月の食費を比べて ↗
          </button>
        )}
        {!messages.length && (
          <button className="example" disabled={busy || !plan.ready}
            onClick={() => send("今月と翌月の購入実績とカード引落を比べて")}>
            今月と翌月の購入実績とカード引落を比べて ↗
          </button>
        )}
        {!messages.length && (
          <button className="example" disabled={busy || !plan.ready}
            onClick={() => send("今月の購入実績と資金移動を比べて")}>
            今月の購入実績と資金移動を比べて ↗
          </button>
        )}
        {!messages.length && (
          <button className="example" disabled={busy || !plan.ready}
            onClick={() => send("今月と翌月の購入実績と資金移動を比べて")}>
            今月と翌月の購入実績と資金移動を比べて ↗
          </button>
        )}
        {!messages.length && (
          <button className="example" disabled={busy || !plan.ready}
            onClick={() => send("今月と翌月の継続支出を比べて")}>
            今月と翌月の継続支出を比べて ↗
          </button>
        )}
        {!messages.length && (
          <button className="example" disabled={busy || !plan.ready}
            onClick={() => send("次に増額する支出は？")}>
            次に増額する支出は？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("食費で外食に1200円使っていい？")}
          >
            食費で外食に1,200円使っていい？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("副業はいつまでにいくら必要？")}
          >
            副業はいつまでにいくら必要？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() =>
              send("4月12日に副業の手取り3,000円が入ったらあといくら必要？")
            }
          >
            4月12日に副業の手取り3,000円が入ったらあといくら必要？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("4月15日から4月16日までの給与の照合結果は？")}
          >
            4月15日から4月16日までの給与の照合結果は？ ↗
          </button>
        )}
        {!messages.length && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("見込み入金をすべて除くと副業はいくら必要？")}
          >
            見込み入金をすべて除くと副業はいくら必要？ ↗
          </button>
        )}
        {!messages.length && pendingExpenses && version && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() => send("確認待ちの支出を含めると副業はいつまでにいくら必要？")}
          >
            確認待ちの支出を含めると副業はいつまでにいくら必要？ ↗
          </button>
        )}
        {!messages.length && pendingCards && version && (
          <button
            className="example"
            disabled={busy || !plan.ready}
            onClick={() =>
              send("未確認分を別払いにして見込み入金も除くと副業はいくら必要？")
            }
          >
            未確認分を別払いにして見込み入金も除くと副業はいくら必要？ ↗
          </button>
        )}
        </>}
        {messages.map(({ user, text, reply, saved }, i) => (
          <PendingEdit.Provider key={i} value={
            !busy && !error && !input && !retry && version && reply?.Version === version
              ? { version, open: key => setChatPending({
                  key, version, question: messages[i - 1]?.user ? reply?.ReaskQuestion || messages[i - 1].text : undefined,
                }) }
              : null
          }>
          <div className={user ? "user" : "answer"}>
            {reply && version && reply.Version !== version && !(i === messages.length - 1 && outdatedExpense) && (
              <p role="status">家計の更新前の回答です。最新の残高や必要額は新しい相談で確認してください。</p>
            )}
            {reply?.FactWindows?.map(window => (
              <div key={window.End} className="fact-window">
                {window.Warning && <strong>{window.Warning}</strong>}
                <details>
                  <summary>試算前の入出金　{calendarRange(window.Start, window.End)}</summary>
                  <p>入金　確定 {window.ConfirmedIncome}件 ・ 見込み {window.EstimatedIncome}件</p>
                  <p>出金　確定 {window.ConfirmedExpense}件 ・ 見込み {window.EstimatedExpense}件</p>
                  <small>回答時点の登録分です。生活費の予算と仮の変更は含みません。</small>
                  {window.Periods && window.Periods.length > 1 && <PeriodCounts rows={window.Periods} />}
                </details>
              </div>
            ))}
            {!!reply?.BudgetChecks?.length && <ChatBudgetChecks checks={reply.BudgetChecks} />}
            <p style={{ whiteSpace: "pre-line" }}>{text}</p>
            {saved && <BudgetReceipt saved={saved} version={version} />}
            {reply?.Sources && (
              <details className="consult-sources">
                <summary>照会と試算（{reply.Sources.length}件）</summary>
                <p>
                  {reply.Disclosure?.Route === "local"
                    ? "今回はアプリ内で処理しました。外部AIへの送信はありません。"
                    : reply.Disclosure?.Route === "demo"
                      ? "ローカルの模擬応答です。外部AIへの送信はありません。"
                      : reply.Disclosure?.Route === "chatgpt"
                        ? `ChatGPTに質問を送信しました。通信は${reply.Disclosure.Calls}回、送信した会話履歴は${reply.Disclosure.Previous}往復分、照会・試算結果は${reply.Disclosure.Results}件です。`
                        : "この回答の外部AIへの送信状況は確認できません。"}
                </p>
                <ol>
                  {reply.Sources.map((source, j) => (
                    <li key={j}>
                      <strong>{source.Title}</strong>
                      <br />
                      {source.Scope}
                      <br />
                      <span className="source-detail">{source.Detail}</span>
                      {source.FactQuery && (
                        <FactEvidence
                          query={source.FactQuery}
                          version={reply.Version}
                        />
                      )}
                    </li>
                  ))}
                </ol>
              </details>
            )}
            {reply?.ExpensePlans && (
              <ExpenseSchedules rows={reply.ExpensePlans} version={version}
                open={i === messages.length - 1 && !busy && !error && !retry && !input && reply.Version === version
                  ? setTrialDraft : undefined} />
            )}
            {reply?.Spending?.map((row, j) => <SpendingCard key={j} row={row} />)}
            {reply?.BudgetPairs?.map((pair, j) => (
              <BudgetPairCard key={j} pair={pair} />
            ))}
            {(reply?.PairPrompt === "month" || reply?.CardPrompt) &&
              i === messages.length - 1 &&
              (reply.CardPrompt === "date"
                ? ["カードの引落日", "副業の最短入金日", "変更しない"]
                : reply.CardPrompt === "yen"
                  ? ["カード払いの金額", "手数料", "変更しない"]
                  : ["今月だけ変更して", "翌月だけ変更して"]
              ).map((choice) => (
                <button
                  key={choice}
                  className="example"
                  disabled={
                    busy || !!error || !!retry || !plan.ready || !!input
                  }
                  onClick={() => send(choice)}
                >
                  {choice}
                </button>
              ))}
            {reply?.Rooms?.map((r, j) => (
              <RoomCard key={reply.Version + "/" + j} room={r} version={reply.Version} />
            ))}
            {reply?.Rooms?.length === 1 &&
              !reply.Proposals?.length &&
              i === messages.length - 1 &&
              roomChoices(reply.Rooms[0]).map((choice) => (
                <button
                  key={choice}
                  className="example"
                  disabled={
                    busy || !!error || !!retry || !plan.ready || !!input
                  }
                  onClick={() => send(choice)}
                >
                  {choice}
                </button>
              ))}
            {i === messages.length - 1 && (reply?.DraftChoices ?? reply?.SpendingChoices)?.map(choice => (
              <button
                key={choice}
                className="example"
                disabled={busy || !!error || !!retry || !plan.ready || (!!input && !reply?.ExpenseHeld)}
                onClick={() => send(choice, !!input && !!reply?.ExpenseHeld)}
              >
                {choice}
              </button>
            ))}
            {reply?.Funding?.map((r, j) => (
              <FundingCard
                key={j}
                data={r}
                openIncome={!input && !error && reply.Funding?.length === 1 ? setTrialDraft : undefined}
                onDistinct={updated => setMessages(all => all.map((message, index) =>
                  index === i && message.reply === reply
                    ? { ...message, reply: { ...reply, Funding: reply.Funding!.map((plan, k) => k === j ? updated : plan) } }
                    : message
                ))}
                sendTrial={
                  i === messages.length - 1 &&
                  (r.BudgetPreview || (r.Through && !r.IncludeAwaitingExpenses)) &&
                  !busy &&
                  !retry &&
                  plan.ready &&
                  !error &&
                  !input
                    ? (message) => send(message)
                    : undefined
                }
                allowCheck={
                  i === messages.length - 1 &&
                  version === r.Version &&
                  !busy &&
                  !retry
                }
              />
            ))}
            {i === messages.length - 1 && reply?.DelayIncome && (
              <button
                className="example"
                disabled={busy || !!error || !!retry || !!input || reply.DelayIncome.Version !== version}
                onClick={() => setTrialDraft(reply.DelayIncome)}
              >
                入金日の訂正候補を確認
              </button>
            )}
            {i === messages.length - 1 && reply?.TrialIncome && (
              <button
                className="example"
                disabled={busy || !!error || !!retry || !!input || reply.TrialIncome.Version !== version}
                onClick={() => setTrialDraft(reply.TrialIncome)}
              >
                副業の入金候補を確認
              </button>
            )}
            {reply?.Advice?.map((a, j) => (
              <ShoppingCard key={j} a={a} />
            ))}
            {i === messages.length - 1 && reply?.ServiceEnds?.map(end => end.Question ? (
              <p key={end.Category}>{end.Category}　{end.Question}</p>
            ) : (
              <button
                key={end.Category}
                className="example"
                disabled={busy || !!error || !!retry || !!input || end.Version !== version}
                onClick={() => setServiceEnd(end)}
              >
                {end.Category}の最終利用日を確認
              </button>
            ))}
            {reply?.Proposals?.map((p, j) => (
              <Card
                key={j}
                version={reply.Version}
                latest={version}
                rechecked={reply.Rechecked}
                allocationLabel={reply.Reallocated ? (j === 0 ? "元の配分" : "最新の配分") : undefined}
                proposal={p}
                simulation={reply.Funding?.some(r =>
                  r.BudgetPreview && !!(r.TrialNet || r.HeldTrial || r.Moves?.length || r.Delays?.length)
                )}
                funding={
                  i === messages.length - 1 && !reply.Funding?.length
                    ? {
                        label:
                          (reply.Proposals!.length === 1
                            ? "この案"
                            : j + 1 + "案目") + "の入金期限を確認",
                        ask: () =>
                          send(
                            (reply.Proposals!.length === 1
                              ? "この案"
                              : j + 1 + "案目") + "だと副業はいくら必要？",
                          ),
                        disabled: !!retry || !plan.ready || !!input,
                      }
                    : undefined
                }
                disabled={busy || !!error || i !== messages.length - 1}
                apply={() =>
                  adopt({
                    ...thread,
                    Version: reply.Version,
                    Number: j + 1,
                    OperationID: crypto.randomUUID(),
                  })
                }
              />
            ))}
          </div>
          </PendingEdit.Provider>
        ))}
        {outdatedExpense && !error && (
          <div className="recheck-expense">
            <strong role="status">家計が更新されました</strong>
            <p>同じ支払日と期限で再試算する支出を選んでください。</p>
            {recoverQuestion && <p>質問は入力欄に残しました。自動では再送しません。
              {plan.enabled && !trialChat && "外部AIが質問を受け取ったか確認できません。"}</p>}
            {lastReply?.ExpensePlans?.slice(1).map((row, index) => (
              <button key={row.Amount} disabled={busy || !!retry}
                onClick={() => recheckExpense(index + 1)}>{yen(row.Amount)}の支出を再試算</button>
            ))}
          </div>
        )}
        {busy && <p>計算しています…</p>}
        {error && (
          <div role="alert">
            {error}
            {recoverQuestion && lookup && <>
              <button disabled={busy} onClick={retrieve}>作成済みの回答を確認</button>
              <p>質問は再送しません。回答は作成後15分間、家計の更新前まで確認できます。</p>
            </>}
            {recoverQuestion && <p>新しい相談には質問だけを引き継ぎます。前の会話に依存する条件は送信前に補ってください。</p>}
            <button
              onClick={() => (retry ? adopt(retry) : reset(recoverQuestion))}
              disabled={busy}
            >
              {retry ? "結果を確認" : recoverQuestion ? "質問を残して相談し直す" : "再読み込み"}
            </button>
          </div>
        )}
        </>}
        <div ref={bottom} />
      </section>
      {consultation && <footer>
        {restoredQuestion && (
          <div role="status">質問を入力欄に戻しました。送信前に質問の期限を確認し、必要な条件を補ってください。</div>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            send(input);
          }}
        >
          <input
            disabled={!plan.ready || busy || recoverQuestion || (owner && refreshFailed)}
            ref={composer}
            aria-label="予算を相談"
            maxLength={500}
            placeholder="費目と金額を入力"
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <button
            aria-label="送信"
            disabled={outdatedExpense || !plan.ready || busy || !!error || !input.trim() || (owner && refreshFailed)}
          >
            ↑
          </button>
        </form>
        <small>
          {trialChat ? "架空データで試します。外部AIには送信しません。" : owner ? "相談時に、質問・会話履歴と必要な記録をChatGPTに送ります。" : plan.enabled === false
            ? "デモ用の数字を入力してください。外部AIには送信しません。"
            : "相談時に質問・会話と関連する家計情報をOpenAIに送ります。架空データ専用です。"}
        </small>
      </footer>}
    </main>
  );
}
