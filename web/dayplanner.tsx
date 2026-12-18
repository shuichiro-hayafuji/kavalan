import { deleteLabel, removedIDs, writeLabel, type Report } from "./daystatus";
import type { Handoff } from "./weekchoice";
import { DayTasks } from "./daytasks";
import { DayPreferences, RuleSummary, type Applied } from "./daypreferences";
import { ActivityBudget } from "./activitybudget";
import { useState, useEffect } from "react";
import { post } from "./api";
import "./dayplanner.css";

type Slot = { Start: number; End: number };
type Row = {
  SourceID?: string;
  Title: string;
  Priority: string;
  Minutes: number;
  Fixed: Slot | null;
  Due: string;
};
type Decision = Row & { ID: string; When: Slot | null; Reason: string };
type Preview = {
  Applied?: Applied | null;
  Date: string;
  Digest: string;
  Plan: { Decisions: Decision[] };
  Review: {
    Delete: { TaskID: string; Title: string }[] | null;
    Events: Decision[];
    Create: (Row & { ID: string })[] | null;
  };
};
type Draft = { Key: string; Preview: Preview };
type Edit = { slot: Slot; active: boolean; keep?: boolean };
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
const entered = (r: Row) =>
  !!(
    r.Title ||
    r.Due ||
    r.SourceID ||
    r.Fixed ||
    r.Minutes !== 30 ||
    r.Priority !== "medium"
  );
const invalidSlot = (s: Slot) =>
  !Number.isFinite(s.Start) || !Number.isFinite(s.End) || s.End <= s.Start;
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

type Candidates = { Free: Slot[] | null; Activities: Row[] | null };
function DayInput({
  ai,
  apply,
}: {
  ai: boolean;
  apply: (v: Candidates) => void;
}) {
  const [text, setText] = useState("");
  const [v, setV] = useState<Candidates>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function parse(aiMode: boolean) {
    setBusy(true);
    setError("");
    setV(undefined);
    try {
      setV(
        await post<Candidates>(
          aiMode ? "day/extract" : "day/lines",
          { Text: text },
          aiMode,
        ),
      );
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      setError(
        code === "401" || code === "409"
          ? "予算相談に戻り、接続を確認してください。"
          : code === "429"
            ? "利用枠を確認してください。行ごとの整理も使えます。"
            : "時間の範囲と活動を確認し、1行ずつ入力してください。",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <details className="day-source">
      <summary>文章から予定を入力</summary>
      <small>
        空き時間と活動を1行ずつ入力します。最上位は下の入力欄で指定してください。
      </small>
      <textarea
        aria-label="予定の説明"
        disabled={busy}
        value={text}
        rows={4}
        maxLength={1500}
        placeholder={"9時から11時\n読書 30分\n散歩 45分 低"}
        onChange={(e) => {
          setText(e.target.value);
          setV(undefined);
          setError("");
        }}
      />
      <button disabled={busy || !text.trim()} onClick={() => parse(false)}>
        AIを使わず行ごとに整理
      </button>
      {ai && (
        <>
          <small>
            自由文で相談する場合は、この欄の文章だけをChatGPTに送信します。
          </small>
          <button disabled={busy || !text.trim()} onClick={() => parse(true)}>
            ChatGPTで候補を作る
          </button>
        </>
      )}
      {busy && <p role="status">候補を作成中…</p>}
      {error && <p role="alert">{error}</p>}
      {v && (
        <article>
          <h2>入力候補</h2>
          {v.Free?.map((s) => (
            <p key={s.Start}>空き時間　{range(s)}</p>
          ))}
          {v.Activities?.map((a) => (
            <p key={a.Title}>
              {a.Title} ・ {a.Priority === "low" ? "低" : "中"} ・{" "}
              {a.Minutes ? a.Minutes + "分" : "30分と仮定"}
              {a.Due ? " ・ 期限 " + a.Due : ""}
            </p>
          ))}
          <small>
            {KAVALAN_DEMO ? (
              <>
                日付と最上位は維持します。
                {v.Free ? "空き時間を置き換えます。" : ""}
                {v.Activities ? "中・低の活動を置き換えます。" : ""}
              </>
            ) : (
              "入力済みの空き時間と活動を残して追加します。"
            )}
            確定や登録は行いません。
          </small>
          <button
            onClick={() => {
              apply(v);
              if (!KAVALAN_DEMO) setText("");
              setV(undefined);
            }}
          >
            候補を入力欄に反映
          </button>
        </article>
      )}
    </details>
  );
}
export function DayPlanner({
  historyOnly = false,
  close,
  ai,
  handoff,
}: {
  historyOnly?: boolean;
  handoff?: Handoff;
  close: () => void;
  ai: boolean;
}) {
  const [date, setDate] = useState(
    handoff?.Date ?? (KAVALAN_DEMO ? "2032-03-15" : ""),
  );
  const [free, setFree] = useState<Slot[]>([
    handoff || !KAVALAN_DEMO
      ? { Start: NaN, End: NaN }
      : { Start: 540, End: 660 },
  ]);
  const [rows, setRows] = useState<Row[]>(
    handoff
      ? [blank(handoff.Title, "medium", handoff.Minutes)]
      : !KAVALAN_DEMO
        ? [blank()]
        : [
            blank("読書"),
            blank("打ち合わせ", "high", 30, { Start: 570, End: 600 }),
            blank("散歩", "low", 45),
          ],
  );
  const [draft, setDraft] = useState<Draft>();
  const [edits, setEdits] = useState<Record<string, Edit>>({});
  const [editing, setEditing] = useState(false);
  const [days, setDays] = useState<Days>({});
  const [history, setHistory] = useState(historyOnly);
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [taskAccess, setTaskAccess] = useState(false);
  const [approved, setApproved] = useState<string[]>([]);
  const additions = draft?.Preview.Review.Create ?? [];
  const deletions = draft?.Preview.Review.Delete ?? [];
  const pendingApproval =
    !KAVALAN_DEMO &&
    !editing &&
    deletions.some((t) => !approved.includes(t.TaskID));
  const [initial, setInitial] = useState<string[]>([]);
  useEffect(() => {
    let live = true;
    if (!KAVALAN_DEMO && !historyOnly)
      post<boolean>("day/task-access", {})
        .then((ok) => {
          if (live) setTaskAccess(ok === true);
        })
        .catch(() => {});
    post<Days>("day/history", {})
      .then((d) => {
        if (live) {
          setDays(d);
          setLoaded(true);
        }
      })
      .catch(() => {
        if (live) setError("履歴を取得できませんでした。");
      });
    return () => {
      live = false;
    };
  }, [historyOnly]);
  function update(i: number, v: Partial<Row>) {
    setRows(rows.map((r, j) => (i === j ? { ...r, ...v } : r)));
  }
  async function run(action: string, body: unknown) {
    setBusy(true);
    setError("");
    try {
      if (action === "preview") {
        const d = await post<Draft>("day/preview", body);
        const expected =
          draft?.Preview.Plan.Decisions.filter(
            (v) =>
              initial.includes(v.ID) &&
              v.Priority === "medium" &&
              !edits[v.ID].active &&
              edits[v.ID].keep === true &&
              !rows.some((r) => r.Title === v.Title && r.SourceID),
          ) ?? [];
        const created = d.Preview.Review.Create ?? [];
        const byID = new Map(expected.map((v) => [v.ID, v]));
        if (
          !KAVALAN_DEMO &&
          ((draft && d.Key !== draft.Key) ||
            created.length !== expected.length ||
            new Set(created.map((v) => v.ID)).size !== created.length ||
            created.some((v) => {
              const chosen = byID.get(v.ID);
              return (
                !taskAccess ||
                !chosen ||
                v.Title !== chosen.Title ||
                v.Due !== chosen.Due
              );
            }) ||
            d.Preview.Review.Delete?.some(
              (t) =>
                !taskAccess ||
                !rows.some(
                  (r) => r.SourceID === t.TaskID && r.Title === t.Title,
                ),
            ))
        )
          throw Error("409");
        if (!draft) setInitial(d.Preview.Review.Events.map((v) => v.ID));
        setApproved([]);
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
                keep: v.When ? undefined : edits[v.ID]?.keep,
              },
            ]),
          ),
        );
      } else {
        const d = await post<Days>("day/" + action, body);
        setDays(d);
        setLoaded(true);
        setHistory(true);
        if (action === "confirm") {
          const deleted = removedIDs(draft && d[draft.Key]);
          setRows((current) =>
            current.filter((r) => !r.SourceID || !deleted.has(r.SourceID)),
          );
          if (!KAVALAN_DEMO) {
            setRows([blank()]);
            setFree([{ Start: NaN, End: NaN }]);
          }
          setDraft(undefined);
          setEdits({});
          setEditing(false);
        }
      }
    } catch (e) {
      setError(
        e instanceof Error && e.message === "412"
          ? "全ての活動が休止中です。休止期間を見直すか別の活動を追加してください。"
          : e instanceof Error && e.message === "422"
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
    const Keep: Record<string, boolean> = {};
    for (const v of movable) {
      if (
        v.Priority !== "medium" ||
        !initial.includes(v.ID) ||
        edits[v.ID].active
      )
        continue;
      const choice = edits[v.ID].keep;
      if (
        !KAVALAN_DEMO &&
        taskAccess &&
        choice === undefined &&
        !rows.some((r) => r.Title === v.Title && r.SourceID)
      ) {
        setError("「" + v.Title + "」を To Do に残すか選んでください。");
        return;
      }
      Keep[v.ID] = choice ?? false;
    }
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
          {KAVALAN_DEMO ? "予算相談へ" : "ホームへ"}
        </button>
      </header>
      <div className="context">
        <span>
          {KAVALAN_DEMO
            ? "架空データ・予定とタスクは模擬登録"
            : historyOnly
              ? "保存済みの予定です。Outlook への登録は利用できません。"
              : "Outlook の既定予定表 ・ 日本時間"}
        </span>
        <button
          disabled={busy || (historyOnly && !loaded && !error)}
          onClick={() => {
            setError("");
            if (history && !historyOnly) setHistory(false);
            else run("history", {});
          }}
        >
          {historyOnly
            ? "履歴を更新"
            : history ? "予定を組む" : "確定履歴 " + Object.keys(days).length}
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
              {!loaded && !error && <p>履歴を確認しています。</p>}
              {loaded && Object.keys(days).length === 0 && (
                <p>確定した予定はありません。</p>
              )}
              {Object.entries(days)
                .sort((a, b) =>
                  b[1].Preview.Date.localeCompare(a[1].Preview.Date),
                )
                .map(([key, s]) => (
                  <article key={key}>
                    <h2>{s.Preview.Date}</h2>
                    {(s.Events.NeedsLogin || s.Tasks?.NeedsLogin) && (
                      <p>登録先に再ログインして結果を確認してください。</p>
                    )}
                    <RuleSummary rules={s.Preview.Applied} />
                    {s.Preview.Review.Events.map((v, i) => (
                      <div className="day-event" key={v.ID}>
                        <strong>
                          {range(v.When!)}　{v.Title}
                        </strong>
                        <small>
                          予定 ・ {writeLabel(s.Events.Writes[i], KAVALAN_DEMO)}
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
                    {s.Preview.Review.Delete?.map((t, i) => (
                      <p key={t.TaskID}>
                        To Do　{t.Title} ・{" "}
                        {deleteLabel(s.Events.Deletes?.[i], KAVALAN_DEMO)}
                      </p>
                    ))}
                    {s.Preview.Review.Create?.map((v, i) => (
                      <p key={i}>
                        To Do　{v.Title} ・{" "}
                        {writeLabel(s.Tasks?.Writes[i], KAVALAN_DEMO)}
                      </p>
                    ))}
                    {!historyOnly && !KAVALAN_DEMO &&
                      ((!s.Preview.Review.Delete?.length && !s.Tasks) ||
                        taskAccess) &&
                      (s.Events.Writes.some(
                        (w) =>
                          w.Outcome !== "confirmed" && w.Outcome !== "skipped",
                      ) ||
                        s.Tasks?.Writes.some(
                          (w) => w.Outcome !== "confirmed",
                        ) ||
                        s.Preview.Review.Delete?.some(
                          (_, i) =>
                            s.Events.Deletes?.[i] !== "confirmed" &&
                            s.Events.Deletes?.[i] !== "mismatch",
                        )) && (
                        <>
                          {(s.Events.Writes.some((w) => w.Outcome === "unknown") ||
                            s.Tasks?.Writes.some((w) => w.Outcome === "unknown")) && (
                            <>
                              <small>
                                結果が不明な登録だけを照合します。新規登録や削除は行いません。
                              </small>
                              <button
                                onClick={() =>
                                  run("check", { Key: key, Digest: s.Preview.Digest })
                                }
                              >
                                登録結果だけを照合
                              </button>
                            </>
                          )}
                          <small>
                            結果が不明な予定は照合だけを行います。送信に失敗した予定や未送信の予定は、開始前に限り再試行します。
                          </small>
                          {s.Tasks && (
                            <small>
                              To Do
                              の登録も再開します。結果が不明なタスクは照合のみ行います。
                            </small>
                          )}
                          {!!s.Preview.Review.Delete?.length && (
                            <small>
                              予定の照合後に、確定した元タスクの削除も再開します。
                            </small>
                          )}
                          <button
                            onClick={() =>
                              run("resume", {
                                Key: key,
                                Digest: s.Preview.Digest,
                              })
                            }
                          >
                            登録結果を確認・再試行
                          </button>
                        </>
                      )}
                  </article>
                ))}
              {KAVALAN_DEMO && (
                <small>予定の履歴はデモサーバーの終了時に消えます。</small>
              )}
            </>
          ) : !draft ? (
            <>
              {(KAVALAN_DEMO || taskAccess) && (
                <DayTasks
                  ai={ai}
                  lock={setBusy}
                  used={rows.map((r) => r.Title.trim())}
                  add={(t) =>
                    setRows([
                      ...(KAVALAN_DEMO ? rows : rows.filter(entered)),
                      { ...blank(t.Title), Due: t.Due, SourceID: t.ID },
                    ])
                  }
                />
              )}
              <DayInput
                ai={KAVALAN_DEMO && ai}
                apply={(v) => {
                  if (v.Free)
                    setFree(
                      KAVALAN_DEMO
                        ? v.Free
                        : [
                            ...free.filter(
                              (s) =>
                                Number.isFinite(s.Start) ||
                                Number.isFinite(s.End),
                            ),
                            ...v.Free,
                          ],
                    );
                  if (v.Activities)
                    setRows([
                      ...rows.filter((r) =>
                        KAVALAN_DEMO ? r.Priority === "high" : entered(r),
                      ),
                      ...v.Activities,
                    ]);
                  setError("");
                }}
              />
              <h2>空き時間</h2>
              {!KAVALAN_DEMO && (
                <small>
                  Outlook
                  で確認した空き時間を入力してください。既存の予定は自動で取得しません。
                </small>
              )}
              {handoff && (
                <small>
                  翌週案から活動と所要時間を引き継ぎました。この日の空き時間を指定してください。
                </small>
              )}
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
                onClick={() =>
                  setFree([
                    ...free,
                    KAVALAN_DEMO
                      ? { Start: 780, End: 840 }
                      : { Start: NaN, End: NaN },
                  ])
                }
              >
                ＋ 空き時間
              </button>
              <h2>やりたいこと</h2>
              <DayPreferences
                date={date}
                lock={setBusy}
                titles={[
                  ...new Set(
                    rows
                      .filter((r) => r.Priority !== "high")
                      .map((r) => r.Title.trim())
                      .filter(Boolean),
                  ),
                ]}
              />
              <small>
                最上位の時間は固定します。所要時間が空欄なら30分で試算します。
              </small>
              {rows.map((r, i) => (
                <article key={i}>
                  {r.SourceID && (
                    <small>
                      To Do ・ {r.SourceID.slice(-8)}
                      （この欄から外しても元のタスクは残ります）
                    </small>
                  )}
                  <div className="day-pair">
                    <input
                      aria-label={"活動名" + (i + 1)}
                      placeholder="活動名"
                      readOnly={!!r.SourceID}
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
                        readOnly={!!r.SourceID}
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
              <RuleSummary rules={draft.Preview.Applied} />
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
                              patch({
                                active: e.target.checked,
                                keep: undefined,
                              })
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
                          v.Priority === "medium" &&
                          (rows.some(
                            (r) => r.Title === v.Title && r.SourceID,
                          ) ? (
                            <small>
                              元のタスクを残します。新しく登録しません。
                            </small>
                          ) : KAVALAN_DEMO ? (
                            <label>
                              <input
                                type="checkbox"
                                checked={edit.keep ?? false}
                                onChange={(e) =>
                                  patch({ keep: e.target.checked })
                                }
                              />
                              To Do に残す
                            </label>
                          ) : taskAccess ? (
                            <label>
                              To Do に残しますか？
                              <select
                                aria-label={v.Title + "を To Do に残すか"}
                                value={
                                  edit.keep === undefined
                                    ? ""
                                    : edit.keep
                                      ? "yes"
                                      : "no"
                                }
                                onChange={(e) =>
                                  patch({
                                    keep:
                                      e.target.value === ""
                                        ? undefined
                                        : e.target.value === "yes",
                                  })
                                }
                              >
                                <option value="">選択してください</option>
                                <option value="yes">
                                  残す（専用リストに追加）
                                </option>
                                <option value="no">残さない</option>
                              </select>
                            </label>
                          ) : (
                            <small>
                              To Do が未接続のためタスクは作成しません。
                            </small>
                          ))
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
                  {KAVALAN_DEMO ? (
                    <>
                      <h2>To Do に新しく残す活動</h2>
                      <p>
                        {draft.Preview.Review.Create?.map((v) => v.Title).join(
                          "、",
                        ) || "なし"}
                      </p>
                      <small>実際の予定表やタスクは変更されません。</small>
                      <h2>To Do から削除するタスク</h2>
                      {draft.Preview.Review.Delete?.length ? (
                        draft.Preview.Review.Delete.map((t) => (
                          <p key={t.TaskID}>
                            {t.Title} ・ {t.TaskID.slice(0, 8)}
                          </p>
                        ))
                      ) : (
                        <p>なし</p>
                      )}
                    </>
                  ) : (
                    <>
                      <p>
                        確定すると、採用した予定を Outlook
                        の既定予定表に登録します。開始時刻を過ぎた予定は登録しません。
                      </p>
                      {additions.length > 0 && (
                        <article>
                          <h2>To Do の専用リストに追加するタスク</h2>
                          {additions.map((v) => (
                            <p key={v.ID}>
                              {v.Title} ・ {v.Due || "期限なし"}
                            </p>
                          ))}
                        </article>
                      )}
                      {deletions.length > 0 && (
                        <article>
                          <h2>Microsoft To Do から削除するタスク</h2>
                          <p>
                            最初の案から外した低優先度のタスクです。予定の登録結果が未確認の間は削除を保留します。全件が開始時刻を過ぎて未登録でも、照合後に削除します。
                          </p>
                          {deletions.map((t) => (
                            <label key={t.TaskID}>
                              <input
                                type="checkbox"
                                checked={approved.includes(t.TaskID)}
                                onChange={(e) =>
                                  setApproved(
                                    e.target.checked
                                      ? [...approved, t.TaskID]
                                      : approved.filter(
                                          (id) => id !== t.TaskID,
                                        ),
                                  )
                                }
                              />
                              「{t.Title}」（{t.TaskID.slice(-8)}
                              ）を専用リストから削除する
                            </label>
                          ))}
                          <small>
                            残す場合は「入力に戻る」で元のタスクを候補から外してください。
                          </small>
                        </article>
                      )}
                    </>
                  )}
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
            disabled={busy || pendingApproval}
            onClick={() => {
              if (pendingApproval) return;
              if (
                !draft &&
                (!date || !rows.length || rows.some((r) => !r.Title.trim()))
              ) {
                setError("日付と活動名を入力してください。");
                return;
              }
              if (!draft && free.some(invalidSlot)) {
                setError(
                  "空き時間の開始と、それより後の終了時刻を指定してください。",
                );
                return;
              }
              if (
                (!draft && rows.some((r) => r.Fixed && invalidSlot(r.Fixed))) ||
                (editing &&
                  Object.values(edits).some(
                    (e) => e.active && invalidSlot(e.slot),
                  ))
              ) {
                setError(
                  "活動の開始と、それより後の終了時刻を指定してください。",
                );
                return;
              }
              if (!draft)
                run("preview", {
                  Links: Object.fromEntries(
                    rows
                      .filter((r) => r.SourceID)
                      .map((r) => [r.Title, r.SourceID]),
                  ),
                  Day: {
                    Date: date,
                    Free: [...free].sort((a, b) => a.Start - b.Start),
                    Activities: rows.map(({ SourceID, ...row }) => row),
                  },
                });
              else if (editing) revise();
              else
                run("confirm", {
                  Key: draft.Key,
                  DeleteIDs: draft.Preview.Review.Delete?.map((t) => t.TaskID),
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
                  : !KAVALAN_DEMO
                    ? additions.length
                      ? deletions.length
                        ? "予定登録とタスクの追加・削除を確定"
                        : "予定とタスクの登録を確定"
                      : deletions.length
                        ? "予定登録とタスク削除を確定"
                        : "Outlook に登録する"
                    : draft.Preview.Review.Delete?.length
                      ? "予定登録とタスク削除を確定（デモ）"
                      : "この内容で確定（デモ）"}
          </button>
        </div>
      )}
    </main>
  );
}
