import { apiFetch } from "./transport";
import { type MealCoverage, intake, MealDetails } from "./meal-coverage";
import { useEffect, useState } from "react";
import { post } from "./api";
type Goal = {
  Mode: string;
  HeightMM: number;
  Burn: number;
  Target: number;
  Aim: number;
  Low: number;
  High: number;
};
type Day = MealCoverage & {
  Date: string;
  Grams: number;
  Burn: number;
  Target: number;
};
type Finding = { Label: string; Share: number; Count: number; Kcal: number };
type Health = {
  Date: string;
  Start: string;
  End: string;
  Revision: number;
  Effective: string;
  Range: string;
  Count: number;
  Average: number;
  Goal: Goal;
  Days: Day[];
  Pace: {
    Next: string;
    NextGrams: number;
    Last: string;
    LastGrams: number;
    Samples: number;
    Arrival: string;
    Reason: string;
  };
  Summary: {
    Kcal: number;
    ComparedKcal: number;
    Recorded: number;
    MealDays: number;
    Days: number;
    Target: number;
    Burn: number;
    VsBurn: number;
    VsTarget: number;
  };
  Meals: Finding[] | null;
  Foods: Finding[] | null;
};
type Proposal = { Grams: number; Date: string; Target: number; Burn: number };
type Request = {
  Date: string;
  Revision: number;
  Goal: Goal;
  OperationID: string;
};
const kg = (g: number) => (g ? g / 1000 + " kg" : "未測定");
const sign = (n: number) => (n > 0 ? "+" : "") + n + " kcal";
const amount = (v: number, unit = 1) => (v ? String(v / unit) : "");
const scaled = (s: string, f = 1) =>
  /^\d+(\.\d+)?$/.test(s) &&
  Math.abs(Number(s) * f - Math.round(Number(s) * f)) < 1e-7
    ? Math.round(Number(s) * f)
    : 0;
function GoalEditor({
  view: h,
  close,
}: {
  view: Health;
  close: (saved: boolean) => void;
}) {
  const g = h.Goal;
  const [mode, setMode] = useState(g.Mode || "maintain");
  const [height, setHeight] = useState(amount(g.HeightMM, 10));
  const [burn, setBurn] = useState(amount(g.Burn));
  const [target, setTarget] = useState(amount(g.Target));
  const [aim, setAim] = useState(amount(g.Aim, 1000));
  const [low, setLow] = useState(amount(g.Low, 1000));
  const [high, setHigh] = useState(amount(g.High, 1000));
  const [proposal, show] = useState<Proposal>();
  const [busy, lock] = useState(false);
  const [error, warn] = useState("");
  const [pending, retry] = useState<Request>();
  const loss = mode === "loss";
  const goal = {
    HeightMM: scaled(height, 10),
    Mode: mode,
    Burn: scaled(burn),
    Target: scaled(target),
    Aim: loss ? scaled(aim, 1000) : 0,
    Low: loss ? 0 : scaled(low, 1000),
    High: loss ? 0 : scaled(high, 1000),
  };
  const ok =
    goal.HeightMM > 0 &&
    goal.Burn > 0 &&
    goal.Target > 0 &&
    (loss ? goal.Aim > 0 : goal.Low > 0 && goal.High >= goal.Low);
  function input(label: string, value: string, set: (s: string) => void) {
    return (
      <label>
        {label}
        <input
          value={value}
          inputMode="decimal"
          onChange={(e) => set(e.target.value)}
        />
      </label>
    );
  }
  async function estimate() {
    lock(true);
    warn("");
    show(undefined);
    try {
      show(
        await post<Proposal>("health/estimate", {
          Date: h.Date,
          Revision: h.Revision,
          Mode: mode,
          HeightMM: goal.HeightMM,
        }),
      );
    } catch (e) {
      warn(
        String(e) === "Error: 409"
          ? "別の更新があります。閉じて再読み込みしてください。"
          : "目安を計算できません。直近7日の体重と試算条件を確認してください。",
      );
    } finally {
      lock(false);
    }
  }
  async function save() {
    lock(true);
    warn("");
    const request = pending ?? {
      Date: h.Date,
      Revision: h.Revision,
      Goal: goal,
      OperationID: crypto.randomUUID(),
    };
    try {
      await post("day", request);
      close(true);
    } catch (e) {
      if (String(e) === "Error: 409" || String(e) === "Error: 422") {
        warn("入力値と最新の記録を確認してください。");
        retry(undefined);
      } else {
        warn("保存結果が不明です。同じ内容で再試行できます。");
        retry(request);
      }
    } finally {
      lock(false);
    }
  }
  return (
    <article>
      <h2>{h.Date} からの目標</h2>
      <p>次の変更日まで適用します。同じ日の設定は上書きします。</p>
      <fieldset disabled={busy || !!pending}>
        <label>
          管理方法
          <select
            value={mode}
            onChange={(e) => {
              setMode(e.target.value);
              show(undefined);
            }}
          >
            <option value="maintain">維持期</option>
            <option value="loss">減量中</option>
          </select>
        </label>
        {loss ? (
          input("目標体重（kg）", aim, setAim)
        ) : (
          <>
            {input("下限（kg）", low, setLow)}
            {input("上限（kg）", high, setHigh)}
          </>
        )}
        {input("身長（cm）", height, (s) => {
          setHeight(s);
          show(undefined);
        })}
        <button disabled={!goal.HeightMM} onClick={estimate}>
          摂取量の目安を試算
        </button>
        <small>
          架空の成人用です。体表面積と仮の活動量で概算します。実際の食事管理には使用できません。
        </small>
        <details>
          <summary>試算条件</summary>身長120〜230 cm、7日以内の測定、BMI
          18.5以上35未満（減量は22以上）。消費量は体表面積 × 37 × 24 ×
          1.5、摂取量は維持期100%、減量中95%で仮置きします。
        </details>
        {proposal && (
          <div className="proposal">
            <p>
              {proposal.Date} の {kg(proposal.Grams)} で試算
              <br />
              消費 {proposal.Burn} ／ 摂取 {proposal.Target} kcal
            </p>
            <button
              onClick={() => {
                setBurn(String(proposal.Burn));
                setTarget(String(proposal.Target));
              }}
            >
              目安を入力欄に反映
            </button>
          </div>
        )}
        {input("1日の推定消費量（kcal）", burn, setBurn)}
        {input("1日の摂取目標（kcal）", target, setTarget)}
      </fieldset>
      {error && <p role="alert">{error}</p>}
      <div className="payment">
        <button disabled={busy || !!pending} onClick={() => close(false)}>
          キャンセル
        </button>
        <button className="primary" disabled={!ok || busy} onClick={save}>
          {pending ? "保存結果を確認" : "目標を確定"}
        </button>
      </div>
    </article>
  );
}
function Ranking({ title, rows }: { title: string; rows: Finding[] | null }) {
  return (
    <article>
      <h2>{title}</h2>
      {rows?.length ? (
        rows.map((f) => (
          <div key={f.Label} className="finding">
            <span>
              {f.Label}
              {f.Count > 1 && " ・ " + f.Count + "食"}
            </span>
            <b>{f.Kcal} kcal</b>
            <progress max={100} value={f.Share} />
            <small>{f.Share}%</small>
          </div>
        ))
      ) : (
        <p>該当する記録がありません。</p>
      )}
    </article>
  );
}
export function HealthView({
  date,
  close,
}: {
  date: string;
  close: (d: string) => void;
}) {
  const [day, select] = useState(date);
  const [view, set] = useState<Health>();
  const [version, refresh] = useState(0);
  const [editing, edit] = useState(false);
  const [error, warn] = useState("");
  useEffect(() => {
    let active = true;
    set(undefined);
    warn("");
    if (day)
      apiFetch("/v1/health?date=" + encodeURIComponent(day))
        .then((r) => {
          if (!r.ok) throw Error();
          return r.json();
        })
        .then((data) => {
          if (active) set(data);
        })
        .catch(() => {
          if (active) warn("週の記録を取得できませんでした。");
        });
    return () => {
      active = false;
    };
  }, [day, version]);
  const h = view?.Date === day ? view : undefined;
  function move(n: number) {
    const d = new Date(day + "T00:00:00Z");
    d.setUTCDate(d.getUTCDate() + n);
    select(d.toISOString().slice(0, 10));
  }
  return (
    <main className="intake diary health">
      <header>
        <div>
          <small>KAVALAN{KAVALAN_DEMO ? "　/　DEMO" : "　/　本人用"}</small>
          <h1>週の振り返り</h1>
        </div>
        <button disabled={editing} onClick={() => close(day || date)}>
          日々の記録
        </button>
      </header>
      <section>
        <fieldset disabled={editing} className="when">
          <label>
            基準日
            <input
              type="date"
              min="0002-01-01"
              max="9998-12-31"
              value={day}
              onChange={(e) => select(e.target.value)}
            />
          </label>
          <button disabled={!h} onClick={() => move(-7)}>
            前週
          </button>
          <button disabled={!h} onClick={() => move(7)}>
            翌週
          </button>
        </fieldset>
        {error && (
          <p role="alert">
            {error}
            <button onClick={() => refresh((v) => v + 1)}>再読み込み</button>
          </p>
        )}
        {h &&
          (editing ? (
            <GoalEditor
              view={h}
              close={() => {
                edit(false);
                refresh((v) => v + 1);
              }}
            />
          ) : (
            <Week h={h} edit={() => edit(true)} close={close} />
          ))}
      </section>
    </main>
  );
}
function Week({
  h,
  edit,
  close,
}: {
  h: Health;
  edit: () => void;
  close: (s: string) => void;
}) {
  const s = h.Summary,
    p = h.Pace,
    g = h.Goal;
  return (
    <>
      <small>
        {h.Start} 〜 {h.End}
      </small>
      <div className="summary">
        <div>
          平均体重 ・ {h.Count}日<b>{kg(h.Average)}</b>
          {h.Range}
        </div>
        <div>
          摂取量
          {s.Recorded > 0 && h.Days.some((d) => d.Partial)
            ? " ・ 記録した分のみ"
            : ""}
          <b>
            {s.Recorded ? s.Kcal + " kcal" : s.MealDays ? "kcal不明" : "未記録"}
          </b>
        </div>
      </div>
      <p>
        食事の記録 {s.MealDays}日 ・ 集計 {s.Recorded}日
      </p>
      <h2>体重と摂取量</h2>
      <small>日付を開くと内訳を確認できます。＊は記録した分のみ。</small>
      {h.Days.map((d, i) => (
        <details key={d.Date}>
          <summary>
            <span>
              {d.Date.slice(5).replace("-", "/")} {"月火水木金土日"[i]}
            </span>
            <span>{kg(d.Grams)}</span>
            <span>{intake(d)}</span>
          </summary>
          <MealDetails day={d} />
          <p>
            {d.Target
              ? "推定消費 " + d.Burn + " ／ 目標 " + d.Target + " kcal"
              : "目標未設定"}
          </p>
          {d.Target > 0 && d.Known && !d.Partial && (
            <p>
              消費との差 {sign(d.Kcal - d.Burn)}
              <br />
              目標との差 {sign(d.Kcal - d.Target)}
            </p>
          )}
          <button onClick={() => close(d.Date)}>{d.Date} の記録へ</button>
        </details>
      ))}
      <article>
        <h2>カロリー収支 ・ {s.Days}日分</h2>
        {s.Days > 0 && (
          <>
            <p>
              摂取 {s.ComparedKcal} ／ 消費 {s.Burn} ／ 目標 {s.Target} kcal
            </p>
            <b>
              消費との差 {sign(s.VsBurn)}
              <br />
              目標との差 {sign(s.VsTarget)}
            </b>
          </>
        )}
        <p>
          目標があり、食事の記録がそろった日だけで比較します。プラスは摂取量が比較対象を上回った分です。
        </p>
        {h.Effective && (
          <p>
            {h.Effective} から
            {g.Mode === "loss"
              ? "減量中 ・ 目標 " + kg(g.Aim)
              : "維持期 ・ " + kg(g.Low) + " 〜 " + kg(g.High)}
            <br />
            推定消費 {g.Burn} ／ 摂取目標 {g.Target} kcal
          </p>
        )}
        <button onClick={edit}>
          {h.Effective ? "目標を変更" : "目標を設定"}
        </button>
      </article>
      <article>
        <h2>今のペースが続いたら</h2>
        <p>基準日までの28日間に{p.Samples}回測定。直近の体重からの目安です。</p>
        {p.Next && (
          <b>
            {p.Next} 頃に約 {kg(Math.round(p.NextGrams / 100) * 100)}
          </b>
        )}
        {p.Arrival && <p>目標到達の目安　{p.Arrival}</p>}
        <p>{p.Reason}</p>
      </article>
      <small>
        以下は週に記録した摂取量に対する割合です。未確認の品目は除きます。
      </small>
      <Ranking title="摂取量が多かった食事" rows={h.Meals} />
      <Ranking title="繰り返し摂った食品・飲み物" rows={h.Foods} />
    </>
  );
}
