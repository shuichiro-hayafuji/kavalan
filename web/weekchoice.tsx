import { DayPreferences } from "./daypreferences";
import { useEffect, useState } from "react";
import { post, yen } from "./api";
export type Handoff = { Title: string; Minutes: number; Date: string; Cost?: number; Category?: string; Selection: { Start: string; Revision: number } };
type Input = {
  Start: string;
  Title: string;
  Desired: number;
  Minutes: number;
  Free: number;
  WeekendMorning: number;
  Cost: number;
  Category: string;
};
type Rule = {
  From: string;
  Through: string;
  Reason: string;
  Limit: number;
  Window: string;
};
type Advice = {
  Input: Input;
  Existing: number;
  Other: number;
  Paused: number;
  Available: number;
  Maximum: number;
  Suggested: number;
  Remaining: number | null;
  Rule: Rule | null;
  Missing: string;
  End: string;
};
type Choice = {
  Advice: Advice;
  Count: number;
  Reason: string;
  Action: string;
  Shared: Rule | null;
};
type View = {
  Revision: number;
  Past: Choice[] | null;
  Rule: Rule | null;
  Advice: Advice | null;
  Digest: string;
  Categories: string[] | null;
};
const windows: Record<string, string> = {
  any: "時間帯を限定しない",
  avoid: "土日の午前を空ける",
  only: "土日の午前だけ使う",
};
function RuleFields({ r, change }: { r: Rule; change: (v: Rule) => void }) {
  return (
    <>
      <label>
        今後の上限（回／週）
        <input
          type="number"
          min={0}
          max={7}
          value={r.Limit}
          onChange={(e) => change({ ...r, Limit: +e.target.value })}
        />
      </label>
      <label>
        時間の希望
        <select
          value={r.Window}
          onChange={(e) => change({ ...r, Window: e.target.value })}
        >
          {Object.entries(windows).map(([k, s]) => (
            <option value={k} key={k}>
              {s}
            </option>
          ))}
        </select>
      </label>
      <label>
        終了日（空欄なら継続）
        <input
          type="date"
          min={r.From}
          value={r.Through}
          onChange={(e) => change({ ...r, Through: e.target.value })}
        />
      </label>
    </>
  );
}
export function WeekChoice({
  end,
  open,
  lock,
}: {
  end: string;
  open?: (v: Handoff) => void;
  lock: (b: boolean) => void;
}) {
  const start = new Date(Date.parse(end) + 86400000).toISOString().slice(0, 10);
  const [v, set] = useState<Input>({
    Start: start,
    Title: "",
    Minutes: 30,
    Desired: 2,
    Free: 0,
    WeekendMorning: 0,
    Cost: 0,
    Category: "",
  });
  const [cost, setCost] = useState(false);
  const [categories, setCategories] = useState<string[]>([]);
  const [saved, setSaved] = useState<View>();
  const [view, show] = useState<View>();
  const [count, choose] = useState(0);
  const [share, remember] = useState(false);
  const [rule, edit] = useState<Rule>({
    From: start,
    Through: "",
    Reason: "",
    Limit: 2,
    Window: "any",
  });
  const [current, correct] = useState<Rule>();
  const [message, warn] = useState("");
  const [dates, setDates] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const a = view?.Advice;
  async function act(action: string, data: object = {}) {
    setBusy(true);
    lock(true);
    warn("");
    try {
      const result = await post<View>("week/" + action, { Input: v, ...data });
      if (action === "categories") {
        setCategories(result.Categories ?? []);
        return;
      }
      if (action === "propose") {
        show(result);
        choose(result.Advice!.Suggested);
        edit({
          From: start,
          Through: "",
          Reason: "",
          Limit: v.Desired,
          Window: "any",
        });
        remember(false);
        return;
      }
      const fresh =
        action === "choices"
          ? result
          : await post<View>("week/choices", { Input: v });
      setSaved(fresh);
      correct(fresh.Rule ?? undefined);
      show(undefined);
      if (action !== "choices")
        warn("保存しました。予定やタスクは登録していません。");
    } catch (e) {
      if (e instanceof Error && e.message === "409") {
        show(undefined);
        correct(undefined);
        setSaved(undefined);
      }
      warn(
        e instanceof Error && e.message === "409"
          ? "根拠が変わりました。もう一度案を作ってください。"
          : "入力と保存状況を確認して再試行してください。",
      );
    } finally {
      setBusy(false);
      lock(false);
    }
  }
  useEffect(() => {
    act("choices");
  }, []);
  async function handoff(choice: Choice, revision: number) {
    const input = choice.Advice.Input;
    const date = dates[input.Title];
    if (!open || !date || date < start || date > choice.Advice.End) return;
    setBusy(true);
    lock(true);
    try {
      const fresh = await post<View>("week/choices", { Input: input });
      if (fresh.Revision !== revision) {
        setSaved(fresh);
        show(undefined);
        correct(undefined);
        warn("選択履歴が更新されました。最新の判断を確認してください。");
        return;
      }
      open({ Date: date, Title: input.Title, Minutes: input.Minutes, Cost: input.Cost, Category: input.Category, Selection: { Start: input.Start, Revision: revision } });
    } catch {
      warn("選択履歴を取得できません。再読み込みしてください。");
    } finally {
      setBusy(false);
      lock(false);
    }
  }
  function update(p: Partial<Input>) {
    set({ ...v, ...p });
    show(undefined);
    warn("");
    if (p.Title !== undefined) correct(undefined);
  }
  return (
    <div className="week-choice">
      <h2>翌週に取り組むこと</h2>
      <small>{start} からの7日間。1日1回を上限に、活動ごとに試算します。</small>
      <fieldset disabled={busy}>
        <label>
          活動名
          <input
            value={v.Title}
            maxLength={200}
            placeholder="読書"
            onChange={(e) => update({ Title: e.target.value })}
          />
        </label>
        <button disabled={!v.Title.trim()} onClick={() => act("choices")}>
          保存した方針を確認
        </button>
        {current && saved && (
          <div className="weekly-detail">
            <strong>{current.From} からの方針</strong>
            <label>
              理由
              <input
                value={current.Reason}
                maxLength={500}
                onChange={(e) =>
                  correct({ ...current, Reason: e.target.value })
                }
              />
            </label>
            <RuleFields r={current} change={correct} />
            <button
              onClick={() =>
                act("rule", { Rule: current, Revision: saved.Revision })
              }
            >
              方針を訂正
            </button>
            <button onClick={() => act("rule", { Revision: saved.Revision })}>
              方針を解除
            </button>
          </div>
        )}
        {(
          [
            ["Desired", "希望回数（確定済みを含む）"],
            ["Minutes", "1回の所要時間（分）"],
            ["Free", "予定を除いた空き時間（分）"],
            ["WeekendMorning", "うち土日の午前（分）"],
          ] as const
        ).map(([k, label]) => (
          <label key={k}>
            {label}
            <input
              type="number"
              min={0}
              value={v[k] || ""}
              placeholder="0"
              onChange={(e) => update({ [k]: +e.target.value })}
            />
          </label>
        ))}
        <label>
          <input
            type="checkbox"
            checked={cost}
            onChange={(e) => {
              setCost(e.target.checked);
              update({ Cost: 0, Category: "" });
              if (e.target.checked) act("categories");
            }}
          />
          費用がかかるので予算も参照する
        </label>
        {cost && (
          <>
            <label>
              費目
              <select
                value={v.Category}
                onChange={(e) => update({ Category: e.target.value })}
              >
                <option value="">費目を選択</option>
                {categories.map((n) => (
                  <option key={n}>{n}</option>
                ))}
              </select>
            </label>
            {!categories.length && (
              <small>対象週に参照できる予算がありません。</small>
            )}
            <label>
              1回の費用（円）
              <input
                type="number"
                min={1}
                value={v.Cost || ""}
                onChange={(e) => update({ Cost: +e.target.value })}
              />
            </label>
          </>
        )}
        <button
          disabled={
            !v.Title.trim() ||
            v.Minutes <= 0 ||
            v.Desired <= 0 ||
            (cost && (!v.Category || v.Cost <= 0))
          }
          onClick={() => act("propose")}
        >
          翌週の案を作る
        </button>
        {a && view && (
          <div className="weekly-detail">
            <strong>
              {v.Title} ・{" "}
              {a.Suggested ? "追加で" + a.Suggested + "回" : "追加の提案なし"}
            </strong>
            <p>
              確定済みは同じ活動が{a.Existing}件、その他が{a.Other}件。休止は
              {a.Paused}日。使える時間は{a.Available}分です。
            </p>
            {a.Rule && (
              <p>
                適用した方針　{a.Rule.Reason} ・ {windows[a.Rule.Window]} ・ 週
                {a.Rule.Limit}回まで
              </p>
            )}
            {a.Remaining !== null && (
              <p>
                {v.Category}の残り {yen(a.Remaining)}
                。期間をまたぐ場合は少ない残額を使用します。
              </p>
            )}
            {a.Missing && <p>{a.Missing}</p>}
            {!a.Maximum && !a.Missing && (
              <p>空き時間、回数の上限、休止期間や予算を確認してください。</p>
            )}
            {a.Maximum > 0 && (
              <label>
                追加する回数（最大{a.Maximum}回）
                <input
                  type="number"
                  min={1}
                  max={a.Maximum}
                  value={count}
                  onChange={(e) => choose(+e.target.value)}
                />
              </label>
            )}
            <label>
              選んだ理由（任意）
              <input
                maxLength={500}
                value={rule.Reason}
                onChange={(e) => edit({ ...rule, Reason: e.target.value })}
              />
            </label>
            <label>
              <input
                type="checkbox"
                checked={share}
                onChange={(e) => remember(e.target.checked)}
              />
              理由と次の条件を今後の方針にする
            </label>
            {share && (
              <>
                <small>
                  同名活動の方針を置き換えます。理由は次回に表示し、回数と時間の条件を計算に使います。
                </small>
                <RuleFields r={rule} change={edit} />
              </>
            )}
            {(["accept", "skip"] as const).map((action) => {
              const choice =
                action === "skip"
                  ? "skip"
                  : count === a.Suggested
                    ? "accept"
                    : "edit";
              return (
                <button
                  key={action}
                  disabled={
                    (share && !rule.Reason.trim()) ||
                    (action !== "skip" && (count < 1 || count > a.Maximum))
                  }
                  onClick={() =>
                    act("choose", {
                      Revision: view.Revision,
                      Digest: view.Digest,
                      Count: action === "skip" ? 0 : count,
                      Reason: rule.Reason,
                      Action: choice,
                      Rule: share ? rule : null,
                    })
                  }
                >
                  {choice === "skip"
                    ? "見送る"
                    : choice === "accept"
                      ? "採用する"
                      : "修正して採用"}
                </button>
              );
            })}
          </div>
        )}
        <p role="status">{message}</p>
        {saved?.Past?.length && (
          <>
            <h2>この週の選択履歴</h2>
            {[...saved.Past].reverse().map((c, i) => (
              <div className="weekly-detail" key={i}>
                <strong>
                  {c.Advice.Input.Title} ・{" "}
                  {c.Count ? "追加" + c.Count + "回を採用" : "見送り"}
                </strong>
                <p>
                  {c.Reason || "理由なし"}（
                  {c.Shared ? "方針に指定" : "今回のみ"}）
                </p>
                {open && c.Count > 0 &&
                  i ===
                    saved
                      .Past!.map((v) => v.Advice.Input.Title)
                      .reverse()
                      .indexOf(c.Advice.Input.Title) && (
                    <>
                      <label>
                        具体的な予定を組む日
                        <input
                          type="date"
                          min={start}
                          max={c.Advice.End}
                          value={dates[c.Advice.Input.Title] ?? ""}
                          onChange={(e) =>
                            setDates({
                              ...dates,
                              [c.Advice.Input.Title]: e.target.value,
                            })
                          }
                        />
                      </label>
                      <button
                        disabled={
                          !dates[c.Advice.Input.Title] ||
                          dates[c.Advice.Input.Title] < start ||
                          dates[c.Advice.Input.Title] > c.Advice.End
                        }
                        onClick={() => handoff(c, saved.Revision)}
                      >
                        {KAVALAN_DEMO ? "1日分の案へ" : "1日分を試算"}
                      </button>
                    </>
                  )}
              </div>
            ))}
          </>
        )}
        {!KAVALAN_DEMO && (
          <DayPreferences
            date={start}
            lock={(value) => { setBusy(value); lock(value); }}
            onChange={() => { show(undefined); warn(""); }}
          />
        )}
      </fieldset>
    </div>
  );
}
