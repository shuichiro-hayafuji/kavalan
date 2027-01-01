import { signIn } from "./google";

function check(ok: boolean) {
  if (!ok) throw Error("unexpected login result");
}
async function attempt(mode: string, candidate = false) {
  const abort = new AbortController();
  const attemptInfo = candidate ? { deadline: Date.now() + 60000 } : undefined;
  const nonce = "a".repeat(43),
    client = "123-web.apps.googleusercontent.com";
  let requests = 0,
    loads = 0;
  globalThis.fetch = async (path, init) => {
    requests++;
    check(
      new Headers(init?.headers).get("X-Kavalan-Candidate") ===
        (attemptInfo ? String(attemptInfo.deadline) : null),
    );
    check(
      init?.signal === abort.signal &&
        init.cache === "no-store" &&
        init.credentials === "same-origin" &&
        init.redirect === "error" &&
        init.mode === "same-origin" &&
        new Headers(init.headers).get("X-Kavalan-Client") === "web",
    );
    if (requests === 3) {
      check(
        path === "/v1/session" &&
          (init?.method ?? "GET") === "GET" &&
          init?.body === undefined &&
          !new Headers(init?.headers).has("Content-Type"),
      );
      if (mode === "expired") return Response.json({ RemainingMS: 0 });
      if (mode === "malformed") return Response.json({ RemainingMS: "60000" });
      if (mode === "anonymous") return new Response(null, { status: 401 });
      if (mode === "cancelProbe") abort.abort();
      return Response.json({ RemainingMS: 60000 });
    }
    check(init?.method === "POST");
    if (requests === 1) {
      check(path === "/v1/login/start");
      if (mode === "active") return new Response(null, { status: 409 });
      return Response.json({
        Nonce: mode === "invalid" ? "" : nonce,
        WebClient: mode === "demo" ? "web" : client,
      });
    }
    check(
      requests === 2 &&
        path === "/v1/login/finish" &&
        init?.body === JSON.stringify("example") &&
        new Headers(init.headers).get("Content-Type") === "application/json",
    );
    if (mode === "cancelFinish") abort.abort();
    if (mode === "lost" || mode === "cancelFinish") throw new TypeError();
    if (mode === "ok") return new Response(null, { status: 204 });
    return new Response(null, { status: mode === "denied" ? 401 : 502 });
  };
  const node = {} as HTMLElement;
  let success = false;
  try {
    await signIn(
      node,
      abort.signal,
      async () => {
        loads++;
        if (mode === "offline") throw Error();
        let finish: (response: { credential?: string }) => void;
        return {
          initialize(options) {
            check(
              options.client_id === client &&
                options.nonce === nonce &&
                !options.auto_select,
            );
            finish = options.callback;
          },
          renderButton(container) {
            check(container === node);
            if (mode === "cancel") abort.abort();
            if (mode === "late" && attemptInfo)
              attemptInfo.deadline = Date.now() - 1;
            finish({ credential: mode === "missing" ? "" : "example" });
            finish({ credential: "duplicate" });
          },
        };
      },
      attemptInfo,
    );
    success = true;
  } catch {}
  check(
    success ===
      (candidate
        ? mode === "ok"
        : ["ok", "active", "lost", "gateway"].includes(mode)),
  );
  const beforeFinish = [
    "late",
    "active",
    "invalid",
    "demo",
    "offline",
    "cancel",
    "missing",
  ];
  const noProbe = ["ok", "denied", "cancelFinish"];
  check(
    requests ===
      (beforeFinish.includes(mode)
        ? 1
        : candidate || noProbe.includes(mode)
          ? 2
          : 3),
  );
  check(loads === (["active", "invalid", "demo"].includes(mode) ? 0 : 1));
}
async function run() {
  for (const mode of [
    "ok",
    "active",
    "invalid",
    "demo",
    "offline",
    "cancel",
    "missing",
    "denied",
    "lost",
    "gateway",
    "anonymous",
    "expired",
    "malformed",
    "cancelFinish",
    "cancelProbe",
  ])
    await attempt(mode);
  for (const mode of ["ok", "active", "lost", "gateway", "denied", "late"])
    await attempt(mode, true);
}
async function expireWhileChoosing() {
  let elapsed!: () => void;
  let render!: () => void;
  const rendered = new Promise<void>((resolve) => {
    render = resolve;
  });
  let shown = false;
  let requests = 0;
  const button = { disabled: false, onclick: async () => {} };
  const message = { textContent: "" };
  const elements: Record<string, unknown> = {
    main: { dataset: { deadline: String(Date.now() + 60000) } },
    button,
    p: message,
    section: {
      replaceChildren() {
        shown = false;
      },
    },
  };
  Object.assign(globalThis, {
    window: {
      setTimeout(fn: () => void, ms: number) {
        check(ms > 0 && ms <= 60000);
        elapsed = fn;
        return 0;
      },
      addEventListener() {},
      google: {
        accounts: {
          id: {
            initialize() {},
            renderButton() {
              shown = true;
              render();
            },
          },
        },
      },
    },
    document: {
      querySelector: (name: string) => elements[name],
      createElement: () => ({}),
      head: {
        appendChild(script: { onload: () => void }) {
          script.onload();
        },
      },
    },
    fetch: async () => {
      requests++;
      return Response.json({
        Nonce: "a".repeat(43),
        WebClient: "123-web.apps.googleusercontent.com",
      });
    },
  });
  await import("./google-candidate");
  const login = button.onclick();
  await Promise.race([rendered, login]);
  check(shown && button.disabled);
  elapsed();
  await login;
  check(
    !shown && message.textContent.includes("受付時間が終了") && requests === 1,
  );
}
const watchdog = setTimeout(() => {
  throw Error("login test timed out");
}, 10000);
void run()
  .then(expireWhileChoosing)
  .finally(() => clearTimeout(watchdog));
