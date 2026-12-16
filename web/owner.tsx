import { useEffect, useRef, useState, type ReactNode } from "react";
import { apiFetch, sessionRequired } from "./transport";
import "./owner.css";

type Provider = {
  label: string;
  credential: (nonce: string) => Promise<string>;
};
type Phase = "checking" | "login" | "active" | "unavailable" | "logout-failed";

export function OwnerAccess({
  children,
  providers,
  description,
}: {
  children: ReactNode;
  providers?: Provider[];
  description: string;
}) {
  const [phase, setPhase] = useState<Phase>("checking");
  const [notice, setNotice] = useState("");
  const sequence = useRef(0);
  const tabs = useRef<BroadcastChannel | null>(null);
  const deadline = useRef(0);
  const timer = useRef<number | undefined>(undefined);

  function change(next: Phase, message = "") {
    clearTimeout(timer.current);
    sequence.current++;
    setPhase(next);
    setNotice(message);
    return sequence.current;
  }

  function expire() {
    change(
      "login",
      "ログインの有効期限が切れました。もう一度ログインしてください。",
    );
  }

  async function check(background = false) {
    const id = background ? sequence.current : change("checking");
    const started = Date.now();
    try {
      const r = await apiFetch("/v1/session");
      if (id !== sequence.current) return;
      if (r.status === 401) {
        if (background) expire();
        else change("login");
        return;
      }
      if (!r.ok) throw new Error();
      const { RemainingMS } = await r.json();
      if (id !== sequence.current) return;
      if (!Number.isSafeInteger(RemainingMS) || RemainingMS < 0)
        throw new Error();
      deadline.current = started + RemainingMS;
      const left = deadline.current - Date.now();
      if (left <= 0) {
        expire();
        return;
      }
      change("active");
      timer.current = window.setTimeout(expire, left);
    } catch {
      if (id === sequence.current)
        change("unavailable", "ログイン状態を確認できません。");
    }
  }

  async function login(provider: Provider) {
    const id = change("checking");
    try {
      const start = await apiFetch("/v1/login/start", { method: "POST" });
      if (start.status === 409) {
        await check();
        return;
      }
      if (!start.ok) throw new Error();
      const { Nonce } = await start.json();
      if (!Nonce || typeof Nonce !== "string") throw new Error();
      const token = await provider.credential(Nonce);
      if (id !== sequence.current) return;
      const finish = await apiFetch("/v1/login/finish", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(token),
      });
      if (finish.status !== 204) throw new Error();
      if (id === sequence.current) await check();
    } catch {
      if (id === sequence.current)
        change(
          "login",
          "本人を確認できませんでした。アカウントを確認してやり直してください。",
        );
    }
  }

  async function logout() {
    const id = change("checking");
    try {
      const r = await apiFetch("/v1/logout", { method: "POST" });
      if (r.status !== 204) throw new Error();
      tabs.current?.postMessage("logout");
      if (id === sequence.current) change("login", "ログアウトしました。");
    } catch {
      if (id === sequence.current)
        change(
          "logout-failed",
          "ログアウトを確認できません。通信を確認して再試行してください。",
        );
    }
  }

  useEffect(() => {
    if ("BroadcastChannel" in window) {
      const channel = new BroadcastChannel("kavalan-session");
      channel.onmessage = (e) => {
        if (e.data === "logout")
          change("login", "別のタブでログアウトしました。");
      };
      tabs.current = channel;
    }
    void check();
    return () => {
      sequence.current++;
      clearTimeout(timer.current);
      tabs.current?.close();
    };
  }, []);
  useEffect(() => {
    if (phase !== "active") return;
    const verify = () => {
      if (Date.now() >= deadline.current) expire();
      else if (!document.hidden) void check(true);
    };
    window.addEventListener(sessionRequired, expire);
    window.addEventListener("pageshow", verify);
    document.addEventListener("visibilitychange", verify);
    const interval = window.setInterval(verify, 30000);
    return () => {
      clearInterval(interval);
      window.removeEventListener(sessionRequired, expire);
      window.removeEventListener("pageshow", verify);
      document.removeEventListener("visibilitychange", verify);
    };
  }, [phase]);

  if (phase === "active")
    return (
      <div className="owner">
        <div className="owner-bar">
          <small>{description}</small>
          <button onClick={logout}>ログアウト</button>
        </div>
        {children}
      </div>
    );

  return (
    <main className="owner-entry">
      <article>
        <small>KAVALAN</small>
        <h1>自分の記録を開く</h1>
        <p>{description}</p>
        {notice && <p role="status">{notice}</p>}
        {phase === "checking" && <p role="status">確認しています…</p>}
        {phase === "login" &&
          (providers ? (
            providers.map((provider) => (
              <button key={provider.label} onClick={() => login(provider)}>
                {provider.label}
              </button>
            ))
          ) : (
            <a href="/login.html">Googleで本人確認</a>
          ))}
        {phase === "unavailable" && (
          <button onClick={() => check()}>もう一度確認</button>
        )}
        {phase === "logout-failed" && (
          <button onClick={logout}>ログアウトを再試行</button>
        )}
      </article>
    </main>
  );
}
