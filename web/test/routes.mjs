// Address parser and serializer of the Web pages (docs/routing.md).
// Run with `npm run test:routes`; Node strips the TypeScript types.
import assert from "node:assert/strict";
import { test } from "node:test";
import { formatConsole, formatHelp, formatWorkbench, parseConsole, parseHelp, parseWorkbench, workbenchOwns } from "../src/routes.ts";

/** Parses an address the way the browser splits it. */
const parse = (parser, address) => {
  const url = new URL(address, "https://support.example.test");
  return parser(url.pathname, url.search);
};

test("workbench addresses round-trip", () => {
  const cases = [
    ["/inbox", { page: "inbox" }],
    ["/inbox?q=refund+L", { page: "inbox", q: "refund L" }],
    ["/inbox/conversations/7310", { page: "inbox", id: "7310" }],
    ["/inbox/conversations/7310?q=%E7%99%BD%E8%89%B2", { page: "inbox", id: "7310", q: "白色" }],
    ["/conversations", { page: "conversations" }],
    ["/conversations/new", { page: "conversations", create: true }],
    ["/conversations/88", { page: "conversations", id: "88" }],
    ["/tickets", { page: "tickets" }],
    ["/tickets?status=pending", { page: "tickets", status: "pending" }],
    ["/tickets/12?status=resolved", { page: "tickets", id: "12", status: "resolved" }],
    ["/knowledge/articles", { page: "articles" }],
    ["/knowledge/articles/new", { page: "articles", create: true }],
    ["/knowledge/articles/5?q=ship", { page: "articles", id: "5", q: "ship" }],
    ["/knowledge/quick-replies?q=hi&owner=shared", { page: "quick-replies", q: "hi", owner: "shared" }],
    ["/knowledge/quick-replies/new", { page: "quick-replies", create: true }],
    ["/knowledge/quick-replies/9", { page: "quick-replies", id: "9" }],
    ["/reports/operations?from=2026-12-01&to=2026-12-07&queue=default", { page: "operations", from: "2026-12-01", to: "2026-12-07", queue: "default" }],
    ["/admin/staff", { page: "admin", panel: "staff" }],
    ["/admin/queues/42", { page: "admin", panel: "queues", id: "42" }],
    ["/admin/capacity", { page: "admin", panel: "capacity" }],
  ];
  for (const [address, route] of cases) {
    const parsed = parse(parseWorkbench, address);
    for (const [key, value] of Object.entries(route)) assert.deepEqual(parsed[key], value, address + " " + key);
    assert.equal(formatWorkbench(parsed), address, "format " + address);
  }
});

test("workbench entry, parents, invalid filters and unknown paths", () => {
  assert.deepEqual(parse(parseWorkbench, "/"), { page: "entry" });
  assert.deepEqual(parse(parseWorkbench, "/index.html?item_type=product&item_id=sku"), { page: "entry" });
  assert.equal(formatWorkbench(parse(parseWorkbench, "/knowledge")), "/knowledge/articles");
  assert.equal(formatWorkbench(parse(parseWorkbench, "/reports")), "/reports/operations");
  assert.equal(formatWorkbench(parse(parseWorkbench, "/admin")), "/admin/staff");
  // Unknown filter values and malformed dates are dropped, not passed on.
  assert.equal(formatWorkbench(parse(parseWorkbench, "/tickets?status=deleted")), "/tickets");
  assert.equal(formatWorkbench(parse(parseWorkbench, "/knowledge/quick-replies?owner=all")), "/knowledge/quick-replies");
  assert.equal(formatWorkbench(parse(parseWorkbench, "/reports/operations?from=2026-13-45&to=yesterday")), "/reports/operations");
  assert.equal(formatWorkbench(parse(parseWorkbench, "/inbox?q=%20%20")), "/inbox");
  assert.equal(parse(parseWorkbench, "/inbox?q=" + "x".repeat(300)).q.length, 100);
  // Trailing slashes are the same address.
  assert.equal(formatWorkbench(parse(parseWorkbench, "/tickets/12/")), "/tickets/12");
  for (const unknown of ["/nope", "/inbox/12", "/inbox/conversations/1/x", "/tickets/1/2", "/knowledge/drafts",
    "/admin/billing", "/admin/staff/3", "/reports/sales", "/conversations/1/2", "/tickets/%E0%A4%A", "/tickets/%2F",
    "/index.html/x"]) {
    assert.deepEqual(parse(parseWorkbench, unknown), { page: "not-found" }, unknown);
  }
  // IDs are encoded on the way out.
  assert.equal(formatWorkbench({ page: "tickets", id: "a b?" }), "/tickets/a%20b%3F");
  assert.equal(parse(parseWorkbench, "/tickets/a%20b%3F").id, "a b?");
});

test("the workbench leaves other pages and the server alone", () => {
  for (const owned of ["/", "/inbox", "/tickets/1", "/index.html", "/consoles", "/helpful"]) assert.equal(workbenchOwns(owned), true, owned);
  for (const other of ["/console", "/console/live", "/console.html", "/help", "/help/en-US/x", "/help.html", "/docs", "/docs/x",
    "/v1/session", "/connection/websocket", "/assets/a.js", "/openapi.json", "/readyz"]) assert.equal(workbenchOwns(other), false, other);
});

test("console addresses", () => {
  const cases = [
    ["/console/live", { page: "live" }],
    ["/console/live?tenant=shop-7&range=24h", { page: "live", tenant: "shop-7", range: "24h" }],
    ["/console/live?tenant=*", { page: "live", tenant: "*" }],
    ["/console/queues", { page: "queues" }],
    ["/console/queues?q=VIP&customized=1", { page: "queues", q: "VIP", customized: true }],
    ["/console/queues/default", { page: "queues", queue: "default" }],
    ["/console/queues/123?q=a", { page: "queues", queue: "123", q: "a" }],
    ["/console/overview?q=shop", { page: "overview", q: "shop" }],
    ["/console/settings", { page: "settings" }],
    ["/console/settings/realtime.user_connections", { page: "settings", setting: "realtime.user_connections" }],
    ["/console/history?setting=geoip.sources&q=ops", { page: "history", setting: "geoip.sources", q: "ops" }],
    ["/console/notifications", { page: "notifications", tab: "business" }],
    ["/console/notifications?tenant=*&from=2026-12-01&to=2026-12-14&category=order.shipped", { page: "notifications", tab: "business", tenant: "*", from: "2026-12-01", to: "2026-12-14", category: "order.shipped" }],
    ["/console/notifications/7203849120", { page: "notifications", tab: "business", id: "7203849120" }],
    ["/console/notifications/deliveries?state=invalid_endpoint&channel=whatsapp&source=business", { page: "notifications", tab: "deliveries", state: "invalid_endpoint", channel: "whatsapp", source: "business" }],
    ["/console/notifications/deliveries/42?tenant=shop-7", { page: "notifications", tab: "deliveries", id: "42", tenant: "shop-7" }],
    ["/console/notifications/audit?source=platform&entity=device", { page: "notifications", tab: "audit", source: "platform", entity: "device" }],
    ["/console/notifications/deliveries?notification=7203849120&actor=88", { page: "notifications", tab: "deliveries", notification: "7203849120", actor: "88" }],
    ["/console/notifications/audit?entity=suppression", { page: "notifications", tab: "audit", entity: "suppression" }],
    ["/console/notifications/usage", { page: "notifications", tab: "usage" }],
    ["/console/notifications/usage?tenant=*&from=2026-11-15&to=2026-12-14&channel=sms", { page: "notifications", tab: "usage", tenant: "*", from: "2026-11-15", to: "2026-12-14", channel: "sms" }],
    ["/console/notifications/policy", { page: "notifications", tab: "policy", id: undefined, tenant: undefined }],
    ["/console/notifications/policy?tenant=shop-7", { page: "notifications", tab: "policy", tenant: "shop-7" }],
    ["/console/notifications/policy/edit", { page: "notifications", tab: "policy", edit: true, id: undefined }],
  ];
  for (const [address, route] of cases) {
    const parsed = parse(parseConsole, address);
    for (const [key, value] of Object.entries(route)) assert.deepEqual(parsed[key], value, address + " " + key);
    assert.equal(formatConsole(parsed), address, "format " + address);
  }
  for (const entry of ["/console", "/console/", "/console.html"]) assert.deepEqual(parse(parseConsole, entry), { page: "entry" }, entry);
  assert.equal(formatConsole(parse(parseConsole, "/console/live?range=7d")), "/console/live");
  assert.equal(formatConsole(parse(parseConsole, "/console/queues?customized=yes")), "/console/queues");
  // Each tab keeps only its own filters, and invalid values are dropped.
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications?state=delivered&entity=device&from=2026-13-01&category=a")), "/console/notifications?category=a");
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications/deliveries?category=a&state=lost&source=im_call")), "/console/notifications/deliveries?source=im_call");
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications/audit?source=im_call&entity=topic")), "/console/notifications/audit?entity=topic");
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications/deliveries?notification=0&actor=x1")), "/console/notifications/deliveries");
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications?notification=7&actor=8")), "/console/notifications");
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications/usage?state=delivered&channel=pager&source=business&notification=7")), "/console/notifications/usage");
  // The policy tab has no filters or days; only the organization stays.
  assert.equal(formatConsole(parse(parseConsole, "/console/notifications/policy?tenant=*&from=2026-12-01&to=2026-12-14&channel=sms&category=a&state=queued")),
    "/console/notifications/policy?tenant=*");
  for (const unknown of ["/console/billing", "/console/live/x", "/console/queues/a/b", "/console.html/live", "/consoles",
    "/console/notifications/1/2", "/console/notifications/audit/1", "/console/notifications/deliveries/x", "/console/notifications/deliveries/0",
    "/console/notifications/usage/1", "/console/notifications/policy/1", "/console/notifications/policy/shop-7",
    "/console/notifications/policy/edit/1", "/console/notifications/audit/edit"]) {
    assert.deepEqual(parse(parseConsole, unknown), { page: "not-found" }, unknown);
  }
});

test("console integration addresses", () => {
  const cases = [
    ["/console/integrations", { page: "integrations", tab: "push", item: undefined, test: undefined }],
    ["/console/integrations/sms", { page: "integrations", tab: "sms" }],
    ["/console/integrations/routes", { page: "integrations", tab: "routes" }],
    ["/console/integrations/whatsapp", { page: "integrations", tab: "whatsapp" }],
    ["/console/integrations/push/ios-main", { page: "integrations", tab: "push", item: "ios-main" }],
    ["/console/integrations/push/new", { page: "integrations", tab: "push", item: "new" }],
    ["/console/integrations/push/ios-main/test", { page: "integrations", tab: "push", item: "ios-main", test: true }],
    ["/console/integrations/sms/oneway_my/test", { page: "integrations", tab: "sms", item: "oneway_my", test: true }],
    ["/console/integrations/email/default", { page: "integrations", tab: "email", item: "default" }],
    ["/console/integrations/routes/default/test", { page: "integrations", tab: "routes", item: "default", test: true }],
    ["/console/integrations/changes", { page: "integrations", tab: "changes", kind: undefined }],
    ["/console/integrations/changes?kind=sms_routes", { page: "integrations", tab: "changes", kind: "sms_routes" }],
  ];
  for (const [address, route] of cases) {
    const parsed = parse(parseConsole, address);
    for (const [key, value] of Object.entries(route)) assert.deepEqual(parsed[key], value, address + " " + key);
    assert.equal(formatConsole(parsed), address, "format " + address);
  }
  // The push tab is the page itself; unknown kinds are dropped from the changes filter.
  assert.equal(formatConsole(parse(parseConsole, "/console/integrations/push")), "/console/integrations");
  assert.equal(formatConsole(parse(parseConsole, "/console/integrations/changes?kind=storage")), "/console/integrations/changes");
  assert.equal(formatConsole({ page: "integrations" }), "/console/integrations");
  for (const unknown of ["/console/integrations/storage", "/console/integrations/mailbox/default", "/console/integrations/email/main",
    "/console/integrations/routes/new", "/console/integrations/push/Bad", "/console/integrations/push/1app", "/console/integrations/push/a/b",
    "/console/integrations/push/a/test/x", "/console/integrations/changes/1", "/console.html/integrations"]) {
    assert.deepEqual(parse(parseConsole, unknown), { page: "not-found" }, unknown);
  }
});

test("help addresses", () => {
  assert.deepEqual(parse(parseHelp, "/help"), { page: "entry", lang: undefined });
  assert.deepEqual(parse(parseHelp, "/help.html?lang=zh-CN"), { page: "entry", lang: "zh-CN" });
  assert.deepEqual(parse(parseHelp, "/help/ms-MY"), { page: "article", locale: "ms-MY", article: undefined });
  assert.deepEqual(parse(parseHelp, "/help/en-US/spring-boot"), { page: "article", locale: "en-US", article: "spring-boot" });
  for (const unknown of ["/help/fr-FR/x", "/help/en-US/a/b", "/help.html/en-US", "/helpdesk"]) assert.deepEqual(parse(parseHelp, unknown), { page: "not-found" }, unknown);
  assert.equal(formatHelp("zh-CN"), "/help/zh-CN");
  assert.equal(formatHelp("en-US", "spring-boot", "sb-token"), "/help/en-US/spring-boot#sb-token");
});
