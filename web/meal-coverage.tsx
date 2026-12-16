export type MealCoverage = {
  Entries: number;
  Missing: string[] | null;
  SkippedSlots: string[] | null;
  UnknownSlots: string[] | null;
  Kcal: number;
  Known: boolean;
  Partial: boolean;
};

export function intake(d: MealCoverage) {
  if (!d.Entries) return "未記録";
  if (!d.Known) return "kcal不明";
  if (d.Entries === d.SkippedSlots?.length) return "欠食のみ";
  return d.Kcal + " kcal" + (d.Partial ? "＊" : "");
}

export function MealDetails({ day }: { day: MealCoverage }) {
  return (
    <>
      {day.Missing?.length ? <div>未記録　{day.Missing.join("・")}</div> : null}
      {day.SkippedSlots?.length ? (
        <div>欠食　{day.SkippedSlots.join("・")}（0 kcal）</div>
      ) : null}
      {day.UnknownSlots?.length ? (
        <div>kcal不明　{day.UnknownSlots.join("・")}</div>
      ) : null}
    </>
  );
}
