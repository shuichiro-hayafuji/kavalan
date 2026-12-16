import { apiFetch } from "./transport";

export type SessionCard = {
  ThreadID: string;
  Revision: number;
  Version: string;
  Title: string;
  ExpiresAt: string;
};

export async function sessions(
  version: string,
  signal?: AbortSignal,
): Promise<SessionCard[]> {
  if (!version || signal?.aborted) throw Error("409");
  const response = await apiFetch("/v1/consult/sessions", { signal });
  if (!response.ok) throw Error(String(response.status));
  const data: unknown = await response.json();
  if (!Array.isArray(data) || data.length > 20) throw Error("409");
  const seen = new Set<string>();
  for (const item of data) {
    if (
      typeof item?.ThreadID !== "string" ||
      !/^[a-f0-9]{32}$/.test(item.ThreadID) ||
      seen.has(item.ThreadID) ||
      !Number.isSafeInteger(item.Revision) ||
      item.Revision <= 0 ||
      item.Version !== version ||
      typeof item.Title !== "string" ||
      !item.Title.trim() ||
      [...item.Title].length > 43 ||
      typeof item.ExpiresAt !== "string" ||
      !Number.isFinite(Date.parse(item.ExpiresAt))
    )
      throw Error("409");
    seen.add(item.ThreadID);
  }
  return data.filter((card) => Date.parse(card.ExpiresAt) > Date.now());
}

export async function verifySession(
  thread: Pick<SessionCard, "ThreadID" | "Revision">,
  version: string,
  signal: AbortSignal,
) {
  const cards = await sessions(version, signal);
  if (
    signal.aborted ||
    !cards.some(
      (c) => c.ThreadID === thread.ThreadID && c.Revision === thread.Revision,
    )
  )
    throw Error("409");
}
