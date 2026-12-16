import { useState } from "react";
import { post } from "./api";
export type TaskOption = { ID: string; Title: string; Due: string };
type Candidate = {
  Intent: "task" | "schedule" | "clarify";
  Title: string;
  Due: string;
};
export function DayTasks({
  ai,
  add,
  lock,
  used,
}: {
  ai: boolean;
  add: (t: TaskOption) => void;
  lock: (b: boolean) => void;
  used: string[];
}) {
  const [request, setRequest] = useState("");
  const [suggestion, setSuggestion] = useState<Candidate>();
  const [issue, setIssue] = useState("");
  async function suggest(remote: boolean) {
    lock(true);
    setIssue("");
    setSuggestion(undefined);
    setNotice("");
    try {
      const v = await post<Candidate>(
        remote ? "day/task-extract" : "day/task-line",
        { Text: request },
        remote,
      );
      if (v.Intent === "task") setSuggestion(v);
      else if (v.Intent === "schedule")
        setIssue(
          "時間を確保する場合は「文章から予定を入力」か「既存のタスクを予定に入れる」を使ってください。",
        );
      else
        setIssue(
          "件名と期限を確認してください。期限を指定する場合は年月日を入力してください。",
        );
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      setIssue(
        code === "401" || code === "409"
          ? "予算相談で接続状態を確認してください。"
          : code === "429"
            ? "利用枠を確認してください。AIを使わずに入力することもできます。"
            : "候補を作れませんでした。下の欄で直接入力できます。",
      );
    } finally {
      lock(false);
    }
  }
  const [title, setTitle] = useState("");
  const [due, setDue] = useState("");
  const [key, setKey] = useState("");
  const [options, setOptions] = useState<TaskOption[]>();
  const [selected, setSelected] = useState("");
  const [notice, setNotice] = useState("");
  async function load(create: boolean) {
    lock(true);
    setNotice("");
    try {
      let data: TaskOption[];
      if (create) {
        const operation = key || crypto.randomUUID();
        setKey(operation);
        data = await post<TaskOption[]>("day/task", {
          Key: operation,
          Task: { Title: title.trim(), Due: due },
        });
        setNotice(
          title.trim() +
            "（" +
            (due || "期限なし") +
            "）を模擬登録しました。予定は作成していません。",
        );
        setKey("");
        setTitle("");
        setDue("");
      } else data = await post<TaskOption[]>("day/task-options", {});
      setOptions(data);
      setSelected("");
    } catch {
      setNotice(
        "登録結果を確認できません。候補を再取得するか、内容を変えずに再試行してください。",
      );
    } finally {
      lock(false);
    }
  }
  const task = options?.find((t) => t.ID === selected);
  return (
    <details className="day-source">
      <summary>To Do を作る・予定に入れる</summary>
      <small>Microsoft To Do ・ KAVALAN（デモ）</small>
      <details>
        <summary>文章からタスクを入力</summary>
        <label>
          タスク1件の依頼
          <input
            value={request}
            maxLength={400}
            placeholder="資料整理 期限2032年3月18日"
            onChange={(e) => {
              setRequest(e.target.value);
              setSuggestion(undefined);
              setIssue("");
            }}
          />
        </label>
        <button disabled={!request.trim()} onClick={() => suggest(false)}>
          AIを使わず整理
        </button>
        {ai && (
          <>
            <small>この依頼文だけをChatGPTに送信します。</small>
            <button disabled={!request.trim()} onClick={() => suggest(true)}>
              ChatGPTでタスク候補を作る
            </button>
          </>
        )}
        {issue && <p role="alert">{issue}</p>}
        {suggestion && (
          <article>
            <strong>{suggestion.Title}</strong>
            <p>{suggestion.Due ? "期限 " + suggestion.Due : "期限なし"}</p>
            <small>
              下の件名と期限を置き換えます。この操作では登録しません。
            </small>
            <button
              onClick={() => {
                setTitle(suggestion.Title);
                setDue(suggestion.Due);
                setKey("");
                setSuggestion(undefined);
                setRequest("");
              }}
            >
              タスク候補を反映
            </button>
          </article>
        )}
      </details>
      <label>
        タスクの件名
        <input
          maxLength={200}
          value={title}
          onChange={(e) => {
            setTitle(e.target.value);
            setKey("");
          }}
        />
      </label>
      <label>
        タスクの期限（任意）
        <input
          type="date"
          value={due}
          onChange={(e) => {
            setDue(e.target.value);
            setKey("");
          }}
        />
      </label>
      <button disabled={!title.trim()} onClick={() => load(true)}>
        タスクだけ登録（デモ）
      </button>
      <p role="status">{notice}</p>
      <h2>既存のタスクを予定に入れる</h2>
      <button onClick={() => load(false)}>候補を取得</button>
      {options &&
        (!options.length ? (
          <small>登録したタスクはありません。</small>
        ) : (
          <>
            <label>
              対象のタスク
              <select
                value={selected}
                onChange={(e) => setSelected(e.target.value)}
              >
                <option value="">選択してください</option>
                {options.map((t) => (
                  <option key={t.ID} value={t.ID}>
                    {t.Title} ・ {t.Due || "期限なし"} ・ {t.ID.slice(0, 8)}
                  </option>
                ))}
              </select>
            </label>
            {task && used.includes(task.Title) && (
              <small>
                同名の活動がすでにあります。入力欄から外してから選択してください。
              </small>
            )}
            <button
              disabled={!task || used.includes(task.Title)}
              onClick={() => {
                if (task) {
                  add(task);
                  setNotice(
                    "やりたいことに追加しました。日時を確認して予定案を作ってください。",
                  );
                  setSelected("");
                }
              }}
            >
              活動に追加
            </button>
          </>
        ))}
    </details>
  );
}
