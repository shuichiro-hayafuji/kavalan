import { TaskInput } from "./task-input";
import { useEffect, useRef, useState } from "react";
import { post } from "./api";

type Request = {
  Key: string;
  Task: { Title: string; Due: string; ReceiptOnly: true };
};

const labels = {
  confirmed: "登録確認済み",
  unknown: "登録結果が未確認",
  unchecked: "送信待ち",
  failed: "登録失敗",
};
type Receipt = {
  Key: string;
  Title: string;
  Due: string;
  Outcome: keyof typeof labels;
};

export async function taskHistory(key?: string, retry?: Receipt) {
  if (retry && (key || !["failed", "unchecked"].includes(retry.Outcome)))
    throw Error("retry");
  const rows = await post<Receipt[]>(
    retry ? "day/task-retry" : "day/task-history",
    retry ?? (key ? { Key: key } : {}),
  );
  if (
    !Array.isArray(rows) ||
    !rows.every(
      (row) =>
        row &&
        typeof row.Key === "string" &&
        row.Key &&
        typeof row.Title === "string" &&
        typeof row.Due === "string" &&
        Object.hasOwn(labels, row.Outcome),
    ) ||
    new Set(rows.map((row) => row.Key)).size !== rows.length ||
    (retry &&
      !rows.some(
        (row) =>
          row.Key === retry.Key &&
          row.Title === retry.Title &&
          row.Due === retry.Due,
      )) ||
    (key && !rows.some((row) => row.Key === key))
  )
    throw Error("history");
  return rows;
}

export async function submitTask(request: Request) {
  try {
    const result = await post<{ Outcome: string }>("day/task", request);
    if (result.Outcome === "confirmed" || result.Outcome === "failed")
      return result.Outcome;
  } catch {
    // 通信が途切れても、登録済みの可能性がある。
  }
  return "unknown";
}

// ホーム以外の画面に移っても、同じ依頼の照合に使うキーを保つ。
export function useOwnerTask(owner: boolean, refresh: () => void) {
  const [available, setAvailable] = useState(false);
  const [title, setTitle] = useState("");
  const [due, setDue] = useState("");
  const [sending, setSending] = useState(false);
  const [notice, setNotice] = useState("");
  const [pending, setPending] = useState<Request>();
  const active = useRef(false);
  const [history, setHistory] = useState<Receipt[]>();
  const [historyNotice, setHistoryNotice] = useState("");
  async function inspect(key?: string, retry?: Receipt) {
    if (active.current) return;
    active.current = true;
    setSending(true);
    setHistoryNotice("");
    if (retry) setNotice("");
    try {
      const rows = await taskHistory(key, retry);
      setHistory(rows);
      const result = rows.find((row) => row.Key === (retry?.Key ?? key));
      if (result)
        setHistoryNotice(result.Title + "　" + labels[result.Outcome]);
      if (
        pending &&
        rows.some(
          (row) => row.Key === pending.Key && row.Outcome === "confirmed",
        )
      ) {
        setPending(undefined);
        setTitle("");
        setDue("");
        setNotice("「" + pending.Task.Title + "」の登録を確認しました。");
      }
    } catch {
      setHistory(undefined);
      setHistoryNotice(
        "登録履歴を確認できませんでした。新しく登録する前に、もう一度履歴を確認してください。",
      );
    } finally {
      active.current = false;
      setSending(false);
      refresh();
    }
  }
  useEffect(() => {
    if (!owner) return;
    let ignore = false;
    post<boolean>("day/task-access", {})
      .then((value) => {
        if (!ignore) setAvailable(value === true);
      })
      .catch(() => {});
    return () => {
      ignore = true;
    };
  }, [owner]);
  async function send() {
    if (active.current || !title.trim()) return;
    const req = pending ?? {
      Key: crypto.randomUUID(),
      Task: { Title: title.trim(), Due: due, ReceiptOnly: true as const },
    };
    setPending(req);
    setHistory(undefined);
    setHistoryNotice("");
    active.current = true;
    setSending(true);
    setNotice("");
    const outcome = await submitTask(req);
    if (outcome === "confirmed") {
      setNotice(
        "「" +
          req.Task.Title +
          "」（" +
          (req.Task.Due || "期限なし") +
          "）の登録を確認しました。",
      );
      setTitle("");
      setDue("");
      setPending(undefined);
    } else if (outcome === "failed") {
      setNotice("登録に失敗しました。登録履歴から同じ依頼で再試行できます。");
      setTitle("");
      setDue("");
      setPending(undefined);
    } else {
      setNotice(
        "登録結果は未確認です。同じ依頼で再試行できます。画面を開き直したときは、先に登録履歴を確認してください。",
      );
    }
    active.current = false;
    setSending(false);
    refresh();
  }
  if (!available) return null;
  return (
    <details>
      <summary>Microsoft To Do にタスクを登録</summary>
      <p>専用リスト「KAVALAN」に追加します。予定は作成しません。</p>
      <button type="button" disabled={sending} onClick={() => void inspect()}>
        登録履歴を確認
      </button>
      <p role="status">{historyNotice}</p>
      {history && (
        <details open>
          <summary>単独で依頼したタスク（{history.length}件）</summary>
          <p>
            登録時の記録です。現在の内容や完了状況は Microsoft To Do
            で確認してください。
          </p>
          {history.map((row) => (
            <article key={row.Key}>
              <strong>{row.Title}</strong>
              <p>
                {row.Due || "期限なし"} ・ {labels[row.Outcome]}
              </p>
              {(row.Outcome === "failed" || row.Outcome === "unchecked") && (
                <button
                  type="button"
                  disabled={sending}
                  onClick={() => void inspect(undefined, row)}
                >
                  この内容で登録を再試行
                </button>
              )}
              {row.Outcome === "unknown" && (
                <button
                  type="button"
                  disabled={sending}
                  onClick={() => void inspect(row.Key)}
                >
                  To Do と照合（再送なし）
                </button>
              )}
            </article>
          ))}
        </details>
      )}
      {!pending && !sending && (
        <TaskInput
          clearNotice={() => setNotice("")}
          apply={(v) => {
            setTitle(v.Title);
            setDue(v.Due);
            setNotice("");
          }}
        />
      )}
      <form
        className="owner-task-form"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <label>
          件名
          <input
            required
            maxLength={200}
            disabled={!!pending}
            value={title}
            onChange={(e) => {
              setTitle(e.target.value);
              setNotice("");
            }}
          />
        </label>
        <label>
          期限（任意）
          <input
            type="date"
            min="0001-01-01"
            max="9999-12-31"
            disabled={!!pending}
            value={due}
            onChange={(e) => {
              setDue(e.target.value);
              setNotice("");
            }}
          />
        </label>
        <button disabled={sending || !title.trim()}>
          {sending ? "確認中…" : pending ? "同じ依頼で再試行" : "タスクを登録"}
        </button>
      </form>
      <p role="status">{notice}</p>
    </details>
  );
}

export function PendingRegistrations({ revision }: { revision: number }) {
  const [counts, setCounts] = useState<{ Plans: number; Tasks: number }>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let last = 0;
    async function read() {
      const request = ++last;
      try {
        const next = await post<{ Plans: number; Tasks: number }>(
          "day/pending",
          {},
        );
        if (request !== last) return;
        if (
          ![next.Plans, next.Tasks].every(
            (v) => Number.isSafeInteger(v) && v >= 0,
          )
        )
          throw Error("pending");
        setCounts(next);
        setFailed(false);
      } catch {
        if (request === last) setFailed(true);
      }
    }
    void read();
    window.addEventListener("online", read);
    window.addEventListener("focus", read);
    return () => {
      last++;
      window.removeEventListener("online", read);
      window.removeEventListener("focus", read);
    };
  }, [revision]);
  if (failed)
    return (
      <p role="alert">
        予定の登録状況を取得できません。確定履歴を確認してください。
      </p>
    );
  if (!counts || (!counts.Plans && !counts.Tasks)) return null;
  return (
    <div role="status">
      {counts.Plans > 0 && (
        <p>
          確定履歴で登録結果の確認が必要な予定案が{counts.Plans}件あります。
        </p>
      )}
      {counts.Tasks > 0 && (
        <p>To Do の登録履歴で確認が必要なタスクが{counts.Tasks}件あります。</p>
      )}
    </div>
  );
}
