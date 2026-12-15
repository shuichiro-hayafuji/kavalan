import { UnknownDetails, type UnknownBreakdown } from "./room";
import {
  final,
  yen,
  type Report,
  increaseSummary,
  type FundingIncrease,
} from "./api";

type Coverage = { Total: number; FirstDeadline: string };
export type Impact = {
  FirstIncrease?: FundingIncrease;
  FirstIncreaseWithoutIncome?: FundingIncrease;
  Unknown?: UnknownBreakdown["Unknown"];
  Through: string;
  EstimatedIncomes: number;
  Current: Coverage;
  Proposed: Coverage;
  WithoutIncome?: { Current: Coverage; Proposed: Coverage } | null;
  Payments: { ID: string; Date: string; Outside: boolean }[] | null;
};
function deadlines(label: string, r: Report, i: number) {
  const p = r.Forecast.Periods[i];
  return (
    <div>
      {p.MaxGap > 0 && (
        <div>
          {label}の最大不足　{p.WorstDate} に{yen(p.MaxGap)}
        </div>
      )}
      {r.Forecast.Days.filter(
        (d) => d.Date >= p.Start && d.Date <= p.End && d.Additional > 0,
      ).map((d) => (
        <div key={d.Date}>
          {label}　{d.Date} までに追加 {yen(d.Additional)}
          {d.Cumulative !== undefined && (
            <small>（累計 {yen(d.Cumulative)}）</small>
          )}
        </div>
      ))}
    </div>
  );
}
export function BudgetExclusions({
  unknown,
  version,
  latest,
}: {
  unknown: Impact["Unknown"];
  version: string;
  latest: string;
}) {
  if (!unknown)
    return <small>この記録には未確認の入出金の件数がありません。</small>;
  const count =
    unknown.Income + unknown.Debit + unknown.MissingAmount + unknown.Zero;
  if (!count) return null;
  return (
    <div>
      <strong>残高に含めていない入出金　{count}件</strong>
      <UnknownDetails
        data={{ Unknown: unknown }}
        version={latest === version ? version : ""}
      />
      {latest && latest !== version && (
        <small>家計が更新されたため、当時の件数だけを表示しています。</small>
      )}
    </div>
  );
}

export function BudgetImpact({
  version,
  latest,
  impact: x,
  current: a,
  proposed: b,
}: {
  version: string;
  latest: string;
  impact: Impact;
  current: Report;
  proposed: Report;
}) {
  return (
    <>
      <p>
        {x.Through} までに必要な追加手取り
        <br />
        <strong>
          {yen(x.Current.Total)} → {yen(x.Proposed.Total)}
        </strong>
        <br />
        最初の期限　{x.Current.FirstDeadline || "なし"} →{" "}
        {x.Proposed.FirstDeadline || "なし"}
      </p>
      <small>
        見込み入金 {x.EstimatedIncomes}
        件を含みます。補填前の日末残高で計算しています。
      </small>
      {x.FirstIncrease && (
        <p>
          <strong>{increaseSummary(x.FirstIncrease, "現行")}</strong>
        </p>
      )}
      {x.WithoutIncome && (
        <p>
          見込み入金がすべて入らない場合
          <br />
          追加手取り（現行 → 変更案）
          <br />
          <strong>
            {yen(x.WithoutIncome.Current.Total)} →{" "}
            {yen(x.WithoutIncome.Proposed.Total)}
          </strong>
          <br />
          最初の期限　{x.WithoutIncome.Current.FirstDeadline || "なし"} →{" "}
          {x.WithoutIncome.Proposed.FirstDeadline || "なし"}
          {x.FirstIncreaseWithoutIncome && (
            <>
              <br />
              <strong>
                {increaseSummary(x.FirstIncreaseWithoutIncome, "現行")}
              </strong>
            </>
          )}
        </p>
      )}
      {!!(
        Object.keys(a.Undated ?? {}).length ||
        Object.keys(b.Undated ?? {}).length
      ) && <p>日末残高に含めない未配分予算　{Object.keys(a.Undated ?? {}).length}件 → {Object.keys(b.Undated ?? {}).length}件</p>}
      <BudgetExclusions unknown={x.Unknown} version={version} latest={latest} />
      <details>
        <summary>全期間の残高と補填期限</summary>
        {a.Forecast.Periods.map((p, i) => (
          <section key={p.Start}>
            <h4>
              {p.Start} 〜 {p.End}
            </h4>
            <div>
              期末残高　{final(a, p.End)} → {final(b, p.End)}
            </div>
            <div>
              追加手取り　{yen(p.Additional)} →{" "}
              {yen(b.Forecast.Periods[i].Additional)}
            </div>
            {deadlines("現行", a, i)}
            {deadlines("変更案", b, i)}
          </section>
        ))}
      </details>
    </>
  );
}
