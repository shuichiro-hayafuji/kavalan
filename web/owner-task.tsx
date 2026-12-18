import { useEffect, useRef, useState } from "react";
import { post } from "./api";

type Request = {
  Key: string;
  Task: { Title: string; Due: string; ReceiptOnly: true };
};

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
export function useOwnerTask(owner: boolean) {
  const [available, setAvailable] = useState(false);
  const [title, setTitle] = useState("");
  const [due, setDue] = useState("");
  const [sending, setSending] = useState(false);
  const [notice, setNotice] = useState("");
  const [pending, setPending] = useState<Request>();
  const active = useRef(false);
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
      setNotice("登録できませんでした。内容を確認して再試行してください。");
      setPending(undefined);
    } else {
      setNotice(
        "登録結果は未確認です。再読み込みせずに同じ依頼で再試行してください。登録済みの可能性がある場合は照合だけを行います。",
      );
    }
    active.current = false;
    setSending(false);
  }
  if (!available) return null;
  return (
    <details>
      <summary>Microsoft To Do にタスクを登録</summary>
      <p>専用リスト「KAVALAN」に追加します。予定は作成しません。</p>
      <form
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
          {sending
            ? "確認中…"
            : pending
              ? "同じ依頼で再試行"
              : "タスクを登録"}
        </button>
      </form>
      <p role="status">{notice}</p>
    </details>
  );
}
