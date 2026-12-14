import assert from "node:assert/strict";
import { test } from "node:test";
import { Centrifuge } from "centrifuge";
import { APIError, SupportClient } from "../sdk/dist/sdk.js";

const origin = "https://support.example.test";
const client = new SupportClient("guest-session", origin);
const result = { completed: true };
// Push registration reports this runtime's locale and time zone.
const device = { locale: globalThis.navigator.language, time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone };

test("guest startup omits authentication and encodes the tenant path", async (t) => {
  const fetch = t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url.href, origin + "/v1/tenants/company%2Fshop/guest-sessions");
    assert.equal(init.method, "POST");
    assert.equal(init.headers.get("accept"), "application/json");
    assert.equal(init.headers.has("authorization"), false);
    return Response.json({ token: "guest-session", actor_id: "visitor", expires_at: "2030-01-01T00:00:00Z" });
  });
  assert.equal((await new SupportClient(undefined, origin).openGuest("company/shop")).actor_id, "visitor");
  assert.equal(fetch.mock.callCount(), 1);
});

const schedule = { enabled: true, revision: 2, shifts: [] };
const article = { id: "article/01", title: "Help", revision: 5, published: false };
const quickReply = { id: "reply/1", revision: 3 };
const syncItem = { external_key: "faq/shipping", title: "Shipping", texts: { "en-US": "Ships in 2 days." }, item_id: "sku-1", variant_id: "sku-1-red" };
const cases = [
  ["identity", [], "GET", "/v1/session"],
  ["openPlatformSupport", [], "POST", "/v1/platform-support/sessions"],
  ["conversationContext", ["A/B"], "GET", "/v1/conversations/A%2FB/context"],
  ["changeConversationItem", ["A/B", { type: "product", id: "sku-tee", variant_id: "tee-01" }], "PUT", "/v1/conversations/A%2FB/context/item",
    { type: "product", id: "sku-tee", variant_id: "tee-01" }],
  ["realtimeUsers", [], "GET", "/v1/realtime/users"],
  ["queueStatus", ["r/1"], "GET", "/v1/conversations/r%2F1/queue"],
  ["leaveMessage", ["r1", { email: "a@b.my" }], "POST", "/v1/conversations/r1/leave-message", { email: "a@b.my" }],
  ["suggestedArticle", ["r1", "a/1"], "GET", "/v1/conversations/r1/articles/a%2F1"],
  ["sendCard", ["r/1", { template: "product", title: "Desk lamp", price: "RM 59.00" }, "k1"], "POST", "/v1/conversations/r%2F1/cards",
    { request_key: "k1", card: { template: "product", title: "Desk lamp", price: "RM 59.00" } }],
  ["sendCard", ["r/1", { template: "product", id: "lamp", variant_id: "lamp-bs", title: "Desk lamp", fields: [{ label: "Colour", value: "Black" }] }, "k2"],
    "POST", "/v1/conversations/r%2F1/cards",
    { request_key: "k2", card: { template: "product", id: "lamp", variant_id: "lamp-bs", title: "Desk lamp", fields: [{ label: "Colour", value: "Black" }] } }],
  ["queuePolicies", [], "GET", "/v1/console/queue-policies"],
  ["queuePolicies", [{ q: "VIP & co", cursor: "c/1", limit: 20, customized: true }], "GET", "/v1/console/queue-policies?q=VIP+%26+co&cursor=c%2F1&limit=20&customized=true"],
  ["queuePolicies", [{ customized: false }], "GET", "/v1/console/queue-policies"],
  ["queuePolicy", ["default"], "GET", "/v1/console/queue-policies/default"],
  ["queuePolicy", ["q/1"], "GET", "/v1/console/queue-policies/q%2F1"],
  ["updateQueuePolicy", ["default", { bot: false }], "PUT", "/v1/console/queue-policies/default", { bot: false }],
  ["consoleLive", [], "GET", "/v1/console/live"],
  ["consoleLive", ["*"], "GET", "/v1/console/live?tenant=*"],
  ["consoleLive", ["shop/7"], "GET", "/v1/console/live?tenant=shop%2F7"],
  ["consoleChildren", [], "GET", "/v1/console/children"],
  ["consoleChildren", [{ q: "mall", cursor: "c/1", limit: 30 }], "GET", "/v1/console/children?q=mall&cursor=c%2F1&limit=30"],
  ["consoleTrends", [], "GET", "/v1/console/trends?range=1h"],
  ["consoleTrends", ["*", "24h"], "GET", "/v1/console/trends?range=24h&tenant=*"],
  ["consoleOverview", [], "GET", "/v1/console/overview"],
  ["consoleOverview", ["shop&7"], "GET", "/v1/console/overview?q=shop%267"],
  ["consoleSettings", [], "GET", "/v1/console/settings"],
  ["updateConsoleSetting", ["geoip.sources", ["dbip", "ip2region"], "rev/1", "Add feed"], "PUT", "/v1/console/settings/geoip.sources", { value: ["dbip", "ip2region"], revision: "rev/1", reason: "Add feed" }],
  ["updateConsoleSetting", ["visitor.ip_capture", false, "7", "Privacy"], "PUT", "/v1/console/settings/visitor.ip_capture", { value: false, revision: "7", reason: "Privacy" }],
  ["resetConsoleSetting", ["a/b", "rev&1", "Back to env"], "DELETE", "/v1/console/settings/a%2Fb?revision=rev%261&reason=Back+to+env"],
  ["consoleSettingChanges", [], "GET", "/v1/console/settings/changes"],
  ["consoleSettingChanges", ["id/9"], "GET", "/v1/console/settings/changes?after=id%2F9"],
  ["consoleIntegrations", [], "GET", "/v1/console/integrations"],
  ["saveIntegration", ["sms", "one/way", { document: { type: "onewaysms", password: { set: true } }, revision: "0", reason: "Add" }], "PUT", "/v1/console/integrations/sms/one%2Fway",
    { document: { type: "onewaysms", password: { set: true } }, revision: "0", reason: "Add" }],
  ["saveIntegration", ["email", "default", { document: {}, revision: "9", reason: "Off", disabled: true }], "PUT", "/v1/console/integrations/email/default",
    { document: {}, revision: "9", reason: "Off", disabled: true }],
  ["saveIntegration", ["sms", "aliyun-cn", { document: { type: "aliyun", access_key_secret: { set: true }, callback_key: { rotate: true } }, revision: "4", reason: "Rotate" }],
    "PUT", "/v1/console/integrations/sms/aliyun-cn",
    { document: { type: "aliyun", access_key_secret: { set: true }, callback_key: { rotate: true } }, revision: "4", reason: "Rotate" }],
  ["resetIntegration", ["push_app", "app&1", "12", "Back to file"], "DELETE", "/v1/console/integrations/push_app/app%261?revision=12&reason=Back+to+file"],
  ["testIntegration", ["sms_routes", "default", { probe: { to: "+60123456789", text: "Hi" } }], "POST", "/v1/console/integrations/sms_routes/default/test",
    { probe: { to: "+60123456789", text: "Hi" } }],
  ["consoleIntegrationChanges", [], "GET", "/v1/console/integrations/changes"],
  ["consoleIntegrationChanges", [{ kind: "sms", after: "41" }], "GET", "/v1/console/integrations/changes?kind=sms&after=41"],
  ["updateNotificationPolicy", [{ quiet_start: 1320, quiet_end: 480, time_zone: "Asia/Kuala_Lumpur" }, "Night hours"], "PUT", "/v1/console/notification-policy",
    { policy: { quiet_start: 1320, quiet_end: 480, time_zone: "Asia/Kuala_Lumpur" }, reason: "Night hours" }],
  ["consoleNotifications", [], "GET", "/v1/console/notifications"],
  ["consoleNotifications", [{ tenant: "*", from: "2026-12-01T00:00:00+08:00", category: "order.shipped", cursor: "17.4", limit: 50 }], "GET", "/v1/console/notifications?tenant=*&from=2026-12-01T00%3A00%3A00%2B08%3A00&category=order.shipped&cursor=17.4&limit=50"],
  ["consoleNotification", ["123"], "GET", "/v1/console/notifications/123"],
  ["consoleNotification", ["a/b", "shop-7"], "GET", "/v1/console/notifications/a%2Fb?tenant=shop-7"],
  ["consoleNotificationDeliveries", [{ state: "invalid_endpoint", channel: "fcm", source: "business" }], "GET", "/v1/console/notification-deliveries?state=invalid_endpoint&channel=fcm&source=business"],
  ["consoleNotificationDelivery", [42], "GET", "/v1/console/notification-deliveries/42"],
  ["consoleNotificationDelivery", [42, "*"], "GET", "/v1/console/notification-deliveries/42?tenant=*"],
  ["consoleNotificationDeliveries", [{ notification: "7203849120", actor: "88" }], "GET", "/v1/console/notification-deliveries?notification=7203849120&actor=88"],
  ["consoleNotificationUsage", [], "GET", "/v1/console/notification-usage"],
  ["consoleNotificationUsage", [{ tenant: "*", from: "2026-11-15", to: "2026-12-14", channel: "sms" }], "GET", "/v1/console/notification-usage?tenant=*&from=2026-11-15&to=2026-12-14&channel=sms"],
  ["consoleNotificationPolicy", [], "GET", "/v1/console/notification-policy"],
  ["consoleNotificationPolicy", ["shop-7"], "GET", "/v1/console/notification-policy?tenant=shop-7"],
  ["consoleNotificationAudit", [{ source: "platform", entity: "device", to: "2026-12-02T00:00:00Z" }], "GET", "/v1/console/notification-audit?source=platform&entity=device&to=2026-12-02T00%3A00%3A00Z"],
  ["staffLogin", ["shop", "operator", "example"], "POST", "/v1/staff/login", { tenant: "shop", login: "operator", password: "example" }],
  ["acceptInvitation", ["invite", "example"], "POST", "/v1/staff/invitations/accept", { token: "invite", password: "example" }],
  ["inviteStaff", ["operator"], "POST", "/v1/staff/invitations", { login: "operator" }],
  ["staffMembers", [], "GET", "/v1/staff"],
  ["staffMembers", [{ after: "A/B", q: "li", enabled: true }], "GET", "/v1/staff?after=A%2FB&q=li&enabled=true"],
  ["disableStaff", ["A/B"], "POST", "/v1/staff/A%2FB/disable"],
  ["logout", [], "POST", "/v1/session/logout"],
  ["createTicket", ["room/01"], "POST", "/v1/conversations/room%2F01/ticket"],
  ["tickets", ["cursor/1", "resolved", 7], "GET", "/v1/tickets?after=cursor%2F1&limit=7&status=resolved"],
  ["tickets", [], "GET", "/v1/tickets?after=&limit=30"],
  ["ticketSLAPolicy", ["queue/1"], "GET", "/v1/tickets/sla-policy?queue_id=queue%2F1"],
  ["setTicketSLAPolicy", ["queue/1", 60, 5, undefined, true], "PUT", "/v1/tickets/sla-policy?queue_id=queue%2F1", { resolution_minutes: 60, first_response_minutes: 5, escalate_overdue: true }],
  ["ticket", ["ticket/1"], "GET", "/v1/tickets/ticket%2F1"],
  ["ticketEvents", ["ticket/1", 4, 9], "GET", "/v1/tickets/ticket%2F1/events?after=4&limit=9"],
  ["ticketAssignees", ["ticket/1", "after+1"], "GET", "/v1/tickets/ticket%2F1/assignees?after=after%2B1"],
  ["ticketAssignees", ["ticket/1", "", "Li"], "GET", "/v1/tickets/ticket%2F1/assignees?q=Li"],
  ["updateTicketWork", ["ticket/1", 4, "note", "Follow up"], "PATCH", "/v1/tickets/ticket%2F1", { revision: 4, action: "note", value: "Follow up" }],
  ["changeTicketStatus", ["ticket/1", 4, "resolved"], "PUT", "/v1/tickets/ticket%2F1/status", { revision: 4, status: "resolved" }],
  ["conversations", [], "GET", "/v1/conversations"],
  ["inbox", ["new + old", "cursor/1", 10], "GET", "/v1/conversations/page?q=new+%2B+old&cursor=cursor%2F1&limit=10"],
  ["conversation", ["room/01"], "GET", "/v1/conversations/room%2F01"],
  ["markRead", ["room/01", 13], "PUT", "/v1/conversations/room%2F01/read", { sequence: 13 }],
  ["routing", [], "GET", "/v1/routing"],
  ["availability", [false], "PUT", "/v1/routing/availability", { available: false }],
  ["knowledge", ["help", "", true], "GET", "/v1/knowledge/articles?q=help&after=&drafts=true"],
  ["article", ["article/01"], "GET", "/v1/knowledge/articles/article%2F01?draft=false"],
  ["saveArticle", ["Help", "Details"], "POST", "/v1/knowledge/articles", { title: "Help", body: "Details" }],
  ["saveArticle", ["Help", "Edited", article], "PUT", "/v1/knowledge/articles/article%2F01", { title: "Help", body: "Edited", revision: 5 }],
  ["publishArticle", [article, true], "PUT", "/v1/knowledge/articles/article%2F01/publication", { published: true, revision: 5 }],
  ["quickReplies", [], "GET", "/v1/quick-replies"],
  ["quickReplies", [{ conversation_id: "room/01", q: "refund & return", owner: "personal", cursor: "", limit: 5, extra: undefined }], "GET",
    "/v1/quick-replies?conversation_id=room%2F01&q=refund+%26+return&owner=personal&limit=5"],
  ["quickReply", ["reply/1"], "GET", "/v1/quick-replies/reply%2F1"],
  ["createQuickReply", [{ shared: true, title: "Refund", shortcut: "refund", texts: { "zh-CN": "{customer_name}您好" }, item_id: "sku-1" }], "POST", "/v1/quick-replies",
    { shared: true, title: "Refund", shortcut: "refund", texts: { "zh-CN": "{customer_name}您好" }, item_id: "sku-1" }],
  ["updateQuickReply", [quickReply, { title: "Refunds", queue_id: "", revision: 99 }], "PATCH", "/v1/quick-replies/reply%2F1", { title: "Refunds", queue_id: "", revision: 3 }],
  ["deleteQuickReply", ["reply/1"], "DELETE", "/v1/quick-replies/reply%2F1"],
  ["useQuickReply", ["reply/1"], "POST", "/v1/quick-replies/reply%2F1/use"],
  ["syncQuickReplies", [[syncItem]], "PUT", "/v1/quick-replies/external", { items: [syncItem] }],
  ["deleteSyncedQuickReplies", [["faq/shipping", "faq:returns"]], "POST", "/v1/quick-replies/external/deletions", { external_keys: ["faq/shipping", "faq:returns"] }],
  ["operationsReport", ["2026-01-01", "2026-01-02", "queue/1"], "GET", "/v1/reports/operations?from=2026-01-01&to=2026-01-02&queue=queue%2F1&after_agent="],
  ["registerPushDevice", ["device/1", "fcm", "token"], "PUT", "/v1/devices/device%2F1/fcm", { token: "token", ...device }],
  ["setNotificationPreference", ["shop.app", "promo/1", false], "PUT", "/v1/notification-preferences/shop.app/promo%2F1", { enabled: false }],
  ["setNotificationPreference", ["default", "*", true, "push"], "PUT", "/v1/notification-preferences/default/*", { enabled: true, channel: "push" }],
  ["setNotificationPreference", ["default", "promo", false, "whatsapp"], "PUT", "/v1/notification-preferences/default/promo", { enabled: false, channel: "whatsapp" }],
  ["markNotificationsRead", [["11", "12"]], "POST", "/v1/notification-inbox/read", { ids: ["11", "12"] }],
  ["markNotificationsRead", [["11"], "shop.app"], "POST", "/v1/notification-inbox/read", { app: "shop.app", ids: ["11"] }],
  ["markAllNotificationsRead", [], "POST", "/v1/notification-inbox/read", { all: true }],
  ["deleteInboxNotification", ["11/2"], "DELETE", "/v1/notification-inbox/11%2F2"],
  ["leaveNotificationTopic", ["store-12.news"], "DELETE", "/v1/notification-topics/default/store-12.news"],
  ["leaveNotificationTopic", ["news/1", "shop.app"], "DELETE", "/v1/notification-topics/shop.app/news%2F1"],
  ["unregisterPushDevice", ["device/1", "apns"], "DELETE", "/v1/devices/device%2F1/apns"],
  ["staffSchedule", ["agent/1"], "GET", "/v1/staff/agent%2F1/schedule"],
  ["setStaffSchedule", ["agent/1", schedule], "PUT", "/v1/staff/agent%2F1/schedule", schedule],
  ["setCapacity", ["agent/1", 6], "PUT", "/v1/staff/agent%2F1/capacity", { capacity: 6 }],
  ["queues", [], "GET", "/v1/queues"],
  ["queues", [{ q: "sales", cursor: "c/1", limit: 30 }], "GET", "/v1/queues?q=sales&cursor=c%2F1&limit=30"],
  ["createQueue", ["Returns"], "POST", "/v1/queues", { name: "Returns" }],
  ["setQueueMember", ["queue/1", "agent/1", false], "PUT", "/v1/queues/queue%2F1/members/agent%2F1", { member: false }],
  ["queueMembers", ["queue/1", "agent/1"], "GET", "/v1/queues/queue%2F1/members?after=agent%2F1"],
  ["create", ["New conversation", "request-1"], "POST", "/v1/conversations", { request_key: "request-1", subject: "New conversation" }],
  ["create", ["New conversation", "request-1", "queue/1"], "POST", "/v1/conversations", { request_key: "request-1", subject: "New conversation", queue_id: "queue/1" }],
  ["claim", ["room/01"], "POST", "/v1/conversations/room%2F01/claim"],
  ["transferTargets", ["next", "room/01"], "GET", "/v1/conversations/transfer-targets?after=next&conversation_id=room%2F01"],
  ["transferTargets", ["", "room/01", "客服"], "GET", "/v1/conversations/transfer-targets?conversation_id=room%2F01&q=%E5%AE%A2%E6%9C%8D"],
  ["transfer", ["room/01", "agent/1"], "POST", "/v1/conversations/room%2F01/transfer", { agent_id: "agent/1" }],
  ["close", ["room/01"], "POST", "/v1/conversations/room%2F01/close"],
  ["send", ["room/01", "Hello", "request-2"], "POST", "/v1/conversations/room%2F01/messages", { request_key: "request-2", body: "Hello" }],
  ["history", ["room/01", 12], "GET", "/v1/conversations/room%2F01/messages?limit=100&after=12"],
  ["earlierHistory", ["room/01", 3001], "GET", "/v1/conversations/room%2F01/messages?limit=50&before=3001"],
  ["capabilities", [], "GET", "/v1/capabilities"],
  ["catalogProducts", [], "GET", "/v1/catalog/products"],
  ["catalogProducts", [{ q: "lamp & shade", cursor: "page/2", limit: 10, extra: undefined }], "GET", "/v1/catalog/products?q=lamp+%26+shade&cursor=page%2F2&limit=10"],
  ["catalogProducts", [{ q: "" }], "GET", "/v1/catalog/products"],
  ["catalogProduct", ["sku/1"], "GET", "/v1/catalog/products/sku%2F1"],
  ["catalogProduct", ["sku/1", "room/01"], "GET", "/v1/catalog/products/sku%2F1?conversation_id=room%2F01"],
  ["sendCatalogCard", ["room/01", "lamp", "lamp-ws", "card-1"], "POST", "/v1/conversations/room%2F01/catalog-cards",
    { request_key: "card-1", product_id: "lamp", variant_id: "lamp-ws" }],
  ["sendCatalogCard", ["room/01", "mug", "", "card-2"], "POST", "/v1/conversations/room%2F01/catalog-cards", { request_key: "card-2", product_id: "mug" }],
  ["sendCatalogCard", ["room/01", "mug", undefined, "card-3"], "POST", "/v1/conversations/room%2F01/catalog-cards", { request_key: "card-3", product_id: "mug" }],
  ["activeCalls", [], "GET", "/v1/calls"],
  ["latestCall", ["room/01"], "GET", "/v1/conversations/room%2F01/calls/latest"],
  ["startCall", ["room/01", "request-3"], "POST", "/v1/conversations/room%2F01/calls", { request_key: "request-3" }],
  ["changeCallState", ["room/01", "call/1", "accept"], "POST", "/v1/conversations/room%2F01/calls/call%2F1/state", { action: "accept" }],
  ["callCredentials", ["room/01", "call/1"], "POST", "/v1/conversations/room%2F01/calls/call%2F1/credentials"],
];

for (const [operation, args, method, path, body] of cases) {
  test(`${operation} sends ${method} ${path}`, async (t) => {
    const fetch = t.mock.method(globalThis, "fetch", async (url, init) => {
      assert.equal(url.href, origin + path);
      assert.equal(init.method, method);
      assert.equal(init.headers.get("authorization"), "Bearer guest-session");
      assert.equal(init.headers.get("accept"), "application/json");
      assert.equal(init.headers.get("content-type"), body === undefined ? null : "application/json");
      assert.deepEqual(init.body === undefined ? undefined : JSON.parse(init.body), body);
      return Response.json(result);
    });
    assert.deepEqual(await client[operation](...args), result);
    assert.equal(fetch.mock.callCount(), 1);
  });
}

test("push registration sends the configured app with a safe device locale and time zone", async (t) => {
  const bodies = [];
  t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url.href, origin + "/v1/devices/install-1/apns");
    bodies.push(JSON.parse(init.body));
    return Response.json(result);
  });
  const shop = new SupportClient("guest-session", origin, { appID: "shop.app" });
  t.mock.getter(globalThis, "navigator", () => ({ language: "ms-MY" }));
  t.mock.method(Intl, "DateTimeFormat", () => ({ resolvedOptions: () => ({ timeZone: "Asia/Kuala_Lumpur" }) }));
  await shop.registerPushDevice("install-1", "apns", "t1");
  t.mock.restoreAll();
  t.mock.method(globalThis, "fetch", async (url, init) => { bodies.push(JSON.parse(init.body)); return Response.json(result); });
  // A tag with too many subtags and a failing time zone lookup are left for the server defaults.
  t.mock.getter(globalThis, "navigator", () => ({ language: "en-US-u-ca-gregory-nu-latn" }));
  t.mock.method(Intl, "DateTimeFormat", () => { throw new RangeError("no time zone"); });
  await client.registerPushDevice("install-1", "apns", "t2");
  assert.deepEqual(bodies, [
    { token: "t1", app_id: "shop.app", locale: "ms-MY", time_zone: "Asia/Kuala_Lumpur" },
    { token: "t2" },
  ]);
});

test("notification preferences default to the configured app and parse categories", async (t) => {
  const category = { key: "order.shipped", kind: "transactional", name: "订单发货", enabled: true, locked: true, default_enabled: true };
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/notification-preferences?app=shop.app&locale=zh-CN");
    assert.equal(init.method, "GET");
    assert.equal(init.headers.get("authorization"), "Bearer guest-session");
    return Response.json({ app: "shop.app", marketing: false, categories: [category] });
  });
  const shop = new SupportClient("guest-session", origin, { appID: "shop.app" });
  assert.deepEqual(await shop.notificationPreferences(undefined, "zh-CN"), { app: "shop.app", marketing: false, categories: [category] });
  fetch.mock.mockImplementationOnce(async (url) => {
    assert.equal(url.href, origin + "/v1/notification-preferences");
    return Response.json({ app: "default", marketing: true, categories: null });
  });
  assert.deepEqual(await client.notificationPreferences(), { app: "default", marketing: true, categories: [] });
  fetch.mock.mockImplementationOnce(async (url) => {
    assert.equal(url.href, origin + "/v1/notification-preferences?app=other");
    return Response.json({ detail: "unknown app" }, { status: 400 });
  });
  await assert.rejects(shop.notificationPreferences("other"), { constructor: APIError, status: 400, message: "unknown app" });
  fetch.mock.mockImplementationOnce(async () => Response.json({ detail: "category is locked" }, { status: 409 }));
  await assert.rejects(client.setNotificationPreference("default", "order.shipped", false), { constructor: APIError, status: 409 });
});

test("notification preferences keep channel switches, including channels this SDK does not know", async (t) => {
  const channels = { push: true, sms: false, email: true, whatsapp: false, line: true };
  const category = { key: "promo", kind: "marketing", name: "Promotions", enabled: true, locked: false, default_enabled: true, channels };
  t.mock.method(globalThis, "fetch", async () => Response.json({ app: "default", marketing: true, categories: [category] }));
  const preferences = await client.notificationPreferences();
  assert.deepEqual(preferences.categories[0].channels, channels);
});

test("the notification inbox pages with the configured app and marks items read", async (t) => {
  const item = { id: "11", category: "order.shipped", title: "Shipped", body: "Order A-1", loc_key: "order_shipped", loc_args: ["A-1"],
    link: "https://shop.example/orders/A-1", image: "https://shop.example/a.png", data: { order_id: "A-1" }, created_at: "2027-01-02T03:04:05Z" };
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/notification-inbox?app=shop.app&locale=ms-MY&cursor=c1&limit=20&unread=true");
    assert.equal(init.method, "GET");
    assert.equal(init.headers.get("authorization"), "Bearer guest-session");
    return Response.json({ items: [item], next: "c2", unread: 3 });
  });
  const shop = new SupportClient("guest-session", origin, { appID: "shop.app" });
  assert.deepEqual(await shop.notificationInbox({ locale: "ms-MY", cursor: "c1", limit: 20, unread: true }),
    { items: [item], next: "c2", unread: 3 });
  fetch.mock.mockImplementationOnce(async (url) => {
    assert.equal(url.href, origin + "/v1/notification-inbox?app=other");
    return Response.json({ items: null, unread: 0 });
  });
  assert.deepEqual(await shop.notificationInbox({ app: "other", unread: false }), { items: [], unread: 0 });
  fetch.mock.mockImplementationOnce(async (url) => {
    assert.equal(url.href, origin + "/v1/notification-inbox");
    return Response.json({ detail: "invalid cursor" }, { status: 400 });
  });
  await assert.rejects(client.notificationInbox(), { constructor: APIError, status: 400, message: "invalid cursor" });
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.deepEqual(JSON.parse(init.body), { app: "shop.app", all: true });
    return Response.json({ updated: 3 });
  });
  assert.deepEqual(await shop.markAllNotificationsRead(), { updated: 3 });
  fetch.mock.mockImplementationOnce(async () => Response.json({ detail: "not found" }, { status: 404 }));
  await assert.rejects(shop.deleteInboxNotification("99"), { constructor: APIError, status: 404 });
});

test("notification topics list with the configured app and leave one", async (t) => {
  const topic = { topic: "store-12-news", subscribed_at: "2027-01-02T03:04:05Z" };
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/notification-topics?app=shop.app");
    assert.equal(init.method, "GET");
    assert.equal(init.headers.get("authorization"), "Bearer guest-session");
    return Response.json({ topics: [topic] });
  });
  const shop = new SupportClient("guest-session", origin, { appID: "shop.app" });
  assert.deepEqual(await shop.notificationTopics(), [topic]);
  fetch.mock.mockImplementationOnce(async (url) => {
    assert.equal(url.href, origin + "/v1/notification-topics");
    return Response.json({ topics: null });
  });
  assert.deepEqual(await client.notificationTopics(), []);
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/notification-topics/shop.app/store-12-news");
    assert.equal(init.method, "DELETE");
    return Response.json({ detail: "not found" }, { status: 404 });
  });
  await assert.rejects(shop.leaveNotificationTopic("store-12-news"), { constructor: APIError, status: 404, message: "not found" });
});

test("reports catalog failures with their stable codes", async (t) => {
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async () => Response.json({ detail: "catalog_unavailable" }, { status: 503 }));
  await assert.rejects(client.catalogProduct("lamp"), { constructor: APIError, status: 503, message: "catalog_unavailable" });
  fetch.mock.mockImplementationOnce(async () => Response.json({ detail: "variant_required" }, { status: 400 }));
  await assert.rejects(client.sendCatalogCard("room", "lamp", undefined, "k"), { constructor: APIError, status: 400, message: "variant_required" });
});

test("translates structured and non-JSON failures to APIError", async (t) => {
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async () => Response.json({ detail: "Revision conflict" }, { status: 409 }));
  await assert.rejects(client.ticket("id"), { constructor: APIError, status: 409, message: "Revision conflict" });
  fetch.mock.mockImplementationOnce(async () => new Response("Service unavailable", { status: 503 }));
  await assert.rejects(client.ticket("id"), { constructor: APIError, status: 503, message: "请求失败（503）" });
});

test("transfers binary attachments with idempotency and cancellation", async (t) => {
  const content = new Blob(["private content"]);
  const { signal } = new AbortController();
  const fetch = t.mock.method(globalThis, "fetch");
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/conversations/room%2F01/attachments?name=%E9%99%84%E4%BB%B6.txt&kind=file");
    assert.equal(init.method, "POST");
    assert.equal(init.headers.get("idempotency-key"), "request-4");
    assert.equal(init.headers.get("content-type"), "application/octet-stream");
    assert.equal(init.body, content);
    assert.equal(init.signal, signal);
    return Response.json({ sequence: 12 });
  });
  assert.equal((await client.sendAttachment("room/01", content, "附件.txt", "file", "request-4", signal)).sequence, 12);
  fetch.mock.mockImplementationOnce(async (url, init) => {
    assert.equal(url.href, origin + "/v1/conversations/room%2F01/attachments/12");
    assert.equal(init.method, "GET");
    assert.equal(init.signal, signal);
    return new Response(content);
  });
  assert.equal(await (await client.downloadAttachment("room/01", 12, signal)).text(), "private content");
});

test("watch refreshes on connection and sync events and releases the fallback timer", (t) => {
  assert.throws(() => new SupportClient(undefined, origin).watch(() => {}, () => {}), /需要会话令牌/);
  const setInterval = t.mock.fn(() => 719);
  const clearInterval = t.mock.fn();
  t.mock.method(globalThis, "setInterval", setInterval);
  t.mock.method(globalThis, "clearInterval", clearInterval);
  Object.defineProperty(globalThis, "window", { configurable: true, value: { setInterval, clearInterval, location: { origin } } });
  t.after(() => { delete globalThis.window; });
  const disconnect = t.mock.method(Centrifuge.prototype, "disconnect", function () { this.emit("disconnected", {}); });
  t.mock.method(Centrifuge.prototype, "connect", function () {
    this.emit("connecting", {});
    this.emit("connected", {});
    this.emit("publication", { data: { type: "sync" } });
    this.emit("publication", { data: { type: "ignored" } });
  });
  const sync = t.mock.fn();
  const states = [];
  const stop = new SupportClient("guest-session").watch(sync, (state) => states.push(state));
  assert.equal(sync.mock.callCount(), 2);
  assert.deepEqual(setInterval.mock.calls[0].arguments, [sync, 15000]);
  stop();
  assert.deepEqual(clearInterval.mock.calls[0].arguments, [719]);
  assert.equal(disconnect.mock.callCount(), 1);
  assert.deepEqual(states, ["实时连接中", "实时在线", "实时断开 · 使用历史同步"]);
});

test("attachment previews follow verified voice types and file extensions", async () => {
  const { attachmentPreview } = await import("../sdk/dist/sdk.js");
  assert.deepEqual(attachmentPreview({ name: "voice-1.webm", kind: "voice", media_type: "audio/webm" }), { kind: "audio", type: "audio/webm" });
  assert.deepEqual(attachmentPreview({ name: "录音.MP3", kind: "voice", media_type: "audio/mpeg" }), { kind: "audio", type: "audio/mpeg" });
  for (const [name, kind, type] of [
    ["Photo.JPG", "image", "image/jpeg"], ["scan.png", "image", "image/png"], ["a.b.webp", "image", "image/webp"],
    ["note.mp3", "audio", "audio/mpeg"], ["note.wav", "audio", "audio/wav"], ["memo.m4a", "audio", "audio/mp4"],
    ["clip.mp4", "video", "video/mp4"], ["IMG_0001.MOV", "video", "video/quicktime"], ["invoice.pdf", "pdf", "application/pdf"],
  ]) assert.deepEqual(attachmentPreview({ name, kind: "file", media_type: "application/octet-stream" }), { kind, type }, name);
  for (const name of ["report.docx", "archive.zip", "noextension", "image.svg", "page.html", ".pdf.exe", "x.pdfx"]) {
    assert.equal(attachmentPreview({ name, kind: "file", media_type: "application/octet-stream" }), undefined, name);
  }
});

test("page context reports safe browser details and the discussed item", async (t) => {
  const { pageContext } = await import("../sdk/dist/sdk.js");
  const restore = {};
  const define = (name, value) => { restore[name] = Object.getOwnPropertyDescriptor(globalThis, name); Object.defineProperty(globalThis, name, { value, configurable: true }); };
  t.after(() => { for (const [name, descriptor] of Object.entries(restore)) descriptor ? Object.defineProperty(globalThis, name, descriptor) : delete globalThis[name]; });
  define("navigator", { userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) MicroMessenger/8.0", language: "ms-MY" });
  define("location", { href: "https://user:pw@m.shop.example/p/77?x=1#handoff=one-time-code" });
  define("document", { title: "  Rain\u0007 Jacket\u202e ".padEnd(260, "x"), referrer: "javascript:alert(1)" });
  const context = pageContext({ item: { type: "product", id: "sku-77", title: "Rain Jacket", url: "data:text/html,x", price: "RM 199",
    variant_id: " sku-77-red-l ", variant: "Colour: Red\u202e / Size: L".padEnd(140, "x") } });
  assert.equal(context.channel, "h5");
  assert.equal(context.page_url, "https://m.shop.example/p/77?x=1");
  assert.equal(Array.from(context.page_title).length, 200);
  assert.equal(context.page_title.includes("\u0007"), false);
  assert.equal(context.page_title.includes("\u202e"), false);
  assert.equal(context.referrer, undefined);
  assert.equal(context.locale, "ms-MY");
  assert.equal(typeof context.time_zone, "string");
  assert.deepEqual(context.item, { type: "product", id: "sku-77", title: "Rain Jacket", url: undefined, price: "RM 199",
    variant_id: "sku-77-red-l", variant: "Colour: Red / Size: L".padEnd(120, "x") });
  define("navigator", { userAgent: "Mozilla/5.0 (Windows NT 10.0) Electron/33.0", language: "not a locale!" });
  define("location", { href: "file:///C:/app/index.html" });
  define("document", { title: "", referrer: "https://www.example/" });
  const desktop = pageContext({ item: { title: " " } });
  assert.equal(desktop.channel, "desktop");
  assert.equal(desktop.page_url, undefined);
  assert.equal(desktop.locale, undefined);
  assert.equal(desktop.referrer, "https://www.example/");
  assert.equal(desktop.item, undefined);
  define("navigator", { userAgent: "Mozilla/5.0 miniProgram", language: "zh-CN" });
  assert.equal(pageContext().channel, "mini_program");
  define("navigator", { userAgent: "Mozilla/5.0 (X11; Linux x86_64) Chrome/130", language: "en-US" });
  assert.equal(pageContext({ channel: "app", app_name: "Shop" }).channel, "app");
  assert.equal(pageContext().channel, "web");
});

test("quick reply texts follow the conversation language and fill known placeholders", async () => {
  const { quickReplyText, fillQuickReply, quickReplyPlaceholders } = await import("../sdk/dist/sdk.js");
  const reply = { texts: { "zh-CN": "{customer_name}您好", "en-US": "Hi {customer_name}, I am {agent_name}." } };
  assert.equal(quickReplyText(reply, "zh-Hans-CN"), "{customer_name}您好");
  assert.equal(quickReplyText(reply, "ms-MY"), "Hi {customer_name}, I am {agent_name}.");
  assert.equal(quickReplyText(reply), "Hi {customer_name}, I am {agent_name}.");
  assert.equal(quickReplyText({ texts: { "ms-MY": "Hai" } }, "zh-CN"), "Hai");
  assert.equal(quickReplyText({ texts: {} }), "");
  assert.equal(fillQuickReply("Hi {customer_name}, I am {agent_name} from {organization_name} about {product_title}. {other}",
    { customer_name: "Ana", agent_name: " ", product_title: "Rain Jacket", organization_name: "Shop 7" }),
    "Hi Ana, I am {agent_name} from Shop 7 about Rain Jacket. {other}");
  assert.deepEqual([...quickReplyPlaceholders], ["customer_name", "agent_name", "product_title", "organization_name"]);
});

test("user agent summaries name the platform, browser, and host app", async () => {
  const { describeUserAgent } = await import("../sdk/dist/sdk.js");
  assert.deepEqual(describeUserAgent("Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit Mobile/15E148 MicroMessenger/8.0.50"),
    { os: "iOS 18.1", browser: "", app: "WeChat", mobile: true });
  assert.deepEqual(describeUserAgent("Mozilla/5.0 (Linux; Android 14; Pixel) AppleWebKit Chrome/130.0 Mobile Safari/537.36"),
    { os: "Android 14", browser: "Chrome", app: "", mobile: true });
  assert.deepEqual(describeUserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/130.0 Safari/537.36 Edg/130.0"),
    { os: "Windows", browser: "Edge", app: "", mobile: false });
  assert.equal(describeUserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit Version/18.0 Safari/605.1.15").browser, "Safari");
  assert.equal(describeUserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) Gecko Firefox/131.0").os, "macOS");
  assert.equal(describeUserAgent("Mozilla/5.0 (Linux; Android 13) AlipayClient/10.5").app, "Alipay");
  assert.equal(describeUserAgent("Mozilla/5.0 (Linux; HarmonyOS 4) DingTalk/7").os, "HarmonyOS");
  assert.equal(describeUserAgent("Mozilla/5.0 (X11; CrOS x86_64) Chrome/130").os, "ChromeOS");
  assert.equal(describeUserAgent("Mozilla/5.0 (X11; Linux x86_64) OPR/110 Chrome/130").browser, "Opera");
  assert.equal(describeUserAgent("Mozilla/5.0 (Linux; Android 14) SamsungBrowser/25 Chrome/121").browser, "Samsung Internet");
  assert.equal(describeUserAgent("Mozilla/5.0 Electron/33").app, "Desktop app");
  assert.deepEqual(describeUserAgent(), { os: "", browser: "", app: "", mobile: false });
});
