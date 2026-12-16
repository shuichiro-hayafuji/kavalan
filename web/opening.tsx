import { apiFetch } from "./transport";
import { useEffect, useState, type ReactNode } from "react";
import { calendarRange, post, yen } from "./api";

type Status = { Ready: boolean; Persistent: boolean };
type Review = Status & {
  ReviewID: string;
  Start: string;
  End: string;
  Balance: { AsOf: string; Yen: number; Source: string };
};

export function Opening({ children, owner = false }: { children: ReactNode; owner?: boolean }) {
  const [status, setStatus] = useState<Status>();
  const [time, setTime] = useState("");
  const [amount, setAmount] = useState("");
  const [source, setSource] = useState("");
  const [review, setReview] = useState<Review>();
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");
  const [uncertain, setUncertain] = useState(false);
  async function load() {
    setBusy(true);
    setError("");
    try {
      const r = await apiFetch("/v1/setup", { cache: "no-store" });
      if (!r.ok) throw new Error();
      const next: Status = await r.json();
      if (owner && next.Persistent !== true) throw new Error();
      setStatus(next);
      setUncertain(false);
      setReview(undefined);
    } catch {
      setError(owner ? "記録を開けません。接続先と保存設定を確認してください。" : "開始状態を取得できません。Macのデモに接続してください。");
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => { void load(); }, []);
  if (status?.Ready) return <>{children}</>;
  async function submit() {
    setError("");
    if (!review && (!/^-?[0-9]{1,12}$/.test(amount) || !source.trim() || time.length !== 16)) {
      setError("確認日時、残高（整数で12桁以内）、取得元を入力してください。");
      return;
    }
    setBusy(true);
    try {
      if (review) {
        const next = await post<Status>("setup", { ReviewID: review.ReviewID });
        if (!next.Ready || (owner && next.Persistent !== true)) throw new Error();
        setStatus(next);
      } else {
        setReview(await post<Review>("setup", {
          Balance: { AsOf: time + ":00+09:00", Yen: Number(amount), Source: source.trim() },
        }));
      }
    } catch {
      setUncertain(true);
      setError(review ? "登録結果を確認してください。別の画面で更新された可能性があります。"
        : "入力内容と接続を確認してください。");
    } finally {
      setBusy(false);
    }
  }
  return <main className="opening">
    <header><div><small>KAVALAN{!owner && "　/　DEMO"}</small><h1>基準残高から始める</h1></div></header>
    <section>
      {status && <>
        {owner ? <p>登録内容を確認して確定すると、同じアカウントの端末で残高を共有できます。</p> : <p>架空のデータ専用です。{status.Persistent ? "確定後はMacに保存します。" : "サーバーを停止すると記録は消えます。"}</p>}
        {review ? <>
          <div className="opening-summary">
            <small>{review.Balance.AsOf.slice(0, 16).replace("T", " ")}（日本時間）</small>
            <strong>{yen(review.Balance.Yen)}</strong>
            <p>取得元　{review.Balance.Source}</p>
          </div>
          <h2>予測期間</h2>
          <p>{calendarRange(review.Start, review.End)}</p>
          <p>毎月15日を区切りに当期を含む6期間を表示します。入出金予定と予算はまだ含みません。</p>
        </> : <>
          <label>確認日時（日本時間）<input type="datetime-local" disabled={busy} value={time} onChange={e => setTime(e.target.value)} /></label>
          <label>残高（円）<input type="text" disabled={busy} maxLength={13} placeholder="0" value={amount} onChange={e => setAmount(e.target.value)} /></label>
          <label>取得元<input disabled={busy} maxLength={60} placeholder="例　見本の残高明細" value={source} onChange={e => setSource(e.target.value)} /></label>
        </>}
      </>}
      {error && <p role="alert">{error}</p>}
      {(!status || uncertain) ? <button disabled={busy} onClick={load}>{busy ? "確認中…" : "開始状態を確認"}</button> : <>
        <button className="primary" disabled={busy} onClick={submit}>{review ? "この残高で始める" : "登録内容を確認"}</button>
        {review && <button disabled={busy} onClick={() => setReview(undefined)}>訂正する</button>}
      </>}
    </section>
  </main>;
}
