const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { fixture } = require("./fixtures/caller-keys.cjs");
const { watchSettingsReads, settingsDrawn } = require("./reader.cjs");

const words = {
  en: { use: "Key is for", more: "Key actions", models: "Models and MCP servers", skills: "Skills only", tag: "Library only · Skills only", both: "Library only · Instructions and skills", off: "Library only · Off", write: "Can write", api: "Library API", any: "From any computer", none: "Off", all: "Instructions and skills", menu: ["Disable key", "Can write", "Library API", "Rotate key", "Remove"], said: "CI: From any computer" },
  zh: { use: "密钥用途", more: "密钥操作", models: "模型和 MCP 服务器", skills: "仅技能", tag: "资源库专用 · 仅技能", both: "资源库专用 · 指令和技能", off: "资源库专用 · 关闭", write: "可写内容", api: "资源库 API", any: "任何电脑均可", none: "关闭", all: "指令和技能", menu: null, said: "CI: 任何电脑均可" },
};

async function openGateway(t, engine, width, lang, opts) {
  const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" })); t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width, height: 700 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(6000); page.setDefaultNavigationTimeout(60000);
  const events = [], errors = []; page.on("pageerror", (e) => errors.push(e.message));
  if (opts.connectAddress) await page.addInitScript((u) => localStorage.setItem("magpie.connectAddress", u), opts.connectAddress);
  await page.route("**/*", fixture(lang, "light", events, opts)); await watchSettingsReads(page); await page.goto("http://magpie.test/?view=gateway"); await settingsDrawn(page);
  return { page, events, errors };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const width of [1100, 420]) for (const [lang, w] of Object.entries(words)) test(`${engine} ${width} ${lang}: provision key`, async (t) => {
    const { page, events, errors } = await openGateway(t, engine, width, lang, { lan: true, keys: [{ id: "laptop", name: "Laptop", masked: "sk-magpie-key-…111111", group: "Team" }] });
    await page.locator('#gatewayKeys .acc[data-key="laptop"]').waitFor();
    const row = page.locator('#gatewayKeys .acc[data-key="new-key-1"]'), tag = row.locator(".key-library"), sent = (a) => events.filter((e) => e.action === a).map((e) => e.body);
    const pick = (n) => page.locator(".proto-menu .pm-item").filter({ has: page.locator(".pm-name", { hasText: new RegExp(`^${n}$`) }) });
    const act = async (n) => { await row.hover(); await row.getByRole("button", { name: w.more, exact: true }).click(); await page.locator(".row-menu").waitFor(); if (n) await page.locator(".row-menu [role=menuitem]").filter({ hasText: n }).click(); };
    await page.locator("#addGatewayKey").click();
    const form = page.locator("#gatewayKeys .acc.adding"), use = form.locator(".key-scopes-draft");
    assert.equal((await use.textContent()).trim(), w.models); assert.equal(await use.getAttribute("aria-label"), w.use); assert.equal(await form.locator(".key-group-draft").isVisible(), true);
    await use.click(); await pick(w.skills).click(); assert.equal((await use.textContent()).trim(), w.tag); assert.equal(await form.locator(".key-group-draft").isVisible(), false);
    await form.locator("input").first().fill("CI"); await form.locator("button.primary").click(); await row.waitFor();
    assert.deepEqual(sent("add-key"), [{ name: "CI", library: "local", libraryScopes: ["library.skills"] }]);
    await page.mouse.move(0, 0); assert.equal((await tag.textContent()).trim(), w.tag); assert.ok((await tag.boundingBox()).width > 0); assert.equal(await row.locator(".amodels").count(), 1);
    await act(); const items = (await page.locator(".row-menu [role=menuitem]").allTextContents()).map((s) => s.trim());
    assert.equal(items.length, 5); if (w.menu) assert.deepEqual(items, w.menu); await page.keyboard.press("Escape");
    await act(w.api); await pick(w.any).click(); await page.waitForFunction((want) => document.querySelector("#status")?.textContent.trim() === want, w.said);
    await act(w.write); await pick(w.all).click(); await page.waitForFunction((want) => document.querySelector('[data-key="new-key-1"] .key-library')?.textContent.trim() === want, w.both);
    await act(w.api); await pick(w.none).click(); await page.waitForFunction((want) => document.querySelector('[data-key="new-key-1"] .key-library')?.textContent.trim() === want, w.off);
    await page.locator("#addGatewayKey").click(); assert.equal((await use.textContent()).trim(), w.models); assert.ok(!sent("copy-key").some((b) => b.key === "new-key-1"));
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth) <= 0); assert.equal(await page.locator("select").count(), 0); assert.deepEqual(errors, []);
  });
  test(`${engine}: Connect skips provision key`, async (t) => {
    const { page, events } = await openGateway(t, engine, 1100, "en", { lan: true, connectAddress: "http://192.168.1.10:3999", keys: [{ id: "ci", name: "CI", masked: "sk-magpie-key-…555555", library: "any", libraryScopes: ["library.skills"] }, { id: "laptop", name: "Laptop", masked: "sk-magpie-key-…111111" }] });
    await page.locator('#gatewayKeys .acc[data-key="ci"]').waitFor();
    for (const until = Date.now() + 6000; !events.some((e) => e.action === "copy-key") && Date.now() < until;) await page.waitForTimeout(50);
    assert.deepEqual([...new Set(events.filter((e) => e.action === "copy-key").map((e) => e.body.key))], ["laptop"]);
  });
}
