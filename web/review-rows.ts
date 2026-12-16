type ReviewRow = {
  Candidate: { Select: boolean; Fact: { ID: string } };
};

// 同じ予定に対する別案はIDが共通でも、本人が選んだ行だけを照合に送る。
export function applyReviewMatches<T extends ReviewRow>(
  rows: T[],
  matches: T[],
): T[] {
  const byID = new Map(matches.map((row) => [row.Candidate.Fact.ID, row]));
  return rows.map((row) =>
    row.Candidate.Select ? (byID.get(row.Candidate.Fact.ID) ?? row) : row,
  );
}
