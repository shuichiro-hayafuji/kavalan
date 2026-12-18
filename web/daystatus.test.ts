import { deleteLabel, removedIDs, writeLabel } from "./daystatus";

function check(value: boolean) {
  if (!value) throw Error("予定の登録・削除結果と表示が一致しません");
}
check(writeLabel({ Outcome: "failed" }) === "登録失敗");
check(writeLabel({ Outcome: "unknown" }).includes("未確認"));
check(writeLabel({ Outcome: "skipped" }).includes("未登録"));
check(writeLabel({ Outcome: "confirmed" }) === "模擬登録済み");
check(writeLabel({ Outcome: "unchecked" }) === "未送信");
check(writeLabel().includes("未確認"));
check(deleteLabel("mismatch").includes("保留"));
check(deleteLabel("unknown").includes("未確認"));
check(removedIDs().size === 0);
const tasks = ["a", "b", "c", "d"].map((TaskID) => ({ TaskID }));
const removed = removedIDs({
  Preview: { Review: { Delete: tasks } },
  Events: { Writes: [], Deletes: ["unknown", "confirmed", "mismatch"] },
});
check(removed.size === 1 && removed.has("b"));
check(writeLabel({ Outcome: "confirmed" }, false) === "登録確認済み");
check(deleteLabel("confirmed", false) === "削除確認済み");
