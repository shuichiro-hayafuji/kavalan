import { apiFetch } from "../../web/transport";
import assert from "node:assert/strict";
const origin = "https://127.0.0.1:19443";
const send = globalThis.fetch;
let cookie = "";
globalThis.fetch = async (path, options) => {
  const headers = new Headers(options?.headers);
  assert.equal(headers.get("X-Kavalan-Client"), "web");
  if (options?.method === "POST") headers.set("Origin", origin);
  if (cookie) headers.set("Cookie", cookie);
  const response = await send(new URL(String(path), origin), {
    ...options,
    headers,
  });
  const set = response.headers.get("set-cookie");
  if (set) {
    for (const attribute of [
      "__Host-kavalan=",
      "Secure",
      "HttpOnly",
      "SameSite=Strict",
    ])
      assert.ok(set.includes(attribute));
    cookie = set.includes("Max-Age=0") ? "" : set.split(";")[0];
  }
  return response;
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
  async function post(path: string, body: unknown = {}) {
    return apiFetch("/v1/" + path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  }
  async function login(account: string) {
    const { Nonce } = await (await post("login/start")).json();
    const token = await (
      await post("mock-account", { nonce: Nonce, account })
    ).text();
    assert.equal(
      (await post("login/finish", token)).status,
      account === "owner" ? 204 : 401,
    );
  }
  const day = "/v1/day?date=" + Date;
  const denied = async () => {
    assert.equal(
      (
        await send(origin + day, {
          headers: { "X-Kavalan-Client": "web", Cookie: cookie },
        })
      ).status,
      401,
    );
    assert.equal(
      (
        await send(origin + "/v1/day", {
          method: "POST",
          headers: {
            Origin: origin,
            "X-Kavalan-Client": "web",
            Cookie: cookie,
          },
        })
      ).status,
      401,
    );
  };
  await denied();
  await login("other");
  await denied();
  await login("owner");
  if (process.argv[2] === "verify") {
    await new Promise((resolve) => setTimeout(resolve, 4500));
    await denied();
    await login("owner");
  }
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
  const before = await read();
  const discussion = await post("consult/chat", {
    Question: Date + "の食事と体重と予定を教えて",
  });
  assert.equal(discussion.status, 200);
  const answer = await discussion.json();
  assert.equal(answer.Disclosure.Route, "demo");
  assert.deepEqual(
    answer.Sources.map((x: { Title: string }) => x.Title),
    ["食事", "体重", "予定"],
  );
  assert.ok(answer.Text.includes((before.Grams / 1000).toFixed(3)));
  assert.ok(!JSON.stringify(answer).includes("iVBOR"));
  const saved = cookie;
  assert.equal((await post("logout")).status, 204);
  cookie = saved;
  await denied();
  await login("owner");
  assert.deepEqual(await read(), before);
  console.log("Web OK", process.argv[2]);
}
check().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
