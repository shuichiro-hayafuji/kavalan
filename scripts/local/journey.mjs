import assert from "node:assert/strict";

// ブラウザの本人セッションで、シミュレータと同じ台帳を読む。
export async function run({ page, click, text, waitFor, setup, phase }) {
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
    await waitFor(page, text("予定を組む"), "calendar enabled");
    await page(click("予定を組む"));
    await waitFor(page, text("予定案を作る"), "day form");
    const fill = async (selector, value) =>
      page(`(()=>{
      const field=document.querySelector(${JSON.stringify(selector)});
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,${JSON.stringify(value)});
      field.dispatchEvent(new Event("input",{bubbles:true}));
    })()`);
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
    await fill(".day-times label:first-child input", "08:00");
    await fill(".day-times label:last-child input", "07:00");
    await fill("[aria-label=活動名1]", "散歩");
    await page(click("予定案を作る"));
    await waitFor(page, text("終了時刻を指定"), "invalid range");
    await fill(".day-times label:last-child input", "09:00");
    await page(click("予定案を作る"));
    await waitFor(page, text("Outlook に登録する"), "calendar preview");
    for (const part of [Date, "08:00 – 08:30", "散歩", "Outlook の既定予定表"])
      assert.ok(await page(text(part)), part);
    assert.deepEqual(await request("day/history", {}), {});
    await page(click("時間・採用を調整"));
    await fill(".day-times label:last-child input", "");
    await page(click("調整した案を確認"));
    await waitFor(page, text("終了時刻を指定"), "incomplete edit");
    await fill(".day-times label:last-child input", "08:45");
    await page(click("調整した案を確認"));
    await waitFor(page, text("08:00 – 08:45"), "adjusted calendar preview");
    assert.deepEqual(await request("day/history", {}), {});
    await page(click("Outlook に登録する"));
    await waitFor(page, text("登録結果が未確認"), "lost calendar response");
    assert.equal(await page(text("登録確認済み")), false);
    await page(click("登録結果を確認・再試行"));
    await waitFor(page, text("登録確認済み"), "calendar receipt");
    assert.equal(await page(text("模擬登録済み")), false);
    assert.equal(Object.keys(await request("day/history", {})).length, 1);
    await page(click("ホームへ"));
    await waitFor(page, text("日々の記録と家計"), "calendar home");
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
  await page(click("ログアウト"));
  await waitFor(page, text("本人として試す"), "logout");
  await request("cashflow", undefined, 401);
  console.log("Owner Web journey", phase, "OK");
}
