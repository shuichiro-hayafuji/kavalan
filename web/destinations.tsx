import { post } from "./api";
import { useEffect, useState } from "react";
import { apiFetch } from "./transport";
import { authorizeURL, microsoftRequest } from "./microsoft";

type Row = { Name: string; Read: string; Target: string; Permission: string };
type Inspection = { Configured: boolean; Calendar: Row; ToDo: Row };

export async function inspectDestinations() {
  const res = await apiFetch("/v1/day/destinations", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!res.ok) throw Error("inspection");
  const result: Inspection = await res.json();
  if (
    typeof result.Configured !== "boolean" ||
    ![result.Calendar, result.ToDo].every(
      (row) =>
        row &&
        [row.Name, row.Read, row.Target, row.Permission].every(
          (v) => typeof v === "string" && v.length > 0,
        ),
    )
  )
    throw Error("inspection");
  return {
    ...result,
    canLink: res.headers.get("X-Kavalan-Microsoft") === "read",
  };
}

// 端末を切り替えた後は、以前の照会結果で新しい権限を上書きしない。
export function useDayAccess(
  enabled: boolean,
  kind: "calendar" | "task",
  revision: number,
) {
  const [allowed, setAllowed] = useState(false);
  useEffect(() => {
    setAllowed(false);
    if (!enabled) return;
    let latest = 0;
    async function check() {
      const id = ++latest;
      const value = await post<boolean>("day/" + kind + "-access", {}).catch(
        () => false,
      );
      if (id === latest) setAllowed(value === true);
    }
    function visible() {
      if (!document.hidden) void check();
    }
    void check();
    window.addEventListener("focus", check);
    document.addEventListener("visibilitychange", visible);
    return () => {
      latest++;
      window.removeEventListener("focus", check);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [enabled, kind, revision]);
  return enabled && allowed;
}

export function Destinations({ onChange }: { onChange: () => void }) {
  const [result, setResult] =
    useState<Awaited<ReturnType<typeof inspectDestinations>>>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  async function link(action: "start" | "disconnect") {
    setBusy(true);
    setFailed(false);
    setNotice("");
    try {
      const r = await microsoftRequest(action);
      if (action === "start") {
        location.assign(authorizeURL((await r.json()).URL, location.origin));
        return;
      }
      setNotice("KAVALAN から切断しました。Microsoft 側の同意は残ります。");
    } catch {
      setNotice(
        "接続状態を確認できません。保存先と権限をもう一度確認してください。",
      );
    }
    onChange();
    setResult(undefined);
    setBusy(false);
  }
  async function inspect() {
    setNotice("");
    setResult(undefined);
    setBusy(true);
    setFailed(false);
    try {
      setResult(await inspectDestinations());
    } catch {
      setFailed(true);
    } finally {
      onChange();
      setBusy(false);
    }
  }
  return (
    <details>
      <summary>予定とタスクの保存先</summary>
      <p>
        Microsoft
        に接続済みの場合、予定表とリストの設定を読み取ります。予定やタスクの登録は行いません。
      </p>
      <button type="button" disabled={busy} onClick={inspect}>
        {busy ? "確認中…" : "保存先と権限を確認"}
      </button>
      {notice && <p role="status">{notice}</p>}
      {failed && (
        <p role="alert">
          確認できませんでした。通信状態を確認して再試行してください。
        </p>
      )}
      {result && (
        <>
          {!result.Configured && <p>Microsoft との接続は未設定です。</p>}
          {result.canLink && (
            <section>
              <p>
                Microsoft
                の画面に移動して、予定表とタスクリストの読み取りを許可します。開始すると現在の接続が切れます。入力中の内容は先に保存してください。
              </p>
              <button
                type="button"
                disabled={busy}
                onClick={() => link("start")}
              >
                {result.Configured
                  ? "読み取り専用で再連携"
                  : "読み取り専用で連携"}
              </button>
              {result.Configured && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => link("disconnect")}
                >
                  KAVALAN から切断
                </button>
              )}
            </section>
          )}
          {[result.Calendar, result.ToDo].map((row) => (
            <article key={row.Name}>
              <strong>{row.Name}</strong>
              <p>読み取り　{row.Read}</p>
              <p>保存先　{row.Target}</p>
              <p>必要な委任権限　{row.Permission}</p>
            </article>
          ))}
          <p>この確認では実際の書き込みと登録後の再取得は検証していません。</p>
        </>
      )}
    </details>
  );
}
