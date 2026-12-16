import { applyReviewMatches } from "./review-rows";

function row(ID: string, Date: string, Select: boolean, Distinct = false) {
  return { Candidate: { Fact: { ID, Date }, Select, Distinct } };
}
const first = row("fixed", "2032-04-27", true);
const second = row("fixed", "2032-04-11", false, true);
const unrelated = row("income", "2032-04-15", true);
const blocked = { ...first, Matches: ["another"] };
for (const rows of [
  [first, second, unrelated],
  [second, unrelated, first],
]) {
  const result = applyReviewMatches(rows, [blocked]);
  if (
    result.length !== rows.length ||
    rows.some((r, i) => result[i] !== (r === first ? blocked : r))
  ) {
    throw Error("未選択の別案または対象外の予定が置き換わりました");
  }
}
const other = row("fixed", "2032-04-11", true);
const unchecked = row("fixed", "2032-04-27", false);
const retry = applyReviewMatches([unchecked, other], [{ ...other }]);
if (
  retry[0] !== unchecked ||
  !retry[1].Candidate.Select ||
  retry[1].Candidate.Fact.Date !== "2032-04-11"
) {
  throw Error("選び直した候補が保持されません");
}
