import type { Capacity } from "./purchases";
import { FactCoverage } from "./fact-coverage";
import { useState, useEffect, useRef } from "react";
import { calendarRange, post, yen, type Report, final } from "./api";
import { useMatching, type Pair } from "./reconcile";
type Item = {
  ID: string;
  Name: string;
  Unit: string;
  Units: number;
  Kcal: number | null;
};
type Lot = {
  Prices?: Record<string, number>;
  ID: string;
  PhotoID: string;
  PurchaseID: string;
  Bought: string;
  Clock: string;
  Items: Item[];
};
type Meal = {
  ID: string;
  ItemID: string;
  Date: string;
  Slot: string;
  Units: number;
  Skipped: boolean;
};
type Day = {
  Date: string;
  Kcal: number;
  Partial: boolean;
  Known: boolean;
  Missing: string[] | null;
  Meals: Meal[];
};
type Week = {
  Version: string;
  Start: string;
  End: string;
  Lots: Lot[] | null;
  Remaining: Record<string, number>;
  Days: Day[];
  Kcal: number;
  Partial: boolean;
  Known: boolean;
  Estimates: Record<string, number>;
};
type Payment = {
  ID: string;
  Date: string;
  Category: string;
  Confidence: string;
};
const methodLabels: Record<string, string> = {
  debit: "即時払い",
  card: "カード引落",
  charge: "チャージ",
  atm: "ATM出金",
};
type Purchase = {
  Method: string;
  PaymentID: string;
  ID: string;
  Use: string;
  Amount: number;
  Label: string;
  BudgetID: string;
};
type Ledger = {
  BillDates?: string[] | null;
  BillOptions?: { ID: string; Card: string; Payment: string; Remaining: number; Confirmed: boolean }[];
  Capacity?: Record<string, Capacity>;
  Linked?: Record<string, string>;
  Automatic: Record<string, Payment>;
  Payments: Payment[] | null;
  ForecastStart: string;
  Periods: { Start: string; End: string }[];
  Version: string;
  Purchases: Purchase[] | null;
  Budgets: {
    Limit: number;
    Spent: number;
    ID: string;
    Category: string;
    Start: string;
    End: string;
  }[];
};
type Review = {
  Version: string;
  ID: string;
  Pairs: Pair[] | null;
  MatchedDebits?: Pair[];
  ReceiptReference?: "matched" | "pending" | "released";
  Before: Report;
  After: Report;
};
type Draft = Item & { Eat: number };
const id = () => crypto.randomUUID();
const blank = (): Draft => ({
  ID: id(),
  Name: "",
  Unit: "個",
  Units: 1000,
  Kcal: null,
  Eat: 1000,
});
const slots = ["朝", "昼", "夜", "間食"];
const summary = (v: Day | Week) =>
  !v.Known
    ? "Meals" in v && !v.Meals.length
      ? "食事は未記録"
      : "摂取量は未確認"
    : v.Kcal + " kcal" + (v.Partial ? "（記録した分のみ）" : "");
const units = (value: string) => Math.round(Number(value) * 1000);
export function Meals({
  date,
  photos,
  close,
}: {
  date: string;
  photos: string[];
  close: (changed: boolean) => void;
}) {
  const [week, setWeek] = useState<Week>();
  const [ledger, setLedger] = useState<Ledger>();
  const [mode, setMode] = useState<"new" | "stock" | "skip" | "edit">("new");
  const [slot, setSlot] = useState("昼");
  const [bought, setBought] = useState(date);
  const [clock, setClock] = useState("");
  const [eaten, setEaten] = useState(date);
  const [photo, setPhoto] = useState("");
  const [drafts, setDrafts] = useState<Draft[]>(() => [blank()]);
  const [source, setSource] = useState("");
  const [ref, setRef] = useState("");
  const [kind, setKind] = useState("bank");
  const [mealOnly, setMealOnly] = useState(false);
  const [amount, setAmount] = useState("");
  const [method, setMethod] = useState("debit");
  const [billID, setBillID] = useState("");
  const [separateBill, setSeparateBill] = useState(false);
  const resetBill = () => { setBillID(""); setSeparateBill(false); };
  const [transferID, setTransferID] = useState("");
  const [payment, setPayment] = useState("");
  const [existing, setExisting] = useState("");
  const [distinct, setDistinct] = useState(false);
  const [selected, setSelected] = useState("");
  const [qty, setQty] = useState(1000);
  const [correction, setCorrection] = useState<number | null>(null);
  const [edit, setEdit] = useState<Meal>();
  const [review, setReview] = useState<Review>();
  const [error, warn] = useState("");
  const [busy, lock] = useState(false);
  const [op, setOp] = useState("");
  const [changed, setChanged] = useState(false);
  const [revision, reload] = useState(0);
  const [lotID, setLotID] = useState(id);
  const match = useMatching();
  const section = useRef<HTMLElement>(null);
  useEffect(() => {
    if (match.active && !review) section.current?.scrollTo(0, 0);
  }, [match.active, review]);
  useEffect(() => {
    let active = true;
    const get = async (path: string) => {
      const r = await fetch("/v1/" + path);
      if (!r.ok) throw Error();
      return r.json();
    };
    Promise.all([get("meals?date=" + date), get("purchases")])
      .then(([v, l]) => {
        if (!active) return;
        if (v.Version !== l.Version) throw Error();
        setWeek(v);
        setLedger(l);
      })
      .catch(() => {
        if (active) warn("記録を取得できません。開き直してください。");
      });
    return () => {
      active = false;
    };
  }, [date, revision]);
  const day = week?.Days.find((d) => d.Date === date);
  const lots = week?.Lots ?? [];
  const foods = lots.flatMap((l) =>
    l.Items.map((item) => ({ ...item, lot: l })),
  );
  const available = foods.filter((f) => week!.Remaining[f.ID] > 0);
  const start = ledger?.Periods[0]?.Start;
  const end = ledger?.Periods.at(-1)?.End;
  const inLedger = start && end && start <= bought && bought <= end;
  const food = ledger?.Budgets.filter((b) => b.Category === "食費") ?? [];
  const candidates = food.filter((b) => b.Start <= bought && bought <= b.End);
  const budget =
    inLedger && candidates.length === 1 ? candidates[0] : undefined;
  const usesTransfer = method === "charge" || method === "atm";
  const transfers = (ledger?.Payments ?? []).flatMap(f => {
    const a = ledger?.Capacity?.[f.ID];
    if (!usesTransfer || f.Date > bought || !a || a.Bill || a.Remaining <= 0 ||
        !Number.isSafeInteger(a.Remaining) || (a.Method && a.Method !== method)) return [];
    return [{ ...f, limit: a.Remaining }];
  });
  const transfer = transfers.find(f => f.ID === transferID);
  const bills = (ledger?.BillOptions ?? []).filter(b => b.Payment >= bought &&
    Number.isSafeInteger(b.Remaining) && b.Remaining > 0);
  const useBill = method === "card" && !!billID;
  const bill = useBill ? bills.find(b => b.ID === billID) : undefined;
  const separateRequired = method === "card" && !useBill && !!payment &&
    !!ledger?.BillDates?.some(day => day >= bought && day.slice(0, 7) === payment.slice(0, 7));
  const paymentDay = usesTransfer || useBill ? "" : method === "card" ? payment : bought;
  const outside =
    ledger &&
    end &&
    paymentDay &&
    (paymentDay < ledger.ForecastStart || paymentDay > end);
  const warning = outside && (
    <p>
      支払日（{paymentDay}
      ）は予測期間外です。購入額は食費予算から差し引きます。予測期間中の食費の見込みが減ると、引き落としを含まない分だけ期末残高が増えることがあります。
    </p>
  );
  const used = new Set(lots.map((l) => l.PurchaseID));
  const [attachment, setAttachment] = useState<{
    lot: Lot;
    before?: string;
    after?: string;
  }>();
  const eatenItems = new Set(day?.Meals.map((m) => m.ItemID));
  const savedLots = lots.filter(
    (lot) =>
      lot.Bought === date || lot.Items.some((item) => eatenItems.has(item.ID)),
  );
  const choices = (use: string, total?: number) =>
    (ledger?.Purchases ?? [])
      .filter(
        (p) => p.Use === use && (total === undefined || p.Amount === total),
      )
      .map((p, i) => {
        const key = ledger?.Linked?.[p.PaymentID] ?? p.PaymentID;
        const payment =
          ledger?.Automatic[key] ?? ledger?.Payments?.find((f) => f.ID === key);
        const category =
          ledger?.Budgets.find((b) => b.ID === p.BudgetID)?.Category ??
          "費目未確認";
        const detail = payment
          ? payment.Date +
            " " +
            payment.Category +
            (payment.Confidence === "confirmed" ? "（確定）" : "（見込み）")
          : "決済日未確認";
        const label = [
          "候補" + (i + 1) + "　" + p.Label + " " + yen(p.Amount),
          category + " ・ " + (methodLabels[p.Method] ?? "支払方法未確認"),
          detail,
        ].join("\n");
        return { id: p.ID, label, used: used.has(p.ID) };
      });
  const matches = choices(bought, Number(amount));
  const linked = matches.find((p) => p.id === existing && !p.used);
  const paid = mode === "new" && !!amount && !mealOnly;
  const matched = review?.MatchedDebits?.find(
    (pair) => pair.Scheduled.ID === "purchase/" + lotID,
  );
  const chosen = foods.find((f) => f.ID === selected);
  const invalid =
    mode === "new"
      ? !bought ||
        drafts.some(
          (d) =>
            !d.Name.trim() ||
            !d.Unit.trim() ||
            d.Units <= 0 ||
            d.Eat < 0 ||
            d.Eat > d.Units ||
            (d.Kcal !== null && (!Number.isSafeInteger(d.Kcal) || d.Kcal < 0)),
        ) ||
        (drafts.some((d) => d.Eat > 0) && eaten < bought) ||
        (paid &&
          (!Number.isSafeInteger(Number(amount)) ||
            Number(amount) < 1 ||
            (!!existing && !linked) ||
            (!existing &&
              (!budget ||
                (usesTransfer
                  ? !transfer || Number(amount) > transfer.limit
                  : useBill ? !bill || Number(amount) > bill.Remaining
                  : !!source.trim() !== !!ref.trim()) ||
                (method === "card" && !useBill && payment < bought) ||
                (separateRequired && !separateBill) ||
                (!!matches.length && !distinct)))))
      : mode === "skip"
        ? false
        : !chosen ||
          qty <= 0 ||
          qty > (week?.Remaining[selected] ?? 0) + (edit?.Units ?? 0) ||
          eaten < chosen.lot.Bought;
  function reset() {
    setEdit(undefined);
    setSelected("");
    setQty(1000);
    setSlot("昼");
    setEaten(date);
    setBought(date);
    setClock("");
    setAmount("");
    setMealOnly(false);
    setSource("");
    setRef("");
    setKind("bank");
    setPayment("");
    resetBill();
    setMethod("debit");
    setTransferID("");
    setExisting("");
    setPhoto("");
    setDistinct(false);
    setDrafts([blank()]);
    setLotID(id());
    match.reset();
    warn("");
  }
  function update(i: number, v: Partial<Draft>) {
    setDrafts(drafts.map((d, j) => (i === j ? { ...d, ...v } : d)));
  }
  async function run(fn: () => Promise<void>) {
    if (busy) return;
    lock(true);
    warn("");
    try {
      await fn();
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      warn(
        code === "409"
          ? "記録が更新されました。開き直してください。"
          : code === "422"
            ? "量・食事区分・支払いを確認してください。食べなかった記録と食事は同時に登録できません。"
            : "通信できません。同じ操作を再試行してください。",
      );
    } finally {
      lock(false);
    }
  }
  async function attach(
    lot: Lot,
    purchase: { id: string; label: string } | null,
  ) {
    if (!week || match.active) return;
    const result = await post<Review>("facts/review", {
      Version: week.Version,
      Food: {
        Link: {
          LotID: lot.ID,
          PreviousID: lot.PurchaseID,
          PurchaseID: purchase?.id ?? "",
          Unlink: purchase === null,
        },
      },
    });
    if (!result.ID) {
      warn("購入を確認できません。最新の候補を確認してください。");
      return;
    }
    setAttachment({
      lot,
      before: choices(lot.Bought).find((p) => p.id === lot.PurchaseID)?.label,
      after: purchase?.label,
    });
    setReview(result);
  }
  async function preview(remove?: Meal) {
    if (!week) return;
    const food: { Lot?: Lot; Meals: Meal[]; Remove?: string[] } = { Meals: [] };
    let purchase;
    const meal = (ItemID: string, Units: number): Meal => ({
      ID: edit?.ID ?? id(),
      ItemID,
      Date: eaten,
      Slot: slot,
      Units,
      Skipped: mode === "skip",
    });
    if (remove) food.Remove = [remove.ID];
    else if (mode === "skip") food.Meals = [meal("", 0)];
    else if (mode === "new") {
      const purchaseID = paid ? existing || lotID : "";
      food.Lot = {
        ID: lotID,
        PhotoID: photo,
        PurchaseID: purchaseID,
        Bought: bought,
        Clock: clock,
        Items: drafts.map(({ Eat, ...item }) => item),
      };
      food.Meals = drafts
        .filter((d) => d.Eat > 0)
        .map((d) => meal(d.ID, d.Eat));
      if (paid && !existing)
        purchase = {
          Purchase: {
            ID: lotID,
            Use: bought,
            BudgetID: budget?.ID,
            PaymentID: useBill ? billID : usesTransfer ? transferID : "purchase/" + lotID,
            Label: "食費",
            Method: method,
            Amount: Number(amount),
          },
          PaymentDate: method === "card" && !useBill ? payment : "",
          SeparateBill: separateRequired && separateBill,
          Distinct: distinct,
        };
    } else {
      food.Meals = [meal(selected, qty)];
      if (edit && chosen && correction !== chosen.Kcal) {
        food.Lot = {
          ...chosen.lot,
          Items: chosen.lot.Items.map((item) =>
            item.ID === selected ? { ...item, Kcal: correction } : item,
          ),
        };
      }
    }
    const result = await post<Review>("facts/review", {
      Version: week.Version,
      Food: {
        ...food,
        ...(purchase && !usesTransfer && !useBill && ref.trim()
          ? { Reference: { Kind: kind, Source: source, ID: ref } }
          : {}),
      },
      Purchase: purchase,
      Decisions: match.choices,
    });
    if (result.Pairs?.length) {
      match.reset(result.Pairs);
      return;
    }
    if (!result.ID) {
      warn("変更はありません。");
      return;
    }
    setReview(result);
    setRemoval(remove);
  }
  const [removal, setRemoval] = useState<Meal>();
  async function discard() {
    if (review) await post("facts/discard", { ID: review.ID });
    match.reset();
    setReview(undefined);
    setRemoval(undefined);
    setAttachment(undefined);
  }
  async function confirm() {
    if (!review) return;
    const key = op || id();
    setOp(key);
    await post("facts/confirm", {
      ID: review.ID,
      OperationID: key,
      Version: review.Version,
    });
    setChanged(true);
    setOp("");
    setReview(undefined);
    setRemoval(undefined);
    setAttachment(undefined);
    if (!attachment) {
      reset();
      setMode("new");
    }
    setWeek(undefined);
    reload((x) => x + 1);
  }
  return (
    <main className="intake diary">
      <header>
        <div>
          <small>KAVALAN　/　{date}</small>
          <h1>食事と購入</h1>
        </div>
        <button
          disabled={busy || !!op}
          onClick={() =>
            run(async () => {
              await discard();
              close(changed);
            })
          }
        >
          記録に戻る
        </button>
      </header>
      <section ref={section} key={review?.ID || mode + revision}>
        {!review && match.view(busy)}
        {!week || !day ? (
          <p>読み込み中…</p>
        ) : review ? (
          <article>
            <h2>反映前の確認</h2>
            {attachment ? (
              <>
                <h2>購入との関連付け</h2>
                <p>
                  {attachment.lot.Bought}　{attachment.lot.Clock}　
                  {attachment.lot.Items.map((i) => i.Name).join("・")}
                </p>
                {attachment.before && (
                  <p className="receipt-choice">
                    変更前
                    <br />
                    {attachment.before}
                  </p>
                )}
                <p className="receipt-choice">
                  変更後
                  <br />
                  {attachment.after ?? "関連付けなし"}
                </p>
                <p>
                  食品と購入の関連付けだけを変更します。支出、明細の照合結果、食事の記録、写真はそのまま残ります。
                </p>
              </>
            ) : removal ? (
              <p>
                {removal.Date} {removal.Slot}
                の記録を取り消します。購入は残ります。
              </p>
            ) : (
              <>
                <p>
                  {eaten}　{slot}
                </p>
                {mode === "new" ? (
                  drafts.map((d) => (
                    <p key={d.ID}>
                      {d.Name}　
                      {d.Eat > 0
                        ? d.Eat / 1000 +
                          d.Unit +
                          " ・ " +
                          (d.Kcal === null
                            ? "未確認"
                            : Math.round((d.Kcal * d.Eat) / 1000) + " kcal")
                        : "後で食べる"}
                    </p>
                  ))
                ) : mode === "skip" ? (
                  <p>食べなかった</p>
                ) : (
                  <p>
                    {chosen?.Name}　{qty / 1000}
                    {chosen?.Unit}
                    {edit && correction !== chosen?.Kcal && (
                      <>
                        <br />1{chosen?.Unit}の概算を
                        {correction === null ? "未確認" : correction + " kcal"}
                        に訂正します。別の日に食べた分も更新します。
                      </>
                    )}
                  </p>
                )}
                <p>
                  {paid
                    ? bought +
                      " " +
                      clock +
                      " ・ " +
                      yen(Number(amount)) +
                      (existing ? "（登録済みの購入に関連付け）" : "")
                    : "支出の追加なし"}
                </p>
                {paid && !existing && review.ReceiptReference && (
                  <p className="receipt-choice">
                    指定した明細　{kind === "bank" ? "銀行" : "カード引落"} ・{" "}
                    {source.trim()} ・ {ref.trim()}
                    <br />
                    {review.ReceiptReference === "matched"
                      ? "指定した明細と照合しました。"
                      : review.ReceiptReference === "released"
                        ? "照合の回答に合わせて、この指定を解除します。"
                        : "未照合です。種類・取得元・取引IDに加えて支払日と金額が一致する確定明細を取り込むと照合します。"}
                  </p>
                )}
                {paid && !existing && matched && (
                  <p className="receipt-choice">
                    照合先　{matched.CSVSource}
                    <br />
                    {matched.CSV.Date} ・ {matched.CSV.Category} ・{" "}
                    {matched.CSV.Yen === null
                      ? "金額未確認"
                      : yen(matched.CSV.Yen)}
                    （
                    {matched.CSV.Confidence === "confirmed" ? "確定" : "見込み"}
                    ）
                    <br />
                    出金は明細だけを計上します。
                  </p>
                )}
                {paid && !existing && !matched && match.active && (
                  <p>
                    別の支払いとして、購入と明細をそれぞれの確度に従って計上します。
                  </p>
                )}
                {paid && linked && (
                  <p className="receipt-choice">
                    {linked.label}
                    <br />
                    支出の追加なし
                  </p>
                )}
                {paid && !existing && bill && <p>
                  登録済みの請求　{bill.Card} {bill.Payment}（{bill.Confirmed ? "確定" : "見込み"}）<br />
                  請求総額を変えずに食費を内訳に加えます。
                </p>}
                {paid && !existing && separateRequired && separateBill && <p>同月の請求とは別に引き落とします。</p>}
                {paid && !existing && method === "card" && !useBill && !outside && (
                  <p>引落日　{payment}</p>
                )}
                {paid && !existing && transfer && (
                  <p>登録済みの出金　{transfer.Date} {transfer.Category}<br />
                    食費に計上し、口座から再度差し引きません。</p>
                )}
                {paid && !existing && warning}
                {paid && !existing && budget && (
                  <p>
                    食費の残り　{yen(budget.Limit - budget.Spent)} →{" "}
                    {yen(budget.Limit - budget.Spent - Number(amount))}
                  </p>
                )}
                {paid && !existing && (
                  <p>
                    予測最終日の残高　
                    {final(
                      review.Before,
                      review.Before.Forecast.Periods.at(-1)!.End,
                    )}{" "}
                    →{" "}
                    {final(
                      review.After,
                      review.After.Forecast.Periods.at(-1)!.End,
                    )}
                  </p>
                )}

                {paid && !existing && (
                  <FactCoverage before={review.Before} after={review.After} />
                )}
              </>
            )}
          </article>
        ) : (
          <>
            <h2>{summary(day)}</h2>
            <small>
              {week.Start}〜{week.End}　{summary(week)}
            </small>
            {day.Missing?.length && <p>未記録　{day.Missing.join("・")}</p>}
            {savedLots.length > 0 && (
              <article>
                <h2>保存した食品と購入</h2>
                {savedLots.map((lot) => {
                  const options = choices(lot.Bought);
                  const selected = options.find((p) => p.id === lot.PurchaseID);
                  const alternatives = options.filter(
                    (p) => p.id !== lot.PurchaseID,
                  );
                  return (
                    <details key={lot.ID}>
                      <summary>
                        {lot.Bought}　{lot.Clock}　
                        {lot.Items.map((i) => i.Name).join("・")}
                      </summary>
                      {lot.PhotoID && (
                        <details>
                          <summary>レシートを確認</summary>
                          <img
                            src={"/v1/day?photo=" + lot.PhotoID}
                            alt="元のレシート"
                          />
                        </details>
                      )}
                      {lot.PurchaseID && (
                        <>
                          <p className="receipt-choice">
                            関連付け済み
                            <br />
                            {selected?.label ?? "購入情報を確認できません。"}
                          </p>
                          <button
                            disabled={busy || match.active}
                            onClick={() => run(() => attach(lot, null))}
                          >
                            関連付けを解除する
                          </button>
                        </>
                      )}
                      {!options.length && <p>この日の購入は未登録です。</p>}
                      {alternatives.length > 0 && (
                        <fieldset disabled={busy || match.active}>
                          <legend>
                            {lot.PurchaseID
                              ? "別の購入に訂正する場合は、変更先を選んでください。"
                              : "購入日が同じ候補です。金額と支払元を確認して選んでください。"}
                          </legend>
                          {alternatives.map((p) => (
                            <button
                              className="receipt-choice"
                              key={p.id}
                              disabled={p.used}
                              onClick={() => run(() => attach(lot, p))}
                            >
                              {p.label}
                              {p.used ? "\n食事に関連付け済み" : ""}
                            </button>
                          ))}
                        </fieldset>
                      )}
                    </details>
                  );
                })}
              </article>
            )}
            {day.Meals.map((m) => {
              const item = foods.find((f) => f.ID === m.ItemID);
              return (
                <article key={m.ID}>
                  <h2>
                    {m.Slot} ・ {m.Skipped ? "食べなかった" : item?.Name}
                  </h2>
                  {item && (
                    <p>
                      {m.Units / 1000}
                      {item.Unit}　
                      {item.Kcal === null
                        ? "未確認"
                        : Math.round((item.Kcal * m.Units) / 1000) +
                          " kcal（概算）"}
                    </p>
                  )}
                  {item && item.lot.Prices?.[item.ID] != null && (
                    <small>品目金額 {yen(item.lot.Prices[item.ID])}</small>
                  )}
                  {item?.lot.PhotoID && (
                    <details>
                      <summary>元のレシートを開く</summary>
                      <img
                        src={"/v1/day?photo=" + item.lot.PhotoID}
                        alt="元のレシート"
                      />
                    </details>
                  )}
                  {!m.Skipped && (
                    <button
                      disabled={busy}
                      onClick={() => {
                        reset();
                        setMode("edit");
                        setEdit(m);
                        setCorrection(item?.Kcal ?? null);
                        setSelected(m.ItemID);
                        setQty(m.Units);
                        setSlot(m.Slot);
                      }}
                    >
                      食べた日・量・kcalを訂正
                    </button>
                  )}
                  <button
                    disabled={busy || match.active}
                    onClick={() => run(() => preview(m))}
                  >
                    取り消しを確認
                  </button>
                </article>
              );
            })}
            <article>
              <fieldset
                disabled={busy}
                onChange={() => {
                  match.reset();
                  warn("");
                }}
              >
                <label>
                  入力方法
                  <select
                    value={mode}
                    onChange={(e) => {
                      reset();
                      setMode(e.target.value as typeof mode);
                    }}
                  >
                    <option value="new">新しい食事・まとめ買い</option>
                    <option value="stock">購入済みの食品から選ぶ</option>
                    <option value="skip">食べなかった</option>
                    {edit && <option value="edit">食事の訂正</option>}
                  </select>
                </label>
                <label>
                  食べた日
                  <input
                    type="date"
                    value={eaten}
                    onChange={(e) => setEaten(e.target.value)}
                  />
                </label>
                <label>
                  区分
                  <select
                    value={slot}
                    onChange={(e) => setSlot(e.target.value)}
                  >
                    {slots.map((s) => (
                      <option key={s}>{s}</option>
                    ))}
                  </select>
                </label>
                {mode === "new" ? (
                  <>
                    <label>
                      購入日・用意した日
                      <input
                        type="date"
                        value={bought}
                        onChange={(e) => {
                          resetBill();
                          setBought(e.target.value);
                          setTransferID("");
                          setExisting("");
                          setDistinct(false);
                        }}
                      />
                    </label>
                    <label>
                      購入時刻（任意）
                      <input
                        type="time"
                        value={clock}
                        onChange={(e) => setClock(e.target.value)}
                      />
                    </label>
                    <label>
                      レシート
                      <select
                        value={photo}
                        onChange={(e) => setPhoto(e.target.value)}
                      >
                        <option value="">なし</option>
                        {photos.map((p, i) => (
                          <option
                            key={p}
                            value={p}
                            disabled={lots.some((l) => l.PhotoID === p)}
                          >
                            写真 {i + 1}
                          </option>
                        ))}
                      </select>
                    </label>
                    {photo && (
                      <img src={"/v1/day?photo=" + photo} alt="レシート" />
                    )}
                    {drafts.map((d, i) => (
                      <fieldset key={d.ID}>
                        <legend>品目 {i + 1}</legend>
                        <label>
                          料理・食品名
                          <input
                            list="examples"
                            value={d.Name}
                            onChange={(e) =>
                              update(i, {
                                Name: e.target.value,
                                Kcal:
                                  d.Unit === "個"
                                    ? (week.Estimates[e.target.value] ?? null)
                                    : null,
                              })
                            }
                          />
                        </label>
                        <label>
                          単位
                          <input
                            value={d.Unit}
                            onChange={(e) =>
                              update(i, { Unit: e.target.value, Kcal: null })
                            }
                          />
                        </label>
                        <label>
                          用意した量
                          <input
                            type="number"
                            step=".001"
                            value={d.Units / 1000 || ""}
                            onChange={(e) =>
                              update(i, { Units: units(e.target.value) })
                            }
                          />
                        </label>
                        <label>
                          今回食べた量（0なら後日）
                          <input
                            type="number"
                            step=".001"
                            value={d.Eat / 1000}
                            onChange={(e) =>
                              update(i, { Eat: units(e.target.value) })
                            }
                          />
                        </label>
                        <label>
                          1{d.Unit}の概算kcal
                          <input
                            type="number"
                            placeholder="未確認"
                            value={d.Kcal ?? ""}
                            onChange={(e) =>
                              update(i, {
                                Kcal:
                                  e.target.value === ""
                                    ? null
                                    : Number(e.target.value),
                              })
                            }
                          />
                        </label>
                        <small>
                          食べた分　
                          {d.Eat === 0
                            ? "後で記録"
                            : d.Kcal === null
                              ? "未確認"
                              : Math.round((d.Kcal * d.Eat) / 1000) +
                                " kcal（概算）"}
                        </small>
                        {drafts.length > 1 && (
                          <button
                            onClick={() => {
                              match.reset();
                              setDrafts(drafts.filter((x) => x.ID !== d.ID));
                            }}
                          >
                            この品目を外す
                          </button>
                        )}
                      </fieldset>
                    ))}
                    <datalist id="examples">
                      {Object.keys(week.Estimates).map((s) => (
                        <option key={s}>{s}</option>
                      ))}
                    </datalist>
                    <button
                      onClick={() => {
                        match.reset();
                        setDrafts([...drafts, blank()]);
                      }}
                    >
                      品目を追加
                    </button>
                    <label>
                      支払合計（円・任意）
                      <input
                        type="number"
                        value={amount}
                        placeholder="空欄なら食事だけ"
                        onChange={(e) => {
                          setAmount(e.target.value);
                          if (!e.target.value) setMealOnly(false);
                          setExisting("");
                          setDistinct(false);
                        }}
                      />
                    </label>
                    {amount && (
                      <label>
                        <input
                          type="checkbox"
                          checked={mealOnly}
                          onChange={(e) => setMealOnly(e.target.checked)}
                        />
                        支出を追加せず食事だけ記録
                      </label>
                    )}
                    {amount && mealOnly && (
                      <small>支払合計は保存しません。</small>
                    )}
                    {paid && (
                      <>
                        {matches.length > 0 && (
                          <fieldset>
                            <legend>同日同額の購入</legend>
                            <small>
                              同じ購入を選ぶと支出を追加しません。判断できない場合は食事だけ記録できます。
                            </small>
                            {matches.map((p) => (
                              <button
                                type="button"
                                key={p.id}
                                className="receipt-choice"
                                disabled={p.used}
                                aria-pressed={p.id === existing}
                                onClick={() => {
                                  setExisting(p.id);
                                  setDistinct(false);
                                }}
                              >
                                {p.label}
                                {p.used
                                  ? "\n食事に関連付け済み"
                                  : p.id === existing
                                    ? "\n選択中"
                                    : ""}
                              </button>
                            ))}
                            {existing && (
                              <button
                                type="button"
                                onClick={() => {
                                  setExisting("");
                                  setDistinct(false);
                                }}
                              >
                                選択を解除して新しく登録
                              </button>
                            )}
                          </fieldset>
                        )}
                        {!existing && (
                          <>
                            {budget ? (
                              <>
                                <small>
                                  食費予算　
                                  {calendarRange(budget.Start, budget.End)} ・
                                  残り{yen(budget.Limit - budget.Spent)}
                                </small>
                                {warning}
                              </>
                            ) : (
                              <p role="alert">
                                {!inLedger && start && end
                                  ? "購入日が家計の対象期間（" +
                                    calendarRange(start, end) +
                                    "）外です。"
                                  : !food.length
                                    ? "食費予算が未登録です。"
                                    : candidates.length > 1
                                      ? "購入日に食費予算が複数あります。"
                                      : "購入日に対応する食費予算がありません。"}
                                食事だけを記録することもできます。
                              </p>
                            )}
                            {matches.length > 0 && (
                              <label>
                                <input
                                  type="checkbox"
                                  checked={distinct}
                                  onChange={(e) =>
                                    setDistinct(e.target.checked)
                                  }
                                />
                                別の購入と確認しました
                              </label>
                            )}
                            <label>
                              支払い
                              <select
                                value={method}
                                onChange={(e) => {
                                  resetBill();
                                  setMethod(e.target.value);
                                  setTransferID("");
                                  match.reset();
                                }}
                              >
                                <option value="debit">即時払い</option>
                                <option value="card">カード</option>
                                <option value="charge">チャージ残高</option>
                                <option value="atm">現金（ATM）</option>
                              </select>
                            </label>
                            {method === "card" && bills.length > 0 && <label>カード請求
                              <select value={billID} onChange={e => {
                                setBillID(e.target.value);
                                setSeparateBill(false);
                                match.reset();
                              }}>
                                <option value="">引落日を指定して新規登録</option>
                                {bills.map(b => <option key={b.ID} value={b.ID}>
                                  {b.Card} {b.Payment}（{b.Confirmed ? "確定" : "見込み"}） ・ 上限 {yen(b.Remaining)}
                                </option>)}
                              </select>
                            </label>}
                            {useBill ? <p>
                              今回の上限 {bill && yen(bill.Remaining)}
                              {bill && Number(amount) > bill.Remaining &&
                                <span role="alert">　上限を{yen(Number(amount) - bill.Remaining)}超えています。</span>}
                              <br />請求総額を変えずに食費を内訳に加えます。
                            </p> : usesTransfer ? <>
                              <label>登録済みの出金
                                <select value={transferID} onChange={e => setTransferID(e.target.value)}>
                                  <option value="">選択してください</option>
                                  {transfers.map(f => <option key={f.ID} value={f.ID}>
                                    {f.Date} {f.Category} ・ 上限 {yen(f.limit)}
                                  </option>)}
                                </select>
                              </label>
                              {!transfers.length && <p>購入日以前のチャージまたはATM出金を入出金画面で登録してください。</p>}
                              {transfer && <p>今回の上限 {yen(transfer.limit)}
                                {Number(amount) > transfer.limit &&
                                  <span role="alert">　上限を{yen(Number(amount) - transfer.limit)}超えています。</span>}
                              </p>}
                              <small>実際に使った出金を選んでください。口座から再度差し引きません。</small>
                            </> : <details>
                              <summary>明細と照合する（任意）</summary>
                              <small>
                                共通CSVの取得元と取引IDが分かる場合のみ入力してください。日付・金額も一致した確定明細とまとめます。
                              </small>
                              <label>
                                明細の種類
                                <select
                                  value={kind}
                                  onChange={(e) => setKind(e.target.value)}
                                >
                                  <option value="bank">銀行</option>
                                  <option value="card_payment">
                                    カード引落
                                  </option>
                                </select>
                              </label>
                              <label>
                                取得元
                                <input
                                  value={source}
                                  onChange={(e) => setSource(e.target.value)}
                                />
                              </label>
                              <label>
                                取引ID
                                <input
                                  value={ref}
                                  onChange={(e) => setRef(e.target.value)}
                                />
                              </label>
                            </details>}
                            {method === "card" && !useBill && (
                              <label>
                                引落日
                                <input
                                  type="date"
                                  value={payment}
                                  onChange={(e) => { setPayment(e.target.value); setSeparateBill(false); }}
                                />
                              </label>
                            )}
                            {separateRequired && <label>
                              <input type="checkbox" checked={separateBill} onChange={e => setSeparateBill(e.target.checked)} />
                              同月の登録済み請求には含まれない
                            </label>}
                          </>
                        )}
                      </>
                    )}
                  </>
                ) : mode !== "skip" ? (
                  <>
                    {edit ? (
                      <>
                        <p>{chosen?.Name}</p>
                        <label>
                          1{chosen?.Unit}の概算kcal
                          <input
                            type="number"
                            value={correction ?? ""}
                            placeholder="未確認"
                            onChange={(e) =>
                              setCorrection(
                                e.target.value === ""
                                  ? null
                                  : Number(e.target.value),
                              )
                            }
                          />
                        </label>
                        <small>
                          同じ品目を分けて食べた日の合計も更新します。
                        </small>
                      </>
                    ) : (
                      <label>
                        残っている食品
                        <select
                          value={selected}
                          onChange={(e) => {
                            setSelected(e.target.value);
                            setQty(week.Remaining[e.target.value] ?? 0);
                          }}
                        >
                          <option value="">選択してください</option>
                          {available.map((f) => (
                            <option key={f.ID} value={f.ID}>
                              {f.lot.Bought} {f.Name} 残り
                              {week.Remaining[f.ID] / 1000}
                              {f.Unit}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}
                    {chosen && (
                      <label>
                        食べた量（{chosen.Unit}）
                        <input
                          type="number"
                          step=".001"
                          value={qty / 1000 || ""}
                          onChange={(e) => setQty(units(e.target.value))}
                        />
                      </label>
                    )}
                  </>
                ) : (
                  <p>0 kcalの記録として扱います。</p>
                )}
              </fieldset>
            </article>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        {review ? (
          <>
            <button
              className="primary"
              disabled={busy}
              onClick={() => run(confirm)}
            >
              {op
                ? "反映結果を確認"
                : attachment && !attachment.after
                  ? "関連付けを解除して保存"
                  : "記録を保存"}
            </button>
            <button disabled={busy || !!op} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : (
          <button
            className="primary"
            disabled={busy || !week || invalid || match.incomplete}
            onClick={() => run(() => preview())}
          >
            反映結果を確認
          </button>
        )}
      </footer>
    </main>
  );
}
