import { yen } from "./api";
type Gap = { Date: string; Additional: number };
export type SpendingRoom = {
  Category: string;
  Start: string;
  End: string;
  Through: string;
  Mode: string;
  Payment: string;
  Limit: number;
  Spent: number;
  Feasible: boolean;
  Maximum: number;
  WithinBudget: number;
  Boundary: string;
  CurrentTotal: number;
  CurrentDeadline: string;
  MinimumTotal: number;
  Deadlines: Gap[] | null;
  DebitRisk: Gap | null;
  EstimatedIncomes: number;
  UnknownFacts: number;
  UndatedBudgets: number;
};
export function RoomCard({ room: r }: { room: SpendingRoom }) {
  return (
    <article>
      <h3>
        {r.Category} ・ {r.Start} 〜 {r.End}
      </h3>
      {r.Feasible ? (
        <>
          <strong>予算内であと使える額　{yen(r.WithinBudget)}</strong>
          <p>
            日末残高で見た上限　{yen(r.Maximum)}
            <br />
            上限を1円超えると {r.Boundary} に不足します。
          </p>
          {r.DebitRisk && (
            <p>
              上限まで使い、出金が先なら {r.DebitRisk.Date} に一時的に
              {yen(r.DebitRisk.Additional)}不足します。
            </p>
          )}
        </>
      ) : (
        <>
          <strong>残りを使わなくても必要な手取り　{yen(r.MinimumTotal)}</strong>
          <details>
            <summary>不足を補う期限</summary>
            {r.Deadlines?.map((d) => (
              <p key={d.Date}>
                {d.Date} までに追加 {yen(d.Additional)}
              </p>
            ))}
          </details>
        </>
      )}
      <p>
        予算 {yen(r.Limit)} ・ 利用済み {yen(r.Spent)}
        <br />
        現行予算で必要な手取り　{yen(r.CurrentTotal)}
        {r.CurrentDeadline && (
          <>
            <br />
            最初の不足日　{r.CurrentDeadline}
          </>
        )}
      </p>
      <p>
        {r.Mode === "daily" ? "日割り" : r.Payment + " に一括"}
        で計算。他の予算を維持して {r.Through} まで確認しました。
      </p>
      <small>
        見込み入金 {r.EstimatedIncomes}件を含む。未確認の入出金 {r.UnknownFacts}
        件、支払日未定の予算 {r.UndatedBudgets}件は対象外です。
      </small>
    </article>
  );
}
