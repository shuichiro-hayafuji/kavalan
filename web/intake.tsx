import { applyReviewMatches } from "./review-rows";
import { apiFetch } from "./transport";
import { SavedForecast, pendingNotice, type FactResult } from "./fact-receipt";
import { FactCoverage } from "./fact-coverage";
import { MatchHistory } from "./match-history";
import { Monthly } from "./monthly";
import { Basis } from "./basis";
import {
  ScheduleEditor,
  PreviousImport,
  type Trace,
  type Invoice,
  type PayCorrection,
} from "./schedule";
import { MatchedPayments, useMatching, type Pair } from "./reconcile";
import { useEffect, useState, useRef } from "react";
import { calendarRange, post, final, date, type Report, yen } from "./api";
import "./intake.css";

type Fact = {
  ID: string;
  Category: string;
  Date: string;
  Yen: number | null;
  Confidence: string;
};
type Candidate = {
  BasisChoice?: string;
  Fact: Fact;
  Select: boolean;
  IncomeToken?: string;
  Distinct: boolean;
  Evidence: { Source: string; Included: boolean };
};
type Row = {
  PendingKey?: string;
  Status: "new" | "updated" | "registered" | "review";
  Candidate: Candidate;
  Before: Fact | null;
  BeforeEvidence?: Candidate["Evidence"];
  AmountDelta?: number;
  NewlyCounted?: number;
  RemovalImpact?: number;
  RemovalReason?: string;
  RecurringIncome?: { Yen: number; Delta: number; Linked: boolean; Included: boolean }[];
  Matches: string[] | null;
};
export type TrialDraft = { Version: string; Row: Row };
type Group = { Recurring?: PayCorrection[]; Line: number; Choices: Row[] | null; Problem: string };
const needsChoice = (g: Group) => (g.Choices?.length ?? 0) > 1 || !!g.Recurring?.length;
type Extraction = {
  Start: string;
  End: string;
  Version: string;
  AsOf: string;
  Groups: Group[];
};
const outcomes = {
  locked: "端末ロックのため認証前に停止",
  auth_required: "追加認証が必要です",
  auth_failed: "認証に失敗しました",
  save_failed: "認証後に保存できませんでした",
  invalid_file: "認証後に新しいファイルを確認できませんでした",
  saved: "認証・保存済み",
};
type Acquisition = {
  Service: "smbc" | "myjcb" | "amex";
  Started: string;
  Saved?: string | null;
  Finished: string;
  From: string;
  Through: string;
  Outcome: keyof typeof outcomes;
};
type Batch = Trace & {
  BasisDate?: string;
  SourceLines?: string[];
  AsOf?: string;
  Manual?: boolean;
  EditingPending?: boolean;
  Rows: Row[];
  Version: string;
  Lines: number[];
};
type Review = {
  MatchedIncome?: Pair[];
  MatchedDebits?: Pair[];
  Pairs: Pair[] | null;
  ID: string;
  Before: Report;
  After: Report;
  Rows: Row[];
  Version: string;
};
type Pending = { ID: string; Version: string; OperationID: string };

const sample = `kind,source,id,date,yen,category,confidence,included
bank,sample,A1,2032-03-20,9600,臨時収入,estimated,false
card_payment,card,B2,2032-04-10,-2300,通信費,confirmed,false
bank,sample,A3,2032-04-10,-2300,カード引落,confirmed,false`;
const confidence = (f: Fact) =>
  f.Confidence === "confirmed"
    ? "確定"
    : f.Confidence === "estimated"
      ? "見込み"
      : "未確認";
const excluded = (c: Candidate, start: string, end: string) =>
  c.Evidence.Included
    ? "残高に反映済み"
    : c.Fact.Confidence === "unknown"
      ? "未確認のため試算対象外"
      : c.Fact.Date < start || c.Fact.Date > end
        ? "期間外のため試算対象外"
        : "";
const labels = {
  new: "新規",
  updated: "更新",
  registered: "登録済み",
  review: "要確認",
};
const format = (v: number | null) => (v === null ? "金額未定" : yen(v));
const problem = (e: unknown) => {
  if (e instanceof Error) {
    if (e.message === "409")
      return "家計が更新されました。ファイルを読み直してください。";
    if (e.message === "422")
      return "共通CSVの列、日付、金額を確認してください。";
    if (e.message === "429") return "確認待ちの候補が上限に達しました。";
    if (e.message.startsWith("CSV:")) return e.message.slice(4);
  }
  return "処理に失敗しました。もう一度お試しください。";
};

export function Intake({
  pendingTarget,
  startPending = false,
  fromFunding = false,
  trialDraft,
  ai,
  refreshConnection,
  close,
  start: initialStart,
  end: initialEnd,
}: {
  pendingTarget?: { id: string; version: string } | { key: string; version: string };
  startPending?: boolean;
  fromFunding?: boolean;
  trialDraft?: TrialDraft;
  ai?: boolean;
  refreshConnection: () => Promise<void>;
  start: string;
  end: string;
  close: (changed: boolean) => void;
}) {
  const origin = pendingTarget && "key" in pendingTarget ? "相談" : "資金繰り";
  const [showMatches, setShowMatches] = useState(false);
  const [monthly, setMonthly] = useState(false);
  const [basis, setBasis] = useState(false);
  const [invoice, setInvoice] = useState<Invoice>();
  const [corrected, setCorrected] = useState(false);
  const [correction, setCorrection] = useState<{ Key: string; Version: string; pay: PayCorrection; sourceLine: number }>();
  const [schedule, setSchedule] = useState(false);
  const match = useMatching();
  const [text, setText] = useState("");
  const [extracted, setExtracted] = useState<Extraction>();
  const [targets, setTargets] = useState<Record<number, number>>({});
  const lines = text.split(/\r\n?|\n/);
  const [report, setReport] = useState<Acquisition>();
  const [batch, setBatch] = useState<Batch | undefined>(() => trialDraft && ({
    Version: trialDraft.Version,
    Manual: true,
    Rows: [trialDraft.Row],
    Lines: [1],
  }));
  const [review, setReview] = useState<Review>();
  const [stale, setStale] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<FactResult & { selection?: string }>();
  const [start, setStart] = useState(initialStart);
  const [end, setEnd] = useState(initialEnd);
  const [pending, setPending] = useState<Pending>();
  const input = useRef<HTMLInputElement>(null);
  const expense = (trialDraft?.Row.Candidate.Fact.Yen ?? 0) < 0;
  const selected = batch?.Rows.filter((r) => r.Candidate.Select) ?? [];
  const duplicate =
    new Set(selected.map((r) => r.Candidate.Fact.ID)).size !== selected.length;
  const requiresChoice = (c: Candidate) =>
    !!batch?.AsOf &&
    !batch.Manual &&
    c.Fact.Date === batch.BasisDate &&
    c.Fact.Confidence === "confirmed" &&
    c.Evidence.Source.startsWith("bank/");
  const invalid =
    duplicate ||
    selected.some(
      ({ Candidate: c }) =>
        (requiresChoice(c) && !c.BasisChoice) ||
        !c.Fact.ID ||
        (!!trialDraft && !c.Evidence.Source.trim()) ||
        (expense && c.Fact.Yen !== null && c.Fact.Yen >= 0) ||
        !c.Fact.Category.trim() ||
        (c.Fact.Yen !== null && !Number.isSafeInteger(c.Fact.Yen)) ||
        (c.Fact.Confidence !== "unknown" &&
          (!c.Fact.Date || c.Fact.Yen === null)),
    );
  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      if (pendingTarget && e instanceof Error && e.message === "409") {
        if ("key" in pendingTarget) {
          setStale(true);
          setError("予定が変わりました。質問を再送して最新の予定を確認してください。");
        } else setError("家計が更新されました。資金繰りから選び直してください。");
        setBatch(undefined);
        setReview(undefined);
        return;
      }
      if (trialDraft && e instanceof Error && e.message === "409") {
        setError("家計が更新されました。相談に戻って最新の予定で試算してください。");
        setStale(true);
        return;
      }
      if (batch?.Manual && e instanceof Error && e.message === "409") {
        setBatch(undefined);
        setReview(undefined);
        setExtracted(undefined);
        setTargets({});
        match.reset();
        setError(
          "家計が更新されました。説明を確認し、最新の予定から候補を作り直してください。",
        );
      } else if (batch?.Manual && e instanceof Error && e.message === "422") {
        setError("予定の日付、金額、確度、根拠を確認してください。");
      } else setError(problem(e));
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    if (startPending || pendingTarget) void openPending();
  }, []);
  function openPending() {
    return run(async () => {
      const res = await apiFetch("/v1/facts/pending", { cache: "no-store" });
      if (!res.ok) throw new Error(String(res.status));
      const data: {
        Version: string;
        Start: string;
        End: string;
        AsOf: string;
        Rows: Row[];
      } = await res.json();
      if (pendingTarget) {
        const matches = data.Rows.filter(
          r => r.Candidate.Fact.ID && r.Before?.ID === r.Candidate.Fact.ID &&
            ("key" in pendingTarget
              ? !!pendingTarget.key && r.PendingKey === pendingTarget.key
              : r.Candidate.Fact.ID === pendingTarget.id),
        );
        if (data.Version !== pendingTarget.version || matches.length !== 1 || matches[0].Candidate.Select) {
          if ("key" in pendingTarget) throw new Error("409");
          setError("予定が変わりました。資金繰りから選び直してください。");
          return;
        }
        data.Rows = matches;
      }
      if (!data.Rows.length) {
        setError("直接更新できる未確認の予定はありません。");
        return;
      }
      setStart(data.Start);
      setEnd(data.End);
      match.reset();
      setReport(undefined);
      setBatch({
        Version: data.Version,
        AsOf: data.AsOf,
        Rows: data.Rows,
        Lines: data.Rows.map((_, i) => i + 1),
        Manual: true,
        EditingPending: true,
      });
    });
  }
  function openRows(
    data: Extraction,
    selected: Record<number, number>,
    message: string,
  ) {
    const sources = message.split(/\r\n?|\n/);
    const rows: Row[] = [],
      numbers: number[] = [];
    for (const g of data.Groups) {
      const row = g.Choices?.[needsChoice(g) ? selected[g.Line] : 0];
      if (!row) continue;
      rows.push(row);
      numbers.push(g.Line);
    }
    if (!rows.length) {
      setError("変更する予定を選んでください。");
      return;
    }
    setReport(undefined);
    setBatch({
      Rows: rows,
      Version: data.Version,
      AsOf: data.AsOf,
      Lines: numbers,
      Manual: true,
      SourceLines: sources,
    });
  }
  function suggest(message: string, external = false) {
    return run(async () => {
      setText(message);
      setTargets({});
      setExtracted(undefined);
      try {
        const data = await post<Extraction>(
          external ? "facts/extract" : "facts/lines",
          { Text: message },
          external,
        );
        setStart(data.Start);
        setEnd(data.End);
        if (data.Groups.some((g) => g.Choices?.length !== 1 || needsChoice(g))) {
          setExtracted(data);
          return;
        }
        openRows(data, {}, message);
      } catch (e) {
        const code = e instanceof Error ? e.message : "";
        if (code === "401") await refreshConnection();
        setError(
          code === "401"
            ? "相談画面から再度サインインしてください。"
            : code === "429"
              ? "ChatGPTの利用上限に達しました。端末内での入力は使えます。"
              : code === "409"
                ? "家計か接続設定が変わりました。画面を開き直してください。"
                : code === "422"
                  ? "1行300文字、空行を除いて10件まで入力できます。全体は空行を含めて1500文字以内にしてください。"
                  : "候補を取得できませんでした。入力した内容は保存されていません。",
        );
      }
    });
  }
  function read(file?: File, example = "") {
    return run(async () => {
      setReport(undefined);
      const handoff = file?.name.endsWith(".statement");
      if (handoff && file && file.size > 524288)
        throw new Error("CSV:取得結果は512 KiB以内にしてください。");
      if (!handoff && file && file.size > 262144)
        throw new Error("CSV:256 KiB以内のファイルを選んでください。");
      const CSV = file
        ? new TextDecoder("utf-8", { fatal: true }).decode(
            await file.arrayBuffer(),
          )
        : example;
      const response = await apiFetch("/v1/forecast-window");
      if (!response.ok) throw Error();
      const {
        Version,
        Start,
        End,
      }: { Version: string; Start: string; End: string } =
        await response.json();
      setStart(Start);
      setEnd(End);
      if (handoff) {
        let Transfer: unknown;
        try {
          Transfer = JSON.parse(CSV);
        } catch {
          throw new Error("CSV:取得結果を読み取れません。");
        }
        const result = await post<{
          Report: Acquisition;
          Batch: Batch | null;
          Invoice?: Omit<Invoice, "Version">;
        }>("facts/statement", { Version, Transfer });
        if (result.Invoice) {
          setInvoice({ ...result.Invoice, Version });
          setSchedule(true);
          return;
        }
        setReport(result.Report);
        setBatch(result.Batch ?? undefined);
        return;
      }
      const data = await post<Batch>("facts/csv", { Version, CSV });
      setBatch(data);
    });
  }
  function edit(
    index: number,
    update: Partial<Candidate>,
    fact: Partial<Fact> = {},
  ) {
    if (!batch) return;
    match.reset();
    const changed = Object.keys(fact).length > 0 || update.Evidence !== undefined;
    setBatch({
      ...batch,
      Rows: batch.Rows.map((r, i) =>
        i !== index
          ? r
          : {
              ...r,
              ...(changed && (r.RecurringIncome?.length || expense)
                ? { RecurringIncome: undefined, Matches: null }
                : {}),
              Candidate: {
                ...r.Candidate,
                ...update,
                ...(changed ? { Distinct: false, IncomeToken: undefined } : {}),
                ...(("Date" in fact || "Yen" in fact || "Confidence" in fact) &&
                (!batch.Manual || batch.EditingPending || trialDraft) &&
                (requiresChoice(r.Candidate) ||
                  "Date" in fact ||
                  "Confidence" in fact)
                  ? {
                      BasisChoice: undefined,
                      Evidence: { ...r.Candidate.Evidence, Included: false },
                    }
                  : {}),
                Fact: { ...r.Candidate.Fact, ...fact },
              },
            },
      ),
    });
    setError("");
  }
  async function discard() {
    if (review?.ID) await post("facts/discard", { ID: review.ID });
    setReview(undefined);
  }
  function preview() {
    return run(async () => {
      if (!batch) return;
      const data = await post<Review>("facts/review", {
        Version: batch.Version,
        StatementKey: batch.StatementKey,
        Decisions: match.choices,
        Rows: selected.map((r) => r.Candidate),
      });
      if (data.Pairs?.length) {
        match.reset(data.Pairs);
        return;
      }
      if (!data.ID) {
        const matches = data.Rows.filter((r) => r.Status === "review");
        if (matches.length) {
          setBatch({
            ...batch,
            Rows: applyReviewMatches(batch.Rows, matches),
          });
          setError(
            "重複の可能性があります。該当する行を外すか、別の取引か確認してください。",
          );
        } else setError("反映する変更はありません。");
        return;
      }
      setReview(data);
    });
  }
  function confirm() {
    return run(async () => {
      if (!review) return;
      const token = pending ?? {
        ID: review.ID,
        Version: review.Version,
        OperationID: crypto.randomUUID(),
      };
      setPending(token);
      try {
        const saved = await post<FactResult>("facts/confirm", token);
        const selection = report && batch
          ? `全${batch.Rows.length}件のうち、今回選んだのは${selected.length}件です。`
          : undefined;
        setDone({ ...saved, selection });
        setReview(undefined);
        match.reset();
        setBatch(undefined);
        setPending(undefined);
      } catch (e) {
        if (e instanceof Error && ["409", "422"].includes(e.message)) {
          setPending(undefined);
          setReview(undefined);
          match.reset();
          setBatch(undefined);
        }
        throw e;
      }
    });
  }
  if (stale)
    return (
      <main className="intake">
        <p role="alert">{error}</p>
        <button onClick={() => close(true)}>最新の家計で相談する</button>
      </main>
    );
  if (showMatches)
    return (
      <MatchHistory
        close={(saved) => (saved ? close(true) : setShowMatches(false))}
      />
    );
  if (monthly)
    return (
      <Monthly
        close={(changed) => (changed ? close(true) : setMonthly(false))}
      />
    );
  if (basis)
    return (
      <Basis
        ai={ai}
        refreshConnection={refreshConnection}
        close={(saved) => (saved ? close(true) : setBasis(false))}
      />
    );
  if (correction)
    return <ScheduleEditor direct={correction} close={changed => {
      setCorrection(undefined);
      if (changed) {
        setExtracted(undefined);
        setTargets({});
        setCorrected(true);
        setText(lines.filter((_, i) => i !== correction.sourceLine - 1).join("\n"));
      }
    }} />;
  if (schedule)
    return (
      <ScheduleEditor
        ai={ai}
        refreshConnection={refreshConnection}
        invoice={invoice}
        close={(changed) => {
          setInvoice(undefined);
          if (changed) close(true);
          else setSchedule(false);
        }}
      />
    );
  return (
    <main className="intake">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>入出金の取り込み</h1>
        </div>
        <button
          disabled={busy || !!pending}
          onClick={() =>
            run(async () => {
              await discard();
              close(!!done || corrected);
            })
          }
        >
          {pendingTarget ? origin + "に戻る" : fromFunding ? (done ? "資金繰りに戻る" : "試算に戻る") : KAVALAN_DEMO ? "相談に戻る" : "ホームに戻る"}
        </button>
      </header>
      <div className="context">
        {done?.Current.Forecast.Periods[0]?.Start ?? start} 〜{" "}
        {done?.Current.Forecast.Periods.at(-1)?.End ?? end}　・　{KAVALAN_DEMO ? "架空データ専用" : "本人用の記録"}
      </div>
      <section
        key={
          review?.ID ||
          done?.Version ||
          (match.active ? "pairs" : batch ? "rows" : "choose")
        }
      >
        {report && !batch?.Manual && (
          <article role="status">
            <h2>
              {
                { smbc: "三井住友銀行", myjcb: "MyJCB", amex: "アメックス" }[
                  report.Service
                ]
              }
              の取得結果
            </h2>
            <p>
              {calendarRange(report.From, report.Through)}
              <br />
              起動　{new Date(report.Started).toLocaleString("ja-JP", {timeZone: "Asia/Tokyo"})}（日本時間）
              {report.Saved && (
                <><br />保存　{new Date(report.Saved).toLocaleString("ja-JP", {timeZone: "Asia/Tokyo"})}（日本時間）</>
              )}
              <br />
              終了　{new Date(report.Finished).toLocaleString("ja-JP", {timeZone: "Asia/Tokyo"})}（日本時間）
            </p>
            {batch && !done && <PreviousImport {...batch} />}
            <p>
              {outcomes[report.Outcome]}
              <br />
              {report.Outcome !== "saved"
                ? "未取得のため明細は反映していません。この期間に支出があったかは確認できません。"
                : done
                  ? done.selection
                  : pending
                    ? "受け渡し済み・反映結果を確認中"
                    : batch
                      ? "受け渡し済み・本人の確認待ち（未反映）"
                      : "受け渡し済み・確認を中止（未反映）"}
            </p>
          </article>
        )}
        {match.view(busy || !!review)}
        {done ? (
          <article>
            <h2>取り込み完了</h2>
            <p>{done.Count}件を反映しました。</p>
            <SavedForecast current={done.Current} />
            <button className="primary" onClick={() => close(true)}>
              {pendingTarget ? origin + "で確認する" : KAVALAN_DEMO ? "予算を相談する" : "ホームに戻る"}
            </button>
          </article>
        ) : pendingTarget && !batch ? (
          <p role="status">{busy ? "予定を確認しています…" : origin + "に戻って予定を確認してください。"}</p>
        ) : !batch ? (
          <>
            <article className="manual">
              <h2>予定の追加・変更</h2>
              <button disabled={busy} onClick={openPending}>
                未確認の予定を更新
              </button>
              <button disabled={busy} onClick={() => setBasis(true)}>
                基準残高を更新
              </button>
              <button disabled={busy} onClick={() => setShowMatches(true)}>
                照合結果を見直す
              </button>
              <button disabled={busy} onClick={() => setMonthly(true)}>
                月額支出を探す
              </button>
              <button disabled={busy} onClick={() => setSchedule(true)}>
                繰り返し・カード請求を管理
              </button>
              <p>
                架空の予定を1行に1件、最大10件まで入力できます。空行は読み飛ばします。年を省略すると、予測期間内で日付が一つに決まる場合だけ年を補います。
              </p>
              {KAVALAN_DEMO && [
                "4月3日に交通費を2400円支払い",
                "4月5日に副業で8000円入金",
                "固定費を4月2日に変更",
                "固定費を翌月10日に変更",
                "4月15日の給与は4月16日に82000円入金で確定",
                "4月15日の給与は額面10万円、手取り82000円",
                "4月3日にStudio 365を900円支払い",
              ].map((q) => (
                <button key={q} disabled={busy} onClick={() => suggest(q)}>
                  {q}
                </button>
              ))}
              {corrected && <p role="status">継続入金を1回分更新しました。ほかの行は未反映です。</p>}
              <textarea
                aria-label="予定の説明"
                rows={4}
                maxLength={1500}
                disabled={busy}
                placeholder="予定を入力"
                value={text}
                onChange={(e) => {
                  setText(e.target.value);
                  setExtracted(undefined);
                  setError("");
                }}
              />
              <button
                className="primary"
                disabled={!text.trim() || busy}
                onClick={() => suggest(text)}
              >
                入力候補を作る
              </button>
              <small>{KAVALAN_DEMO ? "デモサーバーで入力例と同じ書き方を読み取ります。" : "入力内容を本人用サーバーで読み取ります。"}給与や賞与は実際に入る手取り額を入力してください。額面からの換算は行いません。</small>
              {ai && (
                <>
                  <p>
                    自由な書き方で入力する場合は、下のボタンから入力欄の文章をOpenAIに送信します。ChatGPTの契約枠を使います。
                  </p>
                  <button
                    disabled={busy || !text.trim()}
                    onClick={() => suggest(text, true)}
                  >
                    ChatGPTで入力候補を作る
                  </button>
                </>
              )}
              {busy && <p role="status">処理しています…</p>}
              {extracted && (
                <div role="group" aria-label="変更対象">
                  <h2>読み取り結果</h2>
                  {extracted.Groups.map((g) => (
                    <div key={g.Line}>
                      <p>
                        {g.Line}行目　{lines[g.Line - 1]}
                      </p>
                      {!!g.Recurring?.length && (
                        <>
                          <p>同じ日の継続入金があります。訂正するときはこの回だけを開いてください。ほかの行は反映されません。</p>
                          {g.Recurring.map(pay => (
                            <div key={pay.Key}>
                              <small>対象日 {pay.Use} ・ 入金日 {pay.Payment}</small>
                              {pay.Amount === pay.Before ? <p>同額の見込みがあります　{yen(pay.Before)}</p> :
                                <button disabled={busy} onClick={() => setCorrection({Key: pay.Key, Version: extracted.Version, pay, sourceLine: g.Line})}>
                                  この回だけ訂正　{yen(pay.Before)} → {yen(pay.Amount)}
                                </button>}
                            </div>
                          ))}
                        </>
                      )}
                      {!g.Choices?.length ? (
                        <strong>{g.Problem} この行は除外します。</strong>
                      ) : !needsChoice(g) ? (
                        <small>候補を作成しました</small>
                      ) : (
                        <>
                          <h2>
                            {g.Recurring?.length ? "別の予定にする場合" : g.Choices.some((r) => !r.Before)
                              ? "同じ費目の予定があります。更新しますか、別の予定として追加しますか？"
                              : "どの予定を変更しますか？"}
                          </h2>
                          {g.Choices.map((r, j) => (
                            <label key={r.Candidate.Fact.ID}>
                              <input
                                type="radio"
                                name={"row" + g.Line}
                                checked={targets[g.Line] === j}
                                onChange={() =>
                                  setTargets({ ...targets, [g.Line]: j })
                                }
                              />
                              {r.Before ? (
                                <span>
                                  {r.Before.Date && r.Before.Yen === null
                                    ? "金額未定の予定に補う　" + r.Before.Date
                                    : r.Before.Date && r.Before.Confidence === "estimated" && g.Choices?.some(x => !x.Before)
                                      ? "見込みを更新　" + r.Before.Date
                                      : r.Before.Date || "日付未定の予定に補う"}
                                  {"　" +
                                    r.Before.Category +
                                    "　" +
                                    format(r.Before.Yen)}
                                  {r.Before.Date && r.Candidate.Fact.Date && r.Before.Date !== r.Candidate.Fact.Date &&
                                    " → " + r.Candidate.Fact.Date}
                                  {(!r.Before.Date || r.Before.Yen === null) &&
                                    r.BeforeEvidence?.Source &&
                                    " ・ " + r.BeforeEvidence.Source}
                                </span>
                              ) : (
                                <span>
                                  {"別の予定として追加　" +
                                    r.Candidate.Fact.Category +
                                    "　" +
                                    format(r.Candidate.Fact.Yen)}
                                </span>
                              )}
                            </label>
                          ))}
                          <label>
                            <input
                              type="radio"
                              name={"row" + g.Line}
                              checked={targets[g.Line] === -1}
                              onChange={() =>
                                setTargets({ ...targets, [g.Line]: -1 })
                              }
                            />
                            今回は除外
                          </label>
                        </>
                      )}
                    </div>
                  ))}
                  {extracted.Groups.some((g) => g.Choices?.length) && (
                    <button
                      disabled={
                        busy ||
                        extracted.Groups.some(
                          (g) =>
                            needsChoice(g) &&
                            targets[g.Line] === undefined,
                        )
                      }
                      onClick={() => openRows(extracted, targets, text)}
                    >
                      候補を確認する
                    </button>
                  )}
                </div>
              )}
            </article>
            <article>
              <h2>明細を選ぶ</h2>
              <p>
                共通CSVまたは週次の取得結果（.statement）を使います。検証中は架空のデータだけを選んでください。
              </p>
              <button
                className="primary"
                disabled={busy}
                onClick={() => input.current?.click()}
              >
                CSVファイルを選ぶ・取得結果を開く
              </button>
              <input
                type="file"
                hidden
                ref={input}
                accept=".csv,text/csv,.statement"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) read(file);
                  e.target.value = "";
                }}
              />
              {KAVALAN_DEMO && (<>
                <button disabled={busy} onClick={() => read(undefined, sample)}>
                  サンプルで試す
                </button>
                <button
                  disabled={busy}
                  onClick={() =>
                    read(
                      undefined,
                      "kind,source,id,date,yen,category,confidence,included\nbank,sample,pay,2032-04-16,82000,給与,confirmed,false",
                    )
                  }
                >
                  給与の照合を試す
                </button>
                <button
                  disabled={busy}
                  onClick={() =>
                    read(
                      undefined,
                      "kind,source,id,date,yen,category,confidence,included\nbank,sample,debit,2032-05-27,-13800,口座振替,confirmed,false",
                    )
                  }
                >
                  固定費の照合を試す
                </button>
              </>)}
            </article>
          </>
        ) : review ? (
          <article>
            <h2>反映前の確認</h2>
            <MatchedPayments
              pairs={[
                ...(review.MatchedIncome ?? []),
                ...(review.MatchedDebits ?? []),
              ]}
            />
            {review.Rows.map(({ Candidate: c, Before: b, AmountDelta, NewlyCounted, RemovalImpact, RemovalReason, RecurringIncome }) => (
              <p key={c.Fact.ID}>
                <b>{c.Fact.Category}</b>
                <br />
                {b && b.Date !== c.Fact.Date
                  ? (b.Date || "日付未確認") + " → "
                  : ""}
                {c.Fact.Date || "日付未確認"}
                <br />
                {b && b.Yen !== c.Fact.Yen ? format(b.Yen) + " → " : ""}
                {format(c.Fact.Yen)}
                {" ・ 確度 " +
                  (b && b.Confidence !== c.Fact.Confidence
                    ? confidence(b) + " → "
                    : "") +
                  confidence(c.Fact)}
                {!!RecurringIncome?.length && (
                  <><br />同日の継続入金とは別に計上します。</>
                )}
                {AmountDelta !== undefined && (
                  <>
                    <br />
                    登録額の差 {AmountDelta > 0 ? "+" : ""}
                    {yen(AmountDelta)}
                  </>
                )}
                {NewlyCounted !== undefined && (
                  <>
                    <br />
                    <strong>残高に新たに含める額 {NewlyCounted > 0 ? "+" : ""}{yen(NewlyCounted)}</strong>
                  </>
                )}
                {RemovalImpact !== undefined && (
                  <>
                    <br />
                    <strong>この予定を外した場合の残高の増減 {RemovalImpact > 0 ? "+" : ""}{yen(RemovalImpact)}</strong>
                    <br />
                    計算対象外 ・ {RemovalReason}
                  </>
                )}
                {c.BasisChoice === "pending" && !c.Evidence.Included && (
                  <small>（これから反映）</small>
                )}
                {!RemovalReason && excluded(c, start, end) && (
                  <small>（{excluded(c, start, end)}）</small>
                )}
              </p>
            ))}
            <table>
              <thead>
                <tr>
                  <th>項目</th>
                  <th>反映前</th>
                  <th>反映後</th>
                </tr>
              </thead>
              <tbody>
                {Array.from(
                  new Set([
                    ...review.Rows.flatMap((r) =>
                      batch.Manual || r.RemovalImpact !== undefined || r.NewlyCounted !== undefined
                        ? [r.Before?.Date, r.Candidate.Fact.Date]
                        : [],
                    ),
                    ...(review.MatchedDebits ?? []).map((p) => p.CSV.Date),
                    ...(review.MatchedIncome ?? []).flatMap((p) => [
                      p.Scheduled.Date,
                      p.CSV.Date,
                    ]),
                  ]),
                )
                  .filter(
                    (d): d is string =>
                      !!d &&
                      review.After.Forecast.Days.some((v) => v.Date === d),
                  )
                  .sort()
                  .map((d) => (
                    <tr key={d}>
                      <th>{date(d)}残高</th>
                      <td>{final(review.Before, d)}</td>
                      <td>{final(review.After, d)}</td>
                    </tr>
                  ))}
                <tr>
                  <th>最大不足額</th>
                  <td>
                    {yen(
                      Math.max(
                        ...review.Before.Forecast.Periods.map((p) => p.MaxGap),
                      ),
                    )}
                  </td>
                  <td>
                    {yen(
                      Math.max(
                        ...review.After.Forecast.Periods.map((p) => p.MaxGap),
                      ),
                    )}
                  </td>
                </tr>
                {review.After.Forecast.Periods.map((p) => (
                  <tr key={p.End}>
                    <th>{date(p.End)}残高</th>
                    <td>{final(review.Before, p.End)}</td>
                    <td>{final(review.After, p.End)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <FactCoverage before={review.Before} after={review.After} />
          </article>
        ) : (
          <>
            <h2>
              {batch.EditingPending
                ? "未確認の予定を更新"
                : batch.Manual
                  ? "入力候補を確認"
                  : "取り込む行を選択"}
            </h2>
            {pendingTarget && <p>{origin}で選んだ予定です。内容を確認して反映対象に選んでください。</p>}
            {expense ? (
              <p>選んだ支出案です。支払日、金額、費目、確度と根拠を確認してください。ほかの案や予算は反映しません。</p>
            ) : trialDraft?.Row.Before ? (
              <p>入金日の訂正案です。ほかの試算条件は反映しません。<br />
                {trialDraft.Row.Before.Category}　{trialDraft.Row.Before.Date} → {trialDraft.Row.Candidate.Fact.Date}
              </p>
            ) : trialDraft && <p>試算で仮置きした入金です。入金日、手取り、確度と根拠を確認してください。予算や他の予定は変わりません。</p>}
            {batch.Manual && (
              <p>
                {batch.AsOf && (
                  <>
                    残高の基準日時　{batch.AsOf}
                    <br />
                  </>
                )}
                チェックを入れると、日付・金額・確度を訂正できます。
              </p>
            )}
            <small>{expense ? "出金額はマイナスで入力してください。" : "入金は正、出金は負の金額を入力してください。"}</small>
            {batch.Rows.map(
              ({ Candidate: c, Status: status, Before, Matches, RecurringIncome }, i) => {
                const f = c.Fact,
                  locked = status === "registered" || !f.ID || busy;
                return (
                  <article key={i}>
                    {batch.SourceLines && (
                      <p>
                        {batch.Lines[i]}行目　「
                        {batch.SourceLines[batch.Lines[i] - 1]}」
                      </p>
                    )}
                    <label>
                      <input
                        type="checkbox"
                        disabled={locked}
                        checked={c.Select}
                        onChange={(e) => edit(i, { Select: e.target.checked })}
                      />
                      {batch.Manual ? "" : batch.Lines[i] + "行目　"}
                      {f.Category}
                      <strong>{labels[status]}</strong>
                    </label>
                    <small className="row-meta">
                      <span>
                        {c.Evidence.Source.replace(/^bank\//, "銀行・").replace(
                          /^card_payment\//,
                          "カード・",
                        )}
                      </span>
                      <span>{confidence(f)}</span>
                    </small>
                    <div className="payment">
                      <span>{f.Date || "日付未確認"}</span>
                      <b>{format(f.Yen)}</b>
                    </div>
                    {(!requiresChoice(c) || locked || c.BasisChoice) &&
                      excluded(c, start, end) && (
                        <small>{excluded(c, start, end)}</small>
                      )}
                    {Before && status === "updated" && (
                      <p>
                        登録内容　{Before.Date || "日付未確認"} ・ {format(Before.Yen)} ・ {confidence(Before)}
                      </p>
                    )}
                    {!f.ID ? (
                      <p>取引IDがないため、元のファイルを確認してください。</p>
                    ) : (
                      RecurringIncome?.length ? (
                        <>
                          {RecurringIncome.map((entry, j) => (
                            <p key={j}>
                              同日の継続入金　{yen(entry.Yen)}
                              {entry.Included && " ・ 残高反映済み"}
                              {entry.Linked && " ・ 銀行照合済み"}
                              <br />入力額との差（入力額 − 継続額）　{entry.Delta > 0 ? "+" : ""}{yen(entry.Delta)}
                            </p>
                          ))}
                          <p>同じ入金ならこの行を外してください。継続額の訂正は継続予定から行えます。</p>
                          {(Matches?.length ?? 0) > RecurringIncome.length && <p>ほかにも同日同額の記録があります。</p>}
                        </>
                      ) : !!Matches?.length && (
                        <p>
                          {expense ? "同日同額の出金があります。別の取引か確認してください。" : trialDraft ? "同日同額の入金候補があります。別の入金か確認してください。" : "同日同額の候補です。カード請求と口座引落が同じ支払いなら片方だけを選んでください。"}
                        </p>
                      )
                    )}
                    {c.Select && (
                      <fieldset disabled={locked}>
                        {(batch.EditingPending || trialDraft) &&
                          f.Date === start &&
                          f.Confidence === "confirmed" && (
                            <label>
                              <input
                                type="checkbox"
                                checked={c.Evidence.Included}
                                onChange={(e) =>
                                  edit(i, {
                                    Evidence: {
                                      ...c.Evidence,
                                      Included: e.target.checked,
                                    },
                                  })
                                }
                              />
                              基準残高に反映済み
                            </label>
                          )}
                        {(batch.EditingPending || trialDraft) && (
                          <label>
                            根拠
                            <input
                              value={c.Evidence.Source}
                              onChange={(e) =>
                                edit(i, {
                                  Evidence: {
                                    ...c.Evidence,
                                    Source: e.target.value,
                                  },
                                })
                              }
                            />
                          </label>
                        )}
                        {requiresChoice(c) && (
                          <label>
                            基準日時 {batch.AsOf} の残高
                            <select
                              aria-label={
                                batch.Lines[i] + "行目の基準残高への反映"
                              }
                              value={c.BasisChoice ?? ""}
                              onChange={(e) =>
                                edit(i, {
                                  BasisChoice: e.target.value,
                                  Evidence: {
                                    ...c.Evidence,
                                    Included: e.target.value === "included",
                                  },
                                })
                              }
                            >
                              <option value="">反映状況を選択</option>
                              <option value="included">残高に含む</option>
                              <option value="pending">これから反映</option>
                            </select>
                          </label>
                        )}
                        <label>
                          費目
                          <input
                            value={f.Category}
                            onChange={(e) =>
                              edit(i, {}, { Category: e.target.value })
                            }
                          />
                        </label>
                        <label>
                          日付
                          <input
                            type="date"
                            value={f.Date}
                            onChange={(e) =>
                              edit(i, {}, { Date: e.target.value })
                            }
                          />
                        </label>
                        <label>
                          金額（円）
                          <input
                            type="number"
                            value={f.Yen ?? ""}
                            onChange={(e) =>
                              edit(
                                i,
                                {},
                                {
                                  Yen:
                                    e.target.value === ""
                                      ? null
                                      : Number(e.target.value),
                                },
                              )
                            }
                          />
                        </label>
                        <label>
                          確度
                          <select
                            value={f.Confidence}
                            onChange={(e) =>
                              edit(i, {}, { Confidence: e.target.value })
                            }
                          >
                            <option value="confirmed">確定</option>
                            <option value="estimated">見込み</option>
                            <option value="unknown">未確認</option>
                          </select>
                        </label>
                        {!!Matches?.length && (
                          <label>
                            <input
                              type="checkbox"
                              checked={c.Distinct}
                              onChange={(e) =>
                                edit(i, { Distinct: e.target.checked })
                              }
                            />
                            別の取引と確認しました
                          </label>
                        )}
                      </fieldset>
                    )}
                  </article>
                );
              },
            )}
          </>
        )}
      </section>
      <footer>
        {duplicate && (
          <p role="alert">同じ予定への変更は1件だけ選んでください。</p>
        )}
        {error && <p role="alert">{pending ? pendingNotice : error}</p>}
        {review ? (
          <>
            <button className="primary" disabled={busy} onClick={confirm}>
              {pending ? "反映結果を確認" : expense ? "出金予定を反映" : trialDraft ? "入金予定を反映" : "選択した明細を反映"}
            </button>
            <button disabled={busy || !!pending} onClick={() => run(discard)}>
              訂正する
            </button>
          </>
        ) : (
          batch && (
            <>
              <button
                disabled={
                  busy || match.incomplete || invalid || !selected.length
                }
                className="primary"
                onClick={preview}
              >
                {selected.length}件の反映結果を確認
              </button>
              <button
                disabled={busy}
                onClick={() => {
                  if (trialDraft || pendingTarget) return close(false);
                  match.reset();
                  setBatch(undefined);
                  setError("");
                }}
              >
                {pendingTarget ? origin + "に戻る" : trialDraft ? (fromFunding ? "候補を破棄して試算に戻る" : "候補を破棄して相談に戻る") : batch.EditingPending
                  ? "入力に戻る"
                  : batch.Manual
                    ? "説明を直す"
                    : "ファイルを選び直す"}
              </button>
            </>
          )
        )}
      </footer>
    </main>
  );
}
