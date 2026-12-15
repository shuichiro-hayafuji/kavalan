import { calendarDate, calendarRange, yen } from "./api";

type Difference = { Date: string; Current: number; Without: number };
type Impact = {
  CurrentFirst: string;
  First: string;
  Periods: { Start: string; End: string; Additional: number }[];
  FirstExtra: Difference | null;
  FirstDebit: Difference | null;
  Total: number;
  CurrentTotal: number;
  Deadlines: { Date: string; Additional: number; Cumulative: number }[] | null;
};
export type Comparison = { Count: number; Planned: Impact; Required: Impact };

export type ExpenseComparison = Comparison & {
  Amount: number;
  Items: { Date: string; Category: string; Card?: string; Amount: number }[];
};

export type Risk = Comparison & {
  Amount: number;
  Charges: {
    Card: string;
    Category: string;
    Use: string;
    Payment: string;
    Amount: number;
  }[];
};
export function incomeNotices(data?: Comparison, card = false) {
  if (!data) return [];
  return [true, false].flatMap((planned) => {
    const impact = planned ? data.Planned : data.Required;
    const d = impact.FirstExtra ?? impact.FirstDebit;
    if (!d) return [];
    return [
      {
        planned,
        date: d.Date,
        comparison: !card,
        card,
        text:
          (planned ? "予算込み" : "必須支出のみ") +
          (card ? " ・ 未確認分を別払いにすると" : " ・ 見込み入金を除くと") +
          calendarDate(d.Date) +
          (impact.FirstExtra ? "までにさらに" : "の出金先行時にさらに") +
          yen(d.Without - d.Current) +
          (impact.FirstExtra ? "必要" : "不足"),
      },
    ];
  });
}

export function FundingComparison({
  risk,
  expenses,
  data,
  planned,
  expanded,
}: {
  data: Comparison;
  planned: boolean;
  expanded: boolean;
  risk?: Risk;
  expenses?: ExpenseComparison;
}) {
  const impact = planned ? data.Planned : data.Required;
  const scenario = expenses ? "支出を含めた場合" : risk ? "別払い時" : "除外後";
  const { FirstExtra: extra, FirstDebit: debit } = impact;
  return (
    <details open={expanded}>
      <summary>
        {expenses ? "確認待ちの支出を含めた場合" : risk ? "未確認分を別払いにした場合" : "見込み入金を除いた場合"}（
        {data.Count}件）
      </summary>
      {expenses ? (
        <>
          <p>日付と金額がそろった確認待ちの支出をすべて支払う試算です。見込み入金は含め、未確認の入金は除きます。登録内容は変わりません。</p>
          <div className="entry">
            確認待ちの支出合計<b>{yen(expenses.Amount)}</b>
          </div>
          {expenses.Items.some((item) => item.Card) && (
            <p>カードの別払い分も含みます。別払いだけの試算とは合算しません。</p>
          )}
        </>
      ) : risk ? (
        <>
          <p>
            請求に含まれるか未確認の残額を、それぞれの引落予定日に別途支払う試算です。見込み入金を含みます。登録内容は変わりません。
          </p>
          <div className="entry">
            別払いの合計<b>{yen(risk.Amount)}</b>
          </div>
        </>
      ) : (
        <p>
          見込み入金がすべて期間内に入らない場合の試算です。登録済みの入出金は変わりません。
        </p>
      )}
      {(risk || expenses) && (
          <div className="entry">
            最初の不足日
            <b>
              {impact.CurrentFirst ? calendarDate(impact.CurrentFirst) : "なし"}{" "}
              → {impact.First ? calendarDate(impact.First) : "なし"}
            </b>
          </div>
      )}
      <h2>{planned ? "予算込み" : "必須支出のみ"} ・ 全期間</h2>
      <div className="entry">
        通常の必要手取り<b>{yen(impact.CurrentTotal)}</b>
      </div>
      <div className="entry">
        {scenario}の必要手取り<b>{yen(impact.Total)}</b>
      </div>
      <div className="entry">
        全期間の差額<b>{yen(impact.Total - impact.CurrentTotal)}</b>
      </div>
      <h2>必要手取りが初めて増える日</h2>
      {extra ? (
        <p>
          {calendarDate(extra.Date)}までにさらに
          {yen(extra.Without - extra.Current)}必要
          <br />
          その日までの累計　{yen(extra.Current)} → {yen(extra.Without)}
        </p>
      ) : (
        <p>日末の不足を補う金額は増えません。</p>
      )}
      {debit && (
        <p>
          出金が先の場合は{calendarDate(debit.Date)}に初めて不足が増えます（
          {yen(debit.Current)} → {yen(debit.Without)}
          ）。補填前の不足額は手取りに足しません。
        </p>
      )}
      {risk && (
        <>
          <h2>別払いと仮定した利用分</h2>
          {risk.Charges.map((c, i) => (
            <div key={i} className="entry">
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
        </>
      )}
      {expenses && (
        <>
          <h2>仮に含めた支出</h2>
          {expenses.Items.map((item, i) => (
            <div key={i} className="entry">
              <span>
                {item.Category}
                <small>{calendarDate(item.Date)}{item.Card && " ・ " + item.Card + " 別払い"}</small>
              </span>
              <b>{yen(item.Amount)}</b>
            </div>
          ))}
        </>
      )}
      <h2>{scenario}の補填期限</h2>
      {impact.Total === 0 ? (
        <p>追加の入金は不要です。</p>
      ) : (
        impact.Periods.filter((p) => p.Additional > 0).map((p) => (
          <details key={String(planned) + p.Start}>
            <summary>
              <span>
                {calendarRange(p.Start, p.End)}
                <br />
                追加手取り {yen(p.Additional)}
              </span>
            </summary>
            {impact.Deadlines?.filter(
              (d) => p.Start <= d.Date && d.Date <= p.End,
            ).map((d) => (
              <div className="entry" key={d.Date}>
                <span>
                  {calendarDate(d.Date)}まで
                  <small>累計 {yen(d.Cumulative)}</small>
                </span>
                <b>{yen(d.Additional)}</b>
              </div>
            ))}
          </details>
        ))
      )}
    </details>
  );
}
