const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { randomUUID } = require("node:crypto");
const { mkdtempSync, rmSync, writeFileSync } = require("node:fs");
const { tmpdir } = require("node:os");
const { join, resolve } = require("node:path");
const { createInterface } = require("node:readline");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

test("language switching preserves an active browser call", { timeout: 60000 }, async (t) => {
  const { IM_TEST_BINARY: binary, IM_TEST_MYSQL_DSN: dsn, IM_TEST_REDIS_URL: redis, IM_TEST_BROWSER: executablePath } = process.env;
  assert.ok(binary && dsn && redis && executablePath, "Set IM_TEST_BINARY, IM_TEST_MYSQL_DSN, IM_TEST_REDIS_URL and IM_TEST_BROWSER");
  const tenant = "voice-" + randomUUID();
  const work = mkdtempSync(join(tmpdir(), "im-browser-voice-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const config = join(work, "rtc.json");
  writeFileSync(config, JSON.stringify({
    agora: [{ version: "test", app_id: "1".repeat(32), certificate: "2".repeat(32) }],
    tenants: { [tenant]: { provider: "agora", version: "test" } },
  }));
  const env = { ...process.env, IM_MYSQL_DSN: dsn, IM_REDIS_URL: redis, IM_REDIS_PREFIX: tenant, IM_HTTP_ADDR: "127.0.0.1:0", IM_RTC_CONFIG: config };
  const agent = JSON.parse(execFileSync(binary, ["provision", tenant, "Browser voice test"], { env, windowsHide: true }));
  const child = spawn(binary, { env, stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
  t.after(() => child.kill());
  const backend = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("Go startup timed out")), 8000);
    child.once("error", reject);
    child.once("exit", (code) => reject(new Error("Go stopped with " + code)));
    createInterface({ input: child.stderr }).on("line", (line) => {
      if (!line.startsWith("{")) return;
      const { address } = JSON.parse(line);
      if (address) { clearTimeout(timer); resolve("http://" + address); }
    });
  });
  const root = resolve(__dirname, "../../web");
  const { createServer } = await import(pathToFileURL(resolve(root, "node_modules/vite/dist/node/index.js")).href);
  // The same path addresses as the gateway (docs/routing.md).
  const { historyFallback } = await import(pathToFileURL(resolve(root, "vite.config.js")).href);
  const frontend = await createServer({
    root, configFile: false, logLevel: "silent", plugins: [historyFallback()],
    server: { host: "127.0.0.1", port: 0, hmr: false, proxy: { "/v1": { target: backend }, "/connection": { target: backend, ws: true } } },
  });
  await frontend.listen();
  t.after(() => frontend.close());
  const browser = await chromium.launch({ executablePath, headless: true });
  t.after(() => browser.close());
  const guest = await browser.newPage({ viewport: { width: 375, height: 812 } });
  const staff = await browser.newPage({ viewport: { width: 1024, height: 768 } });
  for (const page of [guest, staff]) {
    await page.route(/\/src\/media-agora\.ts(?:\?.*)?$/, (route) => route.fulfill({
      contentType: "application/javascript",
      body: `
        export async function connect(credentials, events) {
          if (!credentials.token.startsWith("007")) throw Error("Invalid test media token");
          globalThis.media = { room: credentials.room, muted: false, renewals: 0, closed: false };
          events.state("connected");
          events.playbackBlocked(true);
          setTimeout(events.renew, 200);
          return {
            async mute(muted) { media.muted = muted; },
            async renew(next) { if (next.room !== media.room) throw Error("Room changed"); media.renewals++; },
            resumePlayback() { events.playbackBlocked(false); },
            async close() { media.closed = true; }
          };
        }
      `,
    }));
    await page.goto("http://127.0.0.1:" + frontend.httpServer.address().port);
  }
  await staff.locator("#staff-entry").click();
  await staff.locator("#agent-entry").click();
  await staff.locator("#token").fill(agent.token);
  await staff.locator("#agent button").click();
  await guest.locator("#tenant").fill(tenant);
  await guest.locator("#guest button").click();
  for (const page of [guest, staff]) await page.locator("#status").getByText("实时在线").waitFor();
  await guest.locator("#create-open").click();
  await guest.locator("#subject").fill("Voice verification");
  await guest.locator("#create-submit").click();
  await staff.locator("#rooms").getByText("Voice verification").click();
  await staff.locator("#claim").click();
  await guest.locator("#call-start").click();
  await staff.locator("#call-accept").click();
  for (const page of [guest, staff]) {
    await page.waitForFunction(() => globalThis.media?.renewals >= 1);
    await page.locator("#call-play").click();
  }
  assert.equal(await guest.evaluate(() => globalThis.media.room), await staff.evaluate(() => globalThis.media.room));
  await staff.locator("#staff-language").selectOption("en-US");
  await staff.locator("#call-status").getByText("Audio connected", { exact: true }).waitFor();
  await staff.getByRole("button", { name: "Mute", exact: true }).click();
  await staff.waitForFunction(() => globalThis.media?.muted);
  await staff.locator("#staff-language").selectOption("ms-MY");
  await staff.locator("#call-status").getByText("Audio disambungkan", { exact: true }).waitFor();
  assert.equal(await staff.locator("#call-mute").getAttribute("aria-pressed"), "true");
  assert.equal(await staff.evaluate(() => globalThis.media.closed), false);
  await staff.getByRole("button", { name: "Tamatkan panggilan", exact: true }).click();
  for (const page of [guest, staff]) await page.waitForFunction(() => globalThis.media?.closed);
  await guest.locator("#call-status").getByText("通话已结束", { exact: true }).waitFor();
  await guest.locator("#call-start").click();
  await staff.getByRole("button", { name: "Tolak", exact: true }).click();
  await guest.locator("#call-status").getByText("对方未接听", { exact: true }).waitFor();
});
