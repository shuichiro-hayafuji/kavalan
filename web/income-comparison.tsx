import { calendarDate, calendarRange, yen } from "./api";

type Difference = { Date: string; Current: number; Without: number };
type Impact = {
  Periods: { Start: string; End: string; Additional: number }[];
  FirstExtra: Difference | null;
  FirstDebit: Difference | null;
  Total: number;
  CurrentTotal: number;
  Deadlines: { Date: string; Additional: number; Cumulative: number }[] | null;
};
export type Comparison = { Count: number; Planned: Impact; Required: Impact };

export function incomeNotices(data?: Comparison) {
  if (!data) return [];
  return [true, false].flatMap((planned) => {
    const impact = planned ? data.Planned : data.Required;
    const d = impact.FirstExtra ?? impact.FirstDebit;
    if (!d) return [];
    return [
      {
        planned,
        date: d.Date,
        comparison: true,
        text:
          (planned ? "予算込み" : "必須支出のみ") +
          " ・ 見込み入金を除くと" +
          calendarDate(d.Date) +
          (impact.FirstExtra ? "までにさらに" : "の出金先行時にさらに") +
          yen(d.Without - d.Current) +
          (impact.FirstExtra ? "必要" : "不足"),
      },
    ];
  });
}

export function IncomeComparison({
  data,
  planned,
  expanded,
}: {
  data: Comparison;
  planned: boolean;
  expanded: boolean;
}) {
  const impact = planned ? data.Planned : data.Required;
  const { FirstExtra: extra, FirstDebit: debit } = impact;
  return (
    <details open={expanded}>
      <summary>見込み入金を除いた場合（{data.Count}件）</summary>
      <p>
        見込み入金がすべて期間内に入らない場合の試算です。登録済みの入出金は変わりません。
      </p>
      <h2>{planned ? "予算込み" : "必須支出のみ"} ・ 全期間</h2>
      <div className="entry">
        通常の必要手取り<b>{yen(impact.CurrentTotal)}</b>
      </div>
      <div className="entry">
        除外後の必要手取り<b>{yen(impact.Total)}</b>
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
      <h2>除外後の補填期限</h2>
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
