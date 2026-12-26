import { signIn } from "./google";

const start = document.querySelector("button")!;
const status = document.querySelector("p")!;
const target = document.querySelector("section")!;
const cancel = new AbortController();
window.addEventListener("pagehide", () => cancel.abort(), { once: true });
start.onclick = async () => {
  start.disabled = true;
  status.textContent = "本人として登録したいGoogleアカウントを選んでください。";
  try {
    await signIn(target, cancel.signal, undefined, "candidate");
    status.textContent =
      "検証した候補をこのMacに保存しました。本人の登録はまだ完了していません。";
  } catch {
    status.textContent =
      "保存を確認できませんでした。既存の候補と実行結果を確認してください。";
  } finally {
    target.replaceChildren();
  }
};
