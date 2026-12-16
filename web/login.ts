import { signIn } from "./google";
import "./style.css";
import "./owner.css";

const action = document.querySelector("button")!;
const container = document.getElementById("button")!;
const notice = document.querySelector("p")!;
const cancel = new AbortController();

window.addEventListener("pagehide", () => cancel.abort(), { once: true });
window.addEventListener("pageshow", (e) => {
  if (e.persisted) location.replace("/");
});
action.onclick = async () => {
  action.hidden = true;
  notice.textContent =
    "Googleのログインボタンを準備しています。表示されたら、アカウントを選んでください。";
  const timer = window.setTimeout(() => cancel.abort(), 5 * 60 * 1000);
  try {
    await signIn(container, cancel.signal);
    location.replace("/");
  } catch {
    container.replaceChildren();
    notice.textContent =
      "本人を確認できませんでした。通信とアカウントを確認して、もう一度お試しください。";
    action.hidden = false;
    action.textContent = "やり直す";
    action.onclick = () => location.reload();
  } finally {
    clearTimeout(timer);
  }
};
