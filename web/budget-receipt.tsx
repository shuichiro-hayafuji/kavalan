import { BudgetGaps, type BudgetGap } from "./budget-gaps";
import { type Report, final, yen } from "./api";
import { BudgetExclusions, type Impact } from "./impact";

export type Receipt = {
  BudgetGaps?: BudgetGap[];
  Version: string;
  Coverage: Impact["Current"];
  EstimatedIncomes: number | null;
  Unknown?: Impact["Unknown"];
  WithoutIncome?: Impact["Proposed"];
  Payments: Impact["Payments"];
  Current: Report;
};
export function BudgetReceipt({
  saved,
  version,
}: {
  saved: Receipt;
  version: string;
}) {
  const { Periods, Days } = saved.Current.Forecast;
  const end = Periods[Periods.length - 1].End;
  return (
    <article>
      <h3>予算反映時点の見通し</h3>
      <BudgetGaps gaps={saved.BudgetGaps} />
      {version && saved.Version !== version && (
        <p>
          反映後に家計が更新されています。最新の残高は資金繰りで確認してください。
        </p>
      )}
      <strong>
        {end} までの追加手取り　{yen(saved.Coverage.Total)}
      </strong>
      <p>
        最初の補填期限　{saved.Coverage.FirstDeadline || "なし"}
        <br />
        {end} の残高見込み　{final(saved.Current, end)}
      </p>
      {saved.EstimatedIncomes != null && (
        <small>
          見込み入金 {saved.EstimatedIncomes}件を含む、補填前の残高です。
        </small>
      )}
      {saved.WithoutIncome && (
        <p>
          見込み入金を除いた必要手取り　{yen(saved.WithoutIncome.Total)}
          <br />
          除外時の最初の期限　{saved.WithoutIncome.FirstDeadline || "なし"}
        </p>
      )}
      <BudgetExclusions
        unknown={saved.Unknown}
        version={saved.Version}
        latest={version}
      />
      {Object.keys(saved.Current.Undated ?? {}).length > 0 && (
        <p>支払日未定の予算は対象外です。</p>
      )}
      {saved.Payments?.filter((p) => p.Outside).map((p) => (
        <p key={p.ID}>{p.Date} の一括払いは予測期間外です。</p>
      ))}
      <details>
        <summary>反映後の期末残高と補填期限</summary>
        {Periods.map((p) => (
          <section key={p.Start}>
            <h4>
              {p.End}　{final(saved.Current, p.End)}
            </h4>
            {Days.filter(
              (d) => d.Date >= p.Start && d.Date <= p.End && d.Additional > 0,
            ).map((d) => (
              <div key={d.Date}>
                {d.Date} までに追加 {yen(d.Additional)}
                {d.Cumulative !== undefined && (
                  <small>（累計 {yen(d.Cumulative)}）</small>
                )}
              </div>
            ))}
          </section>
        ))}
      </details>
    </article>
  );
}
