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
