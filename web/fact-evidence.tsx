import { createContext, useContext, useState } from "react";
import { post, yen } from "./api";

export type FactQuery = {
  Kind: "facts" | "room_unknown";
  Start: string;
  End: string;
  Category: string;
};
export const PendingEdit = createContext<{ version: string; open: (key: string) => void } | null>(null);
type Row = {
  PendingKey?: string;
  TrialDebit?: boolean;
  Role: string;
  Category: string;
  Date: string;
  Confidence: string;
  Reason: string;
  Yen: number | null;
  Group: number;
  Outside: boolean;
};

export function FactEvidence({
  query,
  version,
  through,
  expenses = false,
  separate = false,
  scope,
}: {
  through?: string;
  expenses?: boolean;
  separate?: boolean;
  scope?: { Card: string; Month: string };
  query: FactQuery;
  version: string;
}) {
  const editor = useContext(PendingEdit);
  const [rows, setRows] = useState<Row[]>();
  const [busy, setBusy] = useState(false);
  const [warning, setWarning] = useState("");
  async function toggle() {
    if (busy) return;
    if (rows) {
      setRows(undefined);
      return;
    }
    setBusy(true);
    setWarning("");
    try {
      setRows(
        await post<Row[]>("consult/evidence", {
          Version: version,
          Through: through,
          Query: query,
          IncludeAwaitingExpenses: expenses,
          SeparatePendingCards: separate,
          PendingScope: scope,
        }),
      );
    } catch (e) {
      setWarning(
        e instanceof Error && e.message === "409"
          ? "家計が更新されました。最新の記録で相談し直してください。"
          : "内訳を読み込めませんでした。もう一度お試しください。",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <div>
      <button onClick={toggle} disabled={busy} aria-expanded={!!rows}>
        {busy
          ? "読み込み中…"
          : rows
            ? "内訳を閉じる"
            : query.Kind === "room_unknown"
              ? "未確認の内訳を見る"
              : "計算の内訳を見る"}
      </button>
      {warning && <p role="alert">{warning}</p>}
      {rows?.length === 0 && <p>該当する入出金はありません。</p>}
      {rows?.map((r, i) => (
        <p key={i}>
          {r.Group > 0 && "照合" + r.Group + " ・ "}
          {r.Role}　{r.Date || "日付未定"}　{r.Category}
          {"　"}
          {r.Yen === null ? "金額未確認" : yen(r.Yen)}
          {"　"}
          {r.Confidence === "confirmed"
            ? "確定"
            : r.Confidence === "estimated"
              ? "見込み"
              : "未確認"}
          <br />
          <strong>
            {r.TrialDebit
              ? expenses ? "変更後のみ支出として計上" : "変更後のみ別払いとして計上"
              : r.Reason
                ? "対象外 ・ " + r.Reason
                : "残高計算に含む"}
          </strong>
          {editor?.version === version && r.PendingKey && (
            <button type="button" onClick={() => editor.open(r.PendingKey!)}>
              {r.Category}の予定を補う
            </button>
          )}
          {r.Outside && (
            <>
              <br />
              照合相手は照会範囲外です。
            </>
          )}
        </p>
      ))}
    </div>
  );
}
