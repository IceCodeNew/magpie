// A provision key (#9999) is a pipeline's credential for the Library: it is
// made one in the new key's form, writes the instructions, the skills or
// both, and reaches no model or MCP server. Its row says so and its menu
// offers only what such a key takes, and Connect a client leaves it out.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { fixture } = require("./fixtures/caller-keys.cjs");
const { watchSettingsReads, settingsDrawn } = require("./reader.cjs");

const words = {
  en: { use: "Key is for", more: "Key actions", models: "Models and MCP servers", skills: "Library: skills only", tag: "Library only · Skills only", both: "Library only · Instructions and skills", off: "Library only · Off", write: "Can write", api: "Library API", any: "From any computer", none: "Off", all: "Instructions and skills", menu: ["Disable key", "Can write", "Library API", "Rotate key", "Remove"], said: "CI works from any computer" },
  zh: { use: "密钥用途", more: "密钥操作", models: "模型和 MCP 服务器", skills: "资源库：仅技能", tag: "资源库专用 · 仅技能", both: "资源库专用 · 指令和技能", off: "资源库专用 · 关闭", write: "可写内容", api: "资源库 API", any: "任何电脑均可", none: "关闭", all: "指令和技能", menu: null, said: "CI 现在可在任何电脑上使用" },
  de: { use: "Schlüssel ist für", more: "Schlüsselaktionen", models: "Modelle und MCP-Server", skills: "Bibliothek: nur Skills", tag: "Nur Bibliothek · Nur Skills", both: "Nur Bibliothek · Anweisungen und Skills", off: "Nur Bibliothek · Aus", write: "Darf schreiben", api: "Bibliotheks-API", any: "Von jedem Computer", none: "Aus", all: "Anweisungen und Skills", menu: null, said: "CI funktioniert von jedem Computer aus" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const width of [1100, 420]) {
    for (const [lang, w] of Object.entries(words)) {
      test(`${engine} ${width} ${lang}: a provision key is made, changed and kept from models`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 700 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(6000);
        page.setDefaultNavigationTimeout(60000);
        const events = [], errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", fixture(lang, "light", events, { lan: true, keys: [
          { id: "laptop", name: "Laptop", masked: "sk-magpie-key-…111111", group: "Team" },
        ] }));
        await watchSettingsReads(page);
        await page.goto("http://magpie.test/?view=gateway");
        await settingsDrawn(page);
        await page.locator('#gatewayKeys .acc[data-key="laptop"]').waitFor();
        const row = page.locator('#gatewayKeys .acc[data-key="new-key-1"]');
        const tag = row.locator(".key-library");
        const pick = (name) => page.locator(".proto-menu .pm-item").filter({ has: page.locator(".pm-name", { hasText: new RegExp(`^${name}$`) }) });
        const act = async (name) => {
          await row.hover();
          await row.getByRole("button", { name: w.more, exact: true }).click();
          await page.locator(".row-menu").waitFor();
          if (name) await page.locator(".row-menu [role=menuitem]").filter({ hasText: name }).click();
        };
        const sent = (action) => events.filter((e) => e.action === action).map((e) => e.body);

        // the form: an ordinary key unless picked otherwise, and no group's
        // settings for one that uses no model
        await page.locator("#addGatewayKey").click();
        const form = page.locator("#gatewayKeys .acc.adding");
        const use = form.locator(".key-scopes-draft");
        assert.equal((await use.textContent()).trim(), w.models);
        assert.equal(await use.getAttribute("aria-label"), w.use);
        assert.equal(await form.locator(".key-group-draft").isVisible(), true);
        await use.click();
        await pick(w.skills).click();
        assert.equal((await use.textContent()).trim(), w.skills);
        assert.equal(await form.locator(".key-group-draft").isVisible(), false);
        await form.locator("input").first().fill("CI");
        await form.locator("button.primary").click();
        await row.waitFor();
        assert.deepEqual(sent("add-key"), [{ name: "CI", library: "local", libraryScopes: ["library.skills"] }]);

        // its row says what it is, always, and none of what it can't use
        await page.mouse.move(0, 0);
        assert.equal((await tag.textContent()).trim(), w.tag);
        assert.ok((await tag.boundingBox()).width > 0, "the tag is hidden");
        assert.equal(await row.locator(".amodels").count(), 1, "a provision key shows a badge for models, limits or MCP");

        await act();
        const items = (await page.locator(".row-menu [role=menuitem]").allTextContents()).map((s) => s.trim());
        assert.equal(items.length, 5);
        if (w.menu) assert.deepEqual(items, w.menu);
        await page.keyboard.press("Escape");

        // the level alone, then the scopes alone: neither changes the other
        await act(w.api);
        await pick(w.any).click();
        await page.waitForFunction((want) => document.querySelector("#status")?.textContent.trim() === want, w.said);
        assert.deepEqual(sent("library-key"), [{ key: "new-key-1", library: "any" }]);
        await act(w.write);
        await pick(w.all).click();
        await page.waitForFunction((want) => document.querySelector('[data-key="new-key-1"] .key-library')?.textContent.trim() === want, w.both);
        assert.deepEqual(sent("library-key").at(-1), { key: "new-key-1", library: "any", libraryScopes: ["library.instructions", "library.skills"] });

        // off, it is a provision key still, and says so
        await act(w.api);
        await pick(w.none).click();
        await page.waitForFunction((want) => document.querySelector('[data-key="new-key-1"] .key-library')?.textContent.trim() === want, w.off);

        // the next key starts as an ordinary one
        await page.locator("#addGatewayKey").click();
        assert.equal((await use.textContent()).trim(), w.models);

        // its secret is never read for Connect a client
        assert.ok(!sent("copy-key").some((b) => b.key === "new-key-1"), "Connect a client took a provision key");
        const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        assert.ok(over <= 0, `the page scrolls sideways by ${over}px`);
        assert.equal(await page.locator("select").count(), 0, "no native select");
        assert.deepEqual(errors, []);
      });
    }
  }

  test(`${engine}: Connect a client passes over a provision key listed first`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const page = await (await browser.newContext({ viewport: { width: 1100, height: 900 } })).newPage();
    page.setDefaultTimeout(6000);
    const events = [];
    // the page is given this computer's network address, where a key is
    // needed and the first is taken when none was picked
    await page.addInitScript(() => localStorage.setItem("magpie.connectAddress", "http://192.168.1.10:3999"));
    await page.route("**/*", fixture("en", "light", events, { lan: true, keys: [
      { id: "ci", name: "CI", masked: "sk-magpie-key-…555555", library: "any", libraryScopes: ["library.skills"] },
      { id: "laptop", name: "Laptop", masked: "sk-magpie-key-…111111" },
    ] }));
    await watchSettingsReads(page);
    await page.goto("http://magpie.test/?view=gateway");
    await settingsDrawn(page);
    await page.locator('#gatewayKeys .acc[data-key="ci"]').waitFor();
    const until = Date.now() + 6000;
    while (!events.some((e) => e.action === "copy-key") && Date.now() < until) await page.waitForTimeout(50);
    assert.deepEqual(events.filter((e) => e.action === "copy-key").map((e) => e.body.key).filter((k, i, a) => a.indexOf(k) === i), ["laptop"]);
  });
}
