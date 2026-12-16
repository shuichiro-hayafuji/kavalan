import { FactEvidence } from "./fact-evidence";
import { calendarRange, calendarDate, yen } from "./api";
type Gap = { Date: string; Additional: number };
type DailyRate = { Start: string; End: string; Days: number; Yen: number };
type RoomLimit = {
  WithinDaily?: DailyRate[];
  Feasible: boolean;
  Maximum: number;
  WithinBudget: number;
  Boundary: string;
  CurrentTotal: number;
  CurrentDeadline: string;
  MinimumTotal: number;
  Deadlines: Gap[] | null;
  DebitRisk: Gap | null;
};
export type UnknownBreakdown = {
  UnknownFacts: number;
  Unknown: {
    Income: number;
    Debit: number;
    MissingAmount: number;
    Zero: number;
    Undated: number;
  };
};
export type SpendingRoom = RoomLimit &
  UnknownBreakdown & {
    Draft?: boolean;
    Simulation?: {
      TrialNet: number | null;
      HeldTrial: number | null;
      AvailableFrom: string;
      BeforeAvailable: number;
      ExcludeEstimatedIncome: boolean;
      Moves: { BudgetID: string; Payment: string; Amount: number; Fee: number }[] | null;
      MoveCategories: Record<string, string> | null;
    };
    Delays?: { Original: string; Category: string; Date: string; Exclude: boolean }[];
    BudgetDaily?: DailyRate[];
    Category: string;
    Start: string;
    End: string;
    Through: string;
    Mode: string;
    Payment: string;
    Limit: number;
    Spent: number;
    Remaining: number;
    WithoutIncome?: RoomLimit;
    EstimatedIncomes: number;
    UndatedBudgets: number;
  };
function DailyRates({ rates, title }: { rates: DailyRate[]; title: string }) {
  return (
    <div>
      <strong>{title}</strong>
      {rates.map((d) => (
        <p key={d.Start}>
          {d.Start === d.End
            ? calendarDate(d.Start)
            : calendarRange(d.Start, d.End)}
          （{d.Days}日間）
          <br />
          <b>1日 {yen(d.Yen)}</b>
        </p>
      ))}
    </div>
  );
}
export function RoomCard({
  room: r,
  version,
}: {
  room: SpendingRoom;
  version: string;
}) {
  const sim = r.Simulation;
  return (
    <article>
      <h3>
        {r.Category} ・ {r.Start} 〜 {r.End}
      </h3>
      {sim && (
        <>
          <strong>この上限に使った試算条件</strong>
          {sim.ExcludeEstimatedIncome && <p>見込み入金はすべて除外</p>}
          {sim.TrialNet && <p>{sim.AvailableFrom} 副業手取り {yen(sim.TrialNet)} を仮に加算</p>}
          {sim.HeldTrial && <p>{sim.AvailableFrom} 副業手取り {yen(sim.HeldTrial)} は同日同額の入金と重なるため保留</p>}
          {sim.Moves?.map(m => (
            <p key={m.BudgetID}>
              {sim.MoveCategories?.[m.BudgetID]} {yen(m.Amount)} を振替<br />
              {m.Payment} 引落 {yen(m.Amount + m.Fee)}（手数料 {yen(m.Fee)} 込み）
            </p>
          ))}
          {sim.BeforeAvailable > 0 && <p>残りを使わなくても {sim.AvailableFrom} より前に {yen(sim.BeforeAvailable)} 不足</p>}
          <small>試算の入出金は予算を採用しても登録されません。</small>
        </>
      )}
      {!!r.Delays?.length && (
        <>
          <strong>この上限に使った入金条件</strong>
          {r.Delays.map((d, i) => (
            <p key={i}>{d.Category} {d.Original} → {d.Exclude ? "期間内の入金なし" : d.Date}</p>
          ))}
          <small>ほかの入金は予定どおりです。登録内容は変わりません。</small>
        </>
      )}
      {r.UnknownFacts > 0 && (
        <div>
          <strong>試算に含めていない入出金　{r.UnknownFacts}件</strong>
          <UnknownDetails data={r} version={version} />
        </div>
      )}
      {r.BudgetDaily && (
        <>
          <DailyRates
            rates={r.BudgetDaily}
            title={"予算を維持 ・ 残り" + yen(r.Remaining)}
          />
          {r.CurrentTotal > 0 && (
            <p>
              予算を維持するには全期間で手取り{yen(r.CurrentTotal)}
              が必要です{sim || r.Delays?.length ? "（上記の入金条件）" : "（見込み入金を含む）"}。
            </p>
          )}
          <hr />
        </>
      )}
      {r.WithoutIncome && <h4>見込み入金を含む場合</h4>}
      <Limit room={r} draft={r.Draft} />
      {r.WithoutIncome && (
        <>
          <hr />
          <h4>見込み入金を除いた場合</h4>
          <Limit room={r.WithoutIncome} draft={r.Draft} />
        </>
      )}
      <hr />
      <p>
        予算 {yen(r.Limit)} ・ 利用済み {yen(r.Spent)}
      </p>
      <p>
        {r.Mode === "daily" ? "日割り" : r.Mode === "hold" ? "残額をまとめて確保する想定" : r.Payment + " に一括"}
        で計算。他の予算を維持して {r.Through} まで確認しました。
      </p>
      <small>
        見込み入金 {r.EstimatedIncomes}件。未配分の予算 {r.UndatedBudgets}
        件は対象外です。
        {r.WithoutIncome &&
          r.UnknownFacts > 0 &&
          "未確認の入出金はどちらの試算にも含みません。"}
      </small>
    </article>
  );
}

function Limit({ room: r, draft }: { room: RoomLimit; draft?: boolean }) {
  return (
    <>
      {r.Feasible ? (
        <>
          <strong>予算内であと使える額　{yen(r.WithinBudget)}</strong>
          {r.WithinDaily && (
            <DailyRates
              rates={r.WithinDaily}
              title="予算内で使える日額"
            />
          )}
          <p>
            日末残高で見た上限　{yen(r.Maximum)}
            <br />
            上限を1円超えると {r.Boundary} に不足します。
          </p>
          {r.DebitRisk && (
            <p>
              上限まで使い、出金が先なら {r.DebitRisk.Date} に一時的に
              {yen(r.DebitRisk.Additional)}不足します。
            </p>
          )}
        </>
      ) : (
        <>
          <strong>残りを使わなくても必要な手取り　{yen(r.MinimumTotal)}</strong>
          {r.Deadlines?.[0] && (
            <p>
              {r.Deadlines[0].Date} までにまず{yen(r.Deadlines[0].Additional)}
              必要です。
            </p>
          )}
          <details>
            <summary>不足を補う期限</summary>
            {r.Deadlines?.map((d) => (
              <p key={d.Date}>
                {d.Date} までに追加 {yen(d.Additional)}
              </p>
            ))}
          </details>
        </>
      )}
      <p>
        {draft ? "未保存の案" : "現行予算"}で必要な手取り　{yen(r.CurrentTotal)}
        {r.CurrentDeadline && (
          <>
            <br />
            最初の不足日　{r.CurrentDeadline}
          </>
        )}
      </p>
    </>
  );
}

export function roomChoices(r: SpendingRoom): string[] {
  const choices: string[] = [];
  if (r.Draft || !r.Feasible) return choices;
  const alt = r.WithoutIncome;
  if (r.Spent + r.Maximum !== r.Limit)
    choices.push(alt ? "見込み入金を含む上限で試算して" : "この上限で試算して");
  if (
    alt?.Feasible &&
    alt.Maximum !== r.Maximum &&
    r.Spent + alt.Maximum !== r.Limit
  )
    choices.push("見込み入金を除いた上限で試算して");
  return choices;
}

export function UnknownDetails({
  through,
  data,
  version,
  separate,
  expenses,
  scope,
}: {
  through?: string;
  data: Pick<UnknownBreakdown, "Unknown">;
  version: string;
  separate?: boolean;
  expenses?: boolean;
  scope?: { Card: string; Month: string };
}) {
  const u = data.Unknown;
  return (
    <>
      <p>
        入金 {u.Income}件 ・ 出金 {u.Debit}件 ・ 金額不明 {u.MissingAmount}件
        {u.Zero > 0 && " ・ 0円 " + u.Zero + "件"}
        {u.Undated > 0 && (
          <>
            <br />
            うち日付未定 {u.Undated}件
          </>
        )}
      </p>
      {version && (
        <FactEvidence
          key={JSON.stringify([version, separate, scope, expenses, through])}
          through={through}
          expenses={expenses}
          separate={separate}
          scope={scope}
          query={{ Kind: "room_unknown", Category: "", Start: "", End: "" }}
          version={version}
        />
      )}
    </>
  );
}
