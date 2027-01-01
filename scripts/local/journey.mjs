import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";

// ブラウザの本人セッションで、シミュレータと同じ台帳を読む。
export async function run({ page, open, click, text, waitFor, setup, phase }) {
  await waitFor(page, text("本人として試す"), "mock login");
  await page(click("本人として試す"));
  if (phase === "create") await setup(page);
  await waitFor(page, text("日々の記録と家計"), "dashboard");
  const Date = "2032-02-13";
  async function request(path, body, status = 200) {
    const options = { headers: { "X-Kavalan-Client": "web" } };
    if (body) {
      options.method = "POST";
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    if (path === "consult/chat") options.headers["X-Kavalan-Plan"] = "chatgpt";
    const [code, raw] = await page(
      "fetch(" +
        JSON.stringify("/v1/" + path) +
        "," +
        JSON.stringify(options) +
        ").then(async r=>[r.status,await r.text()])",
    );
    assert.equal(code, status, path);
    return status === 200 ? JSON.parse(raw) : null;
  }
  const week = () => request("week/review", { Date, Detail: "plans" });
  const flow = await request("cashflow");
  const conflict = phase === "device-conflict";
  if (phase === "device" || phase === "device-refresh" || conflict) {
    assert.equal(flow.Budgets[0].Limit, 300);
    const other = await open();
    await waitFor(other, text("端末での模擬相談"), "second tab");
    // 最初のタブが相談を送ってから受け取るまでの間に、もう一方から受け取りを試す。
    await page(`(()=>{
      const original = window.fetch;
      const ready = new Promise(resolve => { window.releaseTurn = resolve; });
      window.fetch = async (path, options) => {
        if (path === "/v1/plan/turn") {
          window.waitingForTurn = true;
          await ready;
        }
        return original(path, options);
      };
    })()`);
    await waitFor(page, "!!document.querySelector('input[aria-label=予算を相談]:enabled')", "chat ready");
    await page(`(()=>{
      const field=document.querySelector("input[aria-label=予算を相談]");
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,"食費の変更を試算");
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
    await waitFor(page, "!!document.querySelector('button[aria-label=送信]:enabled')", "submit");
    await page("document.querySelector('button[aria-label=送信]').click()");
    await waitFor(page, "window.waitingForTurn", "pending question");
    const attempts = await other(`(async()=>{
      const results = [];
      for (let i=0;i<4;i++) {
        const r = await fetch("/v1/plan/turn", {
          method:"POST", headers:{"Content-Type":"application/json","X-Kavalan-Client":"web","X-Kavalan-Plan":"chatgpt"},
          body:JSON.stringify({RequestID:crypto.randomUUID()})
        });
        results.push([r.status, (await r.text()).length]);
        await new Promise(resolve=>setTimeout(resolve,60));
      }
      return results;
    })()`);
    await page("window.releaseTurn()");
    assert.deepEqual(attempts, Array(4).fill([204,0]), "other tab must not receive a turn");
    await waitFor(page, text("予算案の比較"), "trial proposal");
    assert.ok(await page(text("今回の照会と試算の結果です。")));
    assert.equal(await page(text("食費の試算を確認しました")), false);
    await page("document.querySelector('.consult-sources summary').click()");
    assert.ok(await page(text("ローカルの模擬応答です")));
    const rows = await page("[...document.querySelectorAll('article tbody tr')].map(r=>[...r.cells].map(c=>c.innerText))");
    assert.ok(rows.some(([name,a,b])=>name.startsWith("食費") && a==="300円" && b==="400円"));
    assert.ok(rows.some(([name,a,b])=>name.endsWith("残高") && a==="600円" && b==="500円"));
    assert.deepEqual(await request("cashflow"), flow);
    assert.equal((await request("consult/sessions")).length, 1);
    if (phase === "device-refresh" || conflict) {
      const { LOCAL_SIM, LOCAL_BUILD } = process.env;
      assert.match(LOCAL_SIM, /^[0-9a-f-]{36}$/i);
      execFileSync("xcrun", ["simctl", "spawn", LOCAL_SIM, LOCAL_BUILD + "/../read", "-local-integration", conflict ? "change-budget" : "credit"],
        { stdio: "inherit", timeout: 20000 });
      const updated = await request("cashflow");
      assert.notEqual(updated.Version, flow.Version);
      assert.equal(updated.Budgets[0].Limit, conflict ? 350 : 300);
      await page(`(()=>{
        const original = window.fetch;
        window.decisions = [];
        window.fetch = async (path, options) => {
          const response = await original(path, options);
          if (["/v1/confirm","/v1/recheck","/v1/consult/chat","/v1/plan/turn"].includes(path)) {
            window.decisions.push([path,response.status]);
          }
          return response;
        };
      })()`);
      await page(click("予算に反映"));
      await waitFor(page, text(conflict ? "条件が変わったため、最新の記録で相談し直してください。" : "再試算した案を反映"), "stale proposal rechecked");
      assert.deepEqual(await page("window.decisions"), [["/v1/confirm",409],["/v1/recheck",200]]);
      assert.deepEqual(await request("cashflow"), updated);
      if (conflict) {
        assert.ok(await page(text("予算の設定または利用済み額が変わりました。")));
        assert.equal(await page(text("再試算した案を反映")), false);
        assert.equal(await page("[...document.querySelectorAll('button:enabled')].some(b=>b.innerText.trim()==='予算に反映')"), false);
        console.log("Web refused to replace the budget adopted on the simulator");
        return;
      }
      const comparison = await page("[...document.querySelectorAll('article tbody tr')].map(r=>[...r.cells].map(c=>c.innerText))");
      assert.ok(comparison.some(([name,a,b])=>name.endsWith("残高") && a==="680円" && b==="580円"));
      await page(click("再試算した案を反映"));
      await waitFor(page, text("400円に変更しました"), "adopted after review");
      assert.deepEqual(await page("window.decisions"), [["/v1/confirm",409],["/v1/recheck",200],["/v1/confirm",200]]);
      assert.equal((await request("cashflow")).Budgets[0].Limit, 400);
      console.log("Web stale proposal rejected and refreshed budget explicitly adopted OK");
      return;
    }
    console.log("Web device consultation and unchanged budget OK");
    return;
  }
  assert.equal(flow.Balance.Yen, 49);
  if (phase === "create") {
    await request("day", { OperationID: "web-weight", Date, Grams: 54000 });
    const { Version } = await request("purchases");
    const food = {
      Lot: {
        ID: "lot",
        Bought: Date,
        Items: [
          { ID: "fruit", Name: "みかん", Unit: "個", Units: 1000, Kcal: 320 },
        ],
      },
      Meals: [
        { ID: "morning", ItemID: "fruit", Date, Slot: "朝", Units: 1000 },
      ],
    };
    const row = {
      Select: true,
      Evidence: { Source: "fixture" },
      Fact: {
        ID: "credit",
        Category: "入金",
        Date: "2032-02-20",
        Confidence: "confirmed",
        Yen: 1200,
      },
    };
    const draft = await request("facts/review", {
      Version,
      Food: food,
      Rows: [row],
    });
    assert.ok(draft.ID);
    await request("facts/confirm", {
      ID: draft.ID,
      Version,
      OperationID: "web-input",
    });
    const fill = async (selector, value) =>
      page(`(()=>{
      const field=document.querySelector(${JSON.stringify(selector)});
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field),"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
    const open = async (label) => {
      await waitFor(page, text(label), label);
      await page(
        `[...document.querySelectorAll("summary")].find(s=>s.innerText.trim()===${JSON.stringify(label)}).click()`,
      );
    };
    const value = (selector) =>
      page(`document.querySelector(${JSON.stringify(selector)}).value`);
    await open("Microsoft To Do にタスクを登録");
    await open("文章からタスクを入力");
    const taskLine = '[aria-label="タスク1件の依頼"]';
    const title = ".owner-task-form input";
    const due = ".owner-task-form input[type=date]";
    const before = await request("day/task-history", {});
    await fill(title, "入力中");
    await fill(taskLine, "明日までに資料整理");
    await page(click("AIを使わず整理"));
    await waitFor(page, text("件名と期限を確認"), "ambiguous deadline");
    await fill(taskLine, "資料整理 期限2032年2月13日");
    await page(click("AIを使わず整理"));
    await waitFor(page, text("タスク候補を反映"), "task candidate");
    assert.equal(await value(title), "入力中");
    assert.equal(await value(due), "");
    assert.equal(await page(text("ChatGPTでタスク候補を作る")), false);
    await page(click("タスク候補を反映"));
    assert.equal(await value(title), "資料整理");
    assert.equal(await value(due), Date);
    await fill(taskLine, "買い物");
    await page(click("AIを使わず整理"));
    await waitFor(page, text("タスク候補を反映"), "undated task");
    await page(click("タスク候補を反映"));
    assert.equal(await value(title), "買い物");
    assert.equal(await value(due), "");
    assert.deepEqual(await request("day/task-history", {}), before);
    await fill(title, "片付け");
    await page(click("タスクを登録"));
    await waitFor(page, text("登録に失敗しました"), "task refusal");
    const [failed] = await request("day/task-history", {});
    assert.equal(failed.Outcome, "failed");
    await fill(title, "別の下書き");
    await page(click("登録履歴を確認"));
    await waitFor(page, text("この内容で登録を再試行"), "stored request");
    await page(click("この内容で登録を再試行"));
    await waitFor(page, text("登録確認済み"), "retried");
    assert.equal(await value(title), "別の下書き");
    assert.deepEqual(await request("day/task-history", {}), [
      { ...failed, Outcome: "confirmed" },
    ]);
    await waitFor(page, text("予定を組む"), "calendar enabled");
    await page(click("予定を組む"));
    await waitFor(page, text("予定案を作る"), "day form");
    assert.equal(
      await page(
        "document.querySelector('.day-planner input[type=date]').value",
      ),
      "",
    );
    assert.equal(
      await page("document.querySelector('[aria-label=活動名1]').value"),
      "",
    );
    await fill(".day-planner input[type=date]", Date);
    await fill("[aria-label=活動名1]", "入力中");
    await open("文章から予定を入力");
    await fill("[aria-label=予定の説明]", "8時から9時\n散歩 30分");
    await page(click("AIを使わず行ごとに整理"));
    await waitFor(page, text("候補を入力欄に反映"), "calendar candidates");
    assert.equal(await value(".day-times label:first-child input"), "");
    assert.equal(await page(text("ChatGPTで候補を作る")), false);
    await page(click("候補を入力欄に反映"));
    assert.equal(await value(".day-planner input[type=date]"), Date);
    assert.equal(await value(".day-times label:first-child input"), "08:00");
    assert.equal(await value(".day-times label:last-child input"), "09:00");
    assert.equal(await value("[aria-label=活動名1]"), "入力中");
    assert.equal(await value("[aria-label=活動名2]"), "散歩");
    assert.deepEqual(await request("day/history", {}), {});
    await page(click("削除"));
    await open("既存のタスクを予定に入れる");
    await page(click("候補を取得"));
    await waitFor(
      page,
      "!!document.querySelector('[aria-label=対象のタスク] option:nth-child(2)')",
      "source task",
    );
    const select = async (selector, index) =>
      page(`(()=>{
    const el=document.querySelector(${JSON.stringify(selector)});
    el.selectedIndex=${index};
    el.dispatchEvent(new Event("change",{bubbles:true}));
    })()`);
    await select("[aria-label=対象のタスク]", 1);
    await page(click("活動に追加"));
    assert.equal(await value("[aria-label=活動名2]"), "片付け");
    assert.ok(
      await page("document.querySelector('[aria-label=活動名2]').readOnly"),
    );
    await select("article:has([aria-label=活動名2]) select", 2);
    await page(click("＋ 活動を追加"));
    await fill("[aria-label=活動名3]", "連絡");
    await fill(".day-times label:last-child input", "07:00");
    await page(click("予定案を作る"));
    await waitFor(page, text("終了時刻を指定"), "invalid range");
    await fill(".day-times label:last-child input", "10:00");
    await page(click("予定案を作る"));
    await waitFor(page, text("Outlook に登録する"), "calendar preview");
    for (const part of [Date, "08:00 – 08:30", "散歩", "Outlook の既定予定表"])
      assert.ok(await page(text(part)), part);
    assert.deepEqual(await request("day/history", {}), {});
    await page(click("時間・採用を調整"));
    for (const name of ["片付け", "連絡"])
      await page(
        `[...document.querySelectorAll("article")].find(a=>a.querySelector("strong")?.innerText===${JSON.stringify(name)}).querySelector("input[type=checkbox]").click()`,
      );
    await page(click("調整した案を確認"));
    await waitFor(page, text("残すか選んでください"), "explicit retention");
    await select('[aria-label="連絡を To Do に残すか"]', 1);
    await fill(".day-times label:last-child input", "");
    await page(click("調整した案を確認"));
    await waitFor(page, text("終了時刻を指定"), "incomplete edit");
    await fill(".day-times label:last-child input", "08:45");
    await page(click("調整した案を確認"));
    await waitFor(page, text("08:00 – 08:45"), "adjusted calendar preview");
    assert.deepEqual(await request("day/history", {}), {});
    const confirm = "予定登録とタスクの追加・削除を確定";
    assert.ok(await page(text("専用リストに追加するタスク")));
    await waitFor(page, text(confirm), "deletion review");
    const blocked = "document.querySelector('.day-action button').disabled";
    assert.ok(await page(blocked));
    assert.equal((await request("day/task-options", {})).length, 1);
    await page(
      "document.querySelector('article input[type=checkbox]').click()",
    );
    assert.equal(await page(blocked), false);
    await page(click("時間・採用を調整"));
    await page(click("調整した案を確認"));
    await waitFor(page, text(confirm), "renew deletion review");
    assert.ok(await page(blocked));
    await page(
      "document.querySelector('article input[type=checkbox]').click()",
    );
    await page(click(confirm));
    await waitFor(
      page,
      text("登録結果が未確認です。重複を避けるため"),
      "lost calendar response",
    );
    assert.ok(await page(text("連絡 ・ 登録確認済み")));
    assert.ok(await page(text("削除保留")));
    assert.equal((await request("day/task-options", {})).length, 2);
    const notice = "確定履歴で登録結果の確認が必要な予定案が1件あります。";
    await page(click("ホームへ"));
    await waitFor(page, text(notice), "pending registration");
    assert.deepEqual(await request("day/pending", {}), { Plans: 1, Tasks: 0 });
    await page(click("予定を組む"));
    await waitFor(page, text("確定履歴 1"), "stored plan");
    await page(click("確定履歴 1"));
    await waitFor(page, text("登録結果を確認・再試行"), "resume after returning");
    await page(click("登録結果だけを照合"));
    await waitFor(page, "!" + text("登録結果だけを照合"), "read only reconciliation");
    assert.ok(await page(text("削除保留")));
    assert.equal((await request("day/task-options", {})).length, 2);
    assert.deepEqual(await request("day/pending", {}), { Plans: 1, Tasks: 0 });
    await page(click("登録結果を確認・再試行"));
    await waitFor(page, text("削除確認済み"), "deletion after reconciliation");
    assert.deepEqual(
      (await request("day/task-options", {})).map((t) => t.Title),
      ["連絡"],
    );
    await waitFor(page, text("登録確認済み"), "calendar receipt");
    assert.equal(await page(text("模擬登録済み")), false);
    assert.equal(Object.keys(await request("day/history", {})).length, 1);
    await page(click("ホームへ"));
    await waitFor(page, text("日々の記録と家計"), "calendar home");
    assert.deepEqual(await request("day/pending", {}), { Plans: 0, Tasks: 0 });
    assert.equal(await page(text(notice)), false);
    const view = await week();
    assert.equal(view.Planned, 1);
    assert.equal(view.Kcal, 320);
    await request("week/reflection", {
      Date,
      OperationID: "web-note",
      Revision: view.Revision,
      Reflection: "初回",
    });
  } else {
    const view = await week();
    assert.equal(view.Average, 53200);
    assert.equal(view.MealDays, 1);
    assert.equal(view.Kcal, 160);
    assert.equal(view.Planned, 1);
    assert.equal(view.Reflection, "訂正済み");
    assert.equal(flow.Required.Days.at(-1).Closing, 1299);
    const cards = await request("consult/sessions");
    assert.equal(cards.length, 1);
    if (phase === "compare") {
      assert.equal(view.Missed, 1);
      const history = await request("day/history", {});
      const [Key, d] = Object.entries(history)[0];
      await request("day/missed", {
        Key,
        ID: d.Preview.Review.History.Included[0],
        Missed: false,
      });
      await request(
        "day",
        {
          OperationID: "stale",
          Date,
          OriginalDate: Date,
          Revision: 0,
          Grams: 54100,
        },
        409,
      );
      const reply = await request("consult/chat", {
        ThreadID: cards[0].ThreadID,
        Question: Date + "の体重を教えて",
        Revision: 1,
      });
      assert.ok(JSON.stringify(reply).includes("53.200 kg"));
    } else {
      assert.equal(view.Missed, 0);
      assert.equal(cards[0].Revision, 2);
    }
    await page(click("資金繰り"));
    await waitFor(page, text("毎月15日始まり"), "cashflow");
    await page(click("ホームに戻る"));
  }
  if (phase === "restored") {
    const tasks = text("Microsoft To Do にタスクを登録");
    await waitFor(page, tasks, "task permission before relink");
    await waitFor(page, text("予定を組む"), "calendar permission before relink");
    // 認可画面の遷移は本人用Webの隔離試験で扱い、ここでは外部へ移動しない。
    const { URL: start } = await request("day/microsoft/start", {});
    const params = new URL(start).searchParams;
    assert.equal(params.get("scope"), "openid Calendars.ReadBasic Tasks.Read");
    await request("day/microsoft/finish", {
      State: params.get("state"), Code: "mock-" + params.get("nonce"),
    }, 204);
    assert.equal((await request("day/destinations", {})).Configured, true);
    // 別端末で読み取り専用に変わった後、開いたままの画面に戻る。
    await page('window.dispatchEvent(new Event("focus"))');
    await waitFor(page, text("予定の確定履歴"), "calendar permission after relink");
    await waitFor(page, "!" + tasks, "task permission after relink");
    assert.equal(await page(text("予定を組む")), false);
  }
  if (phase === "disconnected") {
    assert.equal((await request("day/destinations", {})).Configured, false);
    await request("day/task-access", {}, 404);
    await request("day/calendar-access", {}, 404);
    assert.equal(Object.keys(await request("day/history", {})).length, 1);
  }
  await page(click("ログアウト"));
  await waitFor(page, text("本人として試す"), "logout");
  await request("cashflow", undefined, 401);
  console.log("Owner Web journey", phase, "OK");
}
