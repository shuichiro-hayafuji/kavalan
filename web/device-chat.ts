import { apiFetch } from "./transport";

export type DeviceTask = {
  ID: string;
  Instruction: string;
  Turn: {
    Version: string;
    Question: string;
    History?: { Result: string }[] | null;
  };
};
export type Infer = (
  task: DeviceTask,
  signal: AbortSignal,
) => Promise<
  { Output: string } | { Failure: "unauthorized" | "quota" | "unavailable" }
>;

// 相談の応答、画面の終了、通信失敗のいずれでも端末側の処理を止める。
export async function deviceChat<T>(
  infer: Infer,
  requestID: string,
  signal: AbortSignal,
  send: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  const controller = new AbortController();
  const active = AbortSignal.any([
    signal,
    controller.signal,
    AbortSignal.timeout(45000),
  ]);
  const post = (path: string, body: Record<string, string>) =>
    apiFetch("/v1/plan/" + path, {
      method: "POST",
      signal: active,
      headers: {
        "Content-Type": "application/json",
        "X-Kavalan-Plan": "chatgpt",
      },
      body: JSON.stringify({ RequestID: requestID, ...body }),
    });
  async function exchange(chat: Promise<T>): Promise<T> {
    for (;;) {
      active.throwIfAborted();
      const res = await post("turn", {});
      if (res.status === 204) {
        await new Promise((resolve) => setTimeout(resolve, 150));
        continue;
      }
      if (res.status !== 200) throw Error(String(res.status));
      const task: DeviceTask = await res.json();
      if (!task.ID || !task.Instruction || !task.Turn?.Question)
        throw Error("invalid turn");
      active.throwIfAborted();
      const result = await infer(task, active);
      active.throwIfAborted();
      // 認証情報やモデルの応答全体を転送しない。
      const reply = await post(
        "reply",
        "Output" in result
          ? { ID: task.ID, Output: result.Output }
          : { ID: task.ID, Failure: result.Failure },
      );
      if (reply.status !== 204) throw Error(String(reply.status));
      // 失敗を通知した後は、元の相談の終了だけを待つ。
      if ("Failure" in result) return chat;
    }
  }
  try {
    active.throwIfAborted();
    const chat = send(active);
    return await Promise.race([chat, exchange(chat)]);
  } finally {
    controller.abort();
  }
}
