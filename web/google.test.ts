import { signIn } from "./google";

function check(ok: boolean) {
  if (!ok) throw Error("unexpected login result");
}
async function attempt(mode: string) {
  const abort = new AbortController();
  const nonce = "a".repeat(43),
    client = "123-web.apps.googleusercontent.com";
  let requests = 0,
    loads = 0;
  globalThis.fetch = async (path, init) => {
    requests++;
    check(
      init?.method === "POST" &&
        init.credentials === "same-origin" &&
        init.redirect === "error" &&
        init.mode === "same-origin" &&
        new Headers(init.headers).get("X-Kavalan-Client") === "web",
    );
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
    return new Response(null, { status: mode === "denied" ? 401 : 204 });
  };
  const node = {} as HTMLElement;
  let success = false;
  try {
    await signIn(node, abort.signal, async () => {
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
          finish({ credential: mode === "missing" ? "" : "example" });
          finish({ credential: "duplicate" });
        },
      };
    });
    success = true;
  } catch {}
  check(success === (mode === "ok" || mode === "active"));
  check(requests === (mode === "ok" || mode === "denied" ? 2 : 1));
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
  ])
    await attempt(mode);
}
void run();
