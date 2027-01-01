import { apiFetch } from "./transport";
type Period = {
  WorstDate: string;
  Additional: number;
  Start: string;
  End: string;
  FirstGap: string;
  MaxGap: number;
};
export type FundingIncrease = {
  Date: string;
  Current: number;
  Proposed: number;
  Extra: number;
};
export const increaseSummary = (change: FundingIncrease, label: string) =>
  change.Date + " までに" + label + "より " + yen(change.Extra) + " 多く必要です。";

export type Report = {
  WithoutIncome?: { Total: number; FirstDeadline: string };
  Unknown?: import("./room").UnknownBreakdown["Unknown"];
  Funding?: { Total: number; FirstDeadline: string; EstimatedIncomes: number };
  Undated?: Record<string, number>;
  Forecast: {
    Days: { Date: string; Closing: number; Additional: number; Cumulative?: number }[];
    Periods: Period[];
  };
};
export const yen = (n: number) => n.toLocaleString("ja-JP") + "円";
export const date = (s: string) =>
  s ? Number(s.slice(5, 7)) + "月" + Number(s.slice(8)) + "日" : "なし";
// APIの暦日をそのまま表示し、端末のタイムゾーンで日付がずれるのを防ぐ。
export const calendarDate = (s: string) =>
  s
    ? s.slice(0, 4) + "/" + Number(s.slice(5, 7)) + "/" + Number(s.slice(8))
    : "なし";
export const calendarRange = (start: string, end: string) =>
  calendarDate(start) +
  "〜" +
  (start.slice(0, 4) === end.slice(0, 4)
    ? calendarDate(end).slice(5)
    : calendarDate(end));
export const final = (r: Report, end = r.Forecast.Periods[0].End) =>
  yen(r.Forecast.Days.find((d) => d.Date === end)!.Closing);
export const gap = (r: Report) => r.Forecast.Periods[0];
export async function post<T>(
  path: string,
  body: unknown,
  plan = false,
  signal?: AbortSignal,
): Promise<T> {
  const res = await apiFetch("/v1/" + path, {
    method: "POST",
    signal,
    headers: {
      "Content-Type": "application/json",
      ...(plan ? { "X-Kavalan-Plan": "chatgpt" } : {}),
    },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    if (path === "facts/basis" && res.status === 422) {
      const problem = await res.json().catch(() => null);
      if (problem?.ExtensionBlocked) throw new Error("extension");
    }
    if (
      (path === "facts/csv" ||
        path === "facts/statement" ||
        path === "facts/monthly" ||
        path === "facts/monthly/card") &&
      res.status === 422
    ) {
      const problem = await res.json();
      if (path === "facts/monthly/card" && problem.Reason)
        throw new Error("CSV:" + problem.Reason);
      if (problem.Line)
        throw new Error("CSV:" + problem.Line + "行目　" + problem.Reason);
    }
    throw new Error(String(res.status));
  }
  return res.json();
}
