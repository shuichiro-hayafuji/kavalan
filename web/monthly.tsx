import { apiFetch } from "./transport";
import { FactComplete, pendingNotice, type FactResult } from "./fact-receipt";
import { FactCoverage } from "./fact-coverage";
import { useRef, useState } from "react";
import { post, final, yen, type Report } from "./api";
import { useMatching, type Pair } from "./reconcile";

type FileAudit = {
  Rows: number;
  Inspected: number;
  Omissions: { Reason: string; Lines: number[] }[] | null;
};
type Candidate = {
  Hint?: { Month: number; Count: number; Regular: number; Total: number };
  Key: string;
  Kind: "card" | "bank" | "wallet";
  Source: string;
  Merchant: string;
  First: string;
  Previous: string;
  Related?: { Amount: number; Choice: string }[];
  History: { Date: string; Amount: number; Origins?: { File: number; Line: number }[] }[];
  Matches: string[] | null;
};
type Result = {
  Version: string;
  Start: string;
  End: string;
  Inspected: number;
  Ignored: number;
  Candidates: Candidate[] | null;
  NeedsReview?: Candidate[] | null;
};
type Part = { Category: string; Amount: number };
type Choice = {
  Pattern: string;
  HighMonth?: number;
  HighTotal?: number;
  Parts?: Part[];
  Key: string;
  Choice: string;
  Category: string;
  Amount: number;
  First: string;
  MonthsLater: number;
  PaymentDay: number;
  Distinct: boolean;
};
type BundleLink = { Part: string; Rule: string; Label: string };
type Review = {
  Reused?: BundleLink[];
  Overlap?: { Token: string; Reasons: string[]; Options?: BundleLink[] };
  Version: string;
  ID: string;
  Before: Report;
  After: Report;
  Pairs: Pair[] | null;
  Schedule: {
    Lines:
      | { Key: string; Category: string; Yen: number; Use: string; Payment: string; Review: boolean }[]
      | null;
  };
};
const labels: Record<string, string> = {
  once: "単発",
  cancelled: "解約済み",
  continue: "継続",
};
function RelatedDecisions({ candidate }: { candidate: Candidate }) {
  if (!candidate.Related?.length) return null;
  return (
    <div>
      <strong>同じ請求名での別の判断</strong>
      {candidate.Related.map((item) => (
        <p key={item.Amount}>
          {item.Amount ? "月に複数回 ・ " + yen(item.Amount) : "月に1回"}
          {"　"}{labels[item.Choice]}
        </p>
      ))}
      <small>請求回数が異なります。同じ契約かどうかを確認してください。</small>
    </div>
  );
}
const sample = `kind,source,id,date,merchant,amount
card,カードA,a1,2032-01-22,動画配信,860
card,カードA,a2,2032-02-22,動画配信,860
card,カードA,d1,2032-01-10,まとめ請求,420
card,カードA,d2,2032-02-10,まとめ請求,420
card,カードA,d3,2032-02-10,まとめ請求,420
bank,銀行B,b1,2032-01-18,固定費,930
bank,銀行B,b2,2032-02-18,固定費,970
wallet,電子マネーC,c1,2032-01-25,学習サービス,620
wallet,電子マネーC,c2,2032-02-25,学習サービス,620`;
function initial(c: Candidate): Choice {
  return {
    Key: c.Key,
    Choice: "",
    Pattern: c.Hint ? "" : "fixed",
    Category: c.Merchant,
    Amount: c.History.at(-1)!.Amount,
    First: c.First,
    MonthsLater: c.Kind === "card" ? 1 : 0,
    PaymentDay: 0,
    Distinct: false,
  };
}
export function Monthly({ close }: { close: (changed: boolean) => void }) {
  const [saved, setSaved] = useState<FactResult>();
  const [data, setData] = useState<Result>();
  const [csv, setCSV] = useState("");
  const [choices, setChoices] = useState<Record<string, Choice>>({});
  const [busy, lock] = useState(false);
  const [error, warn] = useState("");
  const [reuse, setReuse] = useState<Record<string, string>>({});
  const [accepted, accept] = useState("");
  const [review, setReview] = useState<Review>();
  const [op, setOp] = useState("");
  const [service, setService] = useState("myjcb");
  const [sourceName, setSourceName] = useState("");
  const [pendingFiles, setPendingFiles] = useState<File[]>([]);
  const invalidSource = !/^[A-Za-z0-9_-]{1,48}$/.test(sourceName);
  const [audits, setAudits] = useState<(FileAudit & { name: string })[]>([]);
  const [cardNote, setCardNote] = useState("");
  const file = useRef<HTMLInputElement>(null);
  const match = useMatching();
  const list = data?.Candidates ?? [];
  const selected = list.filter((c) => choices[c.Key]?.Choice);
  const invalid = selected.some((c) => {
    const d = choices[c.Key];
    return (
      d.Choice === "continue" &&
      (!d.Category.trim() || !d.Pattern ||
        (d.Pattern === "semiannual" && (!Number.isSafeInteger(d.HighTotal) ||
          !d.HighTotal || d.HighTotal <= d.Amount || d.HighTotal > 999999999)) ||
        !!partError(d) ||
        !Number.isSafeInteger(d.Amount) ||
        d.Amount < 1 ||
        !d.First ||
        d.First < data!.Start ||
        d.First > data!.End ||
        ((c.Kind === "bank" || !!c.Matches?.length) && !d.Distinct) ||
        (c.Kind === "card" &&
          (!Number.isInteger(d.PaymentDay) ||
            d.PaymentDay < 1 ||
            d.PaymentDay > 31 ||
            !Number.isInteger(d.MonthsLater) ||
            d.MonthsLater < 0 ||
            d.MonthsLater > 12)))
    );
  });
  async function run(fn: () => Promise<void>) {
    if (busy) return;
    lock(true);
    warn("");
    try {
      await fn();
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (code === "409" || code === "422") setOp("");
      warn(
        code.startsWith("CSV:")
          ? code.slice(4)
          : code === "409"
            ? "家計が更新されました。候補を読み直してください。"
            : code === "422"
              ? "利用日と引落日、金額、重複の有無を確認してください。"
              : "処理できませんでした。もう一度お試しください。",
      );
    } finally {
      lock(false);
    }
  }
  function analyzeCards(files: File[]) {
    return run(async () => {
      if (files.length > 12) throw Error("CSV:12ファイルまで選べます。");
      setPendingFiles(files);
      const bad = files.findIndex(f => !f.size || f.size > 1048576);
      if (bad >= 0) throw Error("CSV:ファイル" + (bad + 1) + "　空でない1 MiB以内の明細を選んでください。");
      if (files.reduce((n, f) => n + f.size, 0) > 2097152)
        throw Error("CSV:合計2 MiB以内の明細を選んでください。");
      const Files = await Promise.all(files.map(async (f, index) => {
        const bytes = new Uint8Array(await f.arrayBuffer().catch(() => {
          throw Error("CSV:ファイル" + (index + 1) + "　読み込めません。明細を選び直してください。");
        }));
        let data = "";
        for (let i = 0; i < bytes.length; i += 8192)
          data += String.fromCharCode(...bytes.subarray(i, i + 8192));
        return btoa(data);
      }));
      const res = await apiFetch("/v1/basis");
      if (!res.ok) throw Error();
      const { Version } = await res.json();
      const result = await post<{ Report: Result; CSV: string; Excluded: number; Overlaps: number; Files: FileAudit[] }>(
        "facts/monthly/card", { Version, Service: service, Source: sourceName, Files });
      setPendingFiles([]);
      setAudits(result.Files.map((audit, i) => ({ ...audit, name: files[i].name })));
      const rows = result.Files.reduce((total, file) => total + file.Rows, 0);
      const inspected = result.Files.reduce((total, file) => total + file.Inspected, 0);
      const excluded = rows - inspected;
      const later = excluded - result.Excluded - result.Overlaps;
      setCardNote(
        sourceName + "　全" + rows + "件 ・ 照合" + inspected + "件 ・ 除外" + excluded +
        "件（対象外 " + result.Excluded + "件 ・ ファイル間の重複 " + result.Overlaps +
        "件 ・ 基準日以後 " + later + "件）。請求額の照合や登録は行っていません。"
      );
      setCSV(result.CSV);
      setData(result.Report);
      setChoices({});
      match.reset();
    });
  }
  function analyze(source?: File | string) {
    return run(async () => {
      if (typeof source === "object" && source.size > 262144)
        throw Error("CSV:256 KiB以内のファイルを選んでください。");
      const CSV =
        typeof source === "object"
          ? new TextDecoder("utf-8", { fatal: true }).decode(
              await source.arrayBuffer(),
            )
          : (source ?? "");
      const res = await apiFetch("/v1/basis");
      if (!res.ok) throw Error();
      const { Version } = await res.json();
      const result = await post<Result>("facts/monthly", { Version, CSV });
      setCardNote("");
      setPendingFiles([]);
      setAudits([]);
      setData(result);
      setCSV(CSV);
      setChoices({});
      match.reset();
    });
  }
  function preview() {
    return run(async () => {
      if (!data || invalid || !selected.length) return;
      const result = await post<Review>("facts/monthly/review", {
        Version: data.Version,
        CSV: csv,
        Reuse: reuse,
        OverlapToken: review?.Overlap?.Token || accepted,
        Decisions: match.choices,
        Choices: selected.map((c) => {
          const d = choices[c.Key];
          return d.Choice === "continue" ? d : { Key: c.Key, Choice: d.Choice };
        }),
      });
      if (result.Overlap) {
        setReuse({});
        setReview(result);
        return;
      }
      if (result.Pairs?.length) {
        if (review?.Overlap) accept(review.Overlap.Token);
        setReview(undefined);
        match.reset(result.Pairs);
        return;
      }
      if (!result.ID) {
        warn("前回から変更はありません。");
        return;
      }
      setReview(result);
    });
  }
  async function discard() {
    if (review?.ID) await post("facts/discard", { ID: review.ID });
    setReuse({});
    accept("");
    setReview(undefined);
  }
  function confirm() {
    return run(async () => {
      if (!review?.ID) return;
      const id = op || crypto.randomUUID();
      setOp(id);
      const saved = await post<FactResult>("facts/confirm", {
        ID: review.ID,
        Version: review.Version,
        OperationID: id,
      });
      setSaved(saved);
    });
  }
  if (saved)
    return (
      <FactComplete
        title="月額支出の判断を保存しました"
        saved={saved}
        close={close}
      />
    );
  return (
    <main className="intake monthly">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>月額支出を探す</h1>
        </div>
        <button
          disabled={busy || !!op}
          onClick={() =>
            run(async () => {
              await discard();
              close(false);
            })
          }
        >
          入力に戻る
        </button>
      </header>
      <section
        key={review?.Overlap?.Token || review?.ID || (match.active ? "match" : data ? "list" : "source")}
      >
        {match.view(busy || !!review)}
        {!data ? (
          <article>
            <h2>過去の支払いを調べる</h2>
            <p>
              基準日より前の確定した銀行出金を調べます。カードや電子マネーの利用明細を加える場合は、分析用CSVを選んでください。明細は端末内で照合し、残高には加えません。
            </p>
            <button
              className="primary"
              disabled={busy}
              onClick={() => analyze()}
            >
              登録済みの銀行出金を調べる
            </button>
            <button disabled={busy} onClick={() => file.current?.click()}>
              分析用CSVを選ぶ
            </button>
            <input
              type="file"
              accept=".csv"
              hidden
              ref={file}
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (f) void analyze(f);
              }}
            />
            {KAVALAN_DEMO && <button disabled={busy} onClick={() => analyze(sample)}>
              架空の明細で試す
            </button>}
            <details>
              <summary>銀行・カードの公式明細から探す</summary>
              <label>明細の種類
                <select disabled={busy} value={service} onChange={e => setService(e.target.value)}>
                  <option value="myjcb">MyJCB</option>
                  <option value="amex">アメックス</option>
                  <option value="smbc">三井住友銀行</option>
                </select>
              </label>
              <label>{service === "smbc" ? "口座の識別名" : "カードの識別名"}
                <input disabled={busy} value={sourceName} maxLength={48} placeholder={service === "smbc" ? "例 main-bank" : "例 main-card"}
                  onChange={e => setSourceName(e.target.value)} />
              </label>
              <small>登録時と同じ識別名を半角英数字・ハイフン・下線で入力してください。口座番号やカード番号は不要です。</small>
              <p>{service === "smbc" ? "同じ口座の7列のCSVを選びます。出金の摘要を照合し、入金とカード代金らしい行を除きます。" : "同じカードのCSVを複数月分選べます。返金やMyJCBのスキップ払いは対象外です。"}Macで照合し、外部AIに送りません。</p>
              <label>公式CSVを選択
                <input type="file" accept=".csv" multiple
                  disabled={busy || invalidSource}
                  onChange={e => {
                    const files = Array.from(e.target.files ?? []);
                    e.target.value = "";
                    if (files.length) void analyzeCards(files);
                  }}/>
              </label>
              {!!pendingFiles.length && (
                <div>
                  <p>照合は完了していません。差し替えると全件を再照合します。</p>
                  {pendingFiles.map((f, i) => (
                    <label key={i} style={{ overflowWrap: "anywhere" }}>
                      ファイル{i + 1}を差し替える　<bdi>{f.name}</bdi>
                      <input type="file" accept=".csv" disabled={busy || invalidSource}
                        onChange={e => {
                          const replacement = e.target.files?.[0];
                          e.target.value = "";
                          if (replacement) void analyzeCards(pendingFiles.map((item, j) => j === i ? replacement : item));
                        }} />
                    </label>
                  ))}
                  <button disabled={busy || invalidSource} onClick={() => analyzeCards(pendingFiles)}>選択中の明細で再照合</button>
                  <button disabled={busy} onClick={() => { setPendingFiles([]); warn(""); }}>明細の選択を解除</button>
                </div>
              )}
            </details>
            <details>
              <summary>CSVの書き方</summary>
              <p>
                架空の明細専用です。UTF-8、正の円整数で、カードの請求総額は除いてください。種類はbank、card、walletです。
              </p>
              <pre>{KAVALAN_DEMO ? sample.split("\n").slice(0, 2).join("\n") : "kind,source,id,date,merchant,amount"}</pre>
            </details>
          </article>
        ) : review?.Overlap ? (
          <article>
            <h2>内訳と重なる支払いがあります</h2>
            <p>{review.Overlap.Options?.length
              ? "既存の予定を使う内訳だけ選んでください。選ばない内訳は別の支払いとして追加します。"
              : "支払元・金額・日付・繰り返し条件がすべて一致する予定は確認できませんでした。"}
              同じ支払いを選べない場合は入力に戻って保留にしてください。</p>
            {review.Overlap.Options?.map(({ Part, Rule, Label }) => (
              <label key={JSON.stringify([Part, Rule])}>
                <input type="checkbox" checked={reuse[Part] === Rule}
                  disabled={busy || (reuse[Part] !== Rule && Object.values(reuse).includes(Rule))}
                  onChange={e => {
                    const next = { ...reuse };
                    if (e.target.checked) next[Part] = Rule;
                    else delete next[Part];
                    setReuse(next);
                  }} />
                {Label}
              </label>
            ))}
            {review.Overlap.Reasons.map((reason, i) => <p key={i}>{reason}</p>)}
          </article>
        ) : review ? (
          <>
            <h2>反映前の確認</h2>
            {review.Reused?.map(link => <p key={link.Part}>追加なし　{link.Label}</p>)}
            {selected.map((c) => {
              const d = choices[c.Key],
                lines = review.Schedule.Lines?.filter((l) =>
                  l.Key.startsWith("monthly-" + c.Key + (d.Parts?.length ? "-part-" : "/")),
                );
              return (
                <article key={c.Key}>
                  <small>
                    {c.Source} ・ {labels[d.Choice]}
                  </small>
                  <h2>{c.Merchant}</h2>
                  {d.Choice === "continue" ? (
                    <>
                      <p>
                        {d.Category}　{d.Pattern === "semiannual" ? "通常月" : "毎月"} {yen(d.Amount)}
                        {d.HighMonth && d.HighTotal ? " ・ " + d.HighMonth + "月と" + (d.HighMonth + 6) + "月は総額 " + yen(d.HighTotal) : ""}
                      </p>
                      {d.Parts?.map(p => <p key={p.Category}>{p.Category}　{yen(p.Amount)}</p>)}
                      {lines?.map((l) => (
                        <div key={l.Key}>
                          {d.Parts?.length ? l.Category + "　" : ""}{l.Use} 利用 → {l.Payment} 引落　{yen(-l.Yen)}
                          {l.Review && (
                            <p role="alert">
                              請求内訳の確認まで残高に含めません。
                            </p>
                          )}
                        </div>
                      ))}
                    </>
                  ) : (
                    <p>分類だけを保存します。登録済みの予定は変更しません。</p>
                  )}
                </article>
              );
            })}
            <table>
              <thead>
                <tr>
                  <th>期末残高</th>
                  <th>反映前</th>
                  <th>反映後</th>
                </tr>
              </thead>
              <tbody>
                {review.After.Forecast.Periods.map((p) => (
                  <tr key={p.End}>
                    <td>{p.End}</td>
                    <td>{final(review.Before, p.End)}</td>
                    <td>{final(review.After, p.End)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <FactCoverage before={review.Before} after={review.After} />
          </>
        ) : (
          <>
            <h2>{list.length}件の月額候補</h2>
            {audits.length ? (
              <article>
                <h2>明細の内訳</h2>
                <p>{cardNote}</p>
                {audits.map((file, i) => (
                  <details key={i}>
                    <summary style={{ overflowWrap: "anywhere" }}>
                      ファイル{i + 1}　{file.name}
                      <br />全{file.Rows}件 ・ 照合{file.Inspected}件 ・ 除外{file.Rows - file.Inspected}件
                    </summary>
                    {file.Omissions?.map(({ Reason, Lines }) => (
                      <div key={Reason}>
                        <strong>{Reason}　{Lines.length}件</strong>
                        <p>元のCSVの行番号　{Lines.join("、")}</p>
                      </div>
                    ))}
                    {!file.Omissions?.length && <p>すべて照合しました。</p>}
                  </details>
                ))}
                <small>同じ明細は先に選んだファイルで数えます。照合した全件が月額候補になるとは限りません。</small>
                <p>登録済みの銀行出金も含め、{data.Start}より前の{data.Inspected}件を照合しました。</p>
              </article>
            ) : (
              <p>
                {data.Start}より前の{data.Inspected}件を照合。重複・基準日以後の
                {data.Ignored}件を除外しました。
              </p>
            )}
            <small>
              直近の利用が2か月以上連続し、間隔が24〜38日の支払いです。継続を選ぶと最新の利用額を仮置きします。同じ月に同じ利用先で同額を複数回支払った場合は、明細を個別に確認してください。
            </small>
            {!!data.NeedsReview?.length && (
              <article>
                <h2>要確認　{data.NeedsReview.length}件</h2>
                <p>
                  同じ月に同額の支払いが複数あり、どれが月額か判断できません。契約先の利用履歴と照合してください。予定には追加しません。
                </p>
                {data.NeedsReview.map((c) => (
                  <details key={c.Key}>
                    <summary>
                      {{ bank: "銀行", card: "カード", wallet: "電子マネー" }[c.Kind]} ・ {c.Source} ・ {c.Merchant}（{c.History.length}回）
                    </summary>
                    <MonthlyHistory rows={c.History} files={audits} />
                    <RelatedDecisions candidate={c} />
                    {c.Previous && <p>前回の判断　{labels[c.Previous]}</p>}
                    {!!c.Matches?.length && <p>登録済みの予定と似ています</p>}
                    {c.Matches?.map((m,i) => <p key={i}>{m}</p>)}
                  </details>
                ))}
              </article>
            )}
            {!list.length && !data.NeedsReview?.length && (
              <p>
                候補はありません。明細の対象期間と支払元を確認してください。
              </p>
            )}
            {list.map((c) => {
              const d = choices[c.Key] ?? initial(c);
              const update = (patch: Partial<Choice>) => {
                warn("");
                setReuse({});
                accept("");
                match.reset();
                setChoices({ ...choices, [c.Key]: { ...d, ...patch } });
              };
              return (
                <article key={c.Key}>
                  <small>
                    {
                      { bank: "銀行", card: "カード", wallet: "電子マネー" }[
                        c.Kind
                      ]
                    }{" "}
                    ・ {c.Source}
                  </small>
                  <h2>{c.Merchant}</h2>
                  <MonthlyHistory rows={c.History} files={audits} />
                  {!!c.Matches?.length && (
                    <details open>
                      <summary>登録済みの予定と似ています</summary>
                      {c.Matches.map((m, i) => (
                        <p key={i}>{m}</p>
                      ))}
                    </details>
                  )}
                  {c.Previous && <p>前回の判断　{labels[c.Previous]}</p>}
                  <RelatedDecisions candidate={c} />
                  {c.Previous === "continue" ? (
                    <p>登録済みです。変更は繰り返し予定から行えます。</p>
                  ) : (
                    <fieldset disabled={busy}>
                      <label>
                        今後の扱い
                        <select
                          value={d.Choice}
                          onChange={(e) => update({ Choice: e.target.value })}
                        >
                          <option value="">保留する</option>
                          {Object.entries(labels).map(([k, v]) => (
                            <option key={k} value={k}>
                              {v}
                            </option>
                          ))}
                        </select>
                      </label>
                      {d.Choice === "continue" && (
                        <>
                          <label>
                            費目
                            <input
                              value={d.Category}
                              onChange={(e) =>
                                update({ Category: e.target.value })
                              }
                            />
                          </label>
                          {c.Hint && <p>通常月 {yen(c.Hint.Regular)}、{c.Hint.Month}月と{c.Hint.Month + 6}月は総額 {yen(c.Hint.Total)} とする候補です。増額の記録は{c.Hint.Count}回です。周期は未確認です。</p>}
                          <label>支払いパターン
                            <select value={d.Pattern} onChange={e => {
                              const Pattern = e.target.value;
                              const seasonal = Pattern === "semiannual";
                              update({ Pattern, HighMonth: seasonal ? c.Hint?.Month ?? 1 : undefined,
                                HighTotal: seasonal ? c.Hint?.Total : undefined,
                                Amount: seasonal && c.Hint ? c.Hint.Regular : d.Amount, Distinct: false });
                            }}>
                              {c.Hint && <option value="">履歴を確認して選択</option>}
                              <option value="fixed">毎月同額</option>
                              <option disabled={!!d.Parts?.length} value="semiannual">半年ごとに増額</option>
                            </select>
                          </label>
                          <label>
                            {d.Pattern === "semiannual" ? "通常月（円）" : "月額（円）"}
                            <input
                              type="number"
                              min="1"
                              value={d.Amount || ""}
                              onChange={(e) =>
                                update({ Amount: Number(e.target.value) })
                              }
                            />
                          </label>
                          {d.Pattern === "semiannual" ? <>
                            <label>増額する利用月
                              <select value={d.HighMonth} onChange={e => update({ HighMonth: Number(e.target.value) })}>
                                {[1,2,3,4,5,6].map(m => <option key={m} value={m}>{m}月と{m + 6}月</option>)}
                              </select>
                            </label>
                            <label>増額月の総額（円）
                              <input type="number" min={d.Amount + 1} max={999999999} value={d.HighTotal || ""}
                                onChange={e => update({ HighTotal: Number(e.target.value) })} />
                            </label>
                            <small>通常月より大きい金額を入力します。通常月の金額は加算しません。</small>
                          </> : <PartsEditor choice={d} change={Parts => update({ Parts, Distinct: false })} />}
                          <label>
                            初回利用日
                            <input
                              type="date"
                              min={data.Start}
                              max={data.End}
                              value={d.First}
                              onChange={(e) =>
                                update({ First: e.target.value })
                              }
                            />
                          </label>
                          {c.Kind === "card" ? (
                            <>
                              <label>
                                利用から引落までの月数
                                <input
                                  type="number"
                                  min="0"
                                  max="12"
                                  value={d.MonthsLater}
                                  onChange={(e) =>
                                    update({
                                      MonthsLater: Number(e.target.value),
                                    })
                                  }
                                />
                              </label>
                              <label>
                                引落日（1〜31）
                                <input
                                  type="number"
                                  min="1"
                                  max="31"
                                  value={d.PaymentDay || ""}
                                  onChange={(e) =>
                                    update({
                                      PaymentDay: Number(e.target.value),
                                    })
                                  }
                                />
                              </label>
                            </>
                          ) : (
                            <small>利用日に引き落とす予定です。</small>
                          )}
                          {!!d.Parts?.length && !!c.Matches?.length && (
                            <p role="alert">合算額の予定がすでにある場合は保留にしてください。照合で選べるのは内訳と条件が一致した予定だけです。</p>
                          )}
                          {(c.Kind === "bank" || !!c.Matches?.length) && (
                            <label>
                              <input
                                type="checkbox"
                                checked={d.Distinct}
                                onChange={(e) =>
                                  update({ Distinct: e.target.checked })
                                }
                              />
                              {c.Kind === "bank" ? "カード代金の引落や登録済みの予定とは別の支払いです" : d.Parts?.length ? "合算額は登録済みの予定とは別の支払いです" : "別の支払いとして追加する"}
                            </label>
                          )}
                        </>
                      )}
                    </fieldset>
                  )}
                </article>
              );
            })}
            <button
              disabled={busy}
              onClick={() => {
                setData(undefined);
                setAudits([]);
                setCardNote("");
                setCSV("");
                setReuse({});
                accept("");
                match.reset();
                warn("");
              }}
            >
              明細を選び直す
            </button>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{op ? pendingNotice : error}</p>}
        {review?.Overlap ? (
          <>
            <button disabled={busy} onClick={() => run(discard)}>入力に戻って訂正する</button>
            <button disabled={busy} onClick={preview}>{Object.keys(reuse).length ? "選んだ予定を使って試算する" : "すべて別の支払いとして試算する"}</button>
          </>
        ) : review ? (
          <>
            <button className="primary" disabled={busy} onClick={confirm}>
              {op ? "反映結果を確認" : "選択した内容を反映"}
            </button>
            <button disabled={busy || !!op} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : (
          data && (
            <button
              className="primary"
              disabled={busy || invalid || match.incomplete || !selected.length}
              onClick={preview}
            >
              {selected.length}件の反映結果を確認
            </button>
          )
        )}
      </footer>
    </main>
  );
}

function MonthlyHistory({ rows, files }: { rows: Candidate["History"]; files: { name: string }[] }) {
  return rows.map((h, i) => (
    <div key={i}>
      <div className="payment">
        <span>{h.Date}</span>
        <b>{yen(h.Amount)}</b>
      </div>
      {h.Origins?.map(({ File, Line }, j) => (
        <small key={j} style={{ display: "block", overflowWrap: "anywhere" }}>
          {j > 0 && "重複　"}ファイル{File}　<bdi>{files[File - 1]?.name}</bdi> ・ {Line}行目
        </small>
      ))}
    </div>
  ));
}

function partError(d: Choice) {
  const parts = d.Parts ?? [];
  if (!parts.length) return "";
  const names = parts.map(p => p.Category.trim().replace(/\s+/g, " ").toLowerCase());
  if (names.includes("") || new Set(names).size !== names.length)
    return "サービスごとに異なる名前を入力してください。";
  if (parts.some(p => !Number.isSafeInteger(p.Amount) || p.Amount < 1))
    return "内訳を1円以上の整数で入力してください。";
  if (parts.reduce((n, p) => n + p.Amount, 0) !== d.Amount)
    return "内訳の合計を月額に合わせてください。";
  return "";
}

function PartsEditor({ choice, change }: { choice: Choice; change: (parts: Part[]) => void }) {
  const parts = choice.Parts ?? [];
  const empty = { Category: "", Amount: 0 };
  if (!parts.length) return <button type="button" onClick={() => change([empty, empty])}>合算請求を分ける</button>;
  const edit = (i: number, patch: Partial<Part>) =>
    change(parts.map((p, j) => i === j ? { ...p, ...patch } : p));
  return <>
    <p>利用日と決済日は共通です。各サービスを個別に登録し、合算額は加算しません。</p>
    {parts.map((p, i) => <div key={i}>
      <label>サービス名 {i + 1}<input value={p.Category} onChange={e => edit(i, { Category: e.target.value })} /></label>
      <label>内訳 {i + 1}（円）<input type="number" min="1" value={p.Amount || ""} onChange={e => edit(i, { Amount: Number(e.target.value) })} /></label>
      {parts.length > 2 && <button type="button" onClick={() => change(parts.filter((_, j) => j !== i))}>内訳 {i + 1} を削除</button>}
    </div>)}
    <p aria-live="polite">内訳合計 {yen(parts.reduce((n, p) => n + p.Amount, 0))}　{partError(choice)}</p>
    {parts.length < 20 && <button type="button" onClick={() => change([...parts, empty])}>内訳を追加</button>}
    <button type="button" onClick={() => change([])}>内訳を消して一括で登録する形式に戻す</button>
  </>;
}
