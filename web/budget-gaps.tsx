export type BudgetGap = { Category: string; Start: string; End: string };

export function BudgetGaps({ gaps }: { gaps?: BudgetGap[] | null }) {
  if (!gaps?.length) return null;
  return (
    <div>
      <strong>予算が未設定の期間があります</strong>
      <p>この期間の未設定分は、予算込みの残高からも引いていません。</p>
      {gaps.map((g) => (
        <p key={g.Category + g.Start}>
          {g.Category || "全費目"}　{g.Start} 〜 {g.End}
        </p>
      ))}
    </div>
  );
}

export type BudgetCheck = { Scope: string; Gaps: BudgetGap[] | null };

export function ChatBudgetChecks({ checks }: { checks: BudgetCheck[] }) {
  return (
    <article>
      <strong>予算の設定状況</strong>
      <p>
        未設定分の支出は計算に含みません。未設定区間が残る場合、使える額と必要な手取りは暫定です。
      </p>
      {checks.map(({ Scope, Gaps }) => {
        const label = Scope + "の未設定区間（" + (Gaps?.length ?? 0) + "件）";
        if (!Gaps?.length) return <p key={Scope}>{label}</p>;
        return (
          <details key={Scope}>
            <summary>{label}</summary>
            {Gaps.map((g) => (
              <p key={g.Category + g.Start}>
                {g.Category || "全費目"}　{g.Start} 〜 {g.End}
              </p>
            ))}
          </details>
        );
      })}
    </article>
  );
}
