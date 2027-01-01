import { apiFetch } from "./transport";

type Button = {
  initialize(config: {
    client_id: string;
    nonce: string;
    auto_select: false;
    callback: (response: { credential?: string }) => void;
  }): void;
  renderButton(
    container: HTMLElement,
    options: { type: "standard"; size: "large"; locale: "ja" },
  ): void;
};
declare global {
  interface Window {
    google?: { accounts?: { id?: Button } };
  }
}

export function loadButton(): Promise<Button> {
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "https://accounts.google.com/gsi/client";
    script.async = true;
    script.onerror = () => reject(new Error());
    script.onload = () => {
      const id = window.google?.accounts?.id;
      if (id) resolve(id);
      else reject(new Error());
    };
    document.head.appendChild(script);
  });
}

// ログイン専用ページで一度だけ初期化する。やり直す場合はページを再読込する。
export async function signIn(
  container: HTMLElement,
  signal: AbortSignal,
  load = loadButton,
  candidate?: { deadline: number },
): Promise<void> {
  const headers = new Headers();
  function checkAttempt() {
    signal.throwIfAborted();
    if (
      candidate &&
      (!Number.isSafeInteger(candidate.deadline) ||
        candidate.deadline <= Date.now())
    )
      throw new Error();
  }
  checkAttempt();
  if (candidate) headers.set("X-Kavalan-Candidate", String(candidate.deadline));
  const start = await apiFetch("/v1/login/start", {
    method: "POST",
    signal,
    headers,
  });
  if (start.status === 409 && !candidate) return;
  if (!start.ok) throw new Error();
  const { Nonce, WebClient } = await start.json();
  if (
    typeof Nonce !== "string" ||
    !/^[A-Za-z0-9_-]{43}$/.test(Nonce) ||
    typeof WebClient !== "string" ||
    !/^[0-9]+-[a-z0-9-]+\.apps\.googleusercontent\.com$/.test(WebClient)
  )
    throw new Error();
  checkAttempt();
  const credential = await new Promise<string>((resolve, reject) => {
    signal.addEventListener("abort", () => reject(new Error()), { once: true });
    load()
      .then((button) => {
        checkAttempt();
        button.initialize({
          client_id: WebClient,
          nonce: Nonce,
          auto_select: false,
          callback: (response) => {
            const value = response?.credential;
            if (typeof value !== "string" || !value || value.length > 16384)
              reject(new Error());
            else resolve(value);
          },
        });
        button.renderButton(container, {
          type: "standard",
          size: "large",
          locale: "ja",
        });
      })
      .catch(reject);
  });
  checkAttempt();
  const finish = await apiFetch("/v1/login/finish", {
    signal,
    method: "POST",
    headers: new Headers([
      ...headers.entries(),
      ["Content-Type", "application/json"],
    ]),
    body: JSON.stringify(credential),
  }).catch(() => null);
  signal.throwIfAborted();
  if (finish?.status === 204) return;
  if (candidate || (finish && finish.status < 500)) throw new Error();

  // Cookieだけ届いた可能性がある。トークンは再送しない。
  const started = performance.now();
  const session = await apiFetch("/v1/session", { signal });
  if (session.status !== 200) throw new Error();
  const { RemainingMS } = await session.json();
  signal.throwIfAborted();
  if (
    !Number.isSafeInteger(RemainingMS) ||
    RemainingMS <= performance.now() - started
  )
    throw new Error();
}
