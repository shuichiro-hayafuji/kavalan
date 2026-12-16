export const sessionRequired = "kavalan-session-required";

export async function apiFetch(path: string, options: RequestInit = {}) {
  if (!path.startsWith("/v1/")) throw new Error("invalid API path");
  const headers = new Headers(options.headers);
  headers.set("X-Kavalan-Client", "web");
  const response = await fetch(path, {
    ...options,
    headers,
    credentials: "same-origin",
    mode: "same-origin",
    redirect: "error",
    cache: "no-store",
  });
  if (
    response.status === 401 &&
    response.headers.get("X-Kavalan-Session") === "required"
  ) {
    window.dispatchEvent(new Event(sessionRequired));
  }
  return response;
}
