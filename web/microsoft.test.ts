import { authorizeURL, finishMicrosoft } from "./microsoft";

export async function checkMicrosoft() {
  const origin = "https://app.example.invalid";
  const callback = origin + "/microsoft/callback";
  const u = new URL(
    "https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize",
  );
  const state = "s".repeat(43);
  u.search = new URLSearchParams({
    state,
    client_id: "app",
    scope: "openid Calendars.ReadBasic Tasks.Read",
    response_type: "code",
    response_mode: "fragment",
    code_challenge_method: "S256",
    code_challenge: "c".repeat(43),
    nonce: "n".repeat(43),
    redirect_uri: callback,
  }).toString();
  if (authorizeURL(u.href, origin) !== u.href) throw Error("start");
  for (const bad of [
    u.href + "&scope=openid",
    u.href.replace("login.microsoftonline.com", "other.invalid"),
    u.href.replace("Tasks.Read", "Tasks.ReadWrite"),
    u.href.replace("app.example", "other.example"),
    u.href.replace("S256", "plain"),
  ]) {
    let accepted = false;
    try {
      authorizeURL(bad, origin);
      accepted = true;
    } catch {}
    if (accepted) throw Error("invalid destination");
  }
  let calls = 0;
  let cleared = false;
  const previous = globalThis.fetch;
  try {
    globalThis.fetch = async (path, options) => {
      calls++;
      if (
        !cleared ||
        path !== "/v1/day/microsoft/finish" ||
        options?.body !== JSON.stringify({ Code: "mock", State: state }) ||
        options.redirect !== "error" ||
        options.method !== "POST"
      )
        throw Error("finish");
      return new Response(null, { status: 204 });
    };
    const valid = "code=mock&state=" + state;
    for (const fragment of [
      "",
      valid + "&error=denied",
      valid + "&code=other",
      valid + "&state=other",
      valid + "&access_token=other",
      "state=" + state,
    ]) {
      cleared = false;
      if (
        (await finishMicrosoft(new URL(callback + "#" + fragment), () => {
          cleared = true;
        })) !== "invalid" ||
        !cleared ||
        calls
      )
        throw Error("malformed response");
    }
    cleared = false;
    if (
      (await finishMicrosoft(
        new URL(callback + "#" + valid + "&session_state=extra"),
        () => {
          cleared = true;
        },
      )) !== "done" ||
      calls !== 1
    )
      throw Error("missing exchange");
  } finally {
    globalThis.fetch = previous;
  }
}
