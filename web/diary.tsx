import { ReceiptImage } from "./receipt-image";
import { apiFetch } from "./transport";
import { HealthView } from "./health";
import { Meals } from "./meals";
import { useEffect, useRef, useState } from "react";
import { post } from "./api";
import "./diary.css";
type Day = {
  Version: string;
  Date: string;
  Revision: number;
  Grams: number;
  Photos: { ID: string }[];
};
type Change = {
  OperationID: string;
  Revision: number;
  Date: string;
  OriginalDate?: string;
  Grams?: number;
  Photo?: string;
};
const today = () => {
  const d = new Date();
  return [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, "0"),
    String(d.getDate()).padStart(2, "0"),
  ].join("-");
};
function encode(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error());
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.readAsDataURL(file);
  });
}
export function Diary({ close, owner = false }: { owner?: boolean; close: (changed: boolean) => void }) {
  const [correcting, showCorrection] = useState(false);
  const [health, showHealth] = useState(false);
  const [meals, setMeals] = useState(false);
  const [changed, mark] = useState(false);
  const [date, changeDay] = useState(today);
  const [day, setDay] = useState<Day>();
  const [refresh, reload] = useState(0);
  const [weight, edit] = useState<string>();
  const [measured, move] = useState(date);
  const [photo, choose] = useState<File>();
  const [preview, show] = useState("");
  const [busy, lock] = useState(false);
  const [error, warn] = useState("");
  const [retry, setRetry] = useState<Change>();
  const file = useRef<HTMLInputElement>(null);
  const waiting = busy || !!retry;
  const editing = weight !== undefined || !!photo;
  const kg = Number(weight);
  const valid =
    weight !== undefined &&
    /^\d{1,3}(\.\d{1,3})?$/.test(weight) &&
    kg > 0 &&
    !!measured;
  useEffect(() => {
    if (!photo) {
      show("");
      return;
    }
    const url = URL.createObjectURL(photo);
    show(url);
    return () => URL.revokeObjectURL(url);
  }, [photo]);
  useEffect(() => {
    let current = true;
    setDay(undefined);
    warn("");
    if (!date) return;
    apiFetch("/v1/day?date=" + encodeURIComponent(date))
      .then((res) => {
        if (!res.ok) throw Error();
        return res.json();
      })
      .then((x) => {
        if (current) setDay(x);
      })
      .catch(() => {
        if (current)
          warn("記録を取得できませんでした。再読み込みしてください。");
      });
    return () => {
      current = false;
    };
  }, [date, refresh]);
  function cancel() {
    edit(undefined);
    choose(undefined);
    warn("");
  }
  async function save() {
    if (!day || busy) return;
    lock(true);
    warn("");
    try {
      const request: Change = retry ?? {
        OperationID: crypto.randomUUID(),
        Revision: day.Revision,
        Date: photo ? date : measured,
        ...(photo
          ? { Photo: await encode(photo) }
          : {
              OriginalDate: day.Grams ? date : "",
              Grams: Math.round(kg * 1000),
            }),
      };
      setRetry(request);
      await post("day", request);
      setRetry(undefined);
      cancel();
      changeDay(request.Date);
      reload((n) => n + 1);
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (["409", "422", "400"].includes(code)) {
        setRetry(undefined);
        warn(
          code === "409"
            ? "最新の記録と競合したか、すでに登録されています。入力をキャンセルし、記録を再読み込みしてください。"
            : "体重、測定日、写真の形式を確認してください。",
        );
      } else warn("保存結果を確認できません。もう一度お試しください。");
    } finally {
      lock(false);
    }
  }
  if (correcting && day)
    return (
      <Correction
        day={day}
        close={(changed) => {
          if (changed) mark(true);
          showCorrection(false);
          reload((v) => v + 1);
        }}
      />
    );
  if (health)
    return (
      <HealthView
        date={date}
        close={(d) => {
          changeDay(d);
          reload((v) => v + 1);
          showHealth(false);
        }}
      />
    );
  if (meals && day)
    return (
      <Meals
        date={date}
        photos={day.Photos.map((p) => p.ID)}
        close={(v) => {
          if (v) {
            mark(true);
            reload((n) => n + 1);
          }
          setMeals(false);
        }}
      />
    );
  return (
    <main className="intake diary">
      <header>
        <div>
          <small>{owner ? "KAVALAN" : "KAVALAN　/　DEMO"}</small>
          <h1>日々の記録</h1>
        </div>
        <button disabled={waiting || editing} onClick={() => close(changed)}>
          {owner ? "ホームに戻る" : "予算を相談"}
        </button>
      </header>
      <section>
        <fieldset disabled={waiting || editing} className="when">
          <label>
            記録日
            <input
              type="date"
              value={date}
              onChange={(e) => changeDay(e.target.value)}
            />
          </label>
          <button onClick={() => changeDay(today())}>今日</button>
          <button onClick={() => reload((n) => n + 1)}>再読み込み</button>
        </fieldset>
        <small>
          {owner
            ? "写真は本人用の記録としてサーバーに保存されます。検証中は架空の画像だけを選んでください。"
            : "架空の記録専用です。写真はローカルデモに保存します。"}
        </small>
        {day && day.Date === date && (
          <>
            <div className="diary-actions">
              <button
                disabled={waiting || editing}
                onClick={() => showCorrection(true)}
              >
                言葉で訂正
              </button>
              <button
                disabled={waiting || editing}
                onClick={() => showHealth(true)}
              >
                週の振り返り
              </button>
            </div>
            <article>
              <h2>体重</h2>
              <strong>{day.Grams ? day.Grams / 1000 + " kg" : "未測定"}</strong>
              {weight === undefined ? (
                <button
                  disabled={waiting || !!photo}
                  className="primary"
                  onClick={() => {
                    edit(day.Grams ? String(day.Grams / 1000) : "");
                    move(date);
                    warn("");
                  }}
                >
                  {day.Grams ? "体重を訂正" : "体重を入力"}
                </button>
              ) : (
                <fieldset disabled={waiting}>
                  <label>
                    測定日
                    <input
                      type="date"
                      value={measured}
                      onChange={(e) => move(e.target.value)}
                    />
                  </label>
                  <label>
                    体重（kg）
                    <input
                      autoFocus
                      inputMode="decimal"
                      placeholder="小数点以下3桁まで"
                      value={weight}
                      onChange={(e) => edit(e.target.value)}
                    />
                  </label>
                  <div>
                    <button onClick={cancel}>キャンセル</button>
                    <button
                      className="primary"
                      disabled={!valid}
                      onClick={save}
                    >
                      体重を保存
                    </button>
                  </div>
                </fieldset>
              )}
            </article>
            <article>
              <h2>食事</h2>
              <button
                className="primary"
                disabled={waiting || editing}
                onClick={() => setMeals(true)}
              >
                食事と購入を記録
              </button>
            </article>
            <article>
              <h2>レシート</h2>
              <input
                type="file"
                hidden
                ref={file}
                accept="image/png,image/jpeg"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = "";
                  if (!f) return;
                  if (
                    f.size > 6 * 1024 * 1024 ||
                    !["image/jpeg", "image/png"].includes(f.type)
                  ) {
                    warn("6 MiB以内のJPEGまたはPNGを選んでください。");
                    return;
                  }
                  warn("");
                  choose(f);
                }}
              />
              {photo ? (
                <fieldset disabled={waiting}>
                  {preview && <img src={preview} alt="保存前のレシート" />}
                  <p>{date} に保存します。</p>
                  <div>
                    <button onClick={cancel}>キャンセル</button>
                    <button className="primary" onClick={save}>
                      写真を保存
                    </button>
                  </div>
                </fieldset>
              ) : (
                <>
                  <button
                    disabled={waiting || editing}
                    className="primary"
                    onClick={() => file.current?.click()}
                  >
                    写真を選ぶ
                  </button>
                  {!day.Photos.length && <p>写真はありません</p>}
                  {day.Photos.map(({ ID }, i) => (
                    <details key={ID}>
                      <summary>レシート {i + 1} を開く</summary>
                      <ReceiptImage photo={ID} alt={"レシート " + (i + 1)} />
                    </details>
                  ))}
                </>
              )}
            </article>
          </>
        )}
      </section>
      <footer>
        {error && <p role="alert">{error}</p>}
        {retry && (
          <button disabled={busy} onClick={save}>
            保存結果を確認
          </button>
        )}
      </footer>
    </main>
  );
}

type CorrectionResult = {
  Applied: boolean;
  Message: string;
  Options?: { Key: string; Label: string }[] | null;
};

function Correction({
  day,
  close,
}: {
  day: Day;
  close: (changed: boolean) => void;
}) {
  const [text, setText] = useState("");
  const [result, setResult] = useState<CorrectionResult>();
  const [error, warn] = useState("");
  const [busy, lock] = useState(false);
  const [stale, setStale] = useState(false);
  const [retry, setRetry] = useState<string>();
  async function send(target = "") {
    if (busy) return;
    lock(true);
    warn("");
    try {
      const next = await post<CorrectionResult>("corrections", {
        Date: day.Date,
        Revision: day.Revision,
        Version: day.Version,
        Text: text,
        Target: target,
      });
      setResult(next);
      setRetry(undefined);
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (["409", "422", "400", "401", "429"].includes(code)) {
        setStale(code === "409");
        setRetry(undefined);
        warn(
          code === "409"
            ? "記録が更新されました。閉じて最新の値を確認してください。"
            : "訂正できませんでした。記録と入力を確認してください。",
        );
      } else {
        setRetry(target);
        warn("保存結果を確認できません。再送して確認できます。");
      }
    } finally {
      lock(false);
    }
  }
  return (
    <main className="intake diary">
      <header>
        <div>
          <small>{day.Date} の記録</small>
          <h1>言葉で訂正</h1>
        </div>
        <button
          disabled={busy}
          onClick={() =>
            close(!!result?.Applied || stale || retry !== undefined)
          }
        >
          閉じる
        </button>
      </header>
      <section>
        <article className="correction">
          <p>
            体重、食べた量、購入額を一つずつ訂正します。対象が一つならその場で保存します。
          </p>
          <label>
            訂正内容
            <input
              placeholder="体重を62.3kgに"
              value={text}
              maxLength={200}
              disabled={busy || stale || retry !== undefined || result?.Applied}
              onChange={(e) => {
                setText(e.target.value);
                setResult(undefined);
                warn("");
              }}
            />
          </label>
          {error && <p role="alert">{error}</p>}
          {result && <p role="status">{result.Message}</p>}
          {retry !== undefined ? (
            <button disabled={busy} onClick={() => send(retry)}>
              保存結果を確認
            </button>
          ) : (
            !stale &&
            !result?.Applied &&
            (result?.Options?.length ? (
              result.Options.map((o) => (
                <button disabled={busy} key={o.Key} onClick={() => send(o.Key)}>
                  {o.Label} を訂正
                </button>
              ))
            ) : (
              <button
                className="primary"
                disabled={busy || !text.trim()}
                onClick={() => send()}
              >
                訂正を反映
              </button>
            ))
          )}
        </article>
        <article>
          <h2>入力例</h2>
          <ul>
            <li>体重を62.3kgに</li>
            <li>昼のパンを0.5個に</li>
            <li>パンの支出を350円に</li>
          </ul>
        </article>
      </section>
    </main>
  );
}
