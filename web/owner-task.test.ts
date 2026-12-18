import { submitTask } from "./owner-task";

async function run() {
  const request = {
    Key: "test-standalone-task",
    Task: { Title: "準備", Due: "2032-04-01", ReceiptOnly: true as const },
  };
  let requests = 0;
  for (const [body, want] of [
    ["", "unknown"],
    ["[]", "unknown"],
    ['{"Outcome":"unknown"}', "unknown"],
    ['{"Outcome":"failed"}', "failed"],
    ['{"Outcome":"confirmed"}', "confirmed"],
  ]) {
    globalThis.fetch = async (path, options) => {
      if (
        path === "/v1/day/task" &&
        options?.method === "POST" &&
        options.body === JSON.stringify(request) &&
        !new Headers(options.headers).has("X-Kavalan-Plan")
      )
        requests++;
      if (!body) throw Error("offline");
      return new Response(body);
    };
    if ((await submitTask(request)) !== want) throw Error("receipt");
  }
  if (requests !== 5) throw Error("operation changed");
}
void run();
