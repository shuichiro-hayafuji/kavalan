import { deviceChat } from "./device-chat";

export async function checkDeviceChat() {
  const original = globalThis.fetch;
  try {
    for (const mode of ["cancel", "quota", "offline"]) {
      const screen = new AbortController();
      const calls: string[] = [];
      let finish: (s: string) => void = () => {};
      const main = new Promise<string>((resolve) => {
        finish = resolve;
      });
      let active: AbortSignal | undefined;
      globalThis.fetch = async (path, options) => {
        calls.push(String(path));
        const headers = new Headers(options?.headers);
        if (
          options?.signal !== active ||
          options?.method !== "POST" ||
          options.mode !== "same-origin" ||
          headers.get("X-Kavalan-Plan") !== "chatgpt" ||
          headers.get("X-Kavalan-Client") !== "web"
        )
          throw Error("unexpected request");
        if (
          path === "/v1/plan/turn" &&
          calls.length === 1 &&
          options.body === JSON.stringify({ RequestID: "trial-request" })
        )
          return Response.json({
            ID: "test",
            Instruction: "trial",
            Turn: { Question: "trial", Version: "trial" },
          });
        if (
          path !== "/v1/plan/reply" ||
          options.body !==
            JSON.stringify({
              RequestID: "trial-request",
              ID: "test",
              Failure: "quota",
            })
        )
          throw Error("unexpected reply");
        if (mode === "offline") throw Error("offline");
        finish("stopped");
        return new Response(null, { status: 204 });
      };
      const outcome = await deviceChat(
        async () => {
          if (mode === "cancel") screen.abort();
          return { Failure: "quota", privateValue: "must stay local" };
        },
        "trial-request",
        screen.signal,
        async (signal) => {
          active = signal;
          return main;
        },
      ).catch((e) => e.message);
      if (
        !active?.aborted ||
        calls.length !== (mode === "cancel" ? 1 : 2) ||
        (mode === "quota" && outcome !== "stopped") ||
        (mode === "offline" && outcome !== "offline") ||
        (mode === "cancel" && outcome === "stopped")
      )
        throw Error("device exchange " + mode);
    }
  } finally {
    globalThis.fetch = original;
  }
}
