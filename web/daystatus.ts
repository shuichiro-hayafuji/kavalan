type Write = { Outcome: string; Detail?: string };
export type Report = {
  Deletes: string[] | null;
  Writes: Write[];
  NeedsLogin?: boolean;
};

export function writeLabel(write?: Write) {
  switch (write?.Outcome) {
    case "confirmed":
      return "模擬登録済み";
    case "skipped":
      return "開始時刻を過ぎたため未登録";
    case "failed":
      return "登録失敗";
    case "unchecked":
      return "未送信";
    default:
      return "登録結果が未確認です。重複を避けるため再登録は保留中です。";
  }
}

export function deleteLabel(state?: string) {
  switch (state) {
    case "confirmed":
      return "模擬削除済み";
    case "mismatch":
      return "登録先または内容が変わったため削除保留";
    case "unknown":
      return "削除結果が未確認";
    default:
      return "削除保留";
  }
}

export function removedIDs(day?: {
  Preview: { Review: { Delete: { TaskID: string }[] | null } };
  Events: Report;
}) {
  const tasks = day?.Preview.Review.Delete ?? [];
  return new Set(
    tasks
      .filter((_, i) => day?.Events.Deletes?.[i] === "confirmed")
      .map((task) => task.TaskID),
  );
}
