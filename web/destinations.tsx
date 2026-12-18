import { useState } from "react";
import { post } from "./api";

type Row = { Name: string; Read: string; Target: string; Permission: string };
type Inspection = { Configured: boolean; Calendar: Row; ToDo: Row };

export async function inspectDestinations() {
  const result = await post<Inspection>("day/destinations", {});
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
  return result;
}

export function Destinations() {
  const [result, setResult] = useState<Inspection>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  async function inspect() {
    setResult(undefined);
    setBusy(true);
    setFailed(false);
    try {
      setResult(await inspectDestinations());
    } catch {
      setFailed(true);
    } finally {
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
      {failed && (
        <p role="alert">
          確認できませんでした。通信状態を確認して再試行してください。
        </p>
      )}
      {result && (
        <>
          {!result.Configured && <p>Microsoft との接続は未設定です。</p>}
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
