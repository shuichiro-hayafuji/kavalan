import { apiFetch } from "./transport";
import { MatchedPayments, useMatching, type Pair } from "./reconcile";
import { BudgetGaps, type BudgetGap } from "./budget-gaps";
import { FactComplete, pendingNotice, type FactResult } from "./fact-receipt";
import { FactCoverage } from "./fact-coverage";
import { useState, useEffect } from "react";
import { post, yen, date, final, type Report } from "./api";

type Balance = { AsOf: string; Yen: number; Source: string };
type Item = {
  ID: string;
  Category: string;
  Confidence: string;
  Yen: number | null;
  Date: string;
  Evidence: { Source: string; Included: boolean };
  Linked: boolean;
};
type View = {
  Version: string;
  Start: string;
  End: string;
  Balance: Balance;
  Items: Item[] | null;
};
type Review = {
  Pairs?: Pair[];
  MatchedIncome?: Pair[];
  MatchedDebits?: Pair[];
  Extension?: {
    Start: string;
    End: string;
    Items: Item[] | null;
    BudgetGaps: BudgetGap[] | null;
  };
  Version: string;
  ID: string;
  BeforeBalance: Balance;
  AfterBalance: Balance;
  Before: Report;
  After: Report;
  Items: Item[] | null;
  PastPending: Item[] | null;
  PastConfirmed: Item[] | null;
};
const amount = (f: Item) => (f.Yen === null ? "金額未確認" : yen(f.Yen));
const jst = (s: string) =>
  s ? new Date(Date.parse(s) + 9 * 3600000).toISOString().slice(0, 16) : "";
export function Basis({
  close,
  ai,
  refreshConnection,
}: {
  ai?: boolean;
  refreshConnection: () => Promise<void>;
  close: (saved: boolean) => void;
}) {
  const match = useMatching();
  const [sixPeriods, setSixPeriods] = useState(true);
  const [saved, setSaved] = useState<FactResult>();
  const [data, setData] = useState<View>();
  const [note, setNote] = useState("");
  const [candidate, setCandidate] = useState<Balance>();
  const [timestamp, setTimestamp] = useState("");
  const [value, setValue] = useState("");
  const [source, setSource] = useState("");
  const [status, setStatus] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [review, setReview] = useState<Review>();
  const [operation, setOperation] = useState("");
  useEffect(() => {
    apiFetch("/v1/basis")
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((v: View) => {
        setTimestamp(jst(v.Balance.AsOf) || v.Start + "T00:00");
        setValue(String(v.Balance.Yen));
        setSource(v.Balance.Source);
        setData(v);
      })
      .catch(() => setError("現在の残高を読み込めませんでした。"));
  }, []);
  const day = timestamp.slice(0, 10);
  const items = data?.Items?.filter((f) => f.Date === day && !f.Linked) ?? [];
  const missing = items.some(
    (f) => f.Confidence === "confirmed" && !status[f.ID],
  );
  const run = async (action: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (code === "extension") {
        setError(
          "期間を延長できません。継続予定と銀行明細の重複や件数を確認するか、延長をオフにしてください。",
        );
        return;
      }
      if (code === "409" || code === "422") setOperation("");
      setError(
        code === "409"
          ? "家計が更新されました。画面を開き直してください。"
          : code === "422"
            ? "基準日時、残高、当日の明細の選択を確認してください。"
            : "通信に失敗しました。もう一度お試しください。",
      );
    } finally {
      setBusy(false);
    }
  };
  const suggest = (external = false) =>
    run(async () => {
      if (!data) return;
      setCandidate(undefined);
      const result = await post<{
        Candidate: Balance | null;
        Question: string;
      }>(
        external ? "facts/balance-extract" : "facts/balance-input",
        { Version: data.Version, Text: note },
        external,
      ).catch(async (e) => {
        if (!external) throw e;
        const code = e instanceof Error ? e.message : "";
        if (code === "401" || code === "409") await refreshConnection();
        if (code === "409" || code === "422") throw e;
        setError(
          code === "401"
            ? "ChatGPTに再接続してください。"
            : code === "429"
              ? "ChatGPTの利用上限に達しました。"
              : "AIの応答を確認できません。説明を残したまま端末内でも候補を作れます。",
        );
        return undefined;
      });
      if (!result) return;
      if (result.Candidate) setCandidate(result.Candidate);
      else setError(result.Question);
    });
  const resetNote = () => {
    setNote("");
    setCandidate(undefined);
    setError("");
  };
  const preview = () =>
    run(async () => {
      if (!data) return;
      if (
        day < data.Start ||
        day > data.End ||
        !value.trim() ||
        !Number.isSafeInteger(Number(value)) ||
        !source.trim() ||
        missing
      ) {
        setError(
          "対象期間内の日時、円単位の残高、根拠と明細の選択を確認してください。",
        );
        return;
      }
      const r = await post<Review>("facts/basis", {
        Version: data.Version,
        Balance: {
          AsOf: timestamp + (timestamp.length === 16 ? ":00" : "") + "+09:00",
          Yen: Number(value),
          Source: source.trim(),
        },
        Status: status,
        SixPeriods: sixPeriods,
        Decisions: match.choices,
      });
      if (r.Pairs?.length) {
        match.reset(r.Pairs);
        return;
      }
      if (!r.ID) {
        setError("変更はありません。");
        return;
      }
      setReview(r);
    });
  const discard = async () => {
    if (review) await post("facts/discard", { ID: review.ID });
    match.reset();
    setReview(undefined);
  };
  const confirm = () =>
    run(async () => {
      if (!review) return;
      const id = operation || crypto.randomUUID();
      setOperation(id);
      const saved = await post<FactResult>("facts/confirm", {
        Version: review.Version,
        ID: review.ID,
        OperationID: id,
      });
      setSaved(saved);
    });
  if (saved)
    return (
      <FactComplete
        title="基準残高を更新しました"
        saved={saved}
        close={close}
      />
    );
  return (
    <main className="intake">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>基準残高を更新</h1>
        </div>
        <button
          disabled={busy || !!operation}
          onClick={() =>
            run(async () => {
              await discard();
              close(false);
            })
          }
        >
          戻る
        </button>
      </header>
      <div className="context">日本時間　・　{KAVALAN_DEMO ? "架空データ専用" : "本人用の記録"}</div>
      <section key={review?.ID || (match.active ? "match" : "edit")}>
        {data && (
          <article>
            <h2>現在の基準残高</h2>
            <p>
              {jst(data.Balance.AsOf).replace("T", " ")}
              <br />
              {yen(data.Balance.Yen)}
              <br />
              {data.Balance.Source}
            </p>
          </article>
        )}
        {!data ? (
          <p>{error ? "読み込み失敗" : "読み込み中…"}</p>
        ) : review ? (
          <>
            <article>
              <h2>更新後の基準残高</h2>
              <p>
                {timestamp.replace("T", " ")}　{yen(review.AfterBalance.Yen)}
                <br />
                {review.AfterBalance.Source}
              </p>
              {review.Items?.map((f) => (
                <p key={f.ID}>
                  {f.Category}　{amount(f)}
                  <br />
                  {f.Evidence.Included
                    ? "反映済み・二重に計上しません"
                    : f.Confidence === "confirmed"
                      ? "確定・これからの入出金に含めます"
                      : f.Confidence === "estimated"
                        ? "見込み・これからの入出金に含めます"
                        : "未確認・試算対象外"}
                </p>
              ))}
              {!!review.PastConfirmed?.length && (
                <>
                  <h3>新しい基準日より前の確定明細</h3>
                  <p>
                    更新後の計算から外れます。まだ入出金がなければ、戻って予定日を訂正してください。
                  </p>
                  <details>
                    <summary>
                      確定明細を確認（{review.PastConfirmed.length}件）
                    </summary>
                    {review.PastConfirmed.map((f) => (
                      <p key={f.ID}>
                        {date(f.Date)}　{f.Category}　{amount(f)}
                        {f.Evidence.Source && (
                          <>
                            <br />
                            根拠　{f.Evidence.Source}
                          </>
                        )}
                      </p>
                    ))}
                  </details>
                </>
              )}
              {!!review.PastPending?.length && (
                <details open>
                  <summary>
                    基準日より前の未確定の予定（{review.PastPending.length}件）
                  </summary>
                  <p>
                    今後の残高から除外します。未決済なら予定日を訂正してください。
                  </p>
                  {review.PastPending.map((f) => (
                    <p key={f.ID}>
                      {date(f.Date)}　{f.Category}　{amount(f)}
                    </p>
                  ))}
                </details>
              )}
            </article>
            <MatchedPayments pairs={review.MatchedIncome} />
            <MatchedPayments pairs={review.MatchedDebits} />
            {review.Extension && (
              <article>
                <h2>見通しに追加する期間</h2>
                <p>
                  {review.Extension.Start} 〜 {review.Extension.End}
                </p>
                <p>
                  登録済みの入出金と継続予定を使います。単発の入金や予算は繰り返しません。
                </p>
                <BudgetGaps gaps={review.Extension.BudgetGaps} />
                <details>
                  <summary>
                    追加期間の明細（{review.Extension.Items?.length ?? 0}件）
                  </summary>
                  {review.Extension.Items?.map((f) => (
                    <p key={f.ID}>
                      {f.Date}　{f.Category}　{amount(f)} ・{" "}
                      {f.Confidence === "confirmed"
                        ? "確定"
                        : f.Confidence === "estimated"
                          ? "見込み"
                          : "未確認・試算対象外"}
                    </p>
                  ))}
                </details>
              </article>
            )}
            <article>
              <h2>予算込みの残高見込み</h2>
              <p>
                当期の日割り予算の残りは基準日以降に配分します。当期の一括予算で予定日を過ぎた未使用分は基準日に確保します。
              </p>
              <table>
                <thead>
                  <tr>
                    <th>日付</th>
                    <th>更新前</th>
                    <th>更新後</th>
                  </tr>
                </thead>
                <tbody>
                  {Array.from(
                    new Set([
                      day,
                      ...review.After.Forecast.Periods.map((p) => p.End),
                    ]),
                  ).map((d) => (
                    <tr key={d}>
                      <th>{date(d)}</th>
                      <td>
                        {d > data.End ? "期間外" : final(review.Before, d)}
                      </td>
                      <td>{final(review.After, d)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <FactCoverage before={review.Before} after={review.After} />
            </article>
          </>
        ) : match.active ? (
          <>
            <p>
              追加期間の予定と明細を照合します。まだ残高は更新されていません。
            </p>
            {match.view(busy)}
            <button
              disabled={busy}
              onClick={() => {
                match.reset();
                setError("");
              }}
            >
              残高の入力に戻る
            </button>
          </>
        ) : (
          <>
            <article>
              <h2>説明から残高を読み取る</h2>
              <fieldset disabled={busy}>
                <label>
                  残高を確認した日時と取得元（日本時間）
                  <textarea
                    value={note}
                    maxLength={300}
                    rows={3}
                    placeholder="3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ"
                    onChange={(e) => {
                      setNote(e.target.value);
                      setCandidate(undefined);
                      setError("");
                    }}
                  />
                </label>
                <p>
                  「残高の候補を作る」は外部AIに送信しません。残高1件と取得元を入力してください。
                </p>
                <button disabled={!note.trim()} onClick={() => suggest()}>
                  残高の候補を作る
                </button>
                {ai && (
                  <>
                    <p>
                      自由な書き方の場合は、ChatGPTの契約枠で上の説明文だけをOpenAIに送れます。口座番号や氏名を含めず、架空データでお試しください。
                    </p>
                    <button
                      disabled={!note.trim()}
                      onClick={() => suggest(true)}
                    >
                      説明文をAIに送信して残高の候補を作る
                    </button>
                  </>
                )}
                {candidate && (
                  <>
                    <p role="status">
                      {[
                        "未反映",
                        jst(candidate.AsOf).replace("T", " "),
                        yen(candidate.Yen),
                        candidate.Source,
                      ].join(" ・ ")}
                    </p>
                    <button
                      onClick={() => {
                        setTimestamp(jst(candidate.AsOf));
                        setValue(String(candidate.Yen));
                        setSource(candidate.Source);
                        setStatus({});
                        resetNote();
                      }}
                    >
                      候補を入力欄に移す
                    </button>
                  </>
                )}
                {note.trim() && (
                  <button onClick={resetNote}>説明を破棄して手入力</button>
                )}
              </fieldset>
            </article>
            <article>
              <h2>新しい残高</h2>
              <p>
                {data.Start}から{data.End}
                までの日時を指定します。基準日を進めた後も購入履歴は残ります。
              </p>
              <fieldset disabled={busy}>
                <label>
                  <input
                    type="checkbox"
                    checked={sixPeriods}
                    onChange={(e) => setSixPeriods(e.target.checked)}
                  />
                  当期を含む6期間分まで見通しを延ばす
                </label>
                <label>
                  基準日時
                  <input
                    type="datetime-local"
                    min={data.Start + "T00:00"}
                    max={data.End + "T23:59"}
                    value={timestamp}
                    onChange={(e) => {
                      setTimestamp(e.target.value);
                      setStatus({});
                    }}
                  />
                </label>
                <label>
                  口座残高（円）
                  <input
                    type="number"
                    value={value}
                    onChange={(e) => setValue(e.target.value)}
                  />
                </label>
                <label>
                  根拠
                  <input
                    value={source}
                    placeholder="例　銀行アプリの残高"
                    onChange={(e) => setSource(e.target.value)}
                  />
                </label>
              </fieldset>
            </article>
            <article>
              <h2>基準日当日の入出金</h2>
              {!items.length && <p>当日の登録はありません。</p>}
              {items.map((f) => (
                <fieldset key={f.ID} disabled={busy}>
                  <label>
                    {f.Category}　{amount(f)}
                    <small>
                      {f.Evidence.Source}　
                      {f.Evidence.Included ? "現在の残高に反映済み" : ""}
                    </small>
                    {f.Confidence === "confirmed" ? (
                      <select
                        value={status[f.ID] ?? ""}
                        onChange={(e) =>
                          setStatus({ ...status, [f.ID]: e.target.value })
                        }
                      >
                        <option value="">選択してください</option>
                        <option value="included">新しい残高に反映済み</option>
                        <option value="pending">これから入出金</option>
                      </select>
                    ) : (
                      <small>
                        {f.Confidence === "estimated"
                          ? "見込み・これからの入出金に含めます"
                          : "未確認・試算対象外"}
                      </small>
                    )}
                  </label>
                </fieldset>
              ))}
            </article>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{operation ? pendingNotice : error}</p>}
        {review ? (
          <>
            <button className="primary" disabled={busy} onClick={confirm}>
              {operation ? "反映結果を確認" : "残高を更新"}
            </button>
            <button disabled={busy || !!operation} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : (
          <button
            className="primary"
            disabled={
              busy || !data || missing || !!note.trim() || match.incomplete
            }
            onClick={preview}
          >
            更新結果を確認
          </button>
        )}
      </footer>
    </main>
  );
}
