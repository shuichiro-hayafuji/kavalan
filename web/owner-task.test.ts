import { inspectDestinations } from "./destinations";
import { taskHistory, submitTask } from "./owner-task";

async function run() {
  const rowStatus = {
    Name: "test",
    Read: "未確認",
    Target: "未確認",
    Permission: "未確認",
  };
  globalThis.fetch = async (path, options) => {
    if (
      path !== "/v1/day/destinations" ||
      options?.body !== "{}" ||
      options.method !== "POST"
    )
      throw Error("route");
    return Response.json({
      Configured: false,
      Calendar: rowStatus,
      ToDo: rowStatus,
    });
  };
  if ((await inspectDestinations()).Configured) throw Error("unconfigured");
  globalThis.fetch = async () => Response.json({ Configured: true });
  if (
    await inspectDestinations().then(
      () => true,
      () => false,
    )
  )
    throw Error("invalid inspection");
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
  const calls: string[] = [];
  const row = { Key: request.Key, Title: "準備", Due: "", Outcome: "unknown" };
  globalThis.fetch = async (path, options) => {
    calls.push(String(path) + " " + options?.body);
    return Response.json([row]);
  };
  await taskHistory();
  await taskHistory(request.Key);
  if (
    calls.join("|") !==
    '/v1/day/task-history {}|/v1/day/task-history {"Key":"test-standalone-task"}'
  )
    throw Error("unexpected write");
  for (const outcome of ["invalid", "toString"]) {
    row.Outcome = outcome;
    if (
      await taskHistory().then(
        () => true,
        () => false,
      )
    )
      throw Error("unsafe history");
  }
}
void run();
