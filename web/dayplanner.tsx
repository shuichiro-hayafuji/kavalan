import { ActivityBudget } from "./activitybudget";
import { useState, useEffect } from "react";
import { post } from "./api";
import "./dayplanner.css";

type Slot = { Start: number; End: number };
type Row = {
  Title: string;
  Priority: string;
  Minutes: number;
  Fixed: Slot | null;
  Due: string;
};
type Decision = Row & { ID: string; When: Slot | null; Reason: string };
type Preview = {
  Date: string;
  Digest: string;
  Plan: { Decisions: Decision[] };
  Review: { Events: Decision[]; Create: Row[] | null };
};
type Draft = { Key: string; Preview: Preview };
type Edit = { slot: Slot; active: boolean; keep: boolean };
type Report = { Writes: { Outcome: string }[] };
type Days = Record<
  string,
  {
    Preview: Preview;
    Missed: string[] | null;
    Events: Report;
    Tasks: Report | null;
  }
>;
const pad = (n: number) => String(n).padStart(2, "0");
const clock = (n: number) =>
  Number.isFinite(n) ? pad(Math.floor(n / 60)) + ":" + pad(n % 60) : "";
const minutes = (v: string) =>
  v ? Number(v.slice(0, 2)) * 60 + Number(v.slice(3)) : NaN;
const blank = (
  Title = "",
  Priority = "medium",
  Minutes = 30,
  Fixed: Slot | null = null,
): Row => ({ Title, Priority, Minutes, Fixed, Due: "" });
const range = (s: Slot) => clock(s.Start) + " – " + clock(s.End);
function Times({ slot, set }: { slot: Slot; set: (s: Slot) => void }) {
  return (
    <div className="day-times">
      {(["Start", "End"] as const).map((k) => (
        <label key={k}>
          {k === "Start" ? "開始" : "終了"}
          <input
            type="time"
            value={clock(slot[k])}
            onChange={(e) => set({ ...slot, [k]: minutes(e.target.value) })}
          />
        </label>
      ))}
    </div>
  );
}

export function DayPlanner({ close }: { close: () => void }) {
  const [date, setDate] = useState("2032-03-15");
  const [free, setFree] = useState<Slot[]>([{ Start: 540, End: 660 }]);
  const [rows, setRows] = useState<Row[]>([
    blank("読書"),
    blank("打ち合わせ", "high", 30, { Start: 570, End: 600 }),
    blank("散歩", "low", 45),
  ]);
  const [draft, setDraft] = useState<Draft>();
  const [edits, setEdits] = useState<Record<string, Edit>>({});
  const [editing, setEditing] = useState(false);
  const [days, setDays] = useState<Days>({});
  const [history, setHistory] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [initial, setInitial] = useState<string[]>([]);
  useEffect(() => {
    let live = true;
    post<Days>("day/history", {})
      .then((d) => {
        if (live) setDays(d);
      })
      .catch(() => {
        if (live) setError("履歴を取得できませんでした。");
      });
    return () => {
      live = false;
    };
  }, []);
  function update(i: number, v: Partial<Row>) {
    setRows(rows.map((r, j) => (i === j ? { ...r, ...v } : r)));
  }
  async function run(action: string, body: unknown) {
    setBusy(true);
    setError("");
    try {
      if (action === "preview") {
        const d = await post<Draft>("day/preview", body);
        if (!draft) setInitial(d.Preview.Review.Events.map((v) => v.ID));
        setDraft(d);
        setEditing(false);
        setEdits(
          Object.fromEntries(
            d.Preview.Plan.Decisions.map((v) => [
              v.ID,
              {
                active: !!v.When,
                slot: v.When ??
                  edits[v.ID]?.slot ?? {
                    Start: free[0].Start,
                    End: free[0].Start + v.Minutes,
                  },
                keep: edits[v.ID]?.keep ?? false,
              },
            ]),
          ),
        );
      } else {
        const d = await post<Days>("day/" + action, body);
        setDays(d);
        setHistory(true);
        if (action === "confirm") {
          setDraft(undefined);
          setEdits({});
          setEditing(false);
        }
      }
    } catch (e) {
      setError(
        e instanceof Error && e.message === "422"
          ? "活動名の重複、時間の重なり、空き時間と固定枠を確認してください。"
          : e instanceof Error && e.message === "409"
            ? "確認内容が変わりました。履歴を確認してから案を作り直してください。"
            : "通信できませんでした。履歴を確認し、同じ操作で再試行してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  function revise() {
    if (!draft) return;
    const movable = draft.Preview.Plan.Decisions.filter(
      (v) => v.Priority !== "high",
    );
    const Edits = movable
      .filter((v) => edits[v.ID].active)
      .map((v) => ({ ID: v.ID, ...edits[v.ID].slot }));
    const Keep = Object.fromEntries(
      movable
        .filter(
          (v) =>
            v.Priority === "medium" &&
            initial.includes(v.ID) &&
            !edits[v.ID].active,
        )
        .map((v) => [v.ID, edits[v.ID].keep]),
    );
    run("preview", { Key: draft.Key, Edits, Keep });
  }
  return (
    <main className="day-planner">
      <header>
        <div>
          <small>KAVALAN　/　DAY PLAN</small>
          <h1>
            {history
              ? "確定した予定"
              : draft
                ? editing
                  ? "時間を調整"
                  : "予定案の確認"
                : "予定を組む"}
          </h1>
        </div>
        <button onClick={close} disabled={busy}>
          予算相談へ
        </button>
      </header>
      <div className="context">
        <span>架空データ・外部送信なし</span>
        <button
          disabled={busy}
          onClick={() => {
            setError("");
            if (history) setHistory(false);
            else run("history", {});
          }}
        >
          {history ? "予定を組む" : "確定履歴 " + Object.keys(days).length}
        </button>
      </div>
      <section
        key={
          history ? "history" : draft ? (editing ? "edit" : "review") : "input"
        }
      >
        <fieldset disabled={busy}>
          {history ? (
            <>
              {Object.keys(days).length === 0 && (
                <p>確定した予定はありません。</p>
              )}
              {Object.entries(days)
                .sort((a, b) =>
                  b[1].Preview.Date.localeCompare(a[1].Preview.Date),
                )
                .map(([key, s]) => (
                  <article key={key}>
                    <h2>{s.Preview.Date}</h2>
                    {s.Preview.Review.Events.map((v, i) => (
                      <div className="day-event" key={v.ID}>
                        <strong>
                          {range(v.When!)}　{v.Title}
                        </strong>
                        <small>
                          {s.Events.Writes[i].Outcome === "confirmed"
                            ? "予定を模擬登録済み"
                            : s.Events.Writes[i].Outcome === "skipped"
                              ? "開始時刻を過ぎたため未登録"
                              : "登録を確認中"}
                        </small>
                        <label>
                          <input
                            type="checkbox"
                            checked={s.Missed?.includes(v.ID) ?? false}
                            onChange={(e) =>
                              run("missed", {
                                Key: key,
                                ID: v.ID,
                                Missed: e.target.checked,
                              })
                            }
                          />
                          実施できなかった
                        </label>
                      </div>
                    ))}
                    {s.Preview.Review.Create?.map((v, i) => (
                      <p key={i}>
                        To Do　{v.Title} ・{" "}
                        {s.Tasks?.Writes[i].Outcome === "confirmed"
                          ? "模擬登録済み"
                          : "確認中"}
                      </p>
                    ))}
                  </article>
                ))}
              <small>予定の履歴はデモサーバーの終了時に消えます。</small>
            </>
          ) : !draft ? (
            <>
              <h2>空き時間</h2>
              <label>
                日付（日本時間）
                <input
                  type="date"
                  value={date}
                  onChange={(e) => setDate(e.target.value)}
                />
              </label>
              {free.map((s, i) => (
                <div key={i}>
                  <Times
                    slot={s}
                    set={(v) => setFree(free.map((x, j) => (i === j ? v : x)))}
                  />
                  {free.length > 1 && (
                    <button
                      onClick={() => setFree(free.filter((_, j) => i !== j))}
                    >
                      この枠を削除
                    </button>
                  )}
                </div>
              ))}
              <button
                onClick={() => setFree([...free, { Start: 780, End: 840 }])}
              >
                ＋ 空き時間
              </button>
              <h2>やりたいこと</h2>
              <small>
                最上位の時間は固定します。所要時間が空欄なら30分で試算します。
              </small>
              {rows.map((r, i) => (
                <article key={i}>
                  <div className="day-pair">
                    <input
                      aria-label={"活動名" + (i + 1)}
                      placeholder="活動名"
                      value={r.Title}
                      onChange={(e) => update(i, { Title: e.target.value })}
                    />
                    <button
                      onClick={() => setRows(rows.filter((_, j) => j !== i))}
                    >
                      削除
                    </button>
                  </div>
                  <div className="day-pair">
                    <label>
                      優先度
                      <select
                        value={r.Priority}
                        onChange={(e) =>
                          update(i, {
                            Priority: e.target.value,
                            Fixed:
                              e.target.value === "high" ? { ...free[0] } : null,
                          })
                        }
                      >
                        <option value="high">最上位・固定</option>
                        <option value="medium">中</option>
                        <option value="low">低</option>
                      </select>
                    </label>
                    {!r.Fixed && (
                      <label>
                        所要時間（分）
                        <input
                          type="number"
                          min={1}
                          max={1440}
                          value={r.Minutes || ""}
                          onChange={(e) =>
                            update(i, { Minutes: Number(e.target.value) })
                          }
                        />
                      </label>
                    )}
                  </div>
                  {r.Fixed ? (
                    <Times
                      slot={r.Fixed}
                      set={(Fixed) => update(i, { Fixed })}
                    />
                  ) : (
                    <label>
                      期限（任意）
                      <input
                        type="date"
                        value={r.Due}
                        onChange={(e) => update(i, { Due: e.target.value })}
                      />
                    </label>
                  )}
                </article>
              ))}
              <button onClick={() => setRows([...rows, blank()])}>
                ＋ 活動を追加
              </button>
            </>
          ) : (
            <>
              <h2>{draft.Preview.Date} ・ Outlook の予定案</h2>
              {draft.Preview.Plan.Decisions.map((v) => {
                const edit = edits[v.ID];
                const patch = (a: Partial<Edit>) =>
                  setEdits({ ...edits, [v.ID]: { ...edit, ...a } });
                return (
                  <article key={v.ID}>
                    <strong>{v.Title}</strong>
                    {editing && v.Priority !== "high" ? (
                      <>
                        <label>
                          <input
                            type="checkbox"
                            checked={edit.active}
                            onChange={(e) =>
                              patch({ active: e.target.checked })
                            }
                          />
                          予定に入れる
                        </label>
                        {edit.active ? (
                          <Times
                            slot={edit.slot}
                            set={(slot) => patch({ slot })}
                          />
                        ) : (
                          initial.includes(v.ID) &&
                          v.Priority === "medium" && (
                            <label>
                              <input
                                type="checkbox"
                                checked={edit.keep}
                                onChange={(e) =>
                                  patch({ keep: e.target.checked })
                                }
                              />
                              To Do に残す
                            </label>
                          )
                        )}
                      </>
                    ) : (
                      <>
                        <p>{v.When ? range(v.When) : "今回は見送り"}</p>
                        <small>{v.Reason}</small>
                      </>
                    )}
                  </article>
                );
              })}
              {!editing && (
                <>
                  <ActivityBudget
                    key={draft.Preview.Digest}
                    draftKey={draft.Key}
                    digest={draft.Preview.Digest}
                    events={draft.Preview.Review.Events}
                    adjust={(ids) => {
                      const next = { ...edits };
                      for (const id of ids)
                        next[id] = { ...next[id], active: false };
                      setEdits(next);
                      setEditing(true);
                    }}
                  />
                  <h2>To Do に残す活動</h2>
                  <p>
                    {draft.Preview.Review.Create?.map((v) => v.Title).join(
                      "、",
                    ) || "なし"}
                  </p>
                  <small>
                    削除対象なし。確定しても実際の予定表やタスクは変更されません。
                  </small>
                  <button onClick={() => setEditing(true)}>
                    時間・採用を調整
                  </button>
                </>
              )}
              <button
                onClick={() => {
                  setDraft(undefined);
                  setEdits({});
                  setEditing(false);
                  setError("");
                }}
              >
                入力に戻る
              </button>
            </>
          )}
        </fieldset>
      </section>
      {error && <p role="alert">{error}</p>}
      {!history && (
        <div className="day-action">
          <button
            disabled={busy}
            onClick={() => {
              if (!draft)
                run("preview", {
                  Day: {
                    Date: date,
                    Free: [...free].sort((a, b) => a.Start - b.Start),
                    Activities: rows,
                  },
                });
              else if (editing) revise();
              else
                run("confirm", {
                  Key: draft.Key,
                  Digest: draft.Preview.Digest,
                });
            }}
          >
            {busy
              ? "処理中…"
              : !draft
                ? "予定案を作る"
                : editing
                  ? "調整した案を確認"
                  : "この内容で確定（デモ）"}
          </button>
        </div>
      )}
    </main>
  );
}
