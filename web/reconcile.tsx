import { useState } from "react";
import { yen } from "./api";
type Payment = {
  ID: string;
  Category: string;
  Date: string;
  Yen: number | null;
  Confidence: string;
};
export type Pair = {
  CSV: Payment;
  Scheduled: Payment;
  CSVSource: string;
  CanLink: boolean;
};
export type Decision = {
  CSV: string;
  Scheduled: string;
  Choice: "same" | "distinct";
};
export function useMatching() {
  const [pairs, setPairs] = useState<Pair[]>([]);
  const [choices, setChoices] = useState<Decision[]>([]);
  function reset(list: Pair[] = []) {
    setPairs(list);
    setChoices([]);
  }
  function view(locked: boolean) {
    if (!pairs.length) return null;
    return (
      <article>
        <h2>同じ取引ですか？</h2>
        <p>
          同じ場合はCSVの明細だけを残高に反映します。別の場合はそれぞれの確度に従って計算します。
        </p>
        {pairs.map(({ CSV: a, Scheduled: b, CSVSource, CanLink }, i) => {
          const incoming = (a.Yen ?? 0) > 0;
          const current = choices.find(
            (d) => d.CSV === a.ID && d.Scheduled === b.ID,
          );
          const used = choices.some(
            (d) =>
              d !== current &&
              d.Choice === "same" &&
              (d.CSV === a.ID || d.Scheduled === b.ID),
          );
          const label = (p: Payment) =>
            [
              p.Category,
              p.Date || "日付未定",
              p.Yen === null ? "金額未定" : yen(p.Yen),
              p.Confidence === "confirmed"
                ? "確定"
                : p.Confidence === "estimated"
                  ? "見込み"
                  : "未確認",
            ].join("　");
          return (
            <fieldset key={i} disabled={locked}>
              <legend>
                照合 {i + 1} / {pairs.length}
              </legend>
              <span>
                {CSVSource}　{label(a)}
              </span>
              <span>予定　{label(b)}</span>
              {incoming && a.Yen !== null && b.Yen !== null && b.Yen > 0 && (
                <strong>
                  予定との差 {a.Yen > b.Yen ? "+" : ""}
                  {yen(a.Yen - b.Yen)}
                </strong>
              )}
              {!CanLink && (
                <small>
                  別の明細との照合状況や日付・金額・確度を確認してください。同じ取引なら入力を訂正してください。
                </small>
              )}
              {used && <small>一方の明細は別の組で選択済みです。</small>}
              <select
                aria-label={"照合結果 " + (i + 1)}
                value={current?.Choice ?? ""}
                onChange={(e) => {
                  const next = choices.filter((d) => d !== current);
                  const Choice = e.target.value;
                  if (Choice === "same" || Choice === "distinct")
                    next.push({ CSV: a.ID, Scheduled: b.ID, Choice });
                  setChoices(next);
                }}
              >
                <option value="">選択してください</option>
                <option disabled={!CanLink || used} value="same">
                  {incoming ? "同じ入金" : "同じ支払い"}
                </option>
                <option value="distinct">
                  {incoming ? "別の入金" : "別の支払い"}
                </option>
              </select>
            </fieldset>
          );
        })}
      </article>
    );
  }
  return {
    reset,
    view,
    choices,
    incomplete: pairs.length !== choices.length,
    active: pairs.length > 0,
  };
}

export function MatchedPayments({ pairs }: { pairs?: Pair[] }) {
  const format = (v: number | null) => (v === null ? "未確認" : yen(v));
  return (
    pairs?.map((p) => (
      <p key={p.CSV.ID}>
        {(p.CSV.Yen ?? 0) > 0 ? "入金" : "出金"}は明細だけを計上します。
        <br />
        計算から外す予定　{p.Scheduled.Date} {p.Scheduled.Category}{" "}
        {format(p.Scheduled.Yen)}
        <br />
        {(p.CSV.Yen ?? 0) > 0 ? "銀行明細" : "取引明細"}　{p.CSV.Date}{" "}
        {p.CSV.Category} {format(p.CSV.Yen)}
      </p>
    )) ?? null
  );
}
