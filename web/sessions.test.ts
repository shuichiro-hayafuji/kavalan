import { sessions, verifySession } from "./sessions";
function check(ok: boolean) {
  if (!ok) throw Error("session check");
}
const sample = {
  ThreadID: "d".repeat(32),
  Revision: 2,
  Title: "一度だけの支出",
  Version: "v",
  ExpiresAt: new Date(Date.now() + 600000).toISOString(),
};
async function run() {
  let data: any = [sample];
  let requests = 0;
  globalThis.fetch = async (path, options) => {
    requests++;
    check(
      path === "/v1/consult/sessions" &&
        options?.cache === "no-store" &&
        options?.credentials === "same-origin" &&
        new Headers(options?.headers).get("X-Kavalan-Client") === "web",
    );
    return Response.json(data);
  };
  const signal = new AbortController();
  await verifySession(sample, "v", signal.signal);
  for (const item of [
    { Version: "old" },
    { Revision: 1 },
    { Revision: -1 },
    { ExpiresAt: "invalid" },
    { ExpiresAt: "2000-01-01T00:00:00Z" },
    { ThreadID: "b".repeat(32) },
    { Title: "" },
  ]) {
    data = [{ ...sample, ...item }];
    let failed = false;
    try {
      await verifySession(sample, "v", signal.signal);
    } catch {
      failed = true;
    }
    check(failed);
  }
  data = [sample, sample];
  check(
    await sessions("v").then(
      () => false,
      () => true,
    ),
  );
  const before = requests;
  signal.abort();
  check(
    await verifySession(sample, "v", signal.signal).then(
      () => false,
      () => true,
    ),
  );
  check(before === requests);
  console.log("session selection OK");
}
void run();
