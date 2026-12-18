import { useState } from "react";
import { post } from "./api";
type Candidate = {
  Intent: "task" | "schedule" | "clarify";
  Title: string;
  Due: string;
};

export function TaskInput({
  ai = false,
  apply,
  lock,
  clearNotice,
}: {
  ai?: boolean;
  apply: (v: Candidate) => void;
  lock?: (busy: boolean) => void;
  clearNotice: () => void;
}) {
  const [parsing, setParsing] = useState(false);
  const [request, setRequest] = useState("");
  const [suggestion, setSuggestion] = useState<Candidate>();
  const [issue, setIssue] = useState("");
  async function suggest(remote: boolean) {
    setParsing(true);
    lock?.(true);
    setIssue("");
    setSuggestion(undefined);
    clearNotice();
    try {
      const v = await post<Candidate>(
        remote ? "day/task-extract" : "day/task-line",
        { Text: request },
        remote,
      );
      if (v.Intent === "task") setSuggestion(v);
      else if (v.Intent === "schedule")
        setIssue(
          KAVALAN_DEMO
            ? "時間を確保する場合は「文章から予定を入力」か「既存のタスクを予定に入れる」を使ってください。"
            : "時間を確保する場合は「予定を組む」を使ってください。",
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
      lock?.(false);
      setParsing(false);
    }
  }
  return (
    <details>
      <summary>文章からタスクを入力</summary>
      <label>
        タスク1件の依頼
        <input
          disabled={parsing}
          aria-label="タスク1件の依頼"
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
      <button
        type="button"
        disabled={parsing || !request.trim()}
        onClick={() => suggest(false)}
      >
        AIを使わず整理
      </button>
      {ai && (
        <>
          <small>この依頼文だけをChatGPTに送信します。</small>
          <button
            type="button"
            disabled={parsing || !request.trim()}
            onClick={() => suggest(true)}
          >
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
            type="button"
            onClick={() => {
              apply(suggestion);
              setSuggestion(undefined);
              setRequest("");
            }}
          >
            タスク候補を反映
          </button>
        </article>
      )}
    </details>
  );
}
