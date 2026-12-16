import { apiFetch } from "../../web/transport";
import assert from "node:assert/strict";
const origin = "https://127.0.0.1:19443";
const send = globalThis.fetch;
globalThis.fetch = (path, options) => {
  const headers = new Headers(options?.headers);
  assert.equal(headers.get("X-Kavalan-Client"), "web");
  if (options?.method === "POST") headers.set("Origin", origin);
  return send(new URL(String(path), origin), { ...options, headers });
};
async function check() {
  for (const path of ["/", "/app.js", "/app.css"]) {
    const res = await send(origin + path);
    assert.equal(res.status, 200);
    assert.ok((await res.text()).length > 0);
  }
  assert.equal(
    (
      await send(origin + "/v1/day", {
        method: "POST",
        headers: { Origin: "https://other.invalid" },
      })
    ).status,
    403,
  );
  const Date = "2032-02-14";
  const read = async () => (await apiFetch("/v1/day?date=" + Date)).json();
  if (["photo", "later"].includes(process.argv[2])) {
    const photo = process.argv[2] === "photo";
    const result = await apiFetch("/v1/day", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        Date,
        Revision: photo ? 1 : 2,
        OperationID: process.argv[2],
        ...(photo
          ? {
              Photo:
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
            }
          : { OriginalDate: Date, Grams: 54300 }),
      }),
    });
    assert.ok(result.ok, String(result.status));
  } else if (process.argv[2] === "create") {
    assert.equal((await read()).Revision, 0);
    const result = await apiFetch("/v1/day", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        Date,
        Revision: 0,
        Grams: 54000,
        OperationID: "local-check-create",
      }),
    });
    assert.ok(result.ok, String(result.status));
  } else {
    const row = await read();
    assert.equal(row.Revision, 2);
    assert.equal(row.Grams, 54100);
  }
  console.log("Web OK", process.argv[2]);
}
check().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
