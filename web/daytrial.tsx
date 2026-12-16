import { useState } from "react";
import { post, yen } from "./api";
import { RuleSummary, type Applied } from "./daypreferences";
import type { Handoff } from "./weekchoice";

type Trial = {
  Date: string;
  ExternalCalendarRead: boolean;
  Applied: Applied | null;
  Review: { Events: { ID: string; Title: string; When: { Start: number; End: number } }[] };
  Budget: { Category: string; Exceeds: boolean; Amounts: { Remaining: number; Estimate: number; Over: number } }[] | null;
};

function clock(minutes: number) {
  return [Math.floor(minutes / 60), minutes % 60].map((n) => String(n).padStart(2, "0")).join(":");
}

export function DayTrial({ activity, close }: { activity: Handoff; close: () => void }) {
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [trial, setTrial] = useState<Trial>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const { Date, Title, Minutes, Category, Cost, Selection } = activity;
  const minutes = (value: string) => Number(value.slice(0, 2)) * 60 + Number(value.slice(3));

  async function run() {
    setBusy(true);
    setError("");
    setTrial(undefined);
    const Day = {
      Date, Free: [{ Start: minutes(start), End: minutes(end) }],
      Activities: [{ Title, Minutes, Priority: "medium" }],
    };
    try {
      const view = await post<Trial>("day/trial", { Day, Selection });
      const event = view.Review.Events[0];
      if (event.Title !== Title || view.Date !== Date) throw new Error();
      if (Cost && Category) {
        const checked = await post<Trial>("day/trial", {
          Day, Selection, Costs: [{ ID: event.ID, Category, Yen: Cost }], Details: true,
        });
        setTrial(checked);
      } else setTrial(view);
    } catch (e) {
      setError(e instanceof Error && e.message === "409"
        ? "判断履歴が変わりました。週の振り返りに戻って、最新の判断を確認してください。"
        : e instanceof Error && e.message === "412"
        ? "この日は休止中です。活動の方針を確認してください。"
        : e instanceof Error && e.message === "422"
          ? "この条件では試算できません。空き時間と対象日の予算を確認してください。"
          : "試算結果を取得できませんでした。もう一度お試しください。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="day-planner">
      <header>
        <h1>1日分の試算</h1>
        <button disabled={busy} onClick={close}>週の振り返りに戻る</button>
      </header>
      <article>
        <strong>{Date}　{Title} ・ {Minutes}分</strong>
        {!!Cost && <p>{Category} ・ 1回 {yen(Cost)}</p>}
        <p>外部カレンダーは未接続です。予定を除いた空き時間を入力してください。試算は予定や家計に登録されません。</p>
        <fieldset disabled={busy}>
          <label>空き時間の開始
            <input type="time" value={start} onChange={(e) => { setStart(e.target.value); setTrial(undefined); setError(""); }} />
          </label>
          <label>空き時間の終了
            <input type="time" value={end} onChange={(e) => { setEnd(e.target.value); setTrial(undefined); setError(""); }} />
          </label>
          <button onClick={run} disabled={!start || !end || end <= start}>この日の予定を試算</button>
        </fieldset>
      </article>
      {error && <p role="alert">{error}</p>}
      {trial && (
        <article role="status">
          <h2>試算結果（未登録）</h2>
          {trial.Review.Events.map((v) => (
            <p key={v.ID}>{clock(v.When.Start)} 〜 {clock(v.When.End)}　{v.Title}</p>
          ))}
          <RuleSummary rules={trial.Applied} />
          {trial.Budget?.map((b) => (
            <p key={b.Category}>
              {b.Category}の残り {yen(b.Amounts.Remaining)}。今回の見込み {yen(b.Amounts.Estimate)}。
              {b.Exceeds ? yen(b.Amounts.Over) + "超過します。" : "予算内です。"}
            </p>
          ))}
        </article>
      )}
    </main>
  );
}
