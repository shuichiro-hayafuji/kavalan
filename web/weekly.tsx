import { type MealCoverage, intake, MealDetails } from "./meal-coverage";
import { WeekChoice, type Handoff } from "./weekchoice";
import { useState, useEffect } from "react";
import { post, yen, date } from "./api";
import "./weekly.css";

type Area = "plans" | "budget" | "meals" | "weight";
type Week = {
  Start: string;
  End: string;
  Revision: number;
  Reflection: string;
  Planned: number;
  Missed: number;
  Count: number;
  Spent: number;
  Covered: boolean;
  MealDays: number;
  KnownDays: number;
  CompleteDays: number;
  Kcal: number;
  Weights: number;
  Average: number;
  Plans?: {
    Title: string;
    Date: string;
    Start: number;
    End: number;
    Missed: boolean;
  }[];
  Budgets?: {
    Category: string;
    Start: string;
    End: string;
    Remaining: number;
    WeekSpent: number;
  }[];
  Uses?: { Date: string; Category: string; Label: string; Amount: number }[];
  Meals?: (MealCoverage & { Date: string })[];
  Measurements?: { Date: string; Grams: number }[];
};
const clock = (n: number) =>
  String(Math.floor(n / 60)).padStart(2, "0") +
  ":" +
  String(n % 60).padStart(2, "0");
const kg = (n: number) => n / 1000 + " kg";
function details(w: Week, area: Area) {
  switch (area) {
    case "plans":
      return (
        <>
          {w.Plans?.map((p, i) => (
            <p key={i}>
              {date(p.Date)}　{clock(p.Start)}〜{clock(p.End)}　{p.Title} ・{" "}
              {p.Missed ? "未実施の申告あり" : "実施状況は未入力"}
            </p>
          )) || "KAVALANに記録した計画はありません。"}
        </>
      );
    case "budget":
      return (
        <>
          <small>
            利用日で集計。予算残は各期間の現在の残りです。カード引き落としは加算しません。
          </small>
          {w.Budgets?.map((b, i) => (
            <div key={i}>
              <strong>
                {b.Category}　{date(b.Start)}〜{date(b.End)}
              </strong>
              <p>
                {b.WeekSpent
                  ? "週の購入記録 " + yen(b.WeekSpent)
                  : "週の購入記録なし"}{" "}
                ／ 期間の残り {yen(b.Remaining)}
              </p>
            </div>
          )) || "該当する予算がありません。"}
          {w.Uses?.map((v, i) => (
            <p key={i}>
              {date(v.Date)}　{v.Category} ・ {v.Label}　{yen(v.Amount)}
            </p>
          ))}
        </>
      );
    case "meals":
      return (
        <>
          <small>＊は記録した分のみ</small>
          {w.Meals?.map((m) => (
            <details key={m.Date}>
              <summary>
                {date(m.Date)}　{intake(m)}
              </summary>
              <MealDetails day={m} />
            </details>
          ))}
        </>
      );
    case "weight":
      return (
        <>
          {w.Measurements?.map((m) => (
            <p key={m.Date}>
              {date(m.Date)}　{m.Grams ? kg(m.Grams) : "未測定"}
            </p>
          ))}
        </>
      );
  }
}

export function Weekly({
  open,
  initial,
  close,
}: {
  open?: (v: Handoff) => void;
  initial: string;
  close: () => void;
}) {
  const [nextWeek, toggle] = useState(false);
  const [day, setDay] = useState(initial);
  const [w, setWeek] = useState<Week>();
  const [area, setArea] = useState<Area | "">("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [retry, setRetry] = useState("");
  const dirty = !!w && note !== w.Reflection;
  async function load(target: string, detail: Area | "", save = false) {
    setBusy(true);
    setMessage("");
    try {
      const id = save ? retry || crypto.randomUUID() : "";
      if (save) setRetry(id);
      const v = await post<Week>(save ? "week/reflection" : "week/review", {
        Date: target,
        Detail: detail,
        ...(save
          ? { Revision: w?.Revision, Reflection: note, OperationID: id }
          : {}),
      });
      if (!save && dirty && v.Revision !== w?.Revision) {
        setMessage(
          "記録が更新されました。入力を控えてから再読み込みしてください。",
        );
        return;
      }
      if (target !== day) toggle(false);
      setWeek(v);
      setArea(detail);
      setDay(target);
      if (!dirty || save) setNote(v.Reflection);
      if (save) {
        setMessage("振り返りを保存しました。");
        setRetry("");
      }
    } catch (e) {
      setMessage(
        e instanceof Error && e.message === "409"
          ? "記録が更新されました。入力を控えてから再読み込みしてください。"
          : save && e instanceof Error && e.message === "503"
            ? "保存結果を確認できません。入力したメモはこの画面に残っています。復旧後に同じ内容で再試行してください。"
            : "通信できませんでした。再試行してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    load(initial, "");
  }, []);
  const move = (delta: number) => {
    const d = new Date(day + "T00:00:00Z");
    d.setUTCDate(d.getUTCDate() + delta);
    load(d.toISOString().slice(0, 10), "");
  };
  const rows: [Area, string, string][] = w
    ? [
        [
          "plans",
          "予定",
          w.Planned
            ? "確定" +
              w.Planned +
              "件。未実施の申告" +
              w.Missed +
              "件、実施状況の未入力" +
              (w.Planned - w.Missed) +
              "件。"
            : "KAVALANに記録した計画はありません。",
        ],
        [
          "budget",
          "家計",
          (w.Count
            ? "購入記録" + w.Count + "件、計" + yen(w.Spent) + "。"
            : "購入記録はありません。") +
            (!w.Covered ? "家計の対象期間外を含みます。" : ""),
        ],
        [
          "meals",
          "食事",
          w.MealDays
            ? "記録" +
              w.MealDays +
              "日。" +
              (w.KnownDays
                ? "判明分は計" + w.Kcal + " kcal。"
                : "熱量は不明です。") +
              "朝・昼・夜が記録済みで熱量不明の品がない日は" +
              w.CompleteDays +
              "日。"
            : "食事の記録はありません。",
        ],
        [
          "weight",
          "体重",
          w.Weights
            ? "測定" + w.Weights + "日、平均" + kg(w.Average) + "。"
            : "測定記録はありません。",
        ],
      ]
    : [];
  return (
    <main className="weekly">
      <header>
        <div>
          <small>KAVALAN　/　WEEK</small>
          <h1>週の振り返り</h1>
        </div>
        <button disabled={busy || dirty} onClick={close}>
          予算相談へ
        </button>
      </header>
      <div className="context">
        <button disabled={busy || dirty} onClick={() => move(-7)}>
          前の週
        </button>
        <strong>{w && w.Start + " 〜 " + w.End}</strong>
        <button disabled={busy || dirty} onClick={() => move(7)}>
          次の週
        </button>
      </div>
      <section>
        {!KAVALAN_DEMO && <p>外部カレンダーは未接続です。ここではKAVALANで確定した計画だけを表示します。</p>}
        {w && (
          <button disabled={busy || dirty} onClick={() => toggle(!nextWeek)}>
            {nextWeek ? "翌週案を閉じる" : "翌週を考える"}
          </button>
        )}
        {w && nextWeek && <WeekChoice key={w.End} end={w.End} open={open} lock={setBusy} />}
        {!nextWeek &&
          rows.map(([key, label, text]) => (
            <article key={key}>
              <button
                aria-expanded={area === key}
                disabled={busy}
                onClick={() => load(day, area === key ? "" : key)}
              >
                <h2>{label}</h2>
                <span>{area === key ? "閉じる" : "内訳を見る"}</span>
              </button>
              <p>{text}</p>
              {area === key && w && (
                <div className="weekly-detail">{details(w, key)}</div>
              )}
            </article>
          ))}
        {w && !nextWeek && (
          <>
            <label>
              今週のメモ
              <textarea
                maxLength={1000}
                value={note}
                disabled={busy}
                onChange={(e) => {
                  setNote(e.target.value);
                  setRetry("");
                  setMessage("");
                }}
                placeholder="続けたいこと、次に変えたいことなど"
              />
            </label>
            <small>
              メモはこの週の記録に残ります。今後の方針には自動で反映しません。
            </small>
            <button
              disabled={!dirty || busy}
              onClick={() => load(day, area, true)}
            >
              振り返りを保存
            </button>
            {dirty && (
              <button
                disabled={busy}
                onClick={() => {
                  setNote(w.Reflection);
                  setRetry("");
                  setMessage("");
                }}
              >
                編集を取り消す
              </button>
            )}
          </>
        )}
        <p role="status">{busy ? "処理中…" : message}</p>
        {!busy && !dirty && (
          <button onClick={() => load(day, area)}>再読み込み</button>
        )}
      </section>
    </main>
  );
}
