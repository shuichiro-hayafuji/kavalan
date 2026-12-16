import { useEffect, useState } from "react";
import { post } from "./api";

type Rule = {
  Title: string;
  Start: string;
  End: string;
  Mode: "medium" | "low" | "pause";
};
type Book = { Revision: number; Rules: Rule[] | null };
const names = {
  medium: "優先度を中にする",
  low: "優先度を低にする",
  pause: "休む",
};
function describe(r: Rule) {
  return (
    r.Title +
    " ・ " +
    names[r.Mode] +
    "（" +
    r.Start +
    (r.Start === r.End ? "" : " 〜 " + (r.End || "期限なし")) +
    "）"
  );
}
export function RuleSummary({ rules }: { rules?: Rule[] | null }) {
  if (!rules?.length) return null;
  return (
    <article>
      <strong>この日に適用した方針</strong>
      {rules.map((r) => (
        <p key={r.Title}>{describe(r)}</p>
      ))}
      {rules.some((r) => r.Mode === "pause") && (
        <small>休止中の活動は見送り回数に含めません。</small>
      )}
    </article>
  );
}
export type Applied = Rule[];
export function DayPreferences({
  date: initial,
  titles,
  onChange,
  lock,
}: {
  date: string;
  titles?: string[];
  onChange?: () => void;
  lock: (busy: boolean) => void;
}) {
  const [start, setStart] = useState(initial);
  const date = titles ? initial : start;
  const [book, setBook] = useState<Book>();
  const [title, setTitle] = useState("");
  const [mode, setMode] = useState<Rule["Mode"]>("medium");
  const [end, setEnd] = useState("");
  const [error, setError] = useState("");
  const [reload, setReload] = useState(0);
  useEffect(() => {
    let live = true;
    post<Book>("day/preferences", {})
      .then((b) => {
        if (live) setBook(b);
      })
      .catch(() => {
        if (live) setError("方針を取得できませんでした。");
      });
    return () => {
      live = false;
    };
  }, [reload]);
  const rules = book?.Rules ?? [];
  const active = titles ? (titles.includes(title) ? title : (titles[0] ?? "")) : title.trim();
  async function save(next: Rule[]) {
    if (!book) return;
    lock(true);
    setError("");
    try {
      setBook(
        await post<Book>("day/save-preferences", {
          Preferences: { Revision: book.Revision, Rules: next },
        }),
      );
      onChange?.();
    } catch (e) {
      onChange?.();
      setError(
        e instanceof Error && e.message === "409"
          ? "別の画面で方針が変わりました。再読み込みしてください。"
          : "方針の重複や日付を確認してください。保存結果が不明な場合は再読み込みしてください。",
      );
    } finally {
      lock(false);
    }
  }
  return (
    <details className="day-source">
      <summary>活動の優先期間・休止（{rules.length}件）</summary>
      <small>
        同じ名前の活動に適用します。期間が重なる場合は最後に追加した方針を使います。最上位は変わりません。{KAVALAN_DEMO && "デモ終了時に消えます。"}
      </small>
      {rules.map((r, i) => (
        <article key={i}>
          <p>{describe(r)}</p>
          <button onClick={() => save(rules.filter((_, j) => i !== j))}>
            この方針を解除
          </button>
        </article>
      ))}
      {(!titles || titles.length > 0) && (
        <>
          <label>
            対象の活動
            {titles ? <select value={active} onChange={(e) => setTitle(e.target.value)}>
              {titles.map((t) => (
                <option key={t}>{t}</option>
              ))}
            </select> : (
              <input value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
            )}
          </label>
          <label>
            方針
            <select
              value={mode}
              onChange={(e) => setMode(e.target.value as Rule["Mode"])}
            >
              {Object.entries(names).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          {titles ? <small>開始日　{date || "予定の日付を選んでください"}</small> : (
            <label>開始日
              <input type="date" value={date} onChange={(e) => setStart(e.target.value)} />
            </label>
          )}
          <label>
            終了日（空欄なら継続）
            <input
              type="date"
              min={date}
              value={end}
              onChange={(e) => setEnd(e.target.value)}
            />
          </label>
          <button disabled={!date} onClick={() => setEnd(date)}>当日だけ</button>
          <button
            disabled={!date}
            onClick={() => {
              const d = new Date(date + "T00:00:00Z");
              d.setUTCDate(d.getUTCDate() + ((7 - d.getUTCDay()) % 7));
              setEnd(d.toISOString().slice(0, 10));
            }}
          >
            日曜まで
          </button>
          <button onClick={() => setEnd("")}>期限なし</button>
          {!titles && active && date && (
            <p>追加する方針　{describe({ Title: active, Mode: mode, Start: date, End: end })}</p>
          )}
          <p>
            <button
              disabled={!book || !date || !active || (!!end && end < date)}
              onClick={() =>
                save([
                  ...rules,
                  { Title: active, Start: date, End: end, Mode: mode },
                ])
              }
            >
              方針を保存
            </button>
          </p>
        </>
      )}
      {error && (
        <p role="alert">
          {error}
          <button
            onClick={() => {
              setBook(undefined);
              setError("");
              setReload(reload + 1);
            }}
          >
            方針を再読み込み
          </button>
        </p>
      )}
    </details>
  );
}
