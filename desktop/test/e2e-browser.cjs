// End-to-end browser test for the marketplace support roles:
//   A. customer -> platform agent
//   B. merchant agent -> platform agent ("Contact platform support")
//   C. customer -> merchant agent
// It also checks requester labels, queue-bound sessions and, when IM_TEST_S3_*
// is set, image attachment previews.
const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { generateKeyPairSync, randomBytes, randomUUID, sign } = require("node:crypto");
const { createServer: createHTTPServer } = require("node:http");
const { resolve } = require("node:path");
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

// startPlatform stands in for the integrating backend: it signs assertions with
// an Ed25519 key and serves the public half as JWKS on a loopback address.
async function startPlatform() {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const jwks = JSON.stringify({ keys: [{ ...publicKey.export({ format: "jwk" }), kid: "k1", use: "sig" }] });
  const product = {
    id: "sku-tee", title: "Cotton T-shirt", price: "RM 59.00",
    url: "https://example.com/p/shirt", image: "https://example.com/shirt.png",
    options: [{ name: "Colour", values: ["Black", "White"] }, { name: "Size", values: ["M", "L"] }],
    variants: [
      { id: "black-m", options: { Colour: "Black", Size: "M" }, available: true },
      { id: "white-l", options: { Colour: "White", Size: "L" }, price: "RM 65.00", available: true },
    ],
  };
  const server = createHTTPServer((request, response) => {
    response.setHeader("content-type", "application/json");
    if (request.url === "/jwks.json") return response.end(jwks);
    if (new URL(request.url, "http://127.0.0.1").pathname === "/catalog/products/sku-tee") return response.end(JSON.stringify(product));
    response.writeHead(404).end("{}");
  });
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url");
  return {
    url: "http://127.0.0.1:" + server.address().port + "/jwks.json",
    catalog: "http://127.0.0.1:" + server.address().port + "/catalog",
    close: () => server.close(),
    sign(claims) {
      const now = Math.floor(Date.now() / 1000);
      const input = encode({ alg: "EdDSA", typ: "JWT", kid: "k1" }) + "." +
        encode({ aud: "7link-im", iat: now, exp: now + 60, jti: randomUUID(), ...claims });
      return input + "." + sign(null, Buffer.from(input), privateKey).toString("base64url");
    },
  };
}

test("marketplace roles chat across platform and merchant tenants", { timeout: 120000 }, async (t) => {
  const { IM_TEST_BINARY: binary, IM_TEST_MYSQL_DSN: dsn, IM_TEST_REDIS_URL: redis, IM_TEST_BROWSER: executablePath } = process.env;
  assert.ok(binary && dsn && redis && executablePath, "Set IM_TEST_BINARY, IM_TEST_MYSQL_DSN, IM_TEST_REDIS_URL and IM_TEST_BROWSER");
  const id = randomUUID().slice(0, 8);
  const platform = "e2e-platform-" + id, shop = "e2e-shop-" + id;
  const signer = await startPlatform();
  t.after(() => signer.close());
  const attachments = !!process.env.IM_TEST_S3_ENDPOINT;
  const s3 = attachments ? {
    IM_S3_ENDPOINT: process.env.IM_TEST_S3_ENDPOINT, IM_S3_BUCKET: process.env.IM_TEST_S3_BUCKET,
    IM_S3_REGION: process.env.IM_TEST_S3_REGION ?? "", IM_S3_ACCESS_KEY: process.env.IM_TEST_S3_ACCESS_KEY,
    IM_S3_SECRET_KEY: process.env.IM_TEST_S3_SECRET_KEY,
  } : {};
  const env = {
    ...process.env, ...s3, IM_MYSQL_DSN: dsn, IM_REDIS_URL: redis, IM_REDIS_PREFIX: platform,
    IM_HTTP_ADDR: "127.0.0.1:0", IM_PLATFORM_JWKS_URL: signer.url, IM_BOOTSTRAP_PASSWORD: password,
    IM_PLATFORM_CATALOG_URL: signer.catalog,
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
  // The same path addresses as the gateway (docs/routing.md).
  const { historyFallback } = await import(pathToFileURL(resolve(root, "vite.config.js")).href);
  const frontend = await createServer({
    root, configFile: false, logLevel: "silent", plugins: [historyFallback()],
    server: { host: "127.0.0.1", port: 0, hmr: false, proxy: { "/v1": { target: backend }, "/connection": { target: backend, ws: true } } },
  });
  await frontend.listen();
  t.after(() => frontend.close());
  const site = "http://127.0.0.1:" + frontend.httpServer.address().port;
  const browser = await chromium.launch({ executablePath, headless: true });
  t.after(() => browser.close());

  // The platform places the shop under itself on the first assertion naming it.
  const organizations = { [platform]: { id: platform }, [shop]: { id: shop, parent: { id: platform } } };
  const requesterSession = async (tenant, claims) => {
    const assertion = signer.sign({ act: "requester", tenant: organizations[tenant], ...claims });
    const response = await fetch(backend + "/v1/platform/sessions", {
      method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ assertion }),
    });
    assert.equal(response.status, 200, await response.clone().text());
    return (await response.json()).token;
  };
  // Shop customers sign in first, so the shop is under the platform before its agent signs in.
  const shopperToken = await requesterSession(shop, { sub: "account-14", name: "Ana Lim" });
  const open = async (viewport = { width: 1100, height: 800 }, query = "") => {
    const context = await browser.newContext({ viewport });
    const page = await context.newPage();
    await page.goto(site + query);
    return page;
  };
  const online = (page) => page.locator("#status").getByText("实时在线").waitFor();
  const staff = async (tenant) => {
    const page = await open();
    await page.locator("#staff-entry").click();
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
    if (!(await page.locator("#create-dialog").isVisible())) await page.locator("#create-open").click();
    await page.locator("#subject").fill(subject);
    await page.locator("#create-submit").click();
    await page.locator("#title").getByText(subject).waitFor();
    await page.locator("#text").fill(text);
    await page.locator("#composer-send").click();
    await page.locator("#messages").getByText(text).waitFor();
  };
  const answer = async (agent, subject, label, reply) => {
    const room = agent.locator("#rooms a").filter({ hasText: subject });
    await room.waitFor();
    assert.match(await room.innerText(), label, "room list must identify the requester");
    await room.click();
    assert.match(await agent.locator("#detail").innerText(), label, "header must identify the requester");
    await agent.locator("#claim").click();
    await agent.locator("#text").fill(reply);
    await agent.locator("#composer-send").click();
  };

  const platformAgent = await staff(platform);
  const shopAgent = await staff(shop);
  assert.equal(await platformAgent.locator("#platform-contact").isHidden(), true, "platform agents cannot contact themselves");

  // A. Customer -> platform agent.
  const customer = await requester(await requesterSession(platform, { sub: "account-14", name: "Ana Lim", attributes: { Membership: "Gold" } }),
    { width: 390, height: 844 }, "?item_type=product&item_id=sku-77&item_title=Rain%20Jacket&item_price=RM%20199");
  await customer.locator("#tenant-name").getByText("E2E Platform").waitFor();
  await customer.waitForURL(site + "/conversations/new");
  assert.equal(await customer.locator("#subject").inputValue(), "Rain Jacket");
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
  await platformAgent.locator("#rail [data-rail=staff]").click();
  await platformAgent.locator("#online-users > summary").click();
  await platformAgent.locator("#online-list").getByText(/用户 · Ana Lim — \d+ 个连接/).waitFor();
  assert.match(await platformAgent.locator("#online-summary").innerText(), /人在线 · \d+ 个连接 · 1 个节点/);
  await platformAgent.locator("#drawer-close").click();

  // Product handoffs reuse the open room and distinguish partial and complete selections.
  const roomPath = new URL(customer.url()).pathname;
  assert.match(roomPath, /^\/conversations\/\d+$/);
  const productEntry = async (variant, width, ready) => {
    const response = await fetch(backend + "/v1/platform/sessions", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ assertion: signer.sign({ act: "requester", tenant: organizations[platform], sub: "account-14", name: "Ana Lim" }) }),
    });
    assert.equal(response.status, 200);
    const { handoff } = await response.json();
    const query = new URLSearchParams({ item_type: "product", item_id: "sku-tee", item_title: "Cotton T-shirt", ...variant });
    const context = await browser.newContext({ viewport: { width, height: 840 } });
    const page = await context.newPage();
    const requests = [];
    if (ready) page.on("response", reply => {
      const url = new URL(reply.url());
      if (url.pathname.startsWith("/v1/")) requests.push([url.pathname, url.search, reply.status()]);
    });
    await Promise.all([
      ready?.(page),
      page.goto(site + "/?" + query + "#handoff=" + encodeURIComponent(handoff.code)).then(() => page.waitForURL(site + roomPath)),
    ]).catch(async error => {
      t.diagnostic(JSON.stringify({ requests, pathname: new URL(page.url()).pathname, status: await page.locator("#status").innerText() }));
      throw error;
    });
    if (!ready) await page.locator("#card-offer .product-card.medium").waitFor();
    return page;
  };
  const partial = await productEntry({ item_variant: "Colour: Black" }, 320);
  await partial.locator(".card-offer-variant").getByText("Black · Size待选").waitFor();
  assert.equal(await partial.locator(".product-card-open").first().getAttribute("href"), "https://example.com/p/shirt");
  assert.equal(await partial.evaluate(() => document.documentElement.scrollWidth), 320);
  await partial.getByRole("button", { name: "发送商品", exact: true }).click();
  const picker = partial.locator("dialog[open]");
  await picker.getByRole("radio", { name: "Black" }).waitFor();
  await picker.getByRole("radio", { name: "M", exact: true }).click();
  await picker.getByRole("button", { name: "发送商品", exact: true }).click();
  await partial.locator("#messages .product-card").getByText("Cotton T-shirt").waitFor();
  await partial.locator("#card-offer").waitFor({ state: "hidden" });

  const full = await productEntry({ item_variant_id: "white-l", item_variant: "Colour: White / Size: L" }, 900);
  await full.locator(".card-offer-variant").getByText("White / L").waitFor();
  await full.locator("#card-offer").getByText("RM 65.00").waitFor();
  if (process.env.IM_TEST_ROUTE_SCREENSHOTS) {
    for (const width of [1280, 900, 320]) {
      await full.setViewportSize({ width, height: 840 });
      await full.screenshot({ path: resolve(process.env.IM_TEST_ROUTE_SCREENSHOTS, "routing-offer-" + width + ".png") });
    }
  }
  await full.getByRole("button", { name: "发送商品", exact: true }).click();
  await full.locator("#messages .product-card").getByText("White", { exact: true }).waitFor();
  await full.reload();
  await full.locator("#messages .product-card").getByText("White", { exact: true }).waitFor();
  await full.locator("#card-offer").waitFor({ state: "hidden" });
  // Seed the history from the assigned agent, leaving the requester's rate limit available for the handoff.
  const agentToken = await platformAgent.evaluate(() => JSON.parse(sessionStorage.getItem("im.session")).token);
  for (let index = 1; index <= 50; index++) {
    const message = await fetch(backend + "/v1" + roomPath + "/messages", {
      method: "POST", headers: { authorization: "Bearer " + agentToken, "content-type": "application/json" },
      body: JSON.stringify({ request_key: randomUUID(), body: "Follow-up " + index }),
    });
    assert.equal(message.status, 200, await message.clone().text());
  }
  const sameVariant = await productEntry({ item_variant_id: "white-l" }, 900, page =>
    page.waitForResponse(async response => {
      const url = new URL(response.url());
      if (url.pathname !== "/v1" + roomPath + "/messages" || !url.searchParams.has("before") || !response.ok()) return false;
      const history = await response.json();
      return history.some(message => message.card?.variant_id === "white-l");
    }, { timeout: 8000 }));
  await sameVariant.locator("#messages").getByText("Follow-up 50", { exact: true }).waitFor();
  await sameVariant.locator("#card-offer").waitFor({ state: "hidden" });
  const routeCheck = sameVariant;
  await routeCheck.goto(site + "/conversations?q=Refund");
  const result = routeCheck.locator("#rooms a").filter({ hasText: "Refund for order 1024" });
  await result.click();
  await routeCheck.waitForURL(site + roomPath + "?q=Refund");
  await routeCheck.goBack();
  await routeCheck.waitForURL(site + "/conversations?q=Refund");
  assert.equal(await routeCheck.locator("#inbox-query").inputValue(), "Refund");
  await routeCheck.goForward();
  await routeCheck.locator("#title").getByText("Refund for order 1024").waitFor();
  await routeCheck.goto(site + "/");
  await routeCheck.waitForURL(site + roomPath + "?q=Refund");
  await partial.context().close();
  await full.context().close();
  await sameVariant.context().close();

  const help = await open({ width: 900, height: 600 }, "/help/en-US/integration-principle");
  await help.locator("#content h1").waitFor();
  const helpPath = new URL(help.url()).pathname;
  assert.equal(helpPath, "/help/en-US/integration-principle");
  await help.evaluate(() => window.scrollTo({ top: 500, behavior: "instant" }));
  await help.waitForFunction(() => window.scrollY > 100 && history.state?.scroll?.["html@0"] > 100);
  const scroll = await help.evaluate(() => window.scrollY);
  await help.reload();
  await help.waitForFunction(expected => Math.abs(window.scrollY - expected) <= 2, scroll);
  await help.context().close();

  // B. Merchant agent -> platform agent from the workbench.
  const contact = shopAgent.locator("#platform-contact");
  await contact.waitFor();
  const [merchant] = await Promise.all([shopAgent.context().waitForEvent("page"), contact.click()]);
  await online(merchant);
  assert.equal(new URL(merchant.url()).hash, "", "the session token must leave the address bar");
  await ask(merchant, "Commission rate question", "What is this month's commission?");
  await answer(platformAgent, "Commission rate question", new RegExp("商家 · " + shop + " · E2E Fashion Shop · owner"), "It stays at 5%.");
  await merchant.locator("#messages").getByText("It stays at 5%.").waitFor();
  assert.equal(await shopAgent.locator("#staff-login").isHidden(), true, "the merchant workbench stays signed in");
  assert.equal(await shopAgent.locator("#rooms").getByText("Commission rate question").count(), 0, "platform conversations stay in the platform tenant");

  // C. Customer -> merchant agent.
  const shopper = await requester(shopperToken);
  await ask(shopper, "Size exchange", "Can I swap to size M?");
  await answer(shopAgent, "Size exchange", /用户 · Ana Lim/, "Yes, we will send size M.");
  await shopper.locator("#messages").getByText("Yes, we will send size M.").waitFor();
  assert.equal(await platformAgent.locator("#rooms").getByText("Size exchange").count(), 0, "merchant conversations stay in the merchant tenant");

  // Guests are labelled, and queue-bound sessions only offer their queue.
  const owner = await (await fetch(backend + "/v1/staff/login", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ tenant: platform, login: "owner", password }),
  })).json();
  // With a platform, anonymous chat is open only where an administrator opened it.
  const opened = await fetch(backend + "/v1/console/guest-access", {
    method: "PUT", headers: { authorization: "Bearer " + owner.token, "content-type": "application/json" }, body: JSON.stringify({ open: true }),
  });
  assert.equal(opened.status, 200);
  const guest = await open(undefined, "?tenant=" + platform);
  assert.equal(await guest.locator("#tenant").inputValue(), platform, "?tenant= pre-fills the guest form");
  await guest.locator("#guest button").click();
  await online(guest);
  await ask(guest, "Anonymous question", "Hello?");
  await platformAgent.locator("#rooms a").filter({ hasText: "Anonymous question" }).getByText("访客").waitFor();
  const created = await fetch(backend + "/v1/queues", {
    method: "POST", headers: { authorization: "Bearer " + owner.token, "content-type": "application/json" }, body: JSON.stringify({ name: "Merchant inquiries" }),
  });
  assert.equal(created.status, 200);
  const merchantQueue = await created.json();
  const bound = await requester(await requesterSession(platform, { sub: "member-23", org: "shop-" + id, queue: merchantQueue.name }));
  await bound.locator("#create-open").click();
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
    const page = await open({ width: 1280, height: 900 }, "/console");
    await page.getByLabel("组织标识").fill(tenant);
    await page.getByLabel("账号").fill("owner");
    await page.getByLabel("密码").fill(password);
    await page.getByRole("button", { name: "登录" }).click();
    await page.locator("main").getByText("排队中").first().waitFor();
    return page;
  };
  const operatorConsole = await consolePage(platform);
  await operatorConsole.waitForURL(site + "/console/live");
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
  await operatorConsole.waitForURL(site + "/console/history");
  await operatorConsole.locator("main").locator(".entry-reason").getByText("E2E 验收 " + id).waitFor();
  const merchantConsole = await consolePage(shop);
  assert.equal(await merchantConsole.locator("nav").getByText("平台总览").count(), 0, "tenant admins do not see the platform overview");
  assert.equal((await api("/v1/console/overview", (await (await fetch(backend + "/v1/staff/login", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ tenant: shop, login: "owner", password }),
  })).json()).token)).status, 403);

  if (attachments) {
    await customer.locator("#rooms a").filter({ hasText: "Refund for order 1024" }).click();
    await customer.locator("#attachment-file").setInputFiles({ name: "receipt.png", mimeType: "image/png", buffer: png(64, 48) });
    await customer.locator("#attachment-send").click();
    await platformAgent.locator("#rooms a").filter({ hasText: "Refund for order 1024" }).click();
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
