import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import { PeriodWarnings } from "./cashflow";

const [before, after] = JSON.parse(readFileSync(0, "utf8"));
function screen(data, planned) {
  return renderToStaticMarkup(
    <PeriodWarnings
      balances={data.PeriodBalances}
      warnings={data.Warnings}
      planned={planned}
      report={planned ? data.Planned : data.Required}
      excluded={data.Entries.filter((e) => e.Reason && (planned || !e.Budget))}
      breakdown={() => null}
    />,
  );
}
for (const planned of [true, false]) {
  const html = screen(before, planned);
  assert.equal(html.match(/class="period-card"/g)?.length, 6);
  assert.ok(html.includes("日付未定 ・ 全期間の計算対象外"));
  assert.ok(html.includes("金額未確認 ・ 更新料"));
  assert.ok(!screen(after, planned).includes("金額未確認 ・ 更新料"));
  assert.equal(html.includes("最初の不足 2032/4/10"), planned);
  if (planned) {
    assert.ok(html.includes("出金が先なら"));
    assert.ok(html.includes("期末 -5,200円"));
  }
}
