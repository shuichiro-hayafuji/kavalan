import { type Report, yen } from "./api";
type Counts = NonNullable<Report["Unknown"]>;
function total(u: Counts) {
  return u.Income + u.Debit + u.MissingAmount + u.Zero;
}

export function FactExclusions({
  before,
  after,
}: {
  before?: Report;
  after: Report;
}) {
  const a = before?.Unknown,
    b = after.Unknown;
  if (!b || (before && !a))
    return <p>保存時の未確認件数は記録されていません。</p>;
  function breakdown(label: string, u: Counts) {
    if (!total(u)) return null;
    return (
      <p>
        {label}入金 {u.Income}件 ・ 出金 {u.Debit}件 ・ 金額不明{" "}
        {u.MissingAmount}件{u.Zero > 0 && " ・ 0円 " + u.Zero + "件"}
        <br />
        うち日付未定 {u.Undated}件
      </p>
    );
  }
  return (
    <>
      <strong>
        残高に含めていない入出金　{a && total(a) + "件 → "}
        {total(b)}件
      </strong>
      {a && breakdown("反映前　", a)}
      {breakdown(a ? "反映後　" : "", b)}
    </>
  );
}

export function WithoutIncome({
  before,
  after,
}: {
  before?: Report;
  after: Report;
}) {
  if (
    !after.Funding ||
    (!before?.Funding?.EstimatedIncomes && !after.Funding.EstimatedIncomes)
  )
    return null;
  const a = before?.WithoutIncome,
    b = after.WithoutIncome;
  if (!b || (before && !a))
    return (
      <p>
        {before
          ? "見込み入金を除いた集計がありません。"
          : "見込み入金を除いた集計は保存されていません。"}
      </p>
    );
  return (
    <>
      <h3>見込み入金をすべて除いた場合{a && " ・ 反映前 → 反映後"}</h3>
      <strong>
        必要な追加手取り　{a && yen(a.Total) + " → "}
        {yen(b.Total)}
      </strong>
      <p>
        最初の補填期限　{a && (a.FirstDeadline || "なし") + " → "}
        {b.FirstDeadline || "なし"}
      </p>
      <small>確定した入金と見込みの支出は計算に含めます。</small>
    </>
  );
}

export function FactCoverage({
  before,
  after,
}: {
  before: Report;
  after: Report;
}) {
  const a = before.Funding,
    b = after.Funding;
  if (!a || !b) return null;
  const dates = [
    ...new Set(
      [...before.Forecast.Days, ...after.Forecast.Days]
        .filter((d) => d.Additional > 0)
        .map((d) => d.Date),
    ),
  ].sort();
  const oldDays = new Map(before.Forecast.Days.map((d) => [d.Date, d]));
  const newDays = new Map(after.Forecast.Days.map((d) => [d.Date, d]));
  const sameStart =
    before.Forecast.Days[0]?.Date === after.Forecast.Days[0]?.Date;
  function firstIncrease() {
    if (!sameStart) return;
    for (const day of after.Forecast.Days) {
      const old = oldDays.get(day.Date)?.Cumulative;
      if (old === undefined || day.Cumulative === undefined) return;
      if (day.Cumulative > old)
        return { date: day.Date, extra: day.Cumulative - old };
    }
  }
  const increase = firstIncrease();
  function amount(d?: Report["Forecast"]["Days"][number]) {
    if (!d) return "期間外";
    return (
      <>
        {yen(d.Additional)}
        <br />
        <small>
          累計　{d.Cumulative === undefined ? "未記録" : yen(d.Cumulative)}
        </small>
      </>
    );
  }
  return (
    <>
      <h3>必要な追加手取り ・ 反映前 → 反映後</h3>
      {before.Forecast.Periods.at(-1)?.End !==
      after.Forecast.Periods.at(-1)?.End ? (
        <p>
          反映前　{before.Forecast.Periods.at(-1)?.End}まで　{yen(a.Total)}
          <br />
          反映後　{after.Forecast.Periods.at(-1)?.End}まで　{yen(b.Total)}
        </p>
      ) : (
        <strong>
          {after.Forecast.Periods.at(-1)?.End} まで　{yen(a.Total)} →{" "}
          {yen(b.Total)}
        </strong>
      )}
      <p>
        最初の補填期限　{a.FirstDeadline || "なし"} →{" "}
        {b.FirstDeadline || "なし"}
        <br />
        見込み入金　{a.EstimatedIncomes}件 → {b.EstimatedIncomes}件
      </p>
      {increase && (
        <p>
          <strong>
            {increase.date} までに反映前より {yen(increase.extra)}{" "}
            多く必要です。
          </strong>
        </p>
      )}
      {!sameStart && (
        <p>
          予測開始日が異なるため、累計額はそれぞれの開始日から集計しています。
        </p>
      )}
      <FactExclusions before={before} after={after} />
      <small>予算を含む日末残高で計算し、同じ不足は一度だけ数えます。</small>
      {!!(
        Object.keys(before.Undated ?? {}).length ||
        Object.keys(after.Undated ?? {}).length
      ) && <p>支払日未定の予算は対象外です。</p>}
      {!!dates.length && (
        <details>
          <summary>期限ごとの追加手取り</summary>
          <table>
            <thead>
              <tr>
                <th>期限</th>
                <th>反映前</th>
                <th>反映後</th>
              </tr>
            </thead>
            <tbody>
              {dates.map((d) => (
                <tr key={d}>
                  <th>{d}</th>
                  <td>{amount(oldDays.get(d))}</td>
                  <td>{amount(newDays.get(d))}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
      <WithoutIncome before={before} after={after} />
    </>
  );
}
