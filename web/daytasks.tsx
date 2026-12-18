import { TaskInput } from "./task-input";
import { useState } from "react";
import { post } from "./api";
export type TaskOption = { ID: string; Title: string; Due: string };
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
      <TaskInput
        ai={ai}
        lock={lock}
        clearNotice={() => setNotice("")}
        apply={(v) => {
          setTitle(v.Title);
          setDue(v.Due);
          setKey("");
        }}
      />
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
