import { apiFetch } from "./transport";
import { FactComplete, pendingNotice, type FactResult } from "./fact-receipt";
import { FactCoverage } from "./fact-coverage";
import { useEffect, useState } from "react";
import { date, final, post, yen, type Report } from "./api";
import type { Pair } from "./reconcile";

type Saved = Pair & {
  Same: boolean;
  CSVIncluded: boolean;
  ScheduledIncluded: boolean;
};
type History = { Version: string; Items: Saved[] | null };
type Review = {
  Version: string;
  ID: string;
  Original: Saved;
  Updated: Saved;
  Before: Report;
  After: Report;
};
const label = (p: Saved) =>
  p.Same ? "同じ取引（明細のみ計上）" : "別の取引（両方を計上）";
function Details({ entry: p }: { entry: Saved }) {
  const row = (f: Saved["CSV"]) =>
    [
      f.Date,
      f.Category,
      f.Yen === null ? "未確認" : yen(f.Yen),
      f.Confidence === "confirmed"
        ? "確定"
        : f.Confidence === "estimated"
          ? "見込み"
          : "未確認",
    ].join("　");
  return (
    <>
      <p>
        {p.CSVSource}　{row(p.CSV)}
        {p.CSVIncluded && "（基準残高に反映済み）"}
      </p>
      <p>
        予定　{row(p.Scheduled)}
        {!p.Same && p.ScheduledIncluded && "（基準残高に反映済み）"}
      </p>
    </>
  );
}

export function MatchHistory({ close }: { close: (saved: boolean) => void }) {
  const [data, setData] = useState<History>();
  const [review, setReview] = useState<Review>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [operation, setOperation] = useState("");
  const [saved, setSaved] = useState<FactResult>();
  useEffect(() => {
    apiFetch("/v1/matches")
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then(setData)
      .catch(() => setError("照合結果を取得できませんでした。"));
  }, []);
  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (code === "409" || code === "422") setOperation("");
      setError(
        code === "409"
          ? "家計が更新されました。画面を開き直してください。"
          : code === "422"
            ? "ほかの照合や購入の支払元と矛盾します。明細を確認してください。"
            : "通信に失敗しました。もう一度お試しください。",
      );
    } finally {
      setBusy(false);
    }
  }
  const preview = (p: Saved) =>
    run(async () => {
      const r = await post<Review>("facts/rematch", {
        Version: data?.Version,
        CSV: p.CSV.ID,
        Scheduled: p.Scheduled.ID,
        Choice: p.Same ? "distinct" : "same",
      });
      setReview(r);
    });
  const back = () =>
    run(async () => {
      if (review) {
        await post("facts/discard", { ID: review.ID });
        setReview(undefined);
      } else close(false);
    });
  const confirm = () =>
    run(async () => {
      if (!review) return;
      const id = operation || crypto.randomUUID();
      setOperation(id);
      const saved = await post<FactResult>("facts/confirm", {
        ID: review.ID,
        Version: review.Version,
        OperationID: id,
      });
      setOperation("");
      setReview(undefined);
      setSaved(saved);
    });
  if (saved)
    return (
      <FactComplete
        title="照合結果を訂正しました。"
        saved={saved}
        close={close}
      />
    );
  return (
    <main className="intake">
      <header>
        <h1>照合結果の見直し</h1>
        <button disabled={busy || !!operation} onClick={back}>
          {review ? "破棄" : "戻る"}
        </button>
      </header>
      <section key={review?.ID ?? "list"}>
        {error && <p role="alert">{operation ? pendingNotice : error}</p>}
        {review ? (
          <article>
            <h2>訂正内容</h2>
            <p>変更前　{label(review.Original)}</p>
            <strong>変更後　{label(review.Updated)}</strong>
            <Details entry={review.Updated} />
            <table>
              <thead>
                <tr>
                  <th>日末残高</th>
                  <th>反映前</th>
                  <th>反映後</th>
                </tr>
              </thead>
              <tbody>
                {Array.from(
                  new Set([
                    review.Updated.CSV.Date,
                    review.Updated.Scheduled.Date,
                    ...review.After.Forecast.Periods.map((p) => p.End),
                  ]),
                )
                  .sort()
                  .map((d) => (
                    <tr key={d}>
                      <th>{date(d)}</th>
                      {[review.Before, review.After].map((r, i) => (
                        <td key={i}>
                          {r.Forecast.Days.some((v) => v.Date === d)
                            ? final(r, d)
                            : "期間外"}
                        </td>
                      ))}
                    </tr>
                  ))}
              </tbody>
            </table>
            {review.After.Forecast.Periods.map((p, i) => (
              <p key={p.End}>
                {date(p.End)}までの最大不足額　
                {yen(review.Before.Forecast.Periods[i].MaxGap)} →{" "}
                {yen(p.MaxGap)}
                {p.FirstGap && "　最初の不足日 " + date(p.FirstGap)}
              </p>
            ))}

            <FactCoverage before={review.Before} after={review.After} />
            <button className="primary" disabled={busy} onClick={confirm}>
              {operation ? "反映結果を確認" : "照合の訂正を反映"}
            </button>
          </article>
        ) : data?.Items?.length ? (
          data.Items.map((p, i) => (
            <article key={i}>
              <h2>{label(p)}</h2>
              <Details entry={p} />
              {p.Same || p.CanLink ? (
                <button disabled={busy} onClick={() => preview(p)}>
                  {p.Same ? "別々に計上して試算" : "明細だけで試算"}
                </button>
              ) : (
                <p>ほかの照合を解除するか、取引の確度を確認してください。</p>
              )}
            </article>
          ))
        ) : data ? (
          <p>保存済みの照合結果はありません。</p>
        ) : (
          !error && <p>読み込み中…</p>
        )}
      </section>
    </main>
  );
}
