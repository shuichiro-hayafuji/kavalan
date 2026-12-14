import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";

type Period = { FirstGap: string; MaxGap: number };
type Report = { Forecast: { Days: { Closing: number }[]; Periods: Period[] } };
type Diff = { Category: string; Before: number; After: number; Delta: number };
type Proposal = {
  Result: { Current: Report; Proposed: Report; Differences: Diff[] };
};
type Reply = {
  Revision: number;
  Version: string;
  Text: string;
  Proposals: Proposal[] | null;
};
type Message = { user?: boolean; text: string; reply?: Reply };
type Budget = { Category: string; Limit: number };
type Token = {
  ThreadID: string;
  Revision: number;
  Version: string;
  OperationID: string;
  Number: number;
};
const yen = (n: number) => n.toLocaleString("ja-JP") + "円";
const date = (s: string) =>
  s ? Number(s.slice(5, 7)) + "月" + Number(s.slice(8)) + "日" : "なし";
const final = (r: Report) => yen(r.Forecast.Days.at(-1)!.Closing);
const gap = (r: Report) => r.Forecast.Periods[0];
async function post<T>(path: string, body: unknown): Promise<T> {
  const res = await fetch("/v1/" + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}

function Card({
  proposal,
  apply,
  disabled,
}: {
  proposal: Proposal;
  apply: () => void;
  disabled: boolean;
}) {
  const { Current: a, Proposed: b, Differences: diffs } = proposal.Result;
  if (!diffs.length) return null;
  const rows = [
    ...diffs.map((d) => [d.Category, yen(d.Before), yen(d.After)]),
    ["最初の不足日", date(gap(a).FirstGap), date(gap(b).FirstGap)],
    ["最大不足額", yen(gap(a).MaxGap), yen(gap(b).MaxGap)],
    ["4月14日残高", final(a), final(b)],
  ];
  return (
    <article>
      <h2>予算案の比較</h2>
      <table>
        <thead>
          <tr>
            <th>項目</th>
            <th>現行</th>
            <th>変更案</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, x, y]) => (
            <tr key={name}>
              <th>{name}</th>
              <td>{x}</td>
              <td>{y}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <button className="primary" disabled={disabled} onClick={apply}>
        予算に反映
      </button>
    </article>
  );
}

function App() {
  const [budgets, setBudgets] = useState<Budget[]>([]);
  const [messages, setMessages] = useState<Message[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState<Token | null>(null);
  const [thread, setThread] = useState({ ThreadID: "", Revision: 0 });
  const bottom = useRef<HTMLDivElement>(null);

  async function refresh() {
    const data = await post<{ Budgets: Budget[] }>("consult/query", {
      Kind: "budgets",
      Start: "2032-03-15",
      End: "2032-04-14",
    });
    setBudgets(data.Budgets);
  }
  useEffect(() => {
    refresh().catch(() => setError("予算を取得できませんでした。"));
  }, []);
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" });
  }, [messages, busy, error]);
  function reset() {
    setThread({ ThreadID: "", Revision: 0 });
    setMessages([]);
    setInput("");
    setError("");
    setRetry(null);
    refresh().catch(() => setError("予算を取得できませんでした。"));
  }
  async function send(q: string) {
    if (busy || !q.trim() || retry || error) return;
    setBusy(true);
    setInput("");
    setMessages((m) => [...m, { text: q, user: true }]);
    try {
      const id =
        thread.ThreadID ||
        (await post<{ ThreadID: string }>("threads", {})).ThreadID;
      const reply = await post<Reply>("consult/chat", {
        ThreadID: id,
        Revision: thread.Revision,
        Question: q,
      });
      setThread({ ThreadID: id, Revision: reply.Revision });
      setMessages((m) => [...m, { text: reply.Text, reply }]);
    } catch {
      setError("回答を取得できませんでした。新しい相談を始めてください。");
    } finally {
      setBusy(false);
    }
  }
  async function adopt(token: Token) {
    if (busy) return;
    setBusy(true);
    setRetry(null);
    setError("");
    try {
      const result = await post<{ Differences: Diff[]; Current: Report }>(
        "confirm",
        token,
      );
      setThread({ ThreadID: "", Revision: 0 });
      setMessages((m) => [
        ...m,
        {
          text:
            result.Differences.map(
              (d) => d.Category + "を" + yen(d.After) + "に変更しました。",
            ).join("") +
            "4月14日の残高見込みは" +
            final(result.Current) +
            "です。",
        },
      ]);
      await refresh().catch(() =>
        setError("反映済みです。最新の予算を再読み込みしてください。"),
      );
    } catch (e) {
      if (e instanceof Error && ["409", "404", "422"].includes(e.message)) {
        setError("この案は反映できません。最新の予算で相談し直してください。");
      } else {
        setRetry(token);
        setError("通信が途切れました。同じ操作で結果を確認できます。");
      }
    } finally {
      setBusy(false);
    }
  }
  return (
    <main>
      <header>
        <div>
          <small>KAVALAN　/　DEMO</small>
          <h1>予算を相談</h1>
        </div>
        <button disabled={busy} onClick={reset}>
          ＋ 新しい相談
        </button>
      </header>
      <div className="context">
        <strong>3月15日〜4月14日</strong>
        <span>架空データ・模擬応答</span>
      </div>
      <section aria-live="polite">
        <div className="summary">
          {budgets.map((b) => (
            <div key={b.Category}>
              {b.Category}
              <b>{yen(b.Limit)}</b>
            </div>
          ))}
        </div>
        <p>
          どの予算を調整しましょうか？
          <br />
          変更後の金額を教えてください。
        </p>
        {!messages.length && (
          <button
            className="example"
            disabled={busy}
            onClick={() => send("交際費を14,800円にしたら？")}
          >
            交際費を14,800円にしたら？ ↗
          </button>
        )}
        {messages.map(({ user, text, reply }, i) => (
          <div key={i} className={user ? "user" : "answer"}>
            <p>{text}</p>
            {reply?.Proposals?.map((p, j) => (
              <Card
                key={j}
                proposal={p}
                disabled={busy || !!error || i !== messages.length - 1}
                apply={() =>
                  adopt({
                    ...thread,
                    Version: reply.Version,
                    Number: j + 1,
                    OperationID: crypto.randomUUID(),
                  })
                }
              />
            ))}
          </div>
        ))}
        {busy && <p>計算しています…</p>}
        {error && (
          <div role="alert">
            {error}
            <button
              onClick={() => (retry ? adopt(retry) : reset())}
              disabled={busy}
            >
              {retry ? "結果を確認" : "再読み込み"}
            </button>
          </div>
        )}
        <div ref={bottom} />
      </section>
      <footer>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            send(input);
          }}
        >
          <input
            aria-label="予算を相談"
            maxLength={500}
            placeholder="費目と金額を入力"
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <button aria-label="送信" disabled={busy || !!error || !input.trim()}>
            ↑
          </button>
        </form>
        <small>デモ用の数字を入力してください。外部AIには送信しません。</small>
      </footer>
    </main>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
