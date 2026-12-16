import { useState } from "react";
import { post, yen } from "./api";

type Event = { ID: string; Title: string };
type Result = {
  Category: string;
  Exceeds: boolean;
  AlreadyOver: boolean;
  FixedShortfall: boolean;
  Defer?: string[];
  Amounts?: { Remaining: number; Estimate: number; Over: number };
};
type Cost = { Category: string; Amount: string };
export function ActivityBudget({
  draftKey,
  digest,
  events,
  adjust,
}: {
  draftKey: string;
  digest: string;
  events: Event[];
  adjust: (ids: string[]) => void;
}) {
  const [names, setNames] = useState<string[]>();
  const [costs, setCosts] = useState<Record<string, Cost>>({});
  const [result, setResult] = useState<Result[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ref = { Key: draftKey, Digest: digest };
  function change(id: string, c: Cost) {
    setCosts({ ...costs, [id]: c });
    setResult(undefined);
    setError("");
  }
  async function request(details = false) {
    setError("");
    setBusy(true);
    try {
      if (!names) {
        setNames(await post<string[]>("day/categories", ref));
      } else {
        const Costs = events.map(({ ID }) => ({
          ID,
          Category: costs[ID]?.Category,
          Yen: Number(costs[ID]?.Amount),
        }));
        setResult(
          await post<Result[]>("day/compare", {
            ...ref,
            Costs,
            Details: details,
          }),
        );
      }
    } catch (e) {
      setError(
        e instanceof Error && e.message === "409"
          ? "予定案を開き直してください。"
          : "費目と金額を確認し、もう一度比較してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  const valid = events.every(
    (v) => costs[v.ID] && /^\d{1,9}$/.test(costs[v.ID].Amount),
  );
  const remove = result?.flatMap((r) => r.Defer ?? []) ?? [];
  const possible = result?.every((r) => !r.FixedShortfall && !r.AlreadyOver);
  const title = (id: string) => events.find((v) => v.ID === id)?.Title;
  return (
    <article className="activity-budget">
      <h2>活動費の見込み</h2>
      {!names ? (
        <>
          <small>
            必要なときだけ、予定日の費目別の残り予算と比べられます。
          </small>
          <button disabled={busy} onClick={() => request()}>
            予算も考える
          </button>
        </>
      ) : (
        <>
          {names.length === 0 ? (
            <p>この日に比較できる予算がありません。</p>
          ) : (
            <>
              <small>
                各活動で追加で使う費用を入力してください。予算や支出の記録は変わりません。
              </small>
              {events.map((v) => {
                const c = costs[v.ID] ?? { Category: "?", Amount: "" };
                return (
                  <div key={v.ID}>
                    <strong>{v.Title}</strong>
                    <div className="day-pair">
                      <label>
                        費目
                        <select
                          value={c.Category}
                          onChange={(e) =>
                            change(v.ID, {
                              Category: e.target.value,
                              Amount: e.target.value === "" ? "0" : "",
                            })
                          }
                        >
                          <option value="?" disabled>
                            選択
                          </option>
                          <option value="">費用なし</option>
                          {names.map((n) => (
                            <option key={n}>{n}</option>
                          ))}
                        </select>
                      </label>
                      {c.Category !== "" && c.Category !== "?" && (
                        <label>
                          見込み（円）
                          <input
                            inputMode="numeric"
                            value={c.Amount}
                            onChange={(e) =>
                              change(v.ID, { ...c, Amount: e.target.value })
                            }
                          />
                        </label>
                      )}
                    </div>
                  </div>
                );
              })}
              <button disabled={busy || !valid} onClick={() => request()}>
                予算と比べる
              </button>
              {result && (
                <div aria-live="polite">
                  {result.length === 0 && <p>追加の費用はありません。</p>}
                  {result.map((r) => (
                    <div key={r.Category}>
                      <h2>
                        {r.Category} ・{" "}
                        {r.AlreadyOver
                          ? "すでに予算超過"
                          : r.Exceeds
                            ? "予算を超える見込み"
                            : "予算内"}
                      </h2>
                      {r.AlreadyOver && (
                        <p>
                          追加の支出をなくしても、すでに使った分が予算を超えています。
                        </p>
                      )}
                      {r.FixedShortfall ? (
                        <p>
                          固定予定だけで残り予算を超えます。時間は維持し、追加費用のかからない方法に変えられるか確認してください。
                        </p>
                      ) : (
                        r.Defer && (
                          <p>
                            「{r.Defer.map(title).join("」「")}」を
                            {r.AlreadyOver
                              ? "見送ると追加支出を抑えられます。"
                              : "見送ると予算内に収まります。"}
                          </p>
                        )
                      )}
                      {r.Amounts && (
                        <p>
                          残り {yen(r.Amounts.Remaining)} ・ 見込み{" "}
                          {yen(r.Amounts.Estimate)} ・ 超過{" "}
                          {yen(r.Amounts.Over)}
                        </p>
                      )}
                    </div>
                  ))}
                  {possible &&
                    remove.length > 0 &&
                    (remove.length < events.length ? (
                      <button onClick={() => adjust(remove)}>
                        見送り案を編集する
                      </button>
                    ) : (
                      <p>
                        全件を見送る案です。入力に戻り、費用のかからない活動に差し替えられます。
                      </p>
                    ))}
                  {result.length > 0 && !result[0].Amounts && (
                    <button disabled={busy} onClick={() => request(true)}>
                      残額と超過額を表示
                    </button>
                  )}
                  <small>
                    比較時点の費目別予算です。資金繰りや未記録の出費は含みません。
                  </small>
                </div>
              )}
            </>
          )}
          <button
            disabled={busy}
            onClick={() => {
              setNames(undefined);
              setResult(undefined);
              setCosts({});
              setError("");
            }}
          >
            比較を閉じる
          </button>
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </article>
  );
}
