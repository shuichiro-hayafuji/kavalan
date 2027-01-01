import { signIn } from "./google";

const start = document.querySelector("button")!;
const status = document.querySelector("p")!;
const target = document.querySelector("section")!;
const deadline = Number(document.querySelector("main")!.dataset.deadline);
const cancel = new AbortController();
let finished = false;
function expire() {
  if (finished) return;
  start.disabled = true;
  target.replaceChildren();
  cancel.abort();
  status.textContent =
    "受付時間が終了しました。保存結果を確認し、未保存なら本人確認を起動し直してください。";
}
const remaining = deadline - Date.now();
if (!Number.isSafeInteger(deadline) || remaining <= 0) expire();
const timer = window.setTimeout(expire, Math.max(0, remaining));
window.addEventListener("pagehide", expire, { once: true });
start.onclick = async () => {
  if (Date.now() >= deadline || cancel.signal.aborted) return expire();
  start.disabled = true;
  const until = new Date(deadline).toLocaleTimeString("ja-JP");
  status.textContent = `${until} までに本人として使うGoogleアカウントを選んでください。`;
  try {
    await signIn(target, cancel.signal, undefined, { deadline });
    status.textContent =
      "検証した候補をこのMacに保存しました。本人の登録はまだ完了していません。";
  } catch {
    if (!cancel.signal.aborted)
      status.textContent =
        "保存を確認できませんでした。既存の候補と実行結果を確認してください。";
  } finally {
    finished = true;
    clearTimeout(timer);
    target.replaceChildren();
  }
};
