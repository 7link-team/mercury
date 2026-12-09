// End-to-end browser test for the marketplace support roles:
//   A. customer -> platform agent
//   B. merchant agent -> platform agent ("Contact platform support")
//   C. customer -> merchant agent
// It also checks requester labels, queue-bound sessions and, when IM_TEST_S3_*
// is set, image attachment previews.
const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { randomBytes, randomUUID } = require("node:crypto");
const { mkdtempSync, rmSync, writeFileSync } = require("node:fs");
const { tmpdir } = require("node:os");
const { join, resolve } = require("node:path");
const { createInterface } = require("node:readline");
const { deflateSync } = require("node:zlib");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

const password = "e2e-acceptance-password";

function png(width, height) {
  const crc = (buffer) => {
    let c = ~0;
    for (const byte of buffer) { c ^= byte; for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1)); }
    return ~c >>> 0;
  };
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(crc(body), body.length + 4);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0); header.writeUInt32BE(height, 4); header[8] = 8; header[9] = 2;
  const rows = Buffer.alloc((width * 3 + 1) * height, 0x80);
  for (let y = 0; y < height; y++) rows[y * (width * 3 + 1)] = 0;
  return Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), chunk("IHDR", header), chunk("IDAT", deflateSync(rows)), chunk("IEND", Buffer.alloc(0))]);
}

test("marketplace roles chat across platform and merchant tenants", { timeout: 120000 }, async (t) => {
  const { IM_TEST_BINARY: binary, IM_TEST_MYSQL_DSN: dsn, IM_TEST_REDIS_URL: redis, IM_TEST_BROWSER: executablePath } = process.env;
  assert.ok(binary && dsn && redis && executablePath, "Set IM_TEST_BINARY, IM_TEST_MYSQL_DSN, IM_TEST_REDIS_URL and IM_TEST_BROWSER");
  const id = randomUUID().slice(0, 8);
  const platform = "e2e-platform-" + id, shop = "e2e-shop-" + id;
  const keys = { [platform]: randomBytes(32).toString("base64url"), [shop]: randomBytes(32).toString("base64url") };
  const work = mkdtempSync(join(tmpdir(), "im-browser-b2b2c-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const requesterConfig = join(work, "requesters.json");
  writeFileSync(requesterConfig, JSON.stringify({
    [platform]: { secret: keys[platform], merchant_tenants: { [shop]: { shop: "shop-" + id } } },
    [shop]: keys[shop],
  }));
  const attachments = !!process.env.IM_TEST_S3_ENDPOINT;
  const s3 = attachments ? {
    IM_S3_ENDPOINT: process.env.IM_TEST_S3_ENDPOINT, IM_S3_BUCKET: process.env.IM_TEST_S3_BUCKET,
    IM_S3_REGION: process.env.IM_TEST_S3_REGION ?? "", IM_S3_ACCESS_KEY: process.env.IM_TEST_S3_ACCESS_KEY,
    IM_S3_SECRET_KEY: process.env.IM_TEST_S3_SECRET_KEY,
  } : {};
  const env = {
    ...process.env, ...s3, IM_MYSQL_DSN: dsn, IM_REDIS_URL: redis, IM_REDIS_PREFIX: platform,
    IM_HTTP_ADDR: "127.0.0.1:0", IM_REQUESTER_CONFIG: requesterConfig, IM_BOOTSTRAP_PASSWORD: password,
    IM_OPERATOR_TENANT: platform, IM_SETTINGS_KEY: randomBytes(32).toString("base64"),
  };
  execFileSync(binary, ["bootstrap-admin", platform, "E2E Platform", "owner"], { env, windowsHide: true, stdio: "ignore" });
  execFileSync(binary, ["bootstrap-admin", shop, "E2E Fashion Shop", "owner"], { env, windowsHide: true, stdio: "ignore" });
  const child = spawn(binary, { env, stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
  t.after(() => child.kill());
  const backend = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("Go startup timed out")), 10000);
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
  const frontend = await createServer({
    root, configFile: false, logLevel: "silent",
    server: { host: "127.0.0.1", port: 0, hmr: false, proxy: { "/v1": { target: backend }, "/connection": { target: backend, ws: true } } },
  });
  await frontend.listen();
  t.after(() => frontend.close());
  const site = "http://127.0.0.1:" + frontend.httpServer.address().port;
  const browser = await chromium.launch({ executablePath, headless: true });
  t.after(() => browser.close());

  const requesterSession = async (tenant, identity) => {
    const response = await fetch(backend + "/v1/tenants/" + tenant + "/requester-sessions", {
      method: "POST", headers: { authorization: "Bearer " + keys[tenant], "content-type": "application/json" }, body: JSON.stringify(identity),
    });
    assert.equal(response.status, 200, await response.clone().text());
    return (await response.json()).token;
  };
  const open = async (viewport = { width: 1100, height: 800 }, query = "") => {
    const context = await browser.newContext({ viewport });
    const page = await context.newPage();
    await page.goto(site + query);
    return page;
  };
  const online = (page) => page.locator("#status").getByText("实时在线").waitFor();
  const staff = async (tenant) => {
    const page = await open();
    await page.locator("#staff-tenant").fill(tenant);
    await page.locator("#staff-login-name").fill("owner");
    await page.locator("#staff-password").fill(password);
    await page.locator("#staff-login button").click();
    await online(page);
    return page;
  };
  const requester = async (token, viewport, query) => {
    const page = await open(viewport, query);
    await page.locator("#requester-entry").click();
    await page.locator("#requester-token").fill(token);
    await page.locator("#requester button").click();
    await online(page);
    return page;
  };
  const ask = async (page, subject, text) => {
    await page.locator("#subject").fill(subject);
    await page.locator("#create button").click();
    await page.locator("#title").getByText(subject).waitFor();
    await page.locator("#text").fill(text);
    await page.locator("#composer > button").click();
    await page.locator("#messages").getByText(text).waitFor();
  };
  const answer = async (agent, subject, label, reply) => {
    const room = agent.locator("#rooms button").filter({ hasText: subject });
    await room.waitFor();
    assert.match(await room.innerText(), label, "room list must identify the requester");
    await room.click();
    assert.match(await agent.locator("#detail").innerText(), label, "header must identify the requester");
    await agent.locator("#claim").click();
    await agent.locator("#text").fill(reply);
    await agent.locator("#composer > button").click();
  };

  const platformAgent = await staff(platform);
  const shopAgent = await staff(shop);
  assert.equal(await platformAgent.locator("#platform-contact").isHidden(), true, "platform agents cannot contact themselves");

  // A. Customer -> platform agent.
  const customer = await requester(await requesterSession(platform, { kind: "customer", subject: "account-14", display_name: "Ana Lim", attributes: { Membership: "Gold" } }),
    { width: 390, height: 844 }, "?item_type=product&item_id=sku-77&item_title=Rain%20Jacket&item_price=RM%20199");
  await customer.locator("#tenant-name").getByText("E2E Platform").waitFor();
  await ask(customer, "Refund for order 1024", "Where is my refund?");
  await answer(platformAgent, "Refund for order 1024", /用户 · Ana Lim/, "Your refund is on its way.");
  await customer.locator("#messages").getByText("Your refund is on its way.").waitFor();
  // The agent sees who is asking, from where, and about what.
  const visitor = platformAgent.locator("#visitor-panel");
  await visitor.locator("summary").click();
  await visitor.getByText("Membership: Gold").waitFor();
  const details = await visitor.innerText();
  for (const fact of ["已登录", "127.0.0.1", "网页", "商品 · Rain Jacket", "ID sku-77", "RM 199", site]) {
    assert.ok(details.includes(fact), "visitor panel must show " + fact + ": " + details);
  }
  // The customer's open page keeps a realtime connection, so the agent sees them online.
  await visitor.locator(".presence.is-online").waitFor();
  // Admins list who is connected across replicas.
  await platformAgent.locator("#staff-management > summary").click();
  await platformAgent.locator("#online-users > summary").click();
  await platformAgent.locator("#online-list").getByText(/用户 · Ana Lim — \d+ 个连接/).waitFor();
  assert.match(await platformAgent.locator("#online-summary").innerText(), /人在线 · \d+ 个连接 · 1 个节点/);
  await platformAgent.locator("#staff-management > summary").click();

  // B. Merchant agent -> platform agent from the workbench.
  const contact = shopAgent.locator("#platform-contact");
  await contact.waitFor();
  const [merchant] = await Promise.all([shopAgent.context().waitForEvent("page"), contact.click()]);
  await online(merchant);
  assert.equal(new URL(merchant.url()).hash, "", "the session token must leave the address bar");
  await ask(merchant, "Commission rate question", "What is this month's commission?");
  await answer(platformAgent, "Commission rate question", new RegExp("商家 · shop-" + id + " · E2E Fashion Shop · owner"), "It stays at 5%.");
  await merchant.locator("#messages").getByText("It stays at 5%.").waitFor();
  assert.equal(await shopAgent.locator("#staff-login").isHidden(), true, "the merchant workbench stays signed in");
  assert.equal(await shopAgent.locator("#rooms").getByText("Commission rate question").count(), 0, "platform conversations stay in the platform tenant");

  // C. Customer -> merchant agent.
  const shopper = await requester(await requesterSession(shop, { kind: "customer", subject: "account-14", display_name: "Ana Lim" }));
  await ask(shopper, "Size exchange", "Can I swap to size M?");
  await answer(shopAgent, "Size exchange", /用户 · Ana Lim/, "Yes, we will send size M.");
  await shopper.locator("#messages").getByText("Yes, we will send size M.").waitFor();
  assert.equal(await platformAgent.locator("#rooms").getByText("Size exchange").count(), 0, "merchant conversations stay in the merchant tenant");

  // Guests are labelled, and queue-bound sessions only offer their queue.
  const guest = await open(undefined, "?tenant=" + platform);
  assert.equal(await guest.locator("#tenant").inputValue(), platform, "?tenant= pre-fills the guest form");
  await guest.locator("#guest button").click();
  await online(guest);
  await ask(guest, "Anonymous question", "Hello?");
  await platformAgent.locator("#rooms button").filter({ hasText: "Anonymous question" }).getByText("访客").waitFor();
  const owner = await (await fetch(backend + "/v1/staff/login", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ tenant: platform, login: "owner", password }),
  })).json();
  const created = await fetch(backend + "/v1/queues", {
    method: "POST", headers: { authorization: "Bearer " + owner.token, "content-type": "application/json" }, body: JSON.stringify({ name: "Merchant inquiries" }),
  });
  assert.equal(created.status, 200);
  const merchantQueue = await created.json();
  const bound = await requester(await requesterSession(platform, { kind: "merchant", subject: "member-23", shop: "shop-" + id, queue_id: merchantQueue.id }));
  await bound.locator("#queue-option").waitFor();
  assert.deepEqual(await bound.locator("#create-queue option").allInnerTexts(), ["Merchant inquiries"], "a queue-bound session offers only its queue");

  // Operations console: message counters, the operator's views and an audited setting change.
  const api = async (path, token, init = {}) => {
    const response = await fetch(backend + path, { ...init, headers: { authorization: "Bearer " + token, "content-type": "application/json" } });
    return { status: response.status, body: await response.json() };
  };
  const live = await api("/v1/console/live", owner.token);
  assert.equal(live.status, 200);
  const counted = live.body.messages.per_minute.reduce((sum, point) => sum + point.count, 0);
  assert.ok(counted >= 4, "messages are counted in Redis (" + counted + ")");
  assert.ok(live.body.conversations.last_24h.opened >= 3 && live.body.users.online >= 3, "live figures cover the tenant");
  const consolePage = async (tenant) => {
    const page = await open({ width: 1280, height: 900 }, "/console.html");
    await page.getByLabel("租户标识").fill(tenant);
    await page.getByLabel("账号").fill("owner");
    await page.getByLabel("密码").fill(password);
    await page.getByRole("button", { name: "登录" }).click();
    await page.locator("main").getByText("排队中").first().waitFor();
    return page;
  };
  const operatorConsole = await consolePage(platform);
  await operatorConsole.locator("nav").getByText("平台总览").click();
  await operatorConsole.locator("#overview-q").fill(shop);
  await operatorConsole.locator("main").getByRole("button", { name: "筛选" }).click();
  await operatorConsole.locator("main").getByText(shop).first().waitFor();
  await operatorConsole.locator("nav").getByText("运行时设置").click();
  const row = operatorConsole.locator("article.setting").filter({ hasText: "realtime.max_user_connections" });
  await row.getByRole("button", { name: "编辑" }).click();
  await row.locator("input").first().fill("25");
  await row.getByLabel(/原因/).fill("E2E 验收 " + id);
  await row.getByRole("button", { name: /保存/ }).click();
  await row.getByRole("button", { name: "确认" }).click();
  await row.getByText("已保存。").waitFor();
  await operatorConsole.locator("nav").getByText("变更记录").click();
  await operatorConsole.locator("main").locator(".change-reason").getByText("E2E 验收 " + id).waitFor();
  const merchantConsole = await consolePage(shop);
  assert.equal(await merchantConsole.locator("nav").getByText("平台总览").count(), 0, "tenant admins do not see the platform overview");
  assert.equal((await api("/v1/console/overview", (await (await fetch(backend + "/v1/staff/login", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ tenant: shop, login: "owner", password }),
  })).json()).token)).status, 403);

  if (attachments) {
    await customer.locator("#rooms button").filter({ hasText: "Refund for order 1024" }).click();
    await customer.locator("#attachment-file").setInputFiles({ name: "receipt.png", mimeType: "image/png", buffer: png(64, 48) });
    await customer.locator("#attachment-send").click();
    await platformAgent.locator("#rooms button").filter({ hasText: "Refund for order 1024" }).click();
    const thumb = platformAgent.locator(".attachment-thumb img").last();
    await thumb.waitFor();
    await platformAgent.waitForFunction((image) => image.naturalWidth === 64, await thumb.elementHandle());
    await platformAgent.locator(".attachment-thumb").last().click();
    await platformAgent.waitForFunction(() => document.querySelector("#attachment-preview img")?.naturalWidth === 64);
    await platformAgent.locator("#voice-message-close").click();
  } else {
    t.diagnostic("IM_TEST_S3_ENDPOINT is unset; skipped attachment previews");
  }
});
