const assert = require("node:assert/strict");
const { createServer } = require("node:http");
const { readFile } = require("node:fs/promises");
const { resolve } = require("node:path");
const { test } = require("node:test");
const { _electron: electron } = require("playwright-core");

test("desktop opens the workbench and can sign in as a visitor", async (t) => {
  const dist = resolve(__dirname, "../../web/dist");
  const types = { html: "text/html", js: "text/javascript", css: "text/css" };
  const session = { token: "demo-token", actor_id: "visitor", expires_at: "2030-01-01T00:00:00Z" };
  const room = { id: "1", subject: "Desktop smoke test", channel: "chat", last_sequence: 0 };
  let guestSignIns = 0;
  const server = createServer(async (request, response) => {
    const path = new URL(request.url, "http://localhost").pathname;
    if (path === "/v1/tenants/demo/guest-sessions" && request.method === "POST") {
      guestSignIns++;
      return response.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify(session));
    }
    if (path === "/v1/tenants/missing/guest-sessions" && request.method === "POST") {
      return response.writeHead(404, { "Content-Type": "application/json" })
        .end(JSON.stringify({ detail: "resource not found" }));
    }
    if (path.startsWith("/v1/")) {
      if (request.headers.authorization !== "Bearer demo-token") return response.writeHead(401).end();
      if (path === "/v1/session") {
        return response.writeHead(200, { "Content-Type": "application/json" })
          .end(JSON.stringify({ actor_id: session.actor_id, role: "guest", admin: false, tenant: { slug: "demo" } }));
      }
      if (path === "/v1/capabilities") {
        if (guestSignIns === 1) {
          return response.writeHead(503, { "Content-Type": "application/json" })
            .end(JSON.stringify({ detail: "voice capability unavailable" }));
        }
        return response.writeHead(200, { "Content-Type": "application/json" })
          .end(JSON.stringify({ voice: false, attachments: false }));
      }
      const json = path === "/v1/conversations/page" ? { items: [] } :
        path === "/v1/conversations" || path === "/v1/conversations/1" ? room : [];
      return response.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify(json));
    }
    const file = /^(?:\/|\/conversations(?:\/new)?)$/.test(path) ? "index.html" : path.slice(1);
    if (file !== "index.html" && !/^assets\/[\w.-]+$/.test(file)) return response.writeHead(404).end();
    try {
      const data = await readFile(resolve(dist, file));
      response.writeHead(200, { "Content-Type": types[file.split(".").at(-1)] }).end(data);
    } catch { response.writeHead(404).end(); }
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => server.close());
  const origin = `http://127.0.0.1:${server.address().port}`;
  const app = await electron.launch({
    executablePath: process.env.IM_TEST_DESKTOP_EXE ?? require("electron"),
    args: process.env.IM_TEST_DESKTOP_EXE ? [] : [resolve(__dirname, "..")],
    env: { ...process.env, IM_DESKTOP_URL: origin, IM_DESKTOP_HEADLESS: "1" }
  });
  t.after(() => app.close());
  const screen = await app.firstWindow();
  await screen.setViewportSize({ width: 1280, height: 800 });
  await screen.waitForLoadState("load");
  await screen.locator("#staff-language").selectOption("en-US");
  await screen.locator("#tenant").fill("missing");
  await screen.getByRole("button", { name: "Continue as guest" }).click();
  const error = screen.locator("#guest .form-error");
  await error.getByText("This item is missing or no longer accessible.").waitFor();
  await screen.locator("#staff-language").selectOption("ms-MY");
  await error.getByText("Item ini tiada atau tidak lagi boleh diakses.").waitFor();
  await screen.locator("#staff-language").selectOption("zh-CN");
  await error.getByText("找不到该资源，或你已无法访问。").waitFor();
  await screen.locator("#tenant").fill("demo");
  await screen.locator("#guest button").focus();
  await screen.keyboard.press("Enter");
  await screen.locator("#create-open").waitFor({ state: "visible" });
  await error.waitFor({ state: "hidden" });
  await screen.locator("#create-open").click();
  await screen.locator("#subject").fill(room.subject);
  await screen.locator("#create-submit").click();
  await screen.waitForURL(origin + "/conversations/1");
  const callError = screen.locator("#call-error");
  await callError.getByText("客服服务暂时不可用，请稍后重试。").waitFor();
  await screen.locator("#staff-language").selectOption("en-US");
  await callError.getByText("Support is temporarily unavailable. Try again shortly.").waitFor();
  await screen.locator("#staff-language").selectOption("ms-MY");
  await callError.getByText("Khidmat pelanggan tidak tersedia buat sementara waktu. Cuba lagi sebentar nanti.").waitFor();
  assert.equal(await screen.evaluate(() => typeof globalThis.require), "undefined");
  assert.equal(await screen.evaluate(() => window.open("https://example.test") === null), true);
  assert.equal(new URL(screen.url()).origin, origin);
  await screen.locator("#logout").click();
  await screen.locator("#staff-language").selectOption("en-US");
  await screen.setViewportSize({ width: 375, height: 760 });
  await screen.locator("#requester-entry").click();
  const requesterToken = screen.getByLabel("Customer session token");
  await requesterToken.fill("expired-token");
  await requesterToken.press("Enter");
  const requesterError = screen.locator("#requester .form-error");
  await requesterError.waitFor({ state: "visible" });
  await requesterToken.fill(session.token);
  await requesterToken.press("Enter");
  await screen.waitForURL(origin + "/conversations/1");
  await screen.locator("#title").getByText(room.subject).waitFor();
  assert.equal(await requesterToken.inputValue(), "");
  await requesterError.waitFor({ state: "hidden" });
});
