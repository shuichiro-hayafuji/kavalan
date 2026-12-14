import { useState } from "react";
import { post, date, yen } from "./api";

type Target = { ID: string; Category: string; Start: string; End: string };
export function PolicyEditor({
  target,
  version,
  initial,
  close,
}: {
  target: Target;
  version: string;
  initial: string;
  close: (saved: boolean) => void;
}) {
  const [text, setText] = useState(initial);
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
          Policy: { BudgetID: target.ID, Text: text.trim() },
        });
        if (!r.ID || r.AfterPolicy !== text.trim() || r.Version !== version)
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
          <h2>この期間の{target.Category}</h2>
          <p>現在の方針　{initial || "未設定"}</p>
          <label>
            新しい方針
            <textarea
              maxLength={500}
              rows={5}
              disabled={busy || !!pending}
              value={text}
              placeholder="例　外食は控える"
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <p>
            保存すると新しい相談に適用します。空欄で保存すると解除されます。
          </p>
          <small>
            架空データ専用です。デモでは「外食は控える」などの表現を、質問の中の使い道と照合します。
          </small>
        </article>
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        <button
          className="primary"
          disabled={busy || text.trim() === initial}
          onClick={save}
        >
          {pending
            ? "保存結果を確認"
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
        <p>購入前日までの日割り分{yen(a.DailyBeforeUse)}を確保した場合の予算残です。</p>
      )}
      {a.Policy && <p>今期の方針　{a.Policy}</p>}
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
          {later.Policy && "その期間の方針　" + later.Policy}
        </p>
      )}
      <small>予算込みの試算です。購入は登録されません。</small>
    </article>
  );
}
