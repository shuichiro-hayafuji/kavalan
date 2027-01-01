import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
const asset = (name) =>
  readFileSync(new URL("./dist/private/" + name, import.meta.url), "utf8");
const app = asset("app.js");
const login = asset("login.js");
assert.match(asset("index.html"), /src="\/app.js"/);
assert.match(asset("login.html"), /src="\/login.js"/);
assert.match(app, /\/login.html/);
assert.match(login, /https:\/\/accounts\.google\.com\/gsi\/client/);
assert.doesNotMatch(app, /accounts\.google\.com\/gsi/);
assert.doesNotMatch(login, /\/v1\/(cashflow|health|day|consult|setup)/);
assert.doesNotMatch(login + app, /\/v1\/mock-account/);
for (const file of ["login.css", "app.css", "app-icon.svg"])
  assert.ok(asset(file).length);
// 見本を本人の台帳へ投入する操作は配布用ビルドに含めない。
const labels = app.replace(/\\u([0-9a-f]{4})/gi, (_, code) => String.fromCharCode(parseInt(code, 16)));
assert.doesNotMatch(labels, /bank,sample,|サンプルで試す|照合を試す|見本定期券|架空の教材費を入力|架空の明細で試す|4月3日に交通費を2400円/);
assert.match(labels, /Outlook に登録する/);
assert.doesNotMatch(labels, /この内容で確定（デモ）|タスクだけ登録（デモ）|架空データ・予定とタスクは模擬登録|予定の履歴はデモサーバー/);
assert.doesNotMatch(labels, /食費の試算を確認しました|食費の変更を試算|\/v1\/plan\/(turn|reply)/);
