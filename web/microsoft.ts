import { apiFetch } from "./transport";

const endpoint =
  "https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize";
const callback = "/microsoft/callback";
const statePattern = /^[A-Za-z0-9_-]{43}$/;

export function authorizeURL(value: unknown, origin: string) {
  if (typeof value !== "string") throw Error("authorization");
  const u = new URL(value);
  const p = u.searchParams;
  const required = [
    "client_id",
    "redirect_uri",
    "response_type",
    "response_mode",
    "scope",
    "nonce",
    "state",
    "code_challenge",
    "code_challenge_method",
  ];
  if (
    u.origin + u.pathname !== endpoint ||
    u.username ||
    u.password ||
    u.hash ||
    p.size !== required.length ||
    required.some((k) => !p.get(k)) ||
    p.get("redirect_uri") !== origin + callback ||
    p.get("response_type") !== "code" ||
    p.get("response_mode") !== "fragment" ||
    p.get("scope") !== "openid Calendars.ReadBasic Tasks.Read" ||
    p.get("code_challenge_method") !== "S256" ||
    ["nonce", "state", "code_challenge"].some(
      (k) => !statePattern.test(p.get(k) ?? ""),
    )
  )
    throw Error("authorization");
  return u.href;
}

export async function microsoftRequest(
  action: "start" | "finish" | "disconnect",
  body: object = {},
) {
  const response = await apiFetch("/v1/day/microsoft/" + action, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok || response.status !== (action === "start" ? 200 : 204))
    throw Error("connection");
  return response;
}

export async function finishMicrosoft(url: URL, clear: () => void) {
  if (url.pathname !== callback) return "invalid";
  clear();
  const params = new URLSearchParams(url.hash.slice(1));
  if (
    url.search ||
    params.has("error") ||
    params.has("access_token") ||
    params.has("id_token")
  )
    return "invalid";
  const [State, ...moreState] = params.getAll("state");
  const [Code, ...moreCode] = params.getAll("code");
  if (
    !State ||
    !statePattern.test(State) ||
    moreState.length ||
    moreCode.length ||
    !Code ||
    Code.length > 16384 ||
    /\s/.test(Code)
  )
    return "invalid";
  await microsoftRequest("finish", { Code, State });
  return "done";
}
