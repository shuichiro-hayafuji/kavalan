import { useEffect, useRef, useState } from "react";
import { post } from "./api";
type Status = {
  Enabled: boolean;
  Connected: boolean;
  Welcome: boolean;
  Model: string;
};
const usage = (
  <a href="https://chatgpt.com/settings/usage" target="_blank" rel="noreferrer">
    利用状況を確認
  </a>
);
export function usePlan(busy: boolean) {
  const [state, set] = useState<Status>();
  const [notice, warn] = useState("");
  const [pending, lock] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const disabled = busy || pending;
  async function refresh() {
    try {
      const res = await fetch("/v1/plan");
      if (!res.ok) throw new Error(String(res.status));
      const data: Status = await res.json();
      if (typeof data.Enabled !== "boolean") throw new Error();
      set(data);
    } catch (e) {
      set(undefined);
      warn(
        e instanceof Error && e.message === "429"
          ? "ChatGPTの利用制限に達しました。"
          : "接続状態を取得できませんでした。",
      );
    }
  }
  useEffect(() => {
    if (location.search === "?plan=failed") {
      history.replaceState(null, "", "/");
      warn(
        "サインインできませんでした。アカウントと利用許可を確認してください。",
      );
    }
    void refresh();
  }, []);
  useEffect(() => {
    const d = dialog.current;
    if (state?.Welcome && d) {
      d.showModal();
      return () => d.close();
    }
  }, [state?.Welcome]);
  async function action(key: "start" | "stop" | "ack" | "retry") {
    if (disabled) return;
    warn("");
    lock(true);
    try {
      if (key === "start") {
        const { URL: target } = await post<{ URL: string }>("plan/start", {});
        if (new URL(target).origin !== "https://auth.openai.com")
          throw new Error();
        window.location.assign(target);
        return;
      }
      if (key !== "retry") {
        const result = await post<{ Revoked?: boolean }>("plan/" + key, {});
        if (result.Revoked === false)
          warn(
            "ローカルの接続を終了しました。ChatGPT側で連携の解除を確認してください。",
          );
      }
      await refresh();
    } catch {
      warn("操作を完了できませんでした。接続を確認してください。");
    } finally {
      lock(false);
    }
  }
  const alert = notice && <p role="alert">{notice}</p>;
  const stop = (
    <button disabled={disabled} onClick={() => action("stop")}>
      サインアウト
    </button>
  );
  const controls =
    state?.Enabled === false ? null : (
      <div className="plan">
        {alert}
        {!state ? (
          <>
            <button disabled={disabled} onClick={() => action("retry")}>
              接続状態を再確認
            </button>
            {notice && stop}
          </>
        ) : state.Connected ? (
          <>
            {state.Model}　{usage}　{stop}
            {state.Welcome && (
              <dialog
                ref={dialog}
                aria-labelledby="welcome"
                onCancel={(e) => e.preventDefault()}
              >
                <h2 id="welcome">ChatGPTと接続しました</h2>
                <p>
                  相談にはChatGPTの契約枠を使います。1回の相談で複数回照会することがあります。質問、直近の会話、照会した支出方針や家計情報や試算結果がOpenAIに送られます。架空データだけでお試しください。
                </p>
                {usage}
                {alert}
                <div>
                  <button
                    className="primary"
                    disabled={disabled}
                    onClick={() => action("ack")}
                  >
                    確認して相談を始める
                  </button>
                  {stop}
                </div>
              </dialog>
            )}
          </>
        ) : (
          <>
            <p>
              相談にはChatGPTの契約枠を使います。家計の確認や入力は接続せずに使えます。
            </p>
            <button
              className="signin"
              disabled={disabled}
              onClick={() => action("start")}
            >
              Continue with ChatGPT
            </button>
          </>
        )}
      </div>
    );
  return {
    controls,
    refresh,
    enabled: state?.Enabled,
    ready:
      !!state &&
      !pending &&
      (!state.Enabled || (state.Connected && !state.Welcome)),
  };
}
