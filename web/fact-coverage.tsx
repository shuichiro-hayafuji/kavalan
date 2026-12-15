import { type Report, yen } from "./api";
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
  function amount(report: Report, date: string) {
    const d = report.Forecast.Days.find((d) => d.Date === date);
    return d ? yen(d.Additional) : "期間外";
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
                  <td>{amount(before, d)}</td>
                  <td>{amount(after, d)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
    </>
  );
}
