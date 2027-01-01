import { apiFetch } from "./transport";
import { FactCoverage } from "./fact-coverage";
import { PolicyEditor, type PolicyWindow } from "./policy";
import { useMatching, type Pair } from "./reconcile";
import { useEffect, useRef, useState } from "react";
import { date, final, post, yen, type Report } from "./api";

type Budget = {
  ID: string;
  Category: string;
  Start: string;
  End: string;
  Spent: number;
  Limit: number;
};
type Fact = {
  ID: string;
  Date: string;
  Category: string;
  Yen: number;
  Confidence: string;
};
type CardActivity = {
  Used: number;
  Due: number;
  Later: number;
  Earlier: number;
  Items: { ID: string; Label: string; Use: string; Payment: string; Confidence: string; Amount: number }[];
};
type Period = {
  Cards?: CardActivity;
  Start: string;
  End: string;
  Income: number;
  IncomeCount: number;
  PurchaseCount: number;
  Purchases: number;
  Net: number;
};
type Purchase = {
  ID: string;
  Use: string;
  BudgetID: string;
  Label: string;
  Amount: number;
  Method: string;
  PaymentID: string;
};
export type Capacity = { Assigned: number; Remaining: number; Method: string; Bill: boolean };
export type PurchaseBill = { ID: string; Card: string; Payment: string; Remaining: number; Confirmed: boolean };
type Ledger = {
  BillOptions?: PurchaseBill[];
  Capacity?: Record<string, Capacity>;
  ForecastStart: string;
  Linked?: Record<string, string>;
  PolicyWindows?: PolicyWindow[];
  DefaultPolicies?: Record<string, string>;
  Policies: Record<string, string> | null;
  BillDates: string[] | null;
  Automatic: Record<string, Fact>;
  Version: string;
  Periods: Period[];
  Payments: Fact[] | null;
  Budgets: Budget[];
  Purchases: Purchase[] | null;
};
type Review = {
  Pairs: Pair[] | null;
  ID: string;
  Version: string;
  Before: Report;
  After: Report;
  BeforeLedger: Ledger;
  AfterLedger: Ledger;
  Rows: { Status: string }[] | null;
};
const methods: Record<string, string> = {
  debit: "口座から即時払い",
  card: "カード引落",
  charge: "チャージ残高から",
  atm: "ATMで引き出した現金から",
};
const payment = (f: Fact) =>
  [
    f.Date,
    f.Category,
    yen(-f.Yen),
    f.Confidence === "confirmed" ? "確定" : "見込み",
  ].join("　");
function Remaining({ rows }: { rows: Budget[] }) {
  return (
    <table>
      <thead>
        <tr>
          <th>費目</th>
          <th>予算</th>
          <th>利用済み</th>
          <th>残り</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((b) => (
          <tr key={b.ID}>
            <th>{b.Category}</th>
            <td>{yen(b.Limit)}</td>
            <td>{yen(b.Spent)}</td>
            <td>{yen(b.Limit - b.Spent)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function PurchaseImpact({ review, id }: { review: Review; id: string }) {
  const { BeforeLedger: before, AfterLedger: after } = review;
  const old = before.Purchases?.find(p => p.ID === id);
  const current = after.Purchases?.find(p => p.ID === id);
  const affected = after.Budgets.filter(b => b.ID === old?.BudgetID || b.ID === current?.BudgetID);
  const payment = (ledger: Ledger, item?: Purchase) => {
    if (!item) return;
    const key = ledger.Linked?.[item.PaymentID] ?? item.PaymentID;
    return ledger.Automatic[key] ?? ledger.Payments?.find(f => f.ID === key);
  };
  const prev = payment(before, old);
  const next = payment(after, current);
  const dates = [old?.Use, current?.Use, old?.Method === "card" && prev?.Date, current?.Method === "card" && next?.Date];
  function detail(title: string, ledger: Ledger, item?: Purchase, source?: Fact) {
    if (!item) return null;
    return (
      <p>
        {title}　{item.Use}　{item.Label}　{yen(item.Amount)}<br />
        {ledger.Budgets.find(b => b.ID === item.BudgetID)?.Category} ・ {methods[item.Method]}
        {source && <><br />{item.Method === "card" ? "引落" : "出金"}　{source.Date}（{source.Confidence === "confirmed" ? "確定" : "見込み"}）</>}
      </p>
    );
  }
  const same = prev && next && prev.ID === next.ID && prev.Date === next.Date &&
    prev.Yen === next.Yen && prev.Category === next.Category && prev.Confidence === next.Confidence;
  return (
    <>
      {detail("変更前", before, old, prev)}
      {detail("変更後", after, current, next)}
      <p>
        {!current ? "購入専用の出金は取り消します。登録済みの明細・請求は残ります。"
          : same ? "対応する出金に変更はありません。"
          : !current.PaymentID.startsWith("purchase/") ? "登録済みの出金を使います。"
          : before.Automatic[current.PaymentID] ? "購入専用の出金も更新します。"
          : "新しい出金を同時に登録します。"}
      </p>
      <h3>利用期間の予算残</h3>
      {affected.map(b => {
        const prior = before.Budgets.find(x => x.ID === b.ID);
        return prior && <p key={b.ID}>{b.Start}〜{b.End}　{b.Category}<br />
          {yen(prior.Limit - prior.Spent)} → {yen(b.Limit - b.Spent)}</p>;
      })}
      <h3>購入実績とカード引落</h3>
      {after.Periods.map(p => {
        if (!dates.some(day => day && contains(p, day))) return null;
        const prior = before.Periods.find(x => x.Start === p.Start);
        return prior && <p key={p.Start}>{p.Start}〜{p.End}<br />
          購入　{yen(prior.Purchases)} → {yen(p.Purchases)}<br />
          引落　{yen(prior.Cards?.Due ?? 0)} → {yen(p.Cards?.Due ?? 0)}</p>;
      })}
      <small>引落は登録したカード購入分だけです。購入実績には利用日に一度だけ含めます。</small>
    </>
  );
}

function contains(period: Period, day: string) {
  return period.Start <= day && day <= period.End;
}

function CardSummary({ periods, period, cards, select }: {
  periods: Period[];
  period: Period;
  cards: CardActivity;
  select: (index: number) => void;
}) {
  return (
    <article>
      <h2>カード利用と引落</h2>
      <p>期間中の利用　<b>{yen(cards.Used)}</b><br />
        <small>うち次期以降の引落　{yen(cards.Later)}</small>
      </p>
      <p>期間中の引落　<b>{yen(cards.Due)}</b><br />
        <small>うち前期以前の利用　{yen(cards.Earlier)}</small>
      </p>
      <p>登録した購入分だけを表示します。購入実績には利用日に一度だけ含めます。</p>
      <details>
        <summary>利用日と引落日を確認</summary>
        {cards.Items.map(item => {
          const used = contains(period, item.Use);
          const other = used ? item.Payment : item.Use;
          const target = periods.findIndex(p => contains(p, other));
          return (
            <p key={item.ID} style={{ overflowWrap: "anywhere" }}>
              {item.Label}　<b>{yen(item.Amount)}</b><br />
              <small>{item.Use} 利用 → {item.Payment} 引落
                {item.Confidence === "confirmed" ? "（確定）" : "（見込み）"}
              </small>
              {!contains(period, other) && target >= 0 && (
                <button onClick={() => select(target)}>
                  {used ? "引落期間を見る" : "利用期間を見る"}
                </button>
              )}
            </p>
          );
        })}
      </details>
    </article>
  );
}

export function Purchases({ close }: { close: (changed: boolean) => void }) {
  const match = useMatching();
  const [policy, setPolicy] = useState<Budget>();
  const [ledger, setLedger] = useState<Ledger>();
  const [index, setIndex] = useState(0);
  const category = useRef("");
  const [draft, setDraft] = useState<Purchase>();
  const [payDate, setPayDate] = useState("");
  const [separate, setSeparate] = useState(false);
  const [distinct, setDistinct] = useState(false);
  const [remove, setRemove] = useState(false);
  const [review, setReview] = useState<Review>();
  const [pending, setPending] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    apiFetch("/v1/purchases")
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((data: Ledger) => {
        setIndex(Math.max(0, data.Periods.findIndex(p => contains(p, data.ForecastStart))));
        setLedger(data);
      })
      .catch(() =>
        setError("実績を読み込めません。画面を開き直してください。"),
      );
  }, []);
  const period = ledger?.Periods[index];
  const budgets = (l: Ledger) =>
    l.Budgets.filter(
      (b) => period && b.Start <= period.End && b.End >= period.Start,
    );
  const hasBill =
    draft?.Method === "card" &&
    (!draft.PaymentID || draft.PaymentID.startsWith("purchase/")) &&
    ledger?.BillDates?.some(
      (d) => d >= draft.Use && d.slice(0, 7) === payDate.slice(0, 7),
    );
  const original = ledger?.Purchases?.find((p) => p.ID === draft?.ID);
  const editing = !!original;
  const dateMatches = (f: Fact, p: Purchase) =>
    p.Method === "card" ? f.Date >= p.Use : p.Method === "debit" ? f.Date === p.Use : f.Date <= p.Use;
  const sourceID = (id: string) => ledger?.Linked?.[id] ?? id;
  const matchedBills = new Map((ledger?.BillOptions ?? [])
    .filter(b => ledger?.Linked?.[b.ID])
    .map(b => [sourceID(b.ID), b]));
  const capacity = (id: string) => {
    const source = sourceID(id);
    const base = ledger?.Capacity?.[source];
    if (!base || !Number.isSafeInteger(base.Assigned) || !Number.isSafeInteger(base.Remaining)) return;
    const restored = original && sourceID(original.PaymentID) === source ? original.Amount : 0;
    const assigned = base.Assigned - restored;
    const remaining = base.Remaining + restored;
    if (!Number.isSafeInteger(remaining)) return;
    const method = base.Bill || assigned > 0 ? base.Method : "";
    return { assigned, remaining, method };
  };
  const allocation = draft?.PaymentID ? capacity(draft.PaymentID) : undefined;
  const edit = (p?: Purchase) => {
    match.reset();
    setSeparate(false);
    if (p?.ID !== draft?.ID || p?.BudgetID) {
      category.current = ledger?.Budgets.find(b => b.ID === p?.BudgetID)?.Category ?? "";
    }
    setDraft(p);
    setDistinct(false);
    setError("");
    setRemove(false);
  };
  const run = async (fn: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      const status = e instanceof Error ? e.message : "";
      if (["409", "422"].includes(status)) setPending("");
      setError(
        status === "409"
          ? "別の操作で更新されました。画面を開き直してください。"
          : status === "422"
            ? "支払日と利用日の順序、出金額、同日同額の購入を確認してください。"
            : "通信に失敗しました。もう一度お試しください。",
      );
    } finally {
      setBusy(false);
    }
  };
  const preview = (cancel: boolean) =>
    run(async () => {
      if (!ledger || !draft) return;
      if (
        !draft.Label.trim() ||
        !draft.BudgetID ||
        !Number.isSafeInteger(draft.Amount) ||
        draft.Amount <= 0 ||
        !draft.Use
      ) {
        setError("品名、利用日、費目、正の整数の金額を入力してください。");
        return;
      }
      if (!cancel && !ledger.Budgets.some(b => b.ID === draft.BudgetID && b.Start <= draft.Use && draft.Use <= b.End)) {
        setError("購入日に合う費目を選んでください。");
        return;
      }
      const fresh =
        !draft.PaymentID || draft.PaymentID === "purchase/" + draft.ID;
      const card = draft.Method === "card";
      if (!fresh && !cancel) {
        const payment = ledger.Payments?.find(f => f.ID === (ledger.Linked?.[draft.PaymentID] ?? draft.PaymentID));
        if (allocation?.method && allocation.method !== draft.Method) {
          setError("支払方法に合う出金を選んでください。");
          return;
        }
        if (allocation && draft.Amount > allocation.remaining) {
          setError("この出金に割り当てられるのは" + yen(allocation.remaining) + "までです。");
          return;
        }
        if (!payment || !dateMatches(payment, draft)) {
          setError("購入日に合う出金を選んでください。");
          return;
        }
      }
      if (fresh && draft.Method !== "debit" && !card) {
        setError(
          "先にチャージまたはATM出金を登録し、該当する明細を選んでください。",
        );
        return;
      }
      if (!cancel && fresh && card && (!payDate || payDate < draft.Use)) {
        setError("利用日以降の引落日を指定してください。");
        return;
      }
      const PaymentID = draft.PaymentID || "purchase/" + draft.ID;
      const response = await post<Review>("facts/review", {
        Version: ledger.Version,
        Purchase: {
          SeparateBill: !!hasBill && separate,
          PaymentDate: payDate,
          Purchase: { ...draft, PaymentID },
          Distinct: distinct,
          Remove: cancel,
        },
        Decisions: match.choices,
      });
      if (response.Pairs?.length) {
        match.reset(response.Pairs);
        return;
      }
      if (!response.ID) {
        setError(
          response.Rows?.some((r) => r.Status === "review")
            ? "同日同額の出金があります。登録済みの明細を選ぶか、別の取引か確認してください。"
            : "変更はありません。",
        );
        return;
      }
      setRemove(cancel);
      setReview(response);
    });
  const discard = async () => {
    if (review) await post("facts/discard", { ID: review.ID });
    setReview(undefined);
  };
  const confirm = () =>
    run(async () => {
      if (!review) return;
      const op = pending || crypto.randomUUID();
      setPending(op);
      await post("facts/confirm", {
        ID: review.ID,
        Version: review.Version,
        OperationID: op,
      });
      close(true);
    });
  if (policy && ledger)
    return (
      <PolicyEditor
        version={ledger.Version}
        target={policy}
        common={ledger.DefaultPolicies?.[policy.Category] ?? ""}
        windows={ledger.PolicyWindows ?? []}
        min={ledger.Periods[0].Start}
        max={ledger.Periods[ledger.Periods.length - 1].End}
        initial={ledger.Policies?.[policy.ID] ?? ""}
        close={(saved) => (saved ? close(true) : setPolicy(undefined))}
      />
    );
  return (
    <main className="intake">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>購入実績と予算残</h1>
        </div>
        <button
          disabled={busy || !!pending}
          onClick={() =>
            run(async () => {
              await discard();
              close(false);
            })
          }
        >
          戻る
        </button>
      </header>
      <div className="context">毎月15日〜翌月14日　・　{KAVALAN_DEMO ? "架空データ専用" : "本人用の記録"}</div>
      <section
        key={review?.ID || (match.active ? "match" : draft?.ID) || index}
      >
        {match.view(busy || !!review)}
        {!ledger || !period ? (
          <p>{error ? "読み込み失敗" : "読み込み中…"}</p>
        ) : review && draft ? (
          <>
            <article>
              <h2>{remove ? "購入の取消" : "反映前の確認"}</h2>
              <PurchaseImpact review={review} id={draft.ID} />
            </article>
            <article>
              <h2>残高見込み</h2>
              <table>
                <thead>
                  <tr>
                    <th>期末</th>
                    <th>反映前</th>
                    <th>反映後</th>
                  </tr>
                </thead>
                <tbody>
                  {review.After.Forecast.Periods.map((p) => (
                    <tr key={p.Start}>
                      <th>{date(p.End)}</th>
                      <td>{final(review.Before, p.End)}</td>
                      <td>{final(review.After, p.End)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <FactCoverage before={review.Before} after={review.After} />
            </article>
          </>
        ) : draft ? (
          <article>
            <h2>{editing ? "購入を訂正" : "購入を登録"}</h2>
            <fieldset disabled={busy}>
              <label>
                品名
                <input
                  value={draft.Label}
                  onChange={(e) => edit({ ...draft, Label: e.target.value })}
                />
              </label>
              <label>
                利用日
                <input
                  type="date"
                  min={ledger.Periods[0].Start}
                  max={ledger.Periods[ledger.Periods.length - 1].End}
                  value={draft.Use}
                  onChange={e => {
                    const Use = e.target.value;
                    const candidates = ledger.Budgets.filter(b =>
                      b.Category === category.current && b.Start <= Use && Use <= b.End);
                    const BudgetID = candidates.length === 1 ? candidates[0].ID : "";
                    edit({ ...draft, Use, BudgetID });
                  }}
                />
              </label>
              <label>
                費目
                <select
                  value={draft.BudgetID}
                  onChange={(e) => edit({ ...draft, BudgetID: e.target.value })}
                >
                  <option value="">選択してください</option>
                  {ledger.Budgets.filter(b => b.Start <= draft.Use && draft.Use <= b.End).map((b) => (
                    <option key={b.ID} value={b.ID}>
                      {b.Category}　残り{yen(b.Limit - b.Spent)}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                購入額
                <input
                  type="number"
                  min="1"
                  inputMode="numeric"
                  value={draft.Amount || ""}
                  onChange={(e) =>
                    edit({ ...draft, Amount: Number(e.target.value) })
                  }
                />
              </label>
              <label>
                支払方法
                <select
                  value={draft.Method}
                  onChange={(e) =>
                    edit({ ...draft, Method: e.target.value, PaymentID: "" })
                  }
                >
                  {Object.entries(methods).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                対応する出金
                <select
                  value={
                    draft.PaymentID.startsWith("purchase/")
                      ? ""
                      : draft.PaymentID
                  }
                  onChange={(e) =>
                    edit({ ...draft, PaymentID: e.target.value })
                  }
                >
                  <option value="">
                    {["charge", "atm"].includes(draft.Method)
                      ? "既存の明細を選択"
                      : "購入額と同額の出金を連動"}
                  </option>
                  {matchedBills.has(draft.PaymentID) && (
                    <option value={draft.PaymentID}>登録時の銀行明細を維持</option>
                  )}
                  {ledger.Linked?.[draft.PaymentID] && !matchedBills.has(sourceID(draft.PaymentID)) && (
                    <option value={draft.PaymentID}>照合済みの出金</option>
                  )}
                  {ledger.Payments?.map((f) => {
                    const a = capacity(f.ID);
                    if (a?.method && a.method !== draft.Method) return null;
                    const bill = matchedBills.get(f.ID);
                    const key = bill?.ID ?? f.ID;
                    if (!dateMatches(f, draft) && key !== draft.PaymentID) return null;
                    return <option key={key} value={key} disabled={!dateMatches(f, draft)}>
                      {bill && bill.Card + " 請求（照合済み） ・ "}{payment(f)}{a && " ・ 上限 " + yen(a.remaining)}
                    </option>;
                  })}
                </select>
              </label>
              {allocation && <p>
                ほかの割当 {yen(allocation.assigned)}<br />
                <b>今回の上限 {yen(allocation.remaining)}</b><br />
                {draft.Amount > allocation.remaining && <>
                  上限を{yen(draft.Amount - allocation.remaining)}超えています。<br /></>}
                <small>今回の購入を除いて計算しています。上限は手元の残高とは異なります。</small>
              </p>}
              {(!draft.PaymentID || draft.PaymentID.startsWith("purchase/")) &&
                draft.Method === "card" && (
                  <label>
                    引落予定日
                    <input
                      type="date"
                      value={payDate}
                      onChange={(e) => {
                        match.reset();
                        setSeparate(false);
                        setPayDate(e.target.value);
                        setDistinct(false);
                      }}
                    />
                  </label>
                )}
              {hasBill && (
                <label>
                  <input
                    type="checkbox"
                    checked={separate}
                    onChange={(e) => {
                      match.reset();
                      setSeparate(e.target.checked);
                    }}
                  />
                  同じ支払月のカード請求が登録済みです。請求に含まれる場合は「対応する出金」から選んでください。別の出金として追加する場合だけチェックしてください。
                </label>
              )}
              <label>
                <input
                  type="checkbox"
                  checked={distinct}
                  onChange={(e) => {
                    match.reset();
                    setDistinct(e.target.checked);
                  }}
                />
                同日同額の購入・出金とは別の取引です
              </label>
            </fieldset>
            {editing && (
              <p>
                購入専用の出金は購入と一緒に変更・取消します。登録済みの明細や請求は残ります。
              </p>
            )}
            {editing &&
              ledger.Purchases?.some(
                (p) => JSON.stringify(p) === JSON.stringify(draft),
              ) && (
                <button disabled={busy} onClick={() => preview(true)}>
                  購入の取消を確認
                </button>
              )}
          </article>
        ) : (
          <>
            <div className="summary">
              <button disabled={!index} onClick={() => setIndex(index - 1)}>
                前へ
              </button>
              <b>
                {date(period.Start)}〜{date(period.End)}
              </b>
              <button
                disabled={index === ledger.Periods.length - 1}
                onClick={() => setIndex(index + 1)}
              >
                次へ
              </button>
            </div>
            <article>
              <h2>予算の残り</h2>
              <Remaining rows={budgets(ledger)} />
            </article>
            {period.Cards && (
              <CardSummary periods={ledger.Periods} period={period} cards={period.Cards} select={setIndex} />
            )}
            <article>
              <h2>支出方針</h2>
              {budgets(ledger).map((b) => (
                <p key={b.ID}>
                  <button onClick={() => setPolicy(b)}>
                    {b.Category}の方針を編集
                  </button>
                  　
                  {ledger.Policies?.[b.ID] ||
                    ledger.DefaultPolicies?.[b.Category] ||
                    "未設定"}
                  {ledger.PolicyWindows?.filter(
                    (w) =>
                      w.Category === b.Category &&
                      w.Start <= b.End &&
                      w.End >= b.Start,
                  ).map((w) => (
                    <small key={w.Start}>
                      <br />
                      {w.Start}〜{w.End}　{w.Pause ? "方針を休止" : w.Text}
                    </small>
                  ))}
                </p>
              ))}
            </article>
            <article>
              <h2>登録した購入と確定入金</h2>
              <p>
                確定入金 {period.IncomeCount > 0 ? yen(period.Income) : "登録なし"}　購入 {period.PurchaseCount > 0 ? yen(period.Purchases) : "登録なし"}
                <br />
                {period.PurchaseCount > 0
                  ? <>登録分の差引　<b>{yen(period.Net)}</b></>
                  : "購入の登録がないため、実際の支出額は分かりません。"}
              </p>
              <p>
                未取得の明細、未分類の出金、見込み入金は含みません。引落やチャージは購入と重ねて計上しません。
              </p>
              {ledger.Purchases?.filter(
                (p) => p.Use >= period.Start && p.Use <= period.End,
              ).map((p) => (
                <p key={p.ID}>
                  <button
                    onClick={() => {
                      setPayDate(ledger.Automatic[p.PaymentID]?.Date ?? "");
                      edit(p);
                    }}
                  >
                    {date(p.Use)}　{p.Label}　{yen(p.Amount)}
                  </button>
                </p>
              ))}
            </article>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        {review ? (
          <>
            <button className="primary" disabled={busy} onClick={confirm}>
              {pending
                ? "反映結果を確認"
                : remove
                  ? "購入を取り消す"
                  : "購入を反映"}
            </button>
            <button disabled={busy || !!pending} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : draft ? (
          <>
            <button
              className="primary"
              disabled={busy || match.incomplete || (hasBill && !separate)}
              onClick={() => preview(false)}
            >
              反映結果を確認
            </button>
            <button disabled={busy} onClick={() => edit()}>
              一覧へ
            </button>
          </>
        ) : (
          period && (
            <button
              className="primary"
              onClick={() => {
                setPayDate("");
                edit({
                  ID: crypto.randomUUID(),
                  Use: period.Start,
                  BudgetID: "",
                  Label: "",
                  Amount: 0,
                  Method: "debit",
                  PaymentID: "",
                });
              }}
            >
              購入を追加
            </button>
          )
        )}
      </footer>
    </main>
  );
}
