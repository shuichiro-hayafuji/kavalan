import { apiFetch } from "./transport";
import { FactComplete, pendingNotice, type FactResult } from "./fact-receipt";
import { FactCoverage } from "./fact-coverage";
import { useEffect, useState } from "react";
import { post, final, date, yen, increaseSummary, type FundingIncrease, type Report } from "./api";
import { MatchedPayments, useMatching, type Pair } from "./reconcile";

type Rule = {
  ID: string;
  Category: string;
  First: string;
  Last: string;
  Card: string;
  Every: number;
  MonthsLater: number;
  PaymentDay: number;
  Yen: number;
  ByMonth: Record<string, number> | null;
  Exceptions: Record<
    string,
    { Skip: boolean; Payment: string; Yen: number | null }
  > | null;
};
export type Trace = {
  StatementKey?: string;
  LastImport?: { Confirmed: string; Selected: number };
};
export function PreviousImport({ LastImport }: Trace) {
  return LastImport ? (
    <p>
      このファイルの前回の反映　
      {new Date(LastImport.Confirmed).toLocaleString("ja-JP", {
        timeZone: "Asia/Tokyo",
      })}
      （日本時間）・選択 {LastImport.Selected}件
    </p>
  ) : null;
}
export type Invoice = Trace & {
  Preferred: string;
  Targets: { Card: string; New: boolean; ExistingMonth: boolean }[];
  Service: "myjcb" | "amex";
  ScreenVerified: boolean;
  MissingUse: number;
  MissingAmount: number;
  Changed: number;
  PendingPayment?: number;
  SkipCount: number;
  SkipYen: number;
  Card: string;
  Payment: string;
  Amount: number;
  Count: number;
  Refunds: number;
  PriorPayments: number;
  Version: string;
};
export type BillRevision = {
  First: boolean;
  Payment: string;
  Amount: number;
  Confirmed: boolean;
  AllocationChanged: boolean;
};

export function PreviousBill({ previous, total }: { previous?: BillRevision; total: number }) {
  if (!previous) return <small>前回の記録なし</small>;
  if (previous.First) return <small>初回登録</small>;
  const delta = total - previous.Amount;
  return (
    <small>
      前回 {previous.Payment}　{yen(previous.Amount)}（{previous.Confirmed ? "確定" : "見込み"}）
      <br />前回比 {delta > 0 ? "+" : ""}{yen(delta)}
      {previous.AllocationChanged && " ・ 継続利用の内訳を変更"}
    </small>
  );
}

type Bill = {
  Card: string;
  Payment: string;
  Amount: number;
  Confirmed: boolean;
  Included: Record<string, number> | null;
};
type Line = {
  Invoices?: {Payment: string; Amount: number; Confirmed: boolean}[];
  Key: string;
  Category: string;
  Card: string;
  Use: string;
  Payment: string;
  Yen: number;
  Remaining: number;
  Covered: number;
  Review: boolean;
};
type CardPurchase = {
  ID: string;
  Label: string;
  Use: string;
  Payment: string;
  PaymentID: string;
  Amount: number;
  Linked: boolean;
};
type Bundle = {
  ID: string;
  Name: string;
  Original?: number;
  Members: { Rule: string; Category: string; Original: string; Last: string; Reused: boolean; Registered?: number }[];
  Months: { Month: string; Total: number; Delta?: number; Lines: Line[] | null }[] | null;
};

function Bundles({ items }: { items?: Bundle[] }) {
  return items?.map((group) => (
    <details key={group.ID}>
      <summary>合算の内訳 ・ {group.Name}</summary>
      <p>{group.Original == null ? "登録時の月額は記録なし" : "登録時の月額 " + yen(group.Original)}</p>
      {group.Members.map((m) => (
        <p key={m.Rule}>
          {m.Original && m.Original !== m.Category && m.Original + " → "}{m.Category}
          {m.Registered != null && "（登録時 " + yen(m.Registered) + "）"}
          {m.Reused && " ・ 既存の予定を使用"}
          {m.Last && " ・ " + m.Last + "まで"}
        </p>
      ))}
      <small>利用月ごとの合計と登録時との差額です。カード請求に含まれる利用も表示します。残高には重ねて計上しません。</small>
      {group.Months?.map((m) => (
        <details key={m.Month}>
          <summary>{m.Month}　{yen(m.Total)}
            {m.Delta != null && "（" + (m.Delta > 0 ? "+" : "") + yen(m.Delta) + "）"}
          </summary>
          {!m.Lines?.length && <p>利用予定なし</p>}
          {m.Lines?.map((l) => (
            <p key={l.Key}>
              {l.Category}　{yen(-l.Yen)}<br />
              {l.Use} 利用
              {l.Invoices?.map(i => <span key={i.Payment}><br />{i.Payment} 請求に含む {yen(i.Amount)}（{i.Confirmed ? "確定" : "見込み"}）</span>)}
              {l.Remaining !== 0 && <><br />{l.Payment} {l.Review ? "請求への包含を要確認" : "決済予定"} {yen(-l.Remaining)}</>}
            </p>
          ))}
        </details>
      ))}
    </details>
  ));
}

type Move = { PurchaseID: string; From: string; To: string; Fee: number };
const billKey = (b: Bill) => "bill/" + b.Card + "/" + b.Payment.slice(0,7);
type Data = {
  BillHistory?: Record<string, BillRevision>;
  MovableBills?: string[] | null;
  Bundles?: Bundle[];
  Start: string;
  End: string;
  CardPurchases: CardPurchase[] | null;
  Version: string;
  Rules: Rule[] | null;
  Bills: Bill[] | null;
  Lines: Line[] | null;
};
type IncomeOverlap = {
  Token: string;
  Category: string;
  Date: string;
  Month: string;
  Yen: number;
  Existing: { Yen: number; Confirmed: boolean; Included: boolean; Linked: boolean }[];
  CanSkip: boolean;
  Choice: string;
};
type Coverage = { Total: number; FirstDeadline: string };
type Comparison = {
  Current: Coverage;
  Proposed: Coverage;
  WithoutFee?: Coverage;
  FirstIncrease?: FundingIncrease;
  DebitFirstGap: number;
  Relief?: NonNullable<import("./funding").Funding["CardRelief"]>;
};
type Timing = { Planned: Comparison; Required: Comparison; Matched: boolean; Through: string };
type Review = {
  InvoicePayments?: Record<string, NonNullable<Line["Invoices"]>>;
  Postponed?: { Impact?: Timing; Label: string; Use: string; Amount: number; Fee: number; Before: string; After: string };
  IncomeOverlaps?: IncomeOverlap[];
  Bundles?: Bundle[];
  Single?: { Before: Line; After: Line };
  Assigned: CardPurchase[] | null;
  Unresolved: CardPurchase[] | null;
  ID: string;
  Version: string;
  Pairs: Pair[] | null;
  MatchedIncome?: Pair[];
  MatchedDebits?: Pair[];
  Schedule: { Lines: Line[] | null };
  Before: Report;
  After: Report;
  BillDifferences: { Card: string; Month: string; Delta: number; ReleasedFee?: number; Before?: Bill; After: Bill }[] | null;
};
const blankRule = (start: string): Rule => ({
  ID: crypto.randomUUID(),
  Category: "",
  First: start,
  Last: "",
  Card: "",
  Every: 1,
  MonthsLater: 0,
  PaymentDay: 0,
  Yen: 0,
  ByMonth: null,
  Exceptions: null,
});
type BillDraft = { value: Bill; prior?: Bill };
const billLabel = (b: Bill) =>
  b.Card + "　" + b.Payment + "　" + yen(b.Amount) + (b.Confirmed ? "（確定）" : "（見込み）");
const blankBill = (): Bill => ({
  Card: "",
  Payment: "",
  Amount: Number.NaN,
  Confirmed: false,
  Included: null,
});
const month = (s: string) => s.slice(0, 7);
function RuleForm({ r, update }: { r: Rule; update: (r: Rule) => void }) {
  const [key, setKey] = useState(month(r.First));
  const change = (fields: Partial<Rule>) => update({ ...r, ...fields });
  const ex = r.Exceptions?.[key] ?? { Skip: false, Payment: "", Yen: null };
  const exception = (v: typeof ex) => {
    const next = { ...r.Exceptions };
    if (!v.Skip && !v.Payment && v.Yen === null) delete next[key];
    else next[key] = v;
    change({ Exceptions: next });
  };
  return (
    <>
      <label>
        費目
        <input
          value={r.Category}
          placeholder="例　定期券"
          onChange={(e) => change({ Category: e.target.value })}
        />
      </label>
      <label>
        通常額（入金は正、出金は負）
        <input
          type="number"
          value={r.Yen || ""}
          onChange={(e) => change({ Yen: Number(e.target.value) })}
        />
      </label>
      <label>
        初回利用日
        <input
          type="date"
          value={r.First}
          onChange={(e) => {
            change({ First: e.target.value });
            setKey(month(e.target.value));
          }}
        />
      </label>
      <label>
        何か月ごと
        <input
          type="number"
          min="1"
          max="120"
          value={r.Every || ""}
          onChange={(e) => change({ Every: Number(e.target.value) })}
        />
      </label>
      <label>
        最終利用日（継続なら空欄）
        <input
          type="date"
          value={r.Last}
          onChange={(e) => change({ Last: e.target.value })}
        />
      </label>
      <label>
        カード名（口座なら空欄）
        <input
          value={r.Card}
          onChange={(e) =>
            change({
              Card: e.target.value,
              MonthsLater: e.target.value ? (r.Card ? r.MonthsLater : 1) : 0,
              PaymentDay: e.target.value ? r.PaymentDay || 10 : 0,
            })
          }
        />
      </label>
      {r.Card && (
        <>
          <label>
            何か月後に引き落とすか
            <input
              type="number"
              min="0"
              max="12"
              value={r.MonthsLater}
              onChange={(e) => change({ MonthsLater: Number(e.target.value) })}
            />
          </label>
          <label>
            引落日（1〜31）
            <input
              type="number"
              value={r.PaymentDay || ""}
              onChange={(e) => change({ PaymentDay: Number(e.target.value) })}
            />
          </label>
        </>
      )}
      {Object.entries(r.ByMonth ?? {}).map(([m, v]) => (
        <p key={m}>
          毎年{m}月　{yen(v)}
        </p>
      ))}
      <details>
        <summary>毎年、特定の月だけ金額を変える</summary>
        <p>通常額に戻す月は空欄にします。</p>
        {Array.from({ length: 12 }, (_, i) => i + 1).map((m) => (
          <label key={m}>
            {m}月
            <input
              type="number"
              value={r.ByMonth?.[m] ?? ""}
              onChange={(e) => {
                const map = { ...r.ByMonth };
                if (e.target.value) map[m] = Number(e.target.value);
                else delete map[m];
                change({ ByMonth: map });
              }}
            />
          </label>
        ))}
      </details>
      <details>
        <summary>今回だけ休止・支払日や金額を変更</summary>
        {Object.keys(r.Exceptions ?? {}).map((k) => (
          <button key={k} onClick={() => setKey(k)}>
            {k}
          </button>
        ))}
        <label>
          利用年月
          <input
            type="month"
            value={key}
            onChange={(e) => setKey(e.target.value)}
          />
        </label>
        <fieldset disabled={!key}>
          <label>
            <input
              type="checkbox"
              checked={ex.Skip}
              onChange={(e) =>
                exception({ Skip: e.target.checked, Payment: "", Yen: null })
              }
            />
            この回は利用しない
          </label>
          {!ex.Skip && (
            <>
              <label>
                変更後の支払日
                <input
                  type="date"
                  value={ex.Payment}
                  onChange={(e) =>
                    exception({ ...ex, Payment: e.target.value })
                  }
                />
              </label>
              <label>
                変更後の金額
                <input
                  type="number"
                  value={ex.Yen ?? ""}
                  onChange={(e) =>
                    exception({
                      ...ex,
                      Yen: e.target.value ? Number(e.target.value) : null,
                    })
                  }
                />
              </label>
            </>
          )}
        </fieldset>
      </details>
    </>
  );
}

function PostponeComparison({ impact, payment }: { impact: Timing; payment: string }) {
  const [planned, setPlanned] = useState(true);
  const c = planned ? impact.Planned : impact.Required;
  const a = c.Current.FirstDeadline, b = c.Proposed.FirstDeadline;
  return (
    <>
      <h3>延期前後の資金繰り</h3>
      <div role="group" aria-label="支出の範囲">
        <button aria-pressed={planned} className={planned ? "primary" : ""} onClick={() => setPlanned(true)}>予算込み</button>
        <button aria-pressed={!planned} className={!planned ? "primary" : ""} onClick={() => setPlanned(false)}>必須支出のみ</button>
      </div>
      <p><strong>
        {a === b ? (a ? "最初の不足日は " + a + " のままです。" : "期間内の不足なし")
          : "最初の不足日　" + (a || "なし") + " → " + (b || "なし")}
      </strong></p>
      <p>{impact.Through} までに必要な追加手取り<br />
        <strong>{yen(c.Current.Total)} → {yen(c.Proposed.Total)}</strong>
      </p>
      {impact.Matched ? <p>銀行明細との照合も含むため、延期だけの効果は表示していません。</p> : (
        <>
          {c.Relief?.length ? c.Relief.map(w => (
            <p key={w.Start}>
              {w.Start} 時点で必要な手取りの累計が {yen(w.Initial)} 減ります。
              {w.Peak > w.Initial && <>差が最大になるのは {w.PeakDate} で、{yen(w.Peak)} です。</>}
              {w.Ends ? w.Ends + " に延期前と同額以上になります。" : "予測期間の末日まで延期前を下回ります。"}
            </p>
          )) : <p>必要な手取りの累計が減る日はありません。</p>}
          {c.FirstIncrease && <p><strong>{increaseSummary(c.FirstIncrease, "延期前")}</strong></p>}
          {c.WithoutFee && <p>
            追加手数料なしで延期した場合<br />必要な手取り　{yen(c.WithoutFee.Total)}<br />最初の不足日　{c.WithoutFee.FirstDeadline || "なし"}<br />
            手数料による必要額の増加　{yen(c.Proposed.Total - c.WithoutFee.Total)}
          </p>}
        </>
      )}
      {c.DebitFirstGap > 0 && <p><strong>{payment} に引落が入金より先なら {yen(c.DebitFirstGap)} 不足します。</strong></p>}
      <small>日末残高で比較します。見込み入金を含み、未確認の入出金は除きます。</small>
      <h3>請求明細と予算込みの残高</h3>
    </>
  );
}

function PostponeEditor({ data, busy, preview }: {
  data: Data; busy: boolean; preview: (move: Move) => void;
}) {
  const [id, choose] = useState("");
  const [fee, setFee] = useState("");
  const movable = new Set(data.MovableBills ?? []);
  const bills = (data.Bills ?? []).filter(b => movable.has(billKey(b)));
  const options = (p: CardPurchase) => {
    const from = bills.find(b => billKey(b) === p.PaymentID);
    return from ? bills.filter(b => b.Card === from.Card && b.Payment > from.Payment) : [];
  };
  const purchases = (data.CardPurchases ?? []).filter(p => options(p).length);
  const item = purchases.find(p => p.ID === id);
  if (!purchases.length) return null;
  return <article>
    <h2>購入の支払月を延期</h2>
    <p>同じカードの見込み請求の間で購入額を移します。利用月の予算は変わりません。カード会社への手続きは行いません。</p>
    <fieldset disabled={busy}>
      <label>延期する購入
        <select value={id} onChange={e => { choose(e.target.value); setFee(""); }}>
          <option value="">選んでください</option>
          {purchases.map(p => <option key={p.ID} value={p.ID}>{p.Use}　{p.Label}　{yen(p.Amount)} ・ {p.Payment}引落</option>)}
        </select>
      </label>
      {item && <>
        <label>追加手数料（なしは0円）
          <input value={fee} inputMode="numeric" onChange={e => setFee(e.target.value)} />
        </label>
        {options(item).map(b => <button key={billKey(b)} disabled={!/^[0-9]{1,9}$/.test(fee)}
          onClick={() => preview({PurchaseID: item.ID, From: item.PaymentID, To: billKey(b), Fee: Number(fee)})}>
          {b.Card}　{b.Payment}への延期を確認
        </button>)}
      </>}
    </fieldset>
  </article>;
}

function BillForm({
  b,
  update,
  data,
  editing,
  importing,
}: {
  b: Bill;
  update: (b: Bill) => void;
  data: Data;
  editing: boolean;
  importing: boolean;
}) {
  const change = (v: Partial<Bill>) => update({ ...b, ...v });
  const lines =
    data.Lines?.filter(
      (l) => l.Card && l.Card === b.Card && l.Use <= b.Payment,
    ) ?? [];
  return (
    <>
      <label>
        カード名
        <input
          disabled={editing || importing}
          value={b.Card}
          onChange={(e) => change({ Card: e.target.value, Included: null })}
        />
      </label>
      <label>
        引落日
        <input
          type="date"
          value={b.Payment}
          onChange={(e) => change({ Payment: e.target.value })}
        />
      </label>
      <label>
        請求総額（0円以上）
        <input
          type="number"
          min="0"
          value={Number.isNaN(b.Amount) ? "" : b.Amount}
          onChange={(e) => change({ Amount: e.target.valueAsNumber })}
        />
      </label>
      <label>
        <input
          type="checkbox"
          checked={b.Confirmed}
          disabled={importing}
          onChange={(e) => change({ Confirmed: e.target.checked })}
        />
        請求額は確定済み
      </label>
      {!!lines.length && (
        <>
          <h2>請求に含まれる金額</h2>
          <p>
            含まれない場合は0を入力します。同月の内訳が空欄なら、未確認の残額を試算から外します。
          </p>
          {lines.map((l) => (
            <label key={l.Key}>
              {l.Use}　{l.Category}（{yen(-l.Yen)}）
              <input
                type="number"
                min="0"
                max={-l.Yen}
                placeholder="未確認"
                value={b.Included?.[l.Key] ?? ""}
                onChange={(e) => {
                  const map = { ...b.Included };
                  if (e.target.value) map[l.Key] = Number(e.target.value);
                  else delete map[l.Key];
                  change({ Included: map });
                }}
              />
            </label>
          ))}
        </>
      )}
    </>
  );
}

export type PayCorrection = { Key: string; Use: string; Payment: string; Before: number; Amount: number };
export type Correction =
  | { Key: string; pay?: PayCorrection }
  | { Bill: { Card: string; Payment: string; Total: number } };
export type ServiceEnd = {
  Version: string;
  Category: string;
  Last: string;
  RuleID: string;
  Question: string;
};

export function ScheduleEditor({
  serviceEnd,
  direct,
  ai,
  refreshConnection,
  close,
  invoice,
}: {
  serviceEnd?: ServiceEnd;
  ai?: boolean;
  direct?: Correction & { Version: string };
  refreshConnection?: () => Promise<void>;
  invoice?: Invoice;
  close: (changed: boolean) => void;
}) {
  const [saved, setSaved] = useState<FactResult>();
  const [data, setData] = useState<Data>();
  const [explanation, setExplanation] = useState("");
  type Answer = { Label: string; Text: string };
  const [clarify, setClarify] = useState<{text: string; question: string; options: Answer[]}>();
  const [singlePayment, setSinglePayment] = useState("");
  const [singleAmount, setSingleAmount] = useState("");
  const [selectedLine, selectLine] = useState("");
  const [instruction, instruct] = useState("");
  const [change, setChange] = useState<{
    Before: Line;
    After: Line;
    Text: string;
  }>();
  const [usedAI, setUsedAI] = useState(false);
  const [source, setSource] = useState("");
  const [separate, setSeparate] = useState(false);
  const [draft, setDraft] = useState<Rule | Bill>();
  const [choices, setChoices] = useState<Record<string, string>>({});
  const overlap =
    draft &&
    "ID" in draft &&
    !data?.Rules?.some((r) => r.ID === draft.ID) &&
    data?.Rules?.some(
      (r) =>
        r.Category === draft.Category.trim() &&
        (!r.Last || draft.First <= r.Last) &&
        (!draft.Last || r.First <= draft.Last),
    );
  const bill = draft && !("ID" in draft) ? draft : undefined;
  const [original, setOriginal] = useState<Bill>();
  const [extra, setExtra] = useState<BillDraft[]>([]);
  const batch: BillDraft[] = bill ? [{ value: bill, prior: original }, ...extra] : [];
  const bills = batch.map((row) => row.value);
  const targets = new Set(bills.map(billKey));
  const available = data?.CardPurchases?.filter(
    (c) => !c.Linked && c.PaymentID.startsWith("purchase/") &&
      bills.some((b) => c.Use <= b.Payment),
  ) ?? [];
  const required = (c: CardPurchase) => bills.some(
    (b) => c.Use <= b.Payment && month(c.Payment) === month(b.Payment),
  );
  const missing = targets.size === bills.length && bills.every((b) => b.Card.trim() && b.Payment) &&
    available.some((c) => required(c) && !choices[c.ID]);
  const [review, setReview] = useState<Review>();
  const [op, setOp] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const match = useMatching();
  const [income, setIncome] = useState<IncomeOverlap[]>([]);
  const [decisions, setDecisions] = useState<Record<string, string>>({});
  const resetIncome = () => {
    setIncome([]);
    setDecisions({});
  };
  const chooseCard = (data: Data, source: Invoice, card: string) => {
    const prior = data.Bills?.find(
      (b) => b.Card === card && month(b.Payment) === month(source.Payment),
    );
    setOriginal(prior);
    setDraft({
      Card: card,
      Payment: source.Payment,
      Amount: source.Amount,
      Confirmed: true,
      Included: prior?.Included ?? null,
    });
    setChoices({});
    match.reset();
    setError("");
  };
  useEffect(() => {
    apiFetch("/v1/schedule")
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((data: Data) => {
        if (serviceEnd) {
          const rule = data.Rules?.find(r => r.ID === serviceEnd.RuleID);
          if (!rule || serviceEnd.Version !== data.Version || serviceEnd.Question ||
              rule.Category !== serviceEnd.Category || rule.Yen >= 0 || rule.Last || rule.First > serviceEnd.Last) {
            setError("継続予定を確認できません。最新の家計で再試算してください。");
            return;
          }
          setDraft({ ...rule, Last: serviceEnd.Last });
          setSource("予算相談での仮定　" + rule.Category + "を" + serviceEnd.Last + "まで利用。実際の最終利用日を確認してください。");
        } else if (direct && "Bill" in direct) {
          const target = direct.Bill;
          const current = data.Bills?.find(
            (b) =>
              b.Card === target.Card &&
              b.Payment === target.Payment &&
              b.Amount === target.Total,
          );
          if (data.Version !== direct.Version || !current) {
            setError(
              "記録が更新されました。資金繰りに戻り、請求を確認してください。",
            );
            return;
          }
          setOriginal(current);
          setDraft(current);
        } else if (direct) {
          const line = data.Lines?.find((l) => l.Key === direct.Key);
          const rule = data.Rules?.find(
            (r) => r.ID === direct.Key.slice(0, -8),
          );
          if (
            data.Version !== direct.Version ||
            !line ||
            !rule ||
            line.Review ||
            line.Covered !== 0
          ) {
            setError(
              "記録が変わりました。元の画面で予定を確認してください。",
            );
            return;
          }
          const pay = direct.pay;
          if (pay && (line.Yen <= 0 || pay.Before !== line.Yen || pay.Payment !== line.Payment || pay.Use !== line.Use)) {
            setError("入金予定を確認できません。説明から候補を作り直してください。");
            return;
          }
          setChange({ Before: line, After: line, Text: line.Category });
          setSinglePayment(line.Payment);
          setSingleAmount(String(pay?.Amount ?? Math.abs(line.Yen)));
          setDraft(rule);
        }
        if (invoice) {
          if (data.Version !== invoice.Version) {
            setError("記録が更新されました。取得結果を開き直してください。");
            return;
          }
          chooseCard(data, invoice, invoice.Preferred);
        }
        setData(data);
      })
      .catch(() =>
        setError(
          direct
            ? "予定を取得できませんでした。元の画面から再試行してください。"
            : "登録済みの予定を取得できませんでした。入力画面から開き直してください。",
        ),
      );
  }, [invoice, direct, serviceEnd]);
  const edit = (d?: Rule | Bill) => {
    if (
      !bill ||
      !d ||
      "ID" in d ||
      bill.Payment !== d.Payment ||
      bill.Card !== d.Card
    )
      setChoices({});
    if (!d) {
      setExtra([]);
      setSource("");
      setChange(undefined);
    }
    setSeparate(false);
    resetIncome();
    setDraft(d);
    match.reset();
    setError("");
  };
  const updateBatch = (next: BillDraft[]) => {
    const [first, ...rest] = next;
    if (!first) return;
    if (batch.length !== next.length || next.some(({ value: b }, i) =>
      b.Card !== bills[i]?.Card || b.Payment !== bills[i]?.Payment)) {
      setChoices({});
    }
    setOriginal(first.prior);
    setExtra(rest);
    edit(first.value);
  };
  const run = async (action: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      const status = e instanceof Error ? e.message : "";
      if (status === "409" || status === "422") setOp("");
      setError(
        status === "409"
          ? direct
            ? "記録が更新されました。元の画面で予定を確認してください。"
            : "データが更新されました。入力画面から開き直してください。"
          : status === "422"
            ? change
              ? "元の予定と異なる日付か総額を入力し、予測期間と請求内訳を確認してください。"
              : "日付、金額、間隔、請求内訳を確認してください。"
            : "通信に失敗しました。再試行してください。",
      );
    } finally {
      setBusy(false);
    }
  };
  const adjust = () =>
    run(async () => {
      if (!data || !selectedLine) return;
      const c = await post<{
        Rule: Rule;
        Before: Line;
        After: Line;
        Question: string;
      }>("facts/adjustment-input", {
        Version: data.Version,
        Key: selectedLine,
        Text: instruction,
      });
      if (c.Question) {
        setError(c.Question);
        return;
      }
      setSinglePayment(c.After.Payment);
      setSingleAmount(String(Math.abs(c.After.Yen)));
      setChange({ Before: c.Before, After: c.After, Text: instruction });
      edit(c.Rule);
    });
  const suggest = (external = false, text = explanation) =>
    run(async () => {
      if (!data) return;
      setClarify(undefined);
      const c = await post<
        Pick<Rule, "Category" | "First" | "Yen" | "ByMonth" | "Every" | "Card" | "MonthsLater" | "PaymentDay"> & {
          Question: string;
          Options?: Answer[];
          Last: string;
          ExistingID: string;
        }
      >(
        external ? "facts/recurring-extract" : "facts/recurring-input",
        { Version: data.Version, Text: text },
        external,
      ).catch(async (e) => {
        if (!external) throw e;
        if (["401", "409"].includes(e.message)) await refreshConnection?.();
        if (e.message === "409") throw e;
        setError(
          e.message === "401"
            ? "ChatGPTに接続し直してください。"
            : e.message === "429"
              ? "ChatGPTの利用枠を確認してください。"
              : e.message === "422"
                ? "継続予定を1件、短い1行で入力してください。"
                : "候補を取得できませんでした。入力内容は保存していません。",
        );
        return null;
      });
      if (!c) return;
      if (c.Question) {
        if (c.Options?.length) setClarify({text, question: c.Question, options: c.Options});
        else setError(c.Question);
        return;
      }
      if (c.ExistingID) {
        const previous = data.Rules?.find((r) => r.ID === c.ExistingID);
        if (!previous) {
          setError("継続予定を再読み込みしてください。");
          return;
        }
        setUsedAI(external);
        setSource(text);
        edit({ ...previous, Last: c.Last });
        return;
      }
      setUsedAI(external);
      setSource(text);
      edit({
        ...blankRule(c.First),
        Last: c.Last,
        Category: c.Category,
        Every: c.Every,
        Card: c.Card,
        MonthsLater: c.MonthsLater,
        PaymentDay: c.PaymentDay,
        Yen: c.Yen,
        ByMonth: c.ByMonth,
      });
    });
  const [transfer, setTransfer] = useState<Move>();
  const postpone = (move: Move) => run(async () => {
    if (!data) return;
    const r = await post<Review>("facts/schedule", {
      Version: data.Version, Postpone: move, Decisions: match.choices,
    });
    if (r.Pairs?.length) {
      setTransfer(move);
      match.reset(r.Pairs);
      return;
    }
    if (!r.ID || !r.Postponed) {
      setError("支払月の変更を確認できませんでした。");
      return;
    }
    setReview(r);
  });
  const preview = () =>
    run(async () => {
      if (!data || !draft) return;
      const amounts =
        "ID" in draft
          ? [
              draft.Yen,
              ...Object.values(draft.ByMonth ?? {}),
              ...Object.values(draft.Exceptions ?? {}).map((e) => e.Yen ?? 0),
            ]
          : bills.flatMap((b) => [b.Amount, ...Object.values(b.Included ?? {})]);
      if (!amounts.every(Number.isSafeInteger)) {
        setError("金額は円単位の整数で入力してください。");
        return;
      }
      if ("ID" in draft) {
        if (
          !draft.Category.trim() ||
          !draft.First ||
          !draft.Yen ||
          draft.Card.trim() !== draft.Card ||
          (draft.Card && draft.Yen > 0)
        ) {
          setError(
            "費目、初回利用日、金額を確認してください。カード利用は負の金額です。",
          );
          return;
        }
      } else {
        for (const { value: b, prior } of batch) {
          if (!b.Card || b.Card.trim() !== b.Card || !b.Payment || b.Amount < 0) {
            setError("カード名と引落日、0円以上の請求額を確認してください。");
            return;
          }
          if (prior && billKey(prior) !== billKey(b)) {
            setError("登録済みの請求は同じカード・同じ引落月の範囲で変更してください。");
            return;
          }
          if (!prior && data.Bills?.some((v) => billKey(v) === billKey(b))) {
            setError("この月の請求は登録済みです。登録済みの請求を選んでください。");
            return;
          }
        }
        if (targets.size !== bills.length) {
          setError("同じカードの同じ引落月は1件にまとめてください。");
          return;
        }
      }
      if (
        change &&
        (!singlePayment ||
          !Number.isSafeInteger(Number(singleAmount)) ||
          Number(singleAmount) < 1 ||
          Number(singleAmount) > 999999999)
      ) {
        setError("この回の入出金日と正の総額を確認してください。");
        return;
      }
      const r = await post<Review>("facts/schedule", {
        Version: data.Version,
        Decisions: match.choices,
        IncomeChoices: decisions,
        ...(invoice
          ? {
              StatementKey: invoice.StatementKey,
              InvoiceSource: {
                Service: invoice.Service,
                Alias: invoice.Card,
                Payment: invoice.Payment,
              },
            }
          : {}),
        Assignments: available
          .filter((c) => choices[c.ID])
          .map((c) => ({ PurchaseID: c.ID, Target: choices[c.ID] })),
        ...(change
          ? {
              Single: {
                Key: change.Before.Key,
                Payment: singlePayment,
                Amount: Number(singleAmount),
              },
            }
          : "ID" in draft
            ? { Rules: [draft] }
            : { Bills: bills }),
      });
      if (r.IncomeOverlaps?.some((o) => !o.Choice)) {
        setIncome(r.IncomeOverlaps);
        setDecisions({});
        return;
      }
      if (r.Unresolved?.length) {
        setError("同じ月に支払う購入の内訳を確認してください。");
        return;
      }
      if (r.Pairs?.length) {
        match.reset(r.Pairs);
        return;
      }
      if (!r.ID) {
        setError("変更はありません。");
        return;
      }
      setReview(r);
    });
  const discard = async () => {
    if (review) await post("facts/discard", { ID: review.ID });
    setReview(undefined);
    setTransfer(undefined);
    match.reset();
  };
  const confirm = () =>
    run(async () => {
      if (!review) return;
      const id = op || crypto.randomUUID();
      setOp(id);
      const saved = await post<FactResult>("facts/confirm", {
        ID: review.ID,
        Version: review.Version,
        OperationID: id,
      });
      setSaved(saved);
    });
  const lines = review?.Schedule.Lines?.filter(
    (l) =>
      draft &&
      ("ID" in draft
        ? l.Key.startsWith(draft.ID + "/")
        : bills.some((b) => b.Card === l.Card)),
  );
  const paymentNotice = invoice?.PendingPayment
    ? `要確認　Ｃリ ${invoice.PendingPayment}件は今回の支払額が空欄です。今回の請求には加算していません。今後の支払日と金額を確認してください。`
    : undefined;
  if (saved)
    return (
      <FactComplete
        notice={paymentNotice}
        title="予定・請求を反映しました"
        returnLabel={serviceEnd ? "予算相談に戻る" : direct ? ("pay" in direct ? "入力に戻る" : "資金繰りに戻る") : undefined}
        saved={saved}
        close={close}
      />
    );
  return (
    <main className="intake">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>繰り返し・カード請求</h1>
        </div>
        <button
          disabled={busy || !!op}
          onClick={() =>
            run(async () => {
              await discard();
              close(false);
            })
          }
        >
          {serviceEnd ? "予算相談に戻る" : direct && !("pay" in direct) ? "資金繰りに戻る" : "入力に戻る"}
        </button>
      </header>
      <div className="context">
        {data
          ? data.Start + " 〜 " + data.End
          : error
            ? "期間未取得"
            : "期間を取得中"}
        　・　{KAVALAN_DEMO ? "架空データ専用" : "本人用の記録"}
      </div>
      <section
        key={review?.ID || (match.active ? "match" : income.length ? "income" : draft ? "edit" : "list")}
      >
        {invoice && bill && (
          <article>
            <h2>
              {invoice.Service === "myjcb" ? "MyJCB" : "アメックス"}の確定請求
              ・ 今回は未反映
            </h2>
            <PreviousImport {...invoice} />
            <p>
              {invoice.Card}　{invoice.Payment}　{yen(invoice.Amount)}
            </p>
            {invoice.Service === "myjcb" ? (
              <>
                <p>
                  支払明細 {invoice.Count}件 ・ 利用日なし {invoice.MissingUse}
                  件 ・ 利用額なし {invoice.MissingAmount}件
                </p>
                {paymentNotice && <p>{paymentNotice}</p>}
                {invoice.Changed > 0 && (
                  <p>
                    支払方法変更 {invoice.Changed}
                    件は今回の請求額に含めていません。変更先の支払月を確認してください。
                  </p>
                )}
                {invoice.ScreenVerified ? (
                  <p>
                    会員画面と照合済み
                    <br />
                    スキップ払い {invoice.SkipCount}件 ・ 今回支払分{" "}
                    {yen(invoice.SkipYen)}
                  </p>
                ) : (
                  <p>
                    CSVの合計と一致。会員画面との照合とスキップ払いの内訳は未確認です。
                  </p>
                )}
              </>
            ) : (
              <p>
                照合した明細 {invoice.Count}件（返金 {invoice.Refunds}
                件、前回分の入金 {invoice.PriorPayments}件）
              </p>
            )}
            <small>
              請求総額を1件だけ反映します。カード名と登録済みの内訳を確認してください。
            </small>
            {bill.Card ? (
              <>
                <p>
                  {invoice.Card} → {bill.Card}
                </p>
                <small>同じ引落月の再取り込み先です。</small>
                {!review &&
                  !match.active &&
                  invoice.Targets.length > 1 &&
                  data && (
                    <button
                      disabled={busy}
                      onClick={() => chooseCard(data, invoice, "")}
                    >
                      編集内容を破棄してカードを選び直す
                    </button>
                  )}
              </>
            ) : (
              data && (
                <>
                  <h2>取り込み先のカード</h2>
                  <p>同じカードを登録済みなら、そのカードを選んでください。</p>
                  {invoice.Targets.map((t) => (
                    <button
                      key={t.Card}
                      disabled={busy}
                      onClick={() => chooseCard(data, invoice, t.Card)}
                    >
                      {t.Card}
                      {t.New
                        ? "（新規登録）"
                        : t.ExistingMonth
                          ? "（請求を更新）"
                          : "（登録済み）"}
                    </button>
                  ))}
                </>
              )
            )}
          </article>
        )}
        {!review && income.length > 0 && (
          <article>
            <h2>同じ日に単発の入金があります</h2>
            <p>単発の記録は残ります。重複する場合は、その月の継続入金だけを休止します。</p>
            {income.map((o) => (
              <fieldset key={o.Token} disabled={busy}>
                <legend>{o.Date}　{o.Category}（{o.Month}分）</legend>
                <p>継続　{yen(o.Yen)} ・ 見込み</p>
                {o.Existing.map((entry, i) => (
                  <p key={i}>単発　{yen(entry.Yen)} ・ {entry.Confirmed ? "確定" : "見込み"}
                    {entry.Included && " ・ 残高反映済み"}{entry.Linked && " ・ 銀行照合済み"}</p>
                ))}
                {!o.CanSkip && <p>同じ入金なら反映を中止し、継続予定と銀行の照合を確認してください。</p>}
                {(o.CanSkip ? ["skip", "distinct"] : ["distinct"]).map((choice) => (
                  <label key={choice}>
                    <input type="radio" name={o.Token} checked={decisions[o.Token] === choice}
                      onChange={() => {
                        match.reset();
                        setDecisions({ ...decisions, [o.Token]: choice });
                      }} />
                    {choice === "skip" ? "単発だけを残す" : "別の入金として両方残す"}
                  </label>
                ))}
              </fieldset>
            ))}
          </article>
        )}
        {match.view(busy || !!review)}
        {!data ? (
          <p>{error ? "予定を開けませんでした" : "読み込み中…"}</p>
        ) : review ? (
          <>
            <article>
              <h2>反映前の確認</h2>
              {review.Postponed && (
                <p>
                  {review.Postponed.Label}　{review.Postponed.Use} 利用　{yen(review.Postponed.Amount)}<br />
                  {review.Postponed.Before} → {review.Postponed.After}<br />
                  変更先の追加手数料　{yen(review.Postponed.Fee)}<br />
                  家計の見込みだけを更新します。
                </p>
              )}
              {review.Postponed?.Impact && (
                <PostponeComparison impact={review.Postponed.Impact} payment={review.Postponed.After} />
              )}
              {review.IncomeOverlaps?.map((o) => (
                <p key={o.Token}>{o.Date}　{o.Category}（{o.Month}分）　
                  {o.Choice === "skip" ? "単発だけを残す" : "別の入金として両方残す"}</p>
              ))}
              {review.Single && (
                <>
                  <strong>この回だけ変更 ・ 見込み</strong>
                  <p>
                    {review.Single.Before.Category}　利用日{" "}
                    {review.Single.Before.Use}
                  </p>
                  <p>
                    変更前　{review.Single.Before.Payment}
                    {" ・ "}
                    {yen(review.Single.Before.Yen)}
                    <br />
                    <strong>
                      変更後　{review.Single.After.Payment}
                      {" ・ "}
                      {yen(review.Single.After.Yen)}
                    </strong>
                  </p>
                  <p>通常額、周期、他の回は変わりません。</p>
                </>
              )}
              {!review.Single &&
                draft &&
                ("ID" in draft ? (
                  <p>
                    {draft.Category}　{draft.Every}か月ごと　{yen(draft.Yen)}
                    <br />
                    {draft.First}から{draft.Last ? draft.Last + "まで" : "継続"}
                    {draft.Card && <><br />{draft.Card} ・ 利用月の{draft.MonthsLater}か月後の{draft.PaymentDay}日引落</>}
                    {Object.entries(draft.ByMonth ?? {}).map(([m, v]) => (
                      <span key={m}>
                        <br />
                        毎年{m}月　{yen(v)}
                      </span>
                    ))}
                  </p>
                ) : (
                  <p>今回の請求 {bills.length}件 ・ 変更 {review.BillDifferences?.length ?? 0}件</p>
                ))}
              <Bundles items={review.Bundles} />
              <MatchedPayments
                pairs={[
                  ...(review.MatchedIncome ?? []),
                  ...(review.MatchedDebits ?? []),
                ]}
              />
              {review.Assigned?.map((c) => (
                <p key={c.ID}>
                  {c.Use}　{c.Label}　{yen(c.Amount)}
                  <br />
                  {c.Payment}の個別出金を請求にまとめます。
                </p>
              ))}
              {lines?.some((l) => l.Review) && (
                <p role="alert">
                  請求の内訳に未確認の金額があります。該当する残額を除いて計算しています。
                </p>
              )}
              {review.BillDifferences?.map((d) => (
                <p key={d.Card + d.Month}>
                  <strong>{d.Card}　{d.Month}の請求額の増減　{d.Delta > 0 ? "+" : ""}{yen(d.Delta)}</strong>
                  <br />前　{d.Before ? billLabel(d.Before) : "未登録"}
                  <br />後　{billLabel(d.After)}
                  {d.ReleasedFee != null && <><br />以前の延期手数料の見込み（{yen(d.ReleasedFee)}）を内訳から外します。変更後の総額はそのまま使います。</>}
                </p>
              ))}
              <table>
                <thead>
                  <tr>
                    <th>残高</th>
                    <th>反映前</th>
                    <th>反映後</th>
                  </tr>
                </thead>
                <tbody>
                  {review.After.Forecast.Periods.map((p) => (
                    <tr key={p.End}>
                      <th>{date(p.End)}</th>
                      <td>{final(review.Before, p.End)}</td>
                      <td>{final(review.After, p.End)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <FactCoverage before={review.Before} after={review.After} />
            </article>
            <article>
              <h2>入出金の予定</h2>
              {!lines?.length && <p>該当する繰り返し予定はありません。</p>}
              {lines?.map((l) => (
                <p key={l.Key}>
                  <b>
                    {l.Category}　{yen(l.Yen)}
                  </b>
                  <br />
                  {l.Yen > 0 ? l.Payment + " 入金予定" : l.Use + " 利用"}
                  {!l.Card && l.Yen < 0 && " → " + l.Payment + " 決済"}
                  {l.Card && (
                    <>
                      <br />{l.Card} ・ 請求に含む {yen(l.Covered)}
                      {review.InvoicePayments?.[l.Key]?.map((item) => (
                        <span key={item.Payment}>
                          <br />{item.Payment} 引落　{yen(item.Amount)}（{item.Confirmed ? "確定" : "見込み"}）
                        </span>
                      ))}
                      {l.Review ? (
                        <strong><br />{l.Payment} 残額 {yen(-l.Remaining)} は要確認・試算対象外</strong>
                      ) : l.Remaining !== 0 && (
                        <span><br />{l.Payment} 別払い　{yen(-l.Remaining)}</span>
                      )}
                    </>
                  )}
                </p>
              ))}
            </article>
          </>
        ) : transfer ? (
          <article>
            <button disabled={busy || match.incomplete} onClick={() => postpone(transfer)}>照合して延期を確認</button>
            <button disabled={busy} onClick={() => { setTransfer(undefined); match.reset(); setError(""); }}>一覧へ戻る</button>
          </article>
        ) : invoice && !bill?.Card ? null : draft ? (
          <article>
            <h2>{"ID" in draft ? "繰り返し予定" : "カード請求"}</h2>
            {change && (
              <>
                <strong>1回だけの変更候補 ・ 見込み</strong>
                <p>
                  {change.Text}　利用日 {change.Before.Use}
                </p>
                <p>
                  変更前　{change.Before.Payment}　{yen(change.Before.Yen)}
                  <br />
                  {direct && "pay" in direct && direct.pay && <>入力した手取り　{yen(direct.pay.Amount)}</>}
                  {!direct && (
                    <>
                      当初の候補　{change.After.Payment}　
                      {yen(change.After.Yen)}
                    </>
                  )}
                </p>
                <p>
                  この回の入出金日と総額だけを訂正できます。入出金の向きは維持します。
                </p>
              </>
            )}
            {source && (
              <>
                <strong>
                  {"ID" in draft && data?.Rules?.some((r) => r.ID === draft.ID)
                    ? draft.Yen < 0 ? "最終利用日の変更候補" : "最終入金日の変更候補"
                    : usedAI
                    ? "ChatGPTで整理した新規候補"
                    : "説明から作った新規候補"}{" "}
                  ・ 見込み
                </strong>
                <p>{source}</p>
                {"ID" in draft && draft.Yen < 0 && data?.Rules?.some((r) => r.ID === draft.ID) && (
                  <p>終了日なし → {draft.Last || "終了日なし"}。終了日までの利用分は、その後の引き落としも残ります。サービスの解約手続きは行いません。</p>
                )}
                <p>
                  {"ID" in draft && draft.Card
                    ? "初回は購入日です。カード名が登録済みの表記と一致するか確認してください。残高には引落日に反映します。"
                    : "初回と終了日を確認してください。終了日当日の予定も含みます。"}
                </p>
              </>
            )}
            {overlap && (
              <label>
                <input
                  type="checkbox"
                  checked={separate}
                  onChange={(e) => setSeparate(e.target.checked)}
                  disabled={busy}
                />
                同じ費目の予定とは別に登録する
              </label>
            )}
            <fieldset disabled={busy}>
              {change ? (
                <>
                  <label>
                    変更後の入出金日
                    <input
                      type="date"
                      value={singlePayment}
                      min={
                        change.Before.Use > data.Start
                          ? change.Before.Use
                          : data.Start
                      }
                      max={data.End}
                      onChange={(e) => {
                        setSinglePayment(e.target.value);
                        resetIncome();
                        match.reset();
                        setError("");
                      }}
                    />
                  </label>
                  <label>
                    変更後の総額（円）
                    <input
                      type="number"
                      min="1"
                      max="999999999"
                      value={singleAmount}
                      onChange={(e) => {
                        setSingleAmount(e.target.value);
                        resetIncome();
                        match.reset();
                        setError("");
                      }}
                    />
                  </label>
                </>
              ) : "ID" in draft ? (
                <RuleForm r={draft} update={edit} />
              ) : (
                <>
                  {batch.map(({ value: b, prior }, i) => {
                    const assigned = data.CardPurchases?.filter((c) => c.PaymentID === billKey(b)) ?? [];
                    const added = available.filter((c) => choices[c.ID] === billKey(b));
                    return (
                      <fieldset key={i} aria-label={"請求 " + (i + 1)}>
                        {batch.length > 1 && <legend>請求 {i + 1} / {batch.length}</legend>}
                        <BillForm
                          b={b}
                          update={(value) => updateBatch(batch.map((row, j) =>
                            i === j ? { value, prior } : row))}
                          data={data}
                          editing={!!prior}
                          importing={!!invoice}
                        />
                        {assigned.length > 0 && <h2>登録済みの購入内訳</h2>}
                        {assigned.map((c) => (
                          <p key={c.ID}>{c.Use}　{c.Label}　{yen(c.Amount)}</p>
                        ))}
                        {(assigned.length > 0 || added.length > 0) && (
                          <b>購入内訳の合計　{yen([...assigned, ...added].reduce((a, c) => a + c.Amount, 0))}</b>
                        )}
                        {batch.length > 1 && (
                          <button onClick={() => updateBatch(batch.filter((_, j) => i !== j))}>
                            請求 {i + 1} を今回の変更から外す
                          </button>
                        )}
                      </fieldset>
                    );
                  })}
                  {!invoice && !direct && (
                    <>
                      <button onClick={() => updateBatch([...batch, { value: blankBill() }])}>
                        別の月・カードの請求を追加
                      </button>
                      {data.Bills?.some((v) => !batch.some((row) => row.prior === v)) && (
                        <details>
                          <summary>登録済みの請求も変更する</summary>
                          {data.Bills.filter((v) => !batch.some((row) => row.prior === v)).map((v) => (
                            <button key={billKey(v)} onClick={() => updateBatch([...batch, { value: v, prior: v }])}>
                              {billLabel(v)}
                            </button>
                          ))}
                        </details>
                      )}
                      <small>請求の追加・除外や、カード名・引落日の変更後は、個別の購入を選び直してください。</small>
                    </>
                  )}
                  {available.length > 0 && bills.every((b) => b.Card.trim() && b.Payment) && targets.size === bills.length && (
                    <>
                      <h2>個別に登録したカード購入</h2>
                      <p>
                        同じ支払月の購入は、今回の請求に含めるか選んでください。別の月からまとめることもできます。
                      </p>
                      {available.map((c) => {
                        const mustChoose = required(c);
                        return (
                          <label key={c.ID}>
                            {c.Use}　{c.Label}　{yen(c.Amount)}
                            <small>
                              引落予定 {c.Payment}
                              {mustChoose ? "（選択必須）" : ""}
                            </small>
                            <select
                              value={choices[c.ID] ?? ""}
                              onChange={(e) => {
                                match.reset();
                                setError("");
                                setChoices({
                                  ...choices,
                                  [c.ID]: e.target.value,
                                });
                              }}
                            >
                              <option value="">
                                {mustChoose ? "選択してください" : "変更なし"}
                              </option>
                              {bills.filter((b) => b.Payment >= c.Use).map((b) => (
                                <option key={billKey(b)} value={billKey(b)}>
                                  {bills.length === 1 ? "今回の請求に含める" : b.Card + " " + b.Payment + " の請求に含める"}
                                </option>
                              ))}
                              <option value="separate">
                                別の支払いとして残す
                              </option>
                            </select>
                          </label>
                        );
                      })}
                    </>
                  )}
                </>
              )}
            </fieldset>
          </article>
        ) : (
          <>
            <article>
              <h2>繰り返し予定</h2>
              <p>定期券や毎月の支払い、収入を登録します。</p>
              <Bundles items={data.Bundles} />
              {data.Rules?.map((r) => (
                <p key={r.ID}>
                  <button disabled={busy} onClick={() => edit(r)}>
                    {r.Category}　{yen(r.Yen)}　{r.Every}か月ごと
                  </button>
                  <br />
                  <small>{r.First} 〜 {r.Last || "終了日なし"}{r.Card && " ・ " + r.Card}</small>
                </p>
              ))}
              <button
                disabled={busy}
                onClick={() => edit(blankRule(data.Start))}
              >
                予定を追加
              </button>
            </article>
            <article>
              {!!data.Lines?.length && (
                <details>
                  <summary>1回だけ入出金日や金額を変える</summary>
                  <fieldset disabled={busy}>
                    <label>
                      利用日 → 入出金日
                      <select
                        value={selectedLine}
                        onChange={(e) => {
                          selectLine(e.target.value);
                          instruct("");
                          setError("");
                        }}
                      >
                        <option value="">変更する回を選ぶ</option>
                        {data.Lines.map((l) => (
                          <option key={l.Key} value={l.Key}>
                            {l.Category}　{l.Use} → {l.Payment}　{yen(l.Yen)}
                          </option>
                        ))}
                      </select>
                    </label>
                    <p>
                      翌月は現在の入出金日を基準にします。金額は変更後の総額を入力します。
                    </p>
                    <label>
                      変更内容
                      <input
                        value={instruction}
                        disabled={!selectedLine}
                        placeholder="翌月15日、5200円に変更"
                        onChange={(e) => {
                          instruct(e.target.value);
                          setError("");
                        }}
                      />
                    </label>
                    <button
                      disabled={!selectedLine || !instruction.trim()}
                      onClick={adjust}
                    >
                      この回の変更候補を作る
                    </button>
                  </fieldset>
                </details>
              )}
              <h2>説明から継続予定を作る</h2>
              <fieldset disabled={busy}>
                <label>
                  口座の入出金かカードの定期購入を1件入力
                  <textarea
                    value={explanation}
                    onChange={(e) => {
                      setClarify(undefined);
                      setExplanation(e.target.value);
                      setError("");
                    }}
                  />
                </label>
                {clarify && clarify.text === explanation && <div aria-live="polite">
                  <p>{clarify.question}</p>
                  {clarify.options.map(o => <button key={o.Label} onClick={() => {
                    setExplanation(o.Text);
                    void suggest(false, o.Text);
                  }}>{o.Label}</button>)}
                </div>}
                {KAVALAN_DEMO && (<>
                  <button
                    onClick={() => {
                      setExplanation(
                        "教材費は毎月20日に2,400円を支払い、4月と8月は6,000円",
                      );
                      setError("");
                    }}
                  >
                    架空の教材費を入力
                  </button>
                  <button
                    onClick={() => {
                      const first = data.Start === "2032-03-15" ? "2032年3月31日" : data.Start;
                      setExplanation("見本定期券は" + first + "から3か月ごとに5,678円を見本カードで購入、翌月10日に引落");
                      setError("");
                    }}
                  >
                    架空の定期券を入力
                  </button>
                </>)}
                <p>給与は勤務日ではなく入金日で指定します。「給与は2032年4月15日から毎月手取り12000円入金」「給与は2032年6月15日が最終入金日」</p>
                <p>登録済みの支出を終了するときは「動画は2032年3月31日が最終利用日」のように入力します。カードの定期購入は初回の年月日、周期、1回分の金額、カード名、翌月の引落日を入力します。</p>
                <p>
                  半年ごとの例「会費は毎月22日に310円を支払い、7月から半年ごとに総額700円」。差額なら「390円追加」と書けます。
                </p>
                <button
                  className="primary"
                  disabled={!explanation.trim()}
                  onClick={() => suggest()}
                >
                  {ai
                    ? "定型文から候補を作る（外部送信なし）"
                    : "説明から候補を作る"}
                </button>
                {ai && (
                  <>
                    <p>
                      自由文で相談する場合は、下のボタンでこの入力欄の文章だけをOpenAIに送信します。ChatGPTの契約枠を使います。
                    </p>
                    <button
                      disabled={!explanation.trim()}
                      onClick={() => suggest(true)}
                    >
                      ChatGPTで継続予定の候補を作る
                    </button>
                  </>
                )}
                {busy && <p role="status">候補を確認しています…</p>}
              </fieldset>
            </article>
            <article>
              <h2>カード請求</h2>
              <p>請求を選ぶと、別の月やカードの請求も追加してまとめて変更できます。</p>
              {data.Bills?.map((b) => (
                <p key={b.Card + b.Payment}>
                  <button
                    disabled={busy}
                    onClick={() => {
                      setOriginal(b);
                      edit(b);
                    }}
                  >
                    {b.Card}　{b.Payment}　{yen(b.Amount)}　
                    {b.Confirmed ? "確定" : "見込み"}
                  </button>
                  <br />
                  <PreviousBill previous={data.BillHistory?.[billKey(b)]} total={b.Amount} />
                </p>
              ))}
              <button
                disabled={busy}
                onClick={() => {
                  setOriginal(undefined);
                  edit(blankBill());
                }}
              >
                請求を追加
              </button>
            </article>
            <PostponeEditor data={data} busy={busy} preview={postpone} />
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{op ? pendingNotice : error}</p>}
        {review ? (
          <>
            <button className="primary" disabled={busy} onClick={confirm}>
              {op ? "反映結果を確認" : "変更を反映"}
            </button>
            <button disabled={busy || !!op} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : (
          draft && (
            <>
              <button
                className="primary"
                disabled={
                  busy ||
                  (!!overlap && !separate) ||
                  income.some((o) => !decisions[o.Token]) ||
                  match.incomplete ||
                  missing ||
                  (!!invoice && !bill?.Card)
                }
                onClick={preview}
              >
                反映結果を確認
              </button>
              <button
                disabled={busy}
                onClick={() => (invoice || direct || serviceEnd ? close(false) : edit())}
              >
                {serviceEnd ? "候補を破棄して相談に戻る" : direct
                  ? "訂正をやめる"
                  : invoice
                    ? "取り込みを中止"
                    : "一覧へ戻る"}
              </button>
            </>
          )
        )}
      </footer>
    </main>
  );
}
