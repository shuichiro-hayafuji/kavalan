import { FactExclusions, WithoutIncome } from "./fact-coverage";
import { BudgetGaps, type BudgetGap } from "./budget-gaps";
import { final, yen, type Report } from "./api";

export const pendingNotice =
  "反映結果を受け取れませんでした。画面を閉じずに「反映結果を確認」を押してください。";

export type FactResult = {
  BudgetGaps?: BudgetGap[];
  Count: number;
  Version: string;
  Current: Report;
};

export function SavedForecast({ current }: { current: Report }) {
  const { Days, Periods } = current.Forecast;
  const due = Days.filter((d) => d.Additional > 0);
  const f = current.Funding;
  if (!Periods.length) return <p>予測期間を確認できません。</p>;
  return (
    <>
      <h3>
        反映時点の見通し　{Periods[0].Start} 〜 {Periods.at(-1)!.End}
      </h3>
      {f ? (
        <>
          <strong>必要な追加手取り　{yen(f.Total)}</strong>
          <p>最初の補填期限　{f.FirstDeadline || "なし"}</p>
          <small>
            見込み入金 {f.EstimatedIncomes}件を含む、補填前の残高です。
          </small>
        </>
      ) : (
        <p>
          保存時の集計がありません。期限別の内訳は日別予測から確認できます。
        </p>
      )}
      <div>
        <FactExclusions after={current} />
      </div>
      {!!Object.keys(current.Undated ?? {}).length && (
        <p>未配分の予算は対象外です。</p>
      )}
      {!!due.length && (
        <details>
          <summary>期限ごとの追加手取り</summary>
          {due.map((d) => (
            <div key={d.Date}>
              {d.Date} までに追加 {yen(d.Additional)}
              {d.Cumulative !== undefined && (
                <small>（累計 {yen(d.Cumulative)}）</small>
              )}
            </div>
          ))}
        </details>
      )}
      <WithoutIncome after={current} />
      <table>
        <thead>
          <tr>
            <th>期末日</th>
            <th>残高見込み</th>
          </tr>
        </thead>
        <tbody>
          {Periods.map((p) => (
            <tr key={p.End}>
              <th>{p.End}</th>
              <td>{final(current, p.End)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

export function FactComplete({
  returnLabel = "予算を相談する",
  saved,
  title,
  notice,
  close,
}: {
  saved: FactResult;
  returnLabel?: string;
  title: string;
  notice?: string;
  close: (changed: boolean) => void;
}) {
  return (
    <main className="intake">
      <header>
        <h1>{title}</h1>
        <button onClick={() => close(true)}>完了</button>
      </header>
      <section>
        <article>
          {notice && <p>{notice}</p>}
          <BudgetGaps gaps={saved.BudgetGaps} />
          <SavedForecast current={saved.Current} />
          <button className="primary" onClick={() => close(true)}>
            {returnLabel}
          </button>
        </article>
      </section>
    </main>
  );
}
