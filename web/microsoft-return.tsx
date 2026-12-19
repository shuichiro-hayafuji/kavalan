import { createRoot } from "react-dom/client";
import { finishMicrosoft } from "./microsoft";

export async function microsoftReturn() {
  const root = createRoot(document.getElementById("root")!);
  function show(message: string, complete = false) {
    root.render(
      <main className="owner-entry">
        <article>
          <small>KAVALAN</small>
          <h1>Microsoft との連携</h1>
          <p role="status">{message}</p>
          {complete && <a href="/">ホームへ</a>}
        </article>
      </main>,
    );
  }
  show("接続を確認しています。");
  try {
    const result = await finishMicrosoft(new URL(location.href), () =>
      history.replaceState(null, "", "/"),
    );
    if (result === "done") {
      show(
        "読み取り用の接続を確認しました。ホームの「予定とタスクの保存先」で、予定表とリストをそれぞれ確認してください。",
        true,
      );
      return;
    }
  } catch {}
  show(
    "連携を完了できませんでした。ログイン状態を確認し、ホームからもう一度始めてください。",
    true,
  );
}
