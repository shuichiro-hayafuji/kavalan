// 一時ブラウザで配布用Webを操作する。外部の認証スクリプトだけをテスト用の応答に置換する。
import { spawn, execFileSync } from "node:child_process";
import { once } from "node:events";
import { setTimeout as delay } from "node:timers/promises";
import { X509Certificate, createHash } from "node:crypto";
import { connect } from "node:tls";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";

const [project, dir] = process.argv.slice(2);
const journey = project.startsWith("kavalan-check-");
if (journey) {
  assert.match(project, /^kavalan-check-[0-9a-f-]{36}$/);
  assert.equal(dir, process.env.LOCAL_BUILD);
  assert.ok(["create", "compare", "restored", "disconnected", "device", "device-refresh", "device-conflict"].includes(process.argv[4]));
} else {
  assert.match(project, /^kavalan-owner-[0-9a-f-]{36}$/);
  assert.equal(dir, process.env.OWNER_BUILD);
}
const graph = !journey && process.argv[4] === "graph";
let authorizations = 0;
const opening = process.argv[4] === "opening";
const host = "owner.example.invalid";
const origin = journey ? "https://127.0.0.1:19443" : "https://" + host;
const tls = connect({
  host: "127.0.0.1",
  port: journey ? 19443 : 19444,
  ...(journey ? {} : { servername: host }),
  ca: readFileSync(dir + "/root.crt"),
});
await once(tls, "secureConnect");
const leaf = new X509Certificate(tls.getPeerCertificate().raw);
tls.end();
const pin = createHash("sha256")
  .update(leaf.publicKey.export({ format: "der", type: "spki" }))
  .digest("base64");

const browser = spawn(
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  [
    "--headless",
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-background-networking",
    "--no-proxy-server",
    "--user-data-dir=" + dir + (graph ? "/graph" : opening ? "/opening" : "/browser"),
    "--remote-debugging-pipe",
    journey
      ? "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"
      : "--host-resolver-rules=MAP " + host + " 127.0.0.1:19444, MAP * ~NOTFOUND",
    "--ignore-certificate-errors-spki-list=" + pin,
    "about:blank",
  ],
  { stdio: ["ignore", "ignore", "ignore", "pipe", "pipe"] },
);
const pending = new Map();
let sequence = 0;
function call(method, params = {}, sessionId) {
  return new Promise((resolve, reject) => {
    const id = ++sequence;
    pending.set(id, { resolve, reject });
    browser.stdio[3].write(
      JSON.stringify({ id, method, params, sessionId }) + "\0",
    );
  });
}

const mock = `window.google={accounts:{id:{
  initialize(options){this.options=options},
  renderButton(container){
    const {nonce,client_id,auto_select,callback}=this.options;
    if(client_id!=="123-web.apps.googleusercontent.com"||auto_select!==false) throw Error();
    window.fixture={nonce,callback}
  }
}}}`;
let external = false;
const logins = [];
let buffer = "";
browser.stdio[4].setEncoding("utf8").on("data", (chunk) => {
  buffer += chunk;
  while (buffer.includes("\0")) {
    const i = buffer.indexOf("\0");
    const msg = JSON.parse(buffer.slice(0, i));
    buffer = buffer.slice(i + 1);
    if (
      msg.method === "Network.responseReceived" &&
      msg.params.response.url === origin + "/v1/login/finish"
    )
      logins.push(msg.params.response.status);
    if (msg.id) {
      const p = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) p.reject(Error("browser command failed"));
      else p.resolve(msg.result);
    } else if (msg.method === "Fetch.requestPaused") {
      const { requestId, request } = msg.params;
      if (graph && request.url.startsWith("https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize?")) {
        const params = new URL(request.url).searchParams;
        assert.equal(++authorizations, 1);
        assert.equal(request.method, "GET");
        assert.equal(params.get("scope"), "openid Calendars.ReadBasic Tasks.Read");
        assert.equal(params.get("redirect_uri"), origin + "/microsoft/callback");
        assert.equal(params.get("response_mode"), "fragment");
        assert.equal(params.get("code_challenge_method"), "S256");
        for (const name of ["nonce", "state", "code_challenge"])
          assert.match(params.get(name), /^[A-Za-z0-9_-]{43}$/);
        const target = origin + "/microsoft/callback#code=mock-" + params.get("nonce") + "&state=" + params.get("state");
        void call("Fetch.fulfillRequest", {
          requestId,
          responseCode: 302,
          responseHeaders: [{ name: "Location", value: target }],
        }, msg.sessionId);
      } else if (expectedReturn && request.url === origin + "/v1/day/microsoft/finish") {
        assert.equal(request.method, "POST");
        assert.equal(request.postData, expectedReturn);
        expectedReturn = undefined;
        void call("Fetch.fulfillRequest", { requestId, responseCode: 204 }, msg.sessionId);
      } else if (request.url.startsWith(origin + "/")) {
        void call("Fetch.continueRequest", { requestId }, msg.sessionId);
      } else if (request.url === "https://accounts.google.com/gsi/client") {
        void call(
          "Fetch.fulfillRequest",
          {
            requestId,
            responseCode: 200,
            responseHeaders: [
              { name: "Content-Type", value: "application/javascript" },
            ],
            body: Buffer.from(mock).toString("base64"),
          },
          msg.sessionId,
        );
      } else {
        external = true;
        void call(
          "Fetch.failRequest",
          { requestId, errorReason: "BlockedByClient" },
          msg.sessionId,
        );
      }
    }
  }
});
async function open() {
  const { targetId } = await call("Target.createTarget", {
    url: "about:blank",
  });
  const { sessionId } = await call("Target.attachToTarget", {
    targetId,
    flatten: true,
  });
  const send = (name, args) => call(name, args, sessionId);
  await send("Network.enable");
  await send("Fetch.enable", {
    patterns: [{ urlPattern: "https://*" }, { urlPattern: "http://*" }],
  });
  await send("Page.navigate", { url: origin + "/" });
  return async (expression) => {
    const { result, exceptionDetails } = await send("Runtime.evaluate", {
      expression,
      returnByValue: true,
      awaitPromise: true,
    });
    if (exceptionDetails) throw Error("browser evaluation failed");
    return result.value;
  };
}
async function waitFor(page, expression, label) {
  for (let i = 0; i < 100; i++) {
    if (await page(expression).catch(() => false)) return;
    await delay(80);
  }
  throw Error("timeout: " + label);
}
const text = (label) =>
  "document.body?.innerText.includes(" + JSON.stringify(label) + ")";
const click = (label) =>
  "[...document.querySelectorAll('button,a')].find(b=>b.innerText.trim()===" +
  JSON.stringify(label) +
  ").click()";
const loginLink = "!!document.querySelector('a[href=\"/login.html\"]')";
async function login(page, kind) {
  await waitFor(page, loginLink, "login link");
  await page(click("Googleで本人確認"));
  await waitFor(
    page,
    "document.readyState==='complete' && typeof document.querySelector('button')?.onclick==='function' && location.pathname==='/login.html'",
    "login",
  );
  await page(click("続ける"));
  await waitFor(page, "!!window.fixture", "fixture");
  const nonce = await page("fixture.nonce");
  assert.match(nonce, /^[A-Za-z0-9_-]{43}$/);
  const response = execFileSync(
    "docker",
    [
      "compose",
      "-p",
      project,
      "-f",
      "scripts/owner/compose.yaml",
      "exec",
      "-T",
      "keys",
      "/keys.test",
      "-test.run",
      "^TestFixtureToken$",
    ],
    {
      input: JSON.stringify({ Nonce: nonce, Client: "web", Case: kind }),
      encoding: "utf8",
      timeout: 10000,
    },
  );
  const [token, status] = response.trim().split("\n");
  assert.equal(status, "PASS");
  assert.equal(typeof JSON.parse(token), "string");
  await page("fixture.callback({credential:" + token + "})");
}
async function setup(page) {
  await waitFor(
    page,
    "document.querySelectorAll('input:not([disabled])').length===3",
    "opening form",
  );
  // Reactが実際の入力と同じ順で各値の変更を受け取る。
  async function enter(i, value) {
    await page(`(()=>{
      const field=document.querySelectorAll("input")[${i}];
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
  }
  await enter(0, "2032-02-13T12:00");
  await enter(1, "48");
  await enter(2, "見本の口座");
  await page(click("登録内容を確認"));
  await waitFor(page, text("この残高で始める"), "preview");
  await page(click("訂正する"));
  assert.equal(
    await page(
      "fetch('/v1/cashflow',{headers:{'X-Kavalan-Client':'web'}}).then(r=>r.status)",
    ),
    409,
  );
  await enter(1, "49");
  await page(click("登録内容を確認"));
  await waitFor(page, text("この残高で始める"), "corrected preview");
  const summary = await page(
    "document.querySelector('.opening-summary').innerText",
  );
  for (const part of ["2032-02-13 12:00", "49", "見本の口座"])
    assert.ok(summary.includes(part));
  await page(click("この残高で始める"));
  await waitFor(page, text("日々の記録と家計"), "created");
  const fresh = await open();
  await waitFor(fresh, text("日々の記録と家計"), "new tab");
  assert.deepEqual(
    await fresh(
      "fetch('/v1/cashflow',{headers:{'X-Kavalan-Client':'web'}}).then(r=>r.json()).then(s=>s.Balance)",
    ),
    { AsOf: "2032-02-13T12:00:00+09:00", Yen: 49, Source: "見本の口座" },
  );
  console.log("Owner Web first balance OK");
}
async function clickWhenReady(page, label) {
  await waitFor(
    page,
    `[...document.querySelectorAll('button')].some(b=>b.innerText.trim()===${JSON.stringify(label)}&&!b.disabled)`,
    label,
  );
  await page(click(label));
}

async function chooseFile(page, name, content) {
  await page(`(()=>{
    const field=document.querySelector('input[type=file][accept*=".csv"]');
    const transfer=new DataTransfer();
    transfer.items.add(new File([${JSON.stringify(content)}],${JSON.stringify(name)}));
    field.files=transfer.files;
    field.dispatchEvent(new Event("change",{bubbles:true}));
  })()`);
}

async function checkWeeklyStatement(page) {
  const base = {
    ID: "a".repeat(32),
    Service: "smbc",
    Alias: "demo",
    From: "2032-02-18",
    Through: "2032-02-18",
    Started: "2020-01-01T00:00:00Z",
    Finished: "2020-01-01T00:01:00Z",
  };
  const csv =
    "kind,source,id,date,yen,category,confidence,included\nbank,demo,a,2032-02-18,75,選択分,confirmed,false\nbank,demo,b,2032-02-18,-86,未選択分,confirmed,false\n";
  const read = (Outcome, CSV = "") =>
    chooseFile(
      page,
      "weekly.statement",
      JSON.stringify({
        Report: {
          ...base,
          Outcome,
          ...(Outcome === "saved"
            ? {
                Saved: "2020-01-01T00:00:30Z",
                Digest: createHash("sha256").update(CSV).digest("hex"),
              }
            : {}),
        },
        CSV,
      }),
    );
  const cash = () =>
    page(
      "fetch('/v1/cashflow',{headers:{'X-Kavalan-Client':'web'}}).then(r=>r.json())",
    );
  async function enter() {
    await clickWhenReady(page, "入出金を入力");
    await waitFor(page, text("明細を選ぶ"), "weekly input");
  }
  const before = await cash();
  await enter();
  for (const [outcome, reason] of [
    ["locked", "端末ロックのため認証前に停止"],
    ["auth_required", "追加認証が必要です"],
    ["auth_failed", "認証に失敗しました"],
    ["save_failed", "認証後に保存できませんでした"],
    ["invalid_file", "認証後に新しいファイルを確認できませんでした"],
  ]) {
    await read(outcome);
    await waitFor(page, text(reason), outcome);
    assert.equal(
      await page(text("この期間に支出があったかは確認できません。")),
      true,
    );
    assert.equal(await page(text("取り込む行を選択")), false);
    assert.deepEqual(await cash(), before);
  }
  await read("auth_required", csv);
  await waitFor(
    page,
    text("取得結果の期間、保存日時、内容を確認してください"),
    "old file",
  );
  assert.equal(await page(text("取り込む行を選択")), false);
  await read("saved", csv);
  await waitFor(
    page,
    text("受け渡し済み・本人の確認待ち（未反映）"),
    "weekly preview",
  );
  assert.equal(await page(text("未取得のため")), false);
  await page(
    "document.querySelector('article > label > input[type=checkbox]').click()",
  );
  await waitFor(page, text("1件の反映結果を確認"), "weekly selection");
  await page(click("1件の反映結果を確認"));
  await waitFor(page, text("反映前の確認"), "weekly review");
  assert.deepEqual(await cash(), before);
  await page(click("選択した明細を反映"));
  await waitFor(
    page,
    text("全2件のうち、今回選んだのは1件です。"),
    "partial import",
  );
  assert.equal(await page(text("1件を反映しました。")), true);
  const after = await cash();
  assert.equal(after.Entries.length, before.Entries.length + 1);
  assert.equal(after.Required.Days[5].Closing, 25);
  await page(click("ホームに戻る"));
  await enter();
  await read("saved", csv);
  await waitFor(page, text("このファイルの前回の反映"), "last confirmation");
  assert.equal(await page(text("選択 1件")), true);
  assert.deepEqual(
    await page(
      "[...document.querySelectorAll('article > label > input[type=checkbox]')].map(b=>b.disabled)",
    ),
    [true, false],
  );
  assert.deepEqual(await cash(), after);
  await page(click("ホームに戻る"));
  await waitFor(page, text("日々の記録と家計"), "home after weekly");
  await clickWhenReady(page, "購入実績と予算残");
  await waitFor(page, text("確定入金 登録なし"), "no recorded income");
  await clickWhenReady(page, "次へ");
  await waitFor(page, text("確定入金 195円"), "recorded income");
  assert.equal(await page(text("購入 登録なし")), true);
  assert.equal(await page(text("購入 0円")), false);
  assert.equal(await page(text("登録分の差引")), false);
  assert.equal(await page(text("購入の登録がないため、実際の支出額は分かりません。")), true);
  await page(click("戻る"));
  await waitFor(page, text("日々の記録と家計"), "home after ledger");
  console.log("Owner weekly stops, partial import and reopen OK");
}

// 26Aの初回取り込みと過去分の追加。ファイルの選択から確定まで本人用画面を通す。
async function initialScope(page) {
  const header = "kind,source,id,date,yen,category,confidence,included\n";
  const rows = [
    "bank,alpha,posted,2032-02-13,-90,反映済み,confirmed,true",
    "bank,alpha,due,2032-02-13,-79,未決済,confirmed,false",
    "bank,alpha,pay,2032-02-15,120,給与,confirmed,false",
    "bank,alpha,bill,2032-02-15,-100,引落,confirmed,false",
    "bank,alpha,fee,2032-02-16,-40,会費,confirmed,false",
  ];
  const report = () =>
    page(
      "fetch('/v1/cashflow',{headers:{'X-Kavalan-Client':'web'}}).then(r=>r.json()).then(s=>s.Required)",
    );
  async function submit(csv, count, duplicateCount) {
    await clickWhenReady(page, "入出金を入力");
    await waitFor(page, text("明細を選ぶ"), "CSV intake");
    await chooseFile(page, "initial.csv", header + csv.join("\n") + "\n");
    await waitFor(page, text("取り込む行を選択"), "CSV rows");
    const boxes = "article > label > input[type=checkbox]";
    assert.equal(
      await page(`document.querySelectorAll('${boxes}').length`),
      csv.length,
    );
    assert.equal(
      await page(`document.querySelectorAll('${boxes}:disabled').length`),
      duplicateCount,
    );
    for (let i = 0; i < count; i++) {
      await page(
        `(()=>{const box=document.querySelectorAll('${boxes}:enabled')[${i}];if(!box.checked) box.click()})()`,
      );
    }
    const preview = count + "件の反映結果を確認";
    await waitFor(page, text(preview), "selected rows");
    if (!duplicateCount) {
      for (const [line, choice] of [
        [2, "included"],
        [3, "pending"],
      ]) {
        await page(`(()=>{
          const field=document.querySelector('select[aria-label="${line}行目の基準残高への反映"]');
          field.value="${choice}";
          field.dispatchEvent(new Event("change",{bubbles:true}));
        })()`);
      }
    }
    const before = await report();
    await page(click(preview));
    await waitFor(page, text("反映前の確認"), "CSV review");
    assert.deepEqual(await report(), before);
    await page(click("選択した明細を反映"));
    await waitFor(page, text(count + "件を反映しました。"), "CSV saved");
    await page(click("ホームに戻る"));
    await waitFor(page, text("日々の記録と家計"), "home after CSV");
    return report();
  }
  const initial = await submit(rows, 5, 0);
  assert.deepEqual(
    initial.Days.slice(0, 4).map((d) => [d.Date, d.Closing, d.Additional]),
    [
      ["2032-02-13", -30, 30],
      ["2032-02-14", -30, 0],
      ["2032-02-15", -10, 0],
      ["2032-02-16", -50, 20],
    ],
  );
  assert.equal(initial.Days[2].DebitFirstGap, 130);
  const updated = await submit(
    ["bank,alpha,prior,2032-01-31,-200,過去,confirmed,true", ...rows],
    1,
    5,
  );
  assert.deepEqual(updated.Days, initial.Days);
  assert.deepEqual(updated.Periods, initial.Periods);
  await clickWhenReady(page, "資金繰り");
  const excluded =
    "[...document.querySelectorAll('summary')].find(el=>el.innerText.includes('日別残高に含めていない項目'))";
  await waitFor(page, "!!" + excluded, "excluded receipts");
  await page(excluded + ".click()");
  const entries = await page(
    `[...${excluded}.parentElement.querySelectorAll('.entry')].map(el=>el.innerText)`,
  );
  assert.equal(entries.length, 2);
  for (const name of ["過去", "反映済み"]) {
    assert.ok(
      entries.some(
        (row) => row.startsWith(name) && row.includes("基準残高に反映済み"),
      ),
    );
  }
  await page(click("ホームに戻る"));
  await waitFor(page, text("日々の記録と家計"), "back from initial cashflow");
  console.log("Owner initial statement and overlapping history OK");
}
async function checkFinance(page) {
  await clickWhenReady(page, "資金繰り");
  await waitFor(page, text("毎月15日始まり"), "cashflow");
  assert.equal(await page(text("本人用の記録")), true);
  assert.equal(await page(text("DEMO")), false);
  await page(click("ホームに戻る"));
  await waitFor(
    page,
    "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='入出金を入力'&&!b.disabled)",
    "home",
  );
  await page(click("入出金を入力"));
  await waitFor(page, text("明細を選ぶ"), "import");
  assert.equal(await page(text("本人用の記録")), true);
  for (const forbidden of [
    "DEMO",
    "サンプルで試す",
    "照合を試す",
    "交通費を2400円",
  ])
    assert.equal(await page(text(forbidden)), false);
  assert.equal(await page(text("入力候補を作る")), true);
  assert.equal(await page(text("CSVファイルを選ぶ・取得結果を開く")), true);
  await page(click("ホームに戻る"));
  await waitFor(page, text("日々の記録と家計"), "back home");
}
async function weeklyChoices(page) {
  await waitFor(page, "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='週の振り返り'&&!b.disabled)", "weekly ready");
  await page(click("週の振り返り"));
  await waitFor(page, text("翌週を考える"), "week summary");
  await page(click("翌週を考える"));
  await waitFor(page, "!!document.querySelector('.week-choice fieldset:enabled')", "week history");
}
async function proposeWeek(page) {
  await weeklyChoices(page);
  await fillProposal(page);
}
async function fillProposal(page) {
  for (const [index, value] of [[0, "架空の読書"], [3, "90"]]) {
    await page(`(()=>{
      const field=document.querySelectorAll('.week-choice input')[${index}];
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
  }
  await page(click("翌週の案を作る"));
  await waitFor(page, text("追加で2回"), "proposal");
}
async function activityPolicy(page) {
  await page("document.querySelector('.week-choice .day-source').open=true");
  await page(`(()=>{
    const box=document.querySelector('.week-choice .day-source');
    const name=box.querySelector('input');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(name,"架空の読書");
    name.dispatchEvent(new Event("input",{bubbles:true}));
    const select=box.querySelector('select');
    select.value="pause";
    select.dispatchEvent(new Event("change",{bubbles:true}));
  })()`);
  await page(click("日曜まで"));
  await waitFor(page, text("追加する方針　架空の読書 ・ 休む"), "policy preview");
  await page(click("方針を保存"));
}
async function checkDayTrial(page) {
  const date = ".week-choice .weekly-detail input[type=date]";
  const ready = "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='1日分を試算'&&!b.disabled)";
  async function enter(selector, value) {
    await page(`(()=>{
      const field=document.querySelector(${JSON.stringify(selector)});
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
  }
  assert.equal(await page(ready), false);
  await enter(date, "2000-01-01");
  assert.equal(await page(ready), false);
  const start = await page("document.querySelector("+JSON.stringify(date)+").min");
  await enter(date, start);
  await waitFor(page, ready, "day handoff ready");
  await page(click("1日分を試算"));
  await waitFor(page, text("1日分の試算"), "trial opened");
  assert.equal(await page(text(start)), true);
  assert.equal(await page(text("架空の読書 ・ 30分")), true);
  await enter(".day-planner label:first-child input[type=time]", "09:00");
  await enter(".day-planner label:nth-child(2) input[type=time]", "10:00");
  await page(click("この日の予定を試算"));
  await waitFor(page, text("試算結果（未登録）"), "day trial result");
  assert.equal(await page(text("09:00 〜 09:30")), true);
  assert.equal(await page("[...document.querySelectorAll('button')].some(b=>/確定|登録|削除/.test(b.innerText))"), false);
  const peer = await open();
  await proposeWeek(peer);
  await peer(click("見送る"));
  await waitFor(peer, text("見送り"), "peer skipped activity");
  await page(click("この日の予定を試算"));
  await waitFor(page, text("判断履歴が変わりました"), "stale day trial");
  assert.equal(await page(text("試算結果（未登録）")), false);
  await page(click("週の振り返りに戻る"));
  await waitFor(page, text("翌週を考える"), "week after trial");
}
async function checkWeek(page) {
  const other = await open();
  await proposeWeek(page);
  await proposeWeek(other);
  await page(click("採用する"));
  await waitFor(page, text("追加2回を採用"), "saved decision");
  assert.equal(await page(text("1日分の案へ")), false);
  await other(click("見送る"));
  await waitFor(other, text("根拠が変わりました"), "choice conflict");
  assert.equal(await other(text("採用する")), false);
  await activityPolicy(page);
  await waitFor(page, text("この方針を解除"), "policy saved");
  await page(click("翌週の案を作る"));
  await waitFor(page, text("休止は7日"), "week paused");
  await activityPolicy(other);
  await waitFor(other, text("別の画面で方針が変わりました"), "policy conflict");
  await page(click("翌週案を閉じる"));
  await page(click("次の週"));
  await waitFor(page, "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='翌週を考える'&&!b.disabled)", "next week");
  await page(click("翌週を考える"));
  await waitFor(page, "!!document.querySelector('.week-choice fieldset:enabled')", "next week history");
  await fillProposal(page);
  await waitFor(page, text("休止は0日"), "after pause");
  await other(click("予算相談へ"));
  await waitFor(other, text("日々の記録と家計"), "back from week");
  await other(click("ログアウト"));
  await waitFor(page, loginLink, "week signed out");
  assert.equal(await page(text("架空の読書")), false);
  await login(page, "owner");
  await weeklyChoices(page);
  await waitFor(page, text("追加2回を採用"), "decision restored");
  assert.equal(await page(text("見送り")), false);
  assert.equal(await page(text("1日分の案へ")), false);
  await page("document.querySelector('.week-choice .day-source').open=true");
  await waitFor(page, text("この方針を解除"), "policy restored");
  await page(click("この方針を解除"));
  await waitFor(page, text("活動の優先期間・休止（0件）"), "policy removed");
  await fillProposal(page);
  await waitFor(page, text("休止は0日"), "restored proposal");
  await checkDayTrial(page);
  await page(click("翌週を考える"));
  await waitFor(page, "!!document.querySelector('.week-choice fieldset:enabled')", "history after day trial");
  await waitFor(page, text("見送り"), "skip after trial");
  assert.equal(await page(text("1日分を試算")), false);
  await page(click("予算相談へ"));
  await waitFor(page, text("日々の記録と家計"), "home after weekly choice");
  console.log("Owner weekly choice, stale rejection and re-login OK");
}
async function checkDay(page) {
  await page(click("日々の記録"));
  await waitFor(
    page,
    "!!document.querySelector('.diary .when input')",
    "diary",
  );
  assert.equal(await page(text("ローカルデモ")), false);
  assert.equal(await page(text("本人用の記録")), true);
  async function edit(selector, value) {
    await page(`(()=>{
      const field=document.querySelector(${JSON.stringify(selector)});
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
  }
  const emptyDay = "2032-02-18";
  const readDay = (day) => page(`fetch("/v1/day?date="+${JSON.stringify(day)},{headers:{"X-Kavalan-Client":"web"}}).then(r=>r.json())`);
  const original = await page("document.querySelector('.diary .when input').value");
  const originalBefore = await readDay(original);
  const emptyBefore = await readDay(emptyDay);
  assert.equal(emptyBefore.Grams, 0);
  assert.equal(emptyBefore.Photos.length, 0);
  await edit(".diary .when input", emptyDay);
  await waitFor(page, text("体重を入力"), "empty day");
  await page(click("体重を入力"));
  await edit('.diary input[inputmode="decimal"]', "61.5");
  await page(click("キャンセル"));
  await waitFor(page, text("体重を入力"), "weight cancelled");
  await page(`(async()=>{
    const field=document.querySelector('.diary input[type=file]');
    const canvas=document.createElement("canvas");
    canvas.width=40;
    canvas.height=30;
    const blob=await new Promise(resolve=>canvas.toBlob(resolve));
    const transfer=new DataTransfer();
    transfer.items.add(new File([blob],"synthetic.png",{type:"image/png"}));
    field.files=transfer.files;
    field.dispatchEvent(new Event("change",{bubbles:true}));
  })()`);
  await waitFor(page, text(emptyDay+" に保存します。"), "receipt date");
  await page(click("キャンセル"));
  await waitFor(page, text("写真はありません"), "photo cancelled");
  assert.deepEqual(await readDay(emptyDay),emptyBefore);
  assert.deepEqual(await readDay(original),originalBefore);
  console.log("Owner browser selected day cancel OK");
  await edit(".diary .when input", "2032-02-14");
  await waitFor(page, text("63.5 kg"), "day before");
  await page(click("体重を訂正"));
  await edit('.diary input[inputmode="decimal"]', "61.5");
  // 合成データ専用の別セッションから同じ日に更新する。
  const status = execFileSync(
    "curl",
    [
      "--noproxy",
      "*",
      "--max-time",
      "5",
      "--connect-to",
      host + ":443:127.0.0.1:19444",
      "--cacert",
      dir + "/root.crt",
      "-sS",
      "-o",
      "/dev/null",
      "-w",
      "%{http_code}",
      "-b",
      dir + "/ios.jar",
      "-H",
      "X-Kavalan-Client: ios",
      "-H",
      "Content-Type: application/json",
      "-d",
      JSON.stringify({
        OperationID: "ios-during-web",
        Date: "2032-02-14",
        OriginalDate: "2032-02-14",
        Grams: 64500,
        Revision: 4,
      }),
      origin + "/v1/day",
    ],
    { encoding: "utf8" },
  );
  assert.equal(status, "200");
  await page(click("体重を保存"));
  await waitFor(page, text("最新の記録と競合"), "conflict");
  await page(click("キャンセル"));
  await page(click("再読み込み"));
  await waitFor(page, text("64.5 kg"), "day refreshed");
  const second = await open();
  await waitFor(second, text("日々の記録と家計"), "second tab");
  await second(click("ログアウト"));
  await waitFor(second, loginLink, "second tab logout");
  await waitFor(page, loginLink, "other tab logout");
  assert.equal(await page(text("64.5 kg")), false);
  assert.equal(await page("!!document.querySelector('.diary')"), false);
  console.log("Owner browser conflict and cross-tab logout OK");
}
async function checkGraphConnection(page) {
  await login(page, "owner");
  const inspect = async () => {
    // 戻り先の案内文にも同じ文字列があるため、ホームの操作対象を待つ。
    const summary = "[...document.querySelectorAll('details > summary')].find(el => el.innerText.trim()==='予定とタスクの保存先')";
    await waitFor(page, "!!" + summary, "destination panel");
    await page(summary + ".parentElement.open=true");
    await waitFor(page, "[...document.querySelectorAll('details[open] button')].some(el => !el.disabled && el.innerText.trim()==='保存先と権限を確認')", "destination action");
    await page(click("保存先と権限を確認"));
  };
  await inspect();
  await waitFor(page, text("読み取り専用で連携"), "read-only connect");
  await page(click("読み取り専用で連携"));
  await waitFor(page, text("読み取り用の接続を確認しました"), "Microsoft callback");
  assert.equal(authorizations, 1);
  assert.equal(await page("location.href"), origin + "/");
  await page(click("ホームへ"));
  await inspect();
  await waitFor(page, text("読み取り専用で再連携"), "connected");
  for (const label of ["読み取り可", "指定先と一致", "許可なし"]) {
    assert.equal(await page("document.body.innerText.split(" + JSON.stringify(label) + ").length - 1"), 2);
  }
  assert.equal(await page(text("予定を組む")), false);
  await page(click("KAVALAN から切断"));
  await waitFor(page, text("KAVALAN から切断しました"), "disconnect");
  await inspect();
  await waitFor(page, text("Microsoft との接続は未設定です。"), "disconnected");
  console.log("Owner browser Microsoft read-only connection and disconnect OK");
}
async function checkMicrosoftReturn(page) {
  const state = "s".repeat(43);
  const fragment = "#state=" + state + "&code=fictional";
  expectedReturn = JSON.stringify({Code:"fictional",State:state});
  await page("location.replace(" + JSON.stringify("/microsoft/callback" + fragment) + ")");
  await waitFor(page, text("読み取り用の接続を確認しました"), "read-only callback");
  assert.equal(expectedReturn, undefined);
  assert.equal(await page("location.href"), origin + "/");
  assert.equal(await page(text("fictional")), false);
  await page(click("ホームへ"));
  await waitFor(page, text("日々の記録と家計"), "home after callback");
  await waitFor(page, "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='入出金を入力'&&!b.disabled)", "ledger after callback");
}
let expectedReturn;
const timeout = setTimeout(() => browser.kill("SIGKILL"), 60000);
try {
  const page = await open();
  if (graph) {
    await checkGraphConnection(page);
    assert.equal(external, false);
    assert.deepEqual(logins, [204]);
  } else if (journey) {
    const { run } = await import("../local/journey.mjs");
    await run({ page, open, click, text, waitFor, setup, phase: process.argv[4] });
    assert.equal(external, false);
    assert.deepEqual(logins, [204]);
  } else {
    if (!opening) {
      await waitFor(page, loginLink, "initial login");
      await page("location.replace('/microsoft/callback#error=access_denied&state=fixture')");
      await waitFor(page, text("連携を完了できませんでした"), "cancelled authorization");
      assert.equal(await page("location.href"), origin + "/");
      assert.equal(await page(text("access_denied")), false);
      await page("location.reload()");
      await login(page, "other");
      await waitFor(page, text("本人を確認できませんでした"), "reject other");
      assert.equal(
        await page(
          "fetch('/v1/session',{headers:{'X-Kavalan-Client':'web'}}).then(r=>r.status)",
        ),
        401,
      );
      await page("location.replace('/')");
    }
    await login(page, "owner");
    if (opening) await setup(page);
    await waitFor(page, text("日々の記録と家計"), "owner app");
    await waitFor(
      page,
      "[...document.querySelectorAll('button')].some(b=>b.innerText.trim()==='入出金を入力'&&!b.disabled)",
      "ledger",
    );
    if (opening) {
      await checkMicrosoftReturn(page);
      await page(click("予定の確定履歴"));
      await waitFor(page, text("確定した予定はありません。"), "stored history");
      assert.equal(await page(text("予定を組む")), false);
      assert.equal(await page(text("登録結果を確認・再試行")), false);
      await page(click("ホームへ"));
      await waitFor(page, text("日々の記録と家計"), "back from history");
      await checkFinance(page);
      await checkWeek(page);
      await initialScope(page);
      await checkWeeklyStatement(page);
      await clickWhenReady(page, "ログアウト");
    } else await checkDay(page);
    await waitFor(page, loginLink, "sign out");
    const again = await open();
    await waitFor(again, loginLink, "logged out");
    assert.equal(await again(text("購入実績と予算残")), false);
    assert.deepEqual(logins, opening ? [204, 204] : [401, 204]);
    assert.equal(external, false);
    console.log("Owner isolated browser login and logout OK");
  }
} finally {
  clearTimeout(timeout);
  browser.kill();
  if (browser.exitCode === null && browser.signalCode === null)
    await once(browser, "exit");
}
