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
