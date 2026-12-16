import { useState } from "react";
import { post, date, yen, calendarRange } from "./api";

export type PolicyWindow = {
  Category: string;
  Start: string;
  End: string;
  Pause: boolean;
  Text: string;
};
type Target = { ID: string; Category: string; Start: string; End: string };
export function PolicyEditor({
  target,
  version,
  initial,
  common,
  windows,
  min,
  max,
  close,
}: {
  target: Target;
  version: string;
  initial: string;
  common: string;
  windows: PolicyWindow[];
  min: string;
  max: string;
  close: (saved: boolean) => void;
}) {
  const [text, setText] = useState(initial);
  const [scope, setScope] = useState("");
  const [start, setStart] = useState(target.Start < min ? min : target.Start);
  const [end, setEnd] = useState(target.End > max ? max : target.End);
  const [pause, setPause] = useState(false);
  const limited = scope === "window";
  const relevant = windows.filter(
    (w) =>
      w.Category === target.Category &&
      w.Start <= target.End &&
      w.End >= target.Start,
  );
  const [current, setCurrent] = useState<PolicyWindow>();
  const original = limited
    ? (current?.Text ?? "")
    : scope === "default"
      ? common
      : initial;
  const invalid =
    limited &&
    (!start ||
      !end ||
      start > end ||
      start < min ||
      end > max ||
      start > target.End ||
      end < target.Start ||
      windows.some(
        (w) =>
          w.Category === target.Category &&
          w !== current &&
          w.Start <= end &&
          w.End >= start,
      ));
  function choose(mode: string, w?: PolicyWindow) {
    setCurrent(w);
    setScope(mode);
    setPause(!!w?.Pause);
    setError("");
    setStart(w?.Start ?? (target.Start < min ? min : target.Start));
    setEnd(w?.End ?? (target.End > max ? max : target.End));
    setText(
      mode === "window"
        ? (w?.Text ?? "")
        : mode === "default"
          ? common
          : initial,
    );
  }
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [pending, setPending] = useState<{
    ID: string;
    Version: string;
    OperationID: string;
  }>();
  async function save() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      let token = pending;
      if (!token) {
        const r = await post<{
          ID: string;
          Version: string;
          AfterPolicy: string;
        }>("facts/review", {
          Version: version,
          Policy: {
            BudgetID: target.ID,
            Text: pause ? "" : text.trim(),
            Scope: scope,
            ...(limited ? { Start: start, End: end, Pause: pause } : {}),
          },
        });
        if (
          !r.ID ||
          r.AfterPolicy !== (pause ? "方針を休止" : text.trim()) ||
          r.Version !== version
        )
          throw Error("409");
        token = {
          ID: r.ID,
          Version: version,
          OperationID: crypto.randomUUID(),
        };
        setPending(token);
      }
      await post("facts/confirm", token);
      close(true);
    } catch (e) {
      const conflict = e instanceof Error && ["409", "422"].includes(e.message);
      if (conflict) setPending(undefined);
      setError(
        conflict
          ? "データを確認できません。画面を開き直してください。"
          : "通信に失敗しました。再試行してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="intake">
      <header>
        <h1>支出方針を編集</h1>
        <button disabled={busy || !!pending} onClick={() => close(false)}>
          戻る
        </button>
      </header>
      <div className="context">
        {date(target.Start)}〜{date(target.End)}　・　{target.Category}
      </div>
      <section>
        <article className="manual">
          <h2>{target.Category}の方針</h2>
          <p>
            日付指定、この予算期間、全期間共通の順で優先します。休止が終わると元の方針に戻ります。
          </p>
          <fieldset disabled={busy || !!pending}>
            <label>
              適用範囲
              <select value={scope} onChange={(e) => choose(e.target.value)}>
                <option value="">この予算期間</option>
                <option value="default">全期間共通</option>
                <option value="window">日付を指定</option>
              </select>
            </label>
            {relevant.map((w) => (
              <button key={w.Start} onClick={() => choose("window", w)}>
                {w.Start}〜{w.End}　{w.Pause ? "休止" : w.Text}を編集
              </button>
            ))}
            {limited && (
              <>
                {current && (
                  <button onClick={() => choose("window")}>
                    別の期間を追加
                  </button>
                )}
                <label>
                  開始日
                  <input
                    type="date"
                    disabled={!!current}
                    min={min}
                    max={max}
                    value={start}
                    onChange={(e) => {
                      setStart(e.target.value);
                    }}
                  />
                </label>
                <label>
                  終了日
                  <input
                    type="date"
                    disabled={!!current}
                    min={min}
                    max={max}
                    value={end}
                    onChange={(e) => {
                      setEnd(e.target.value);
                    }}
                  />
                </label>
                {invalid && (
                  <p role="alert">
                    選んだ予算期間と重なる日付を指定してください。登録済みの期間は一覧から編集できます。
                  </p>
                )}
                <label>
                  <input
                    type="checkbox"
                    checked={pause}
                    onChange={(e) => setPause(e.target.checked)}
                  />
                  この間は方針を休止
                </label>
              </>
            )}
          </fieldset>
          <p>
            現在の設定　
            {limited && current?.Pause ? "休止" : original || "未設定"}
          </p>
          <label>
            新しい方針
            <textarea
              maxLength={500}
              rows={5}
              disabled={busy || !!pending || pause}
              value={pause ? "" : text}
              placeholder="例　外食は控える"
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <p>
            保存すると新しい相談に適用します。空欄で保存すると解除されます。
          </p>
          <small>
            {KAVALAN_DEMO ? "架空データ専用です。デモでは「外食は控える」などの表現を、質問の中の使い道と照合します。" : "本人用の記録に支出方針を保存します。検証中は架空の内容だけを入力してください。"}
          </small>
        </article>
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        <button
          className="primary"
          disabled={
            busy ||
            invalid ||
            (pause
              ? !!current?.Pause
              : !(limited && current?.Pause) && text.trim() === original)
          }
          onClick={save}
        >
          {pending
            ? "保存結果を確認"
            : pause
              ? "休止を保存"
              : text.trim()
                ? "この方針を保存"
                : "方針を解除"}
        </button>
      </footer>
    </main>
  );
}

export type Advice = {
  DailyBeforeUse: number;
  PriorGap: number;
  Category: string;
  Use: string;
  Payment: string;
  Amount: number;
  Remaining: number;
  After: number;
  Policy: string;
  PolicyScope?: string;
  FirstGap: string;
  Gap: number;
  BeforePaymentBalance: number;
  PaymentBalance: number;
  DebitFirstGap: number;
  Later: null | {
    PriorGap: number;
    Date: string;
    SalaryDate: string;
    Confidence: string;
    Policy: string;
    PolicyScope?: string;
    Remaining: number;
    PaymentBalance: number;
  };
};
export function ShoppingCard({ a }: { a: Advice }) {
  const later = a.Later;
  return (
    <article>
      <h2>
        {date(a.Use)}　{a.Category}から{yen(a.Amount)}
      </h2>
      {a.DailyBeforeUse > 0 && (
        <p>
          購入前日までの日割り分{yen(a.DailyBeforeUse)}
          を確保した場合の予算残です。
        </p>
      )}
      {(a.PolicyScope || a.Policy) && (
        <p>
          {a.PolicyScope ?? "方針"}　{a.Policy}
        </p>
      )}
      <table>
        <thead>
          <tr>
            <th>項目</th>
            <th>購入前</th>
            <th>購入後</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <th>予算残</th>
            <td>{yen(a.Remaining)}</td>
            <td>{yen(a.After)}</td>
          </tr>
          <tr>
            <th>{date(a.Payment)}残高</th>
            <td>{yen(a.BeforePaymentBalance)}</td>
            <td>{yen(a.PaymentBalance)}</td>
          </tr>
        </tbody>
      </table>
      {a.PriorGap > 0 && (
        <p>購入日より前に最大{yen(a.PriorGap)}の不足が見込まれます。</p>
      )}
      {a.FirstGap && (
        <p>
          購入日以降の最初の不足　{date(a.FirstGap)}に{yen(a.Gap)}
        </p>
      )}
      {a.DebitFirstGap > 0 && (
        <p>引落が入金より先なら、一時的に{yen(a.DebitFirstGap)}不足します。</p>
      )}
      {later && (
        <p>
          {date(later.SalaryDate)}の給与（
          {later.Confidence === "confirmed" ? "確定" : "見込み"}）が入った場合、
          {date(later.Date)}に買うと予算残は{yen(later.Remaining)}、当日の残高は
          {yen(later.PaymentBalance)}です。
          {later.PriorGap > 0 &&
            "購入を延期しても、それまでに最大" +
              yen(later.PriorGap) +
              "の不足が残ります。"}
          {later.PolicyScope}　{later.Policy}
        </p>
      )}
      <small>予算込みの試算です。購入は登録されません。</small>
    </article>
  );
}

type Totals = { Limit: number; Spent: number; Remaining: number };
type PeriodBudget = Totals & {
  Start: string;
  End: string;
  Policies: { Start: string; End: string; Pause: boolean; Text?: string }[];
};
export type BudgetPair = {
  Category: string;
  Current: PeriodBudget | null;
  Next: PeriodBudget | null;
  Delta: Totals | null;
  Missing: string;
};
export function BudgetPairCard({ pair }: { pair: BudgetPair }) {
  const periods = [pair.Current, pair.Next];
  const rows = [
    ["予算", "Limit"],
    ["実績", "Spent"],
    ["予算残", "Remaining"],
  ] as const;
  return (
    <article>
      <h2>{pair.Category}の予算比較</h2>
      {pair.Missing && <p>{pair.Missing}</p>}
      {pair.Current && (
        <>
          <div style={{ overflowX: "auto" }}>
            <table style={{ whiteSpace: "nowrap" }}>
              <thead>
                <tr>
                  <th>項目</th>
                  <th>今月</th>
                  <th>翌月</th>
                  <th>差額</th>
                </tr>
              </thead>
              <tbody>
                {rows.map(([label, key]) => (
                  <tr key={key}>
                    <th scope="row">{label}</th>
                    {periods.map((p, i) => (
                      <td key={i}>{p ? yen(p[key]) : "—"}</td>
                    ))}
                    <td>
                      {pair.Delta
                        ? (pair.Delta[key] > 0 ? "+" : "") +
                          yen(pair.Delta[key])
                        : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <small>
            差額は翌月から今月を引いた額です。実績は利用日で集計した記録済みの金額です。予算残は口座残高と異なります。
          </small>
          <details>
            <summary>利用期間と方針</summary>
            {periods.map(
              (p, i) =>
                p && (
                  <div key={i}>
                    <p>
                      <b>
                        {i === 0 ? "今月" : "翌月"}　
                        {calendarRange(p.Start, p.End)}
                      </b>
                    </p>
                    {p.Policies.map((w) => (
                      <p key={w.Start}>
                        {w.Start === w.End
                          ? date(w.Start)
                          : calendarRange(w.Start, w.End)}
                        　{w.Pause ? "方針を休止" : (w.Text ?? "未設定")}
                      </p>
                    ))}
                  </div>
                ),
            )}
          </details>
        </>
      )}
    </article>
  );
}
