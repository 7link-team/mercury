const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { randomUUID } = require("node:crypto");
const { createInterface } = require("node:readline");
const { resolve } = require("node:path");
const { pathToFileURL } = require("node:url");
const { test } = require("node:test");
const { _electron: electron } = require("playwright-core");

test("desktop exchanges messages with Go and catches up after its socket reconnects", { timeout: 60000 }, async (t) => {
  const executable = process.env.IM_TEST_BINARY;
  const mysql = process.env.IM_TEST_MYSQL_DSN;
  const redis = process.env.IM_TEST_REDIS_URL;
  assert.ok(executable && mysql && redis, "Set IM_TEST_BINARY, IM_TEST_MYSQL_DSN and IM_TEST_REDIS_URL");
  const tenant = "desktop-" + randomUUID();
  const env = { ...process.env, IM_MYSQL_DSN: mysql, IM_REDIS_URL: redis, IM_REDIS_PREFIX: tenant, IM_HTTP_ADDR: "127.0.0.1:0" };
  const agent = JSON.parse(execFileSync(executable, ["provision", tenant, "Desktop acceptance"], { env, windowsHide: true }));
  const go = spawn(executable, { env, stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
  t.after(() => go.kill());
  const backend = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("Go startup timed out")), 7000);
    go.once("error", reject);
    go.once("exit", (code) => reject(new Error(`Go stopped (${code})`)));
    createInterface({ input: go.stderr }).on("line", (line) => {
      if (!line.startsWith("{")) {
        if (line.includes("support request failed")) t.diagnostic(line);
        return;
      }
      const entry = JSON.parse(line);
      if (entry.level === "ERROR") t.diagnostic(entry.error ?? entry.msg);
      if (entry.address) {
        clearTimeout(timer);
        resolve("http://" + entry.address);
      }
    });
  });
  const root = resolve(__dirname, "../../web");
  const { createServer } = await import(pathToFileURL(resolve(root, "node_modules/vite/dist/node/index.js")).href);
  let upstream;
  let disconnected = false;
  const vite = await createServer({
    root, configFile: false, logLevel: "silent",
    server: {
      host: "127.0.0.1", port: 0, hmr: false,
      proxy: {
        "/v1": { target: backend },
        "/connection": {
          target: backend, ws: true,
          configure(proxy) {
            proxy.on("open", (socket) => {
              if (disconnected) socket.destroy();
              else upstream = socket;
            });
          },
        },
      },
    },
  });
  await vite.listen();
  t.after(() => vite.close());
  const origin = `http://127.0.0.1:${vite.httpServer.address().port}`;
  const app = await electron.launch({
    executablePath: process.env.IM_TEST_DESKTOP_EXE ?? require("electron"),
    args: process.env.IM_TEST_DESKTOP_EXE ? [] : [resolve(__dirname, "..")],
    env: { ...process.env, IM_DESKTOP_URL: origin, IM_DESKTOP_HEADLESS: "1" },
  });
  t.after(() => app.close());
  const page = await app.firstWindow();
  await page.waitForLoadState("load");

  const agentRequest = async (path, body, method = body === undefined ? "GET" : "POST") => {
    const response = await fetch(backend + path, {
      method, headers: { Authorization: "Bearer " + agent.token, "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body), signal: AbortSignal.timeout(5000),
    });
    assert.ok(response.ok, `${method} ${path}: ${response.status}`);
    return response.json();
  };
  await page.locator("#tenant").fill(tenant);
  await page.locator("#guest button").click();
  await page.locator("#status").getByText("实时在线").waitFor({ timeout: 7000 });
  await page.locator("#subject").fill("Desktop integration");
  const created = page.waitForResponse((response) => new URL(response.url()).pathname === "/v1/conversations" &&
    response.request().method() === "POST", { timeout: 6000 });
  await page.locator("#create button").click();
  const creation = await created;
  assert.ok(creation.ok(), `Create conversation: ${creation.status()} ${await creation.text()}`);
  await page.locator("#rooms").getByText("Desktop integration").waitFor({ timeout: 6000 });
  const inbox = await agentRequest("/v1/conversations/page");
  const room = inbox.items.find((item) => item.subject === "Desktop integration");
  assert.ok(room);
  const path = "/v1/conversations/" + room.id;
  await agentRequest(path + "/claim", undefined, "POST");
  await agentRequest(path + "/messages", { request_key: randomUUID(), body: "Online from agent" });
  await page.locator("#messages").getByText("Online from agent").waitFor({ timeout: 6000 });
  await page.locator("#text").fill("Desktop visitor reply");
  await page.locator("#composer button[type='submit'], #composer button:not([type])").first().click();
  await page.locator("#messages").getByText("Desktop visitor reply").waitFor({ timeout: 6000 });
  assert.ok((await agentRequest(path + "/messages")).some((message) => message.body === "Desktop visitor reply"));

  disconnected = true;
  assert.ok(upstream);
  upstream.destroy();
  await page.waitForFunction(() => document.querySelector("#status")?.textContent !== "实时在线", { timeout: 6000 });
  await agentRequest(path + "/messages", { request_key: randomUUID(), body: "Sent during disconnect" });
  disconnected = false;
  await page.locator("#status").getByText("实时在线").waitFor({ timeout: 6000 });
  const missed = page.locator("#messages").getByText("Sent during disconnect", { exact: true });
  await missed.waitFor({ timeout: 6000 });
  assert.equal(await missed.count(), 1);
});
