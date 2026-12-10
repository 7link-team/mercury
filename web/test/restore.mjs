import assert from "node:assert/strict";
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";

const binary = process.env.IM_TEST_BINARY;
const sourceBinary = process.env.IM_TEST_UPGRADE_BINARY ?? binary;
const redis = process.env.IM_TEST_REDIS_URL;
const mysql = process.env.IM_TEST_MYSQL_CLI ?? "mysql";
const dump = process.env.IM_TEST_MYSQLDUMP_CLI ?? "mysqldump";
const port = process.env.IM_TEST_MYSQL_PORT ?? "3306";
const user = process.env.IM_TEST_MYSQL_USER ?? "root";
const password = process.env.MYSQL_PWD ?? "";
assert.ok(binary && redis, "Set IM_TEST_BINARY and IM_TEST_REDIS_URL");
assert.match(port, /^[0-9]+$/);
const connection = ["--no-defaults", "--protocol=TCP", "--host=127.0.0.1", "--port=" + port, "--user=" + user];
const tag = randomUUID().replaceAll("-", "");
const source = "im_backup_" + tag;
const target = "im_restore_" + tag;
const endpoint = process.env.IM_TEST_S3_ENDPOINT;
const sourceBucket = "im-backup-" + tag;
const targetBucket = "im-restore-" + tag;
const buckets = [];
let objectPath;
let originalObjectKey;
const tenants = ["restore-" + tag, "outside-" + tag];
const cli = { windowsHide: true, timeout: 20000 };
const mysqlCommand = (sql) => execFileSync(mysql, [...connection, "--execute=" + sql], cli);
const environment = (database) => ({
  ...process.env,
  IM_MYSQL_DSN: `${user}:${password}@tcp(127.0.0.1:${port})/${database}`,
  IM_REDIS_URL: redis, IM_REDIS_PREFIX: database, IM_HTTP_ADDR: "127.0.0.1:0",
  IM_S3_ENDPOINT: endpoint ?? "",
  IM_S3_BUCKET: database === source ? sourceBucket : targetBucket,
  IM_S3_REGION: process.env.IM_TEST_S3_REGION ?? "us-east-1",
  IM_S3_ACCESS_KEY: process.env.IM_TEST_S3_ACCESS_KEY ?? "",
  IM_S3_SECRET_KEY: process.env.IM_TEST_S3_SECRET_KEY ?? "",
});
const command = (database, args) => execFileSync(database === source ? sourceBinary : binary, args,
  { ...cli, env: environment(database) });

function objectRequest(method, bucket, path = "", body) {
  const config = environment(source);
  assert.ok(config.IM_S3_ACCESS_KEY && config.IM_S3_SECRET_KEY, "Set test S3 credentials");
  const curl = process.platform === "win32" ? "curl.exe" : "curl";
  const args = ["--fail", "--silent", "--show-error", "--max-time", "10", "--request", method,
    "--aws-sigv4", "aws:amz:" + config.IM_S3_REGION + ":s3", "--config", "-"];
  const work = body === undefined ? undefined : mkdtempSync(join(tmpdir(), "im-restore-object-"));
  try {
    if (work) {
      const object = join(work, "object");
      writeFileSync(object, body);
      args.push("--data-binary", "@" + object);
    }
    args.push(new URL("/" + bucket + path, endpoint).href);
    const credentials = config.IM_S3_ACCESS_KEY + ":" + config.IM_S3_SECRET_KEY;
    return execFileSync(curl, args, { ...cli, input: "user = " + JSON.stringify(credentials) + "\n" });
  } finally {
    if (work) rmSync(work, { recursive: true, force: true });
  }
}

async function withReplica(database, run) {
  const executable = database === source ? sourceBinary : binary;
  const child = spawn(executable, { env: environment(database), stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
  const exited = once(child, "exit");
  const lines = createInterface({ input: child.stderr });
  try {
    const url = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error("Restore replica did not start")), 8000);
      lines.on("line", (line) => {
        if (!line.startsWith("{")) return;
        const log = JSON.parse(line);
        if (log.address) { clearTimeout(timer); resolve("http://" + log.address); }
      });
      child.once("error", reject);
      child.once("exit", (code) => { clearTimeout(timer); reject(new Error("Replica exited: " + code)); });
    });
    return await run(url);
  } finally {
    child.kill();
    await exited;
    lines.close();
  }
}

async function api(url, path, { token, body, method = "GET", status = 200 } = {}) {
  const headers = { "Content-Type": "application/json" };
  if (token) headers.Authorization = "Bearer " + token;
  const response = await fetch(url + path, {
    method, headers, body: JSON.stringify(body), signal: AbortSignal.timeout(5000),
  });
  assert.equal(response.status, status, method + " " + path);
  return response.json();
}

try {
  mysqlCommand(`CREATE DATABASE \`${source}\`; CREATE DATABASE \`${target}\`;`);
  if (endpoint) {
    for (const bucket of [sourceBucket, targetBucket]) {
      objectRequest("PUT", bucket);
      buckets.push(bucket);
    }
  }
  command(source, ["migrate"]);
  const [agent, outsider] = tenants.map((slug) => JSON.parse(command(source, ["provision", slug, "Backup rehearsal"])));
  const legacyKnowledge = sourceBinary !== binary && mysqlCommand(
    "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'knowledge_articles' AND COLUMN_NAME = 'id'"
  ).toString().split(/\s+/).includes("char");
  const legacyArticleKey = "legacy-" + tag.slice(0, 24);
  const numericArticleID = "9007199254740993";
  if (legacyKnowledge) {
    // Seed both representations used before migration 31.
    for (const slug of tenants) {
      mysqlCommand("INSERT INTO " + source + ".knowledge_articles " +
        "(tenant_id, id, revision, draft_title, draft_body, live_title, live_body) " +
        "SELECT id, '" + legacyArticleKey + "', 7, 'Draft title', 'Draft answer', 'Published title', 'Published answer' FROM " +
        source + ".tenants WHERE slug = '" + slug + "'");
    }
    mysqlCommand("INSERT INTO " + source + ".knowledge_articles " +
      "(tenant_id, id, draft_title, draft_body, live_title, live_body) " +
      "SELECT id, '" + numericArticleID + "', 'Numeric title', 'Numeric draft', 'Numeric title', 'Numeric answer' FROM " +
      source + ".tenants WHERE slug = '" + tenants[0] + "'");
  }

  const legacyAttachment = sourceBinary !== binary && mysqlCommand(
    "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'conversation_attachments' AND COLUMN_NAME = 'object_id'"
  ).toString().split(/\s+/).includes("char");
  const pendingObjectKey = "pending-" + tag.slice(0, 24);
  const legacyCall = sourceBinary !== binary && mysqlCommand(
    "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'calls' AND COLUMN_NAME = 'id'"
  ).toString().split(/\s+/).includes("char");
  const legacyCallKey = "call-" + tag.slice(0, 24);
  const seed = await withReplica(source, async (url) => {
    const guest = await api(url, "/v1/tenants/" + tenants[0] + "/guest-sessions", { method: "POST" });
    const room = await api(url, "/v1/conversations", {
      method: "POST", token: guest.token, body: { subject: "恢复演练", request_key: randomUUID() },
    });
    assert.equal(room.agent_id, "");
    const path = "/v1/conversations/" + room.id;
    await api(url, path + "/claim", { method: "POST", token: agent.token });
    if (legacyCall) {
      const hash = createHash("sha256").update(agent.token).digest("hex");
      const deviceHash = createHash("sha256").update(tag).digest("hex");
      mysqlCommand("SET time_zone = '+00:00'; INSERT INTO " + source + ".calls " +
        "(tenant_id, id, conversation_id, caller_id, callee_id, request_key, provider, provider_version, state, deadline) " +
        "SELECT c.tenant_id, '" + legacyCallKey + "', c.id, c.requester_id, c.agent_id, 'restore-call', " +
        "'test', 'v1', 'ringing', UTC_TIMESTAMP() + INTERVAL 30 MINUTE FROM " + source +
        ".conversations c JOIN " + source + ".tenants t ON t.id = c.tenant_id WHERE t.slug = '" + tenants[0] + "'");
      mysqlCommand("INSERT INTO " + source + ".push_devices VALUES " +
        "(UNHEX('" + hash + "'), 'restore-device', 'fcm', 'restore-token', UNHEX('" + deviceHash + "'))");
      mysqlCommand("INSERT INTO " + source + ".push_outbox " +
        "(tenant_id, conversation_id, session_hash, installation_id, platform, device_token_hash, expires_at, available_at, call_id) " +
        "SELECT tenant_id, conversation_id, UNHEX('" + hash + "'), 'restore-device', 'fcm', UNHEX('" + deviceHash +
        "'), deadline, deadline, id FROM " + source + ".calls WHERE id = '" + legacyCallKey + "'");
    }
    const body = { body: "备份前保留的消息", request_key: randomUUID() };
    const first = await api(url, path + "/messages", { method: "POST", token: guest.token, body });
    const ticket = await api(url, path + "/ticket", { method: "POST", token: agent.token });
    const ticketPath = "/v1/tickets/" + ticket.id;
    const updatedTicket = await api(url, ticketPath + "/status", {
      method: "PUT", token: agent.token, body: { revision: ticket.revision, status: "resolved" },
    });
    const ticketEvents = await api(url, ticketPath + "/events", { token: agent.token });
    const content = Buffer.from([0, 1, 127, 128, 254, 255]);
    let attachment;
    if (endpoint) {
      const upload = await fetch(url + path + "/attachments?name=restore.bin&kind=file", {
        method: "POST", body: content, signal: AbortSignal.timeout(5000),
        headers: { Authorization: "Bearer " + guest.token, "Content-Type": "application/octet-stream", "Idempotency-Key": randomUUID() },
      });
      assert.equal(upload.status, 200);
      attachment = await upload.json();
      const id = execFileSync(mysql, [...connection, "--batch", "--skip-column-names", "--database=" + source,
        "--execute=SELECT object_id FROM conversation_attachments"], { ...cli, encoding: "utf8" }).trim();
      assert.match(id, /^[A-Za-z0-9_-]+$/);
      originalObjectKey = id;
      objectPath = "/attachments/" + id;
    }
    return { guest, path, body, first, ticket, updatedTicket, ticketEvents, attachment, content };
  });

  if (legacyAttachment) {
    mysqlCommand("INSERT INTO " + source + ".conversation_attachments " +
      "(object_id, tenant_id, conversation_id, file_name, kind, media_type, size_bytes, digest) " +
      "SELECT '" + pendingObjectKey + "', c.tenant_id, c.id, 'pending.bin', 'file', 'application/octet-stream', 1, " +
      "UNHEX(REPEAT('00', 32)) FROM " + source + ".conversations c JOIN " + source +
      ".tenants t ON t.id = c.tenant_id WHERE t.slug = '" + tenants[0] + "'");
  }

  const legacyQueue = sourceBinary !== binary && mysqlCommand(
    "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'support_queues' AND COLUMN_NAME = 'id'"
  ).toString().split(/\s+/).includes("char");
  const legacyQueueKey = "queue-" + tag.slice(0, 24);
  const legacyRequesterScope = legacyQueue && mysqlCommand(
    "SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'chat_sessions' AND COLUMN_NAME = 'requester_queue_id'"
  ).toString().trim().split(/\s+/).at(-1) === "1";
  if (legacyQueue) {
    const queueFilter = " WHERE t.slug = '" + tenants[0] + "'";
    mysqlCommand("USE " + source + "; " +
      "INSERT INTO support_queues (tenant_id, id, name) SELECT t.id, '" + legacyQueueKey + "', 'Restore queue' FROM tenants t" + queueFilter + "; " +
      "UPDATE conversations c JOIN tenants t ON c.tenant_id = t.id SET c.queue_id = '" + legacyQueueKey + "'" + queueFilter + "; " +
      "UPDATE support_tickets k JOIN tenants t ON k.tenant_id = t.id SET k.queue_id = '" + legacyQueueKey + "'" + queueFilter + "; " +
      "INSERT INTO support_queue_members (tenant_id, queue_id, agent_id) SELECT c.tenant_id, c.queue_id, c.agent_id FROM conversations c JOIN tenants t ON t.id = c.tenant_id" + queueFilter + "; " +
      "INSERT INTO ticket_sla_policies (tenant_id, queue_key, resolution_minutes) SELECT t.id, '" + legacyQueueKey + "', 45 FROM tenants t" + queueFilter + "; " +
      "INSERT INTO ticket_sla_policies (tenant_id, queue_key, resolution_minutes) SELECT t.id, '', 90 FROM tenants t" + queueFilter);
    if (legacyRequesterScope) {
      mysqlCommand("USE " + source + "; UPDATE chat_sessions s JOIN tenants t ON s.tenant_id = t.id " +
        "SET s.requester_queue_id = '" + legacyQueueKey + "'" + queueFilter);
    }
  }

  const tenantChannels = mysqlCommand("SELECT id FROM " + source + ".tenants WHERE slug = '" + tenants[0] + "'")
    .toString().trim().split(/\s+/);
  const oldTenantID = tenantChannels.at(-1);
  assert.match(oldTenantID, /^[A-Za-z0-9_-]{1,36}$/);
  assert.match(agent.actor_id, /^[A-Za-z0-9_-]{1,36}$/);
  const legacyTransfer = sourceBinary !== binary && mysqlCommand(
    "SELECT EXTRA FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + source +
    "' AND TABLE_NAME = 'conversation_transfers' AND COLUMN_NAME = 'id'"
  ).toString().split(/\s+/).includes("auto_increment");
  if (legacyTransfer) {
    mysqlCommand("USE " + source + "; INSERT INTO conversation_transfers (tenant_id, conversation_id, from_agent_id, to_agent_id) " +
      "SELECT tenant_id, id, agent_id, agent_id FROM conversations WHERE tenant_id = '" + oldTenantID + "'");
  }
  mysqlCommand("INSERT INTO " + source + ".realtime_outbox (channel_name) VALUES ('queue:" + oldTenantID +
    "'), ('user:" + oldTenantID + ":" + agent.actor_id + "')");

  const began = performance.now();
  const backup = execFileSync(dump, [...connection, "--single-transaction", "--no-tablespaces",
    "--set-gtid-purged=OFF", "--default-character-set=utf8mb4", source], { ...cli, maxBuffer: 16 * 1024 * 1024 });
  execFileSync(mysql, [...connection, "--default-character-set=utf8mb4", "--database=" + target], { ...cli, input: backup });
  if (objectPath) {
    const snapshot = objectRequest("GET", sourceBucket, objectPath);
    assert.deepEqual(snapshot, seed.content);
    objectRequest("PUT", targetBucket, objectPath, snapshot);
    objectRequest("DELETE", sourceBucket, objectPath);
  }
  if (sourceBinary !== binary && legacyKnowledge) {
    // Start-up migrates on its own; with that switched off the old schema is refused.
    const beforeMigration = spawnSync(binary, [], { ...cli, env: { ...environment(target), IM_AUTO_MIGRATE: "off" }, encoding: "utf8" });
    assert.equal(beforeMigration.status, 1);
    assert.ok(beforeMigration.stderr.includes("run 7link-im migrate"), beforeMigration.stderr);
  }
  command(target, ["migrate"]);
  const migratedTenantID = mysqlCommand("SELECT id FROM " + target + ".tenants WHERE slug = '" + tenants[0] + "'")
    .toString().trim().split(/\s+/).at(-1);
  assert.match(migratedTenantID, /^[1-9][0-9]{0,18}$/);
  if (legacyTransfer) {
    const transferID = mysqlCommand("SELECT id FROM " + target + ".conversation_transfers")
      .toString().trim().split(/\s+/).at(-1);
    assert.match(transferID, /^[1-9][0-9]{0,18}$/);
    assert.ok(BigInt(transferID) > 1n);
  }
  const migratedChannels = mysqlCommand("SELECT DISTINCT channel_name FROM " + target + ".realtime_outbox")
    .toString().trim().split(/\s+/);
  assert.ok(migratedChannels.includes("queue:" + migratedTenantID));
  const sessionActor = mysqlCommand("SELECT actor_id FROM " + target + ".chat_sessions WHERE token_hash = UNHEX('" +
    createHash("sha256").update(agent.token).digest("hex") + "')").toString().trim().split(/\s+/).at(-1);
  assert.match(sessionActor, /^[1-9][0-9]{0,18}$/);
  assert.ok(migratedChannels.includes("user:" + migratedTenantID + ":" + sessionActor));
  const tenantColumnTypes = mysqlCommand("SELECT DISTINCT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" +
    target + "' AND (COLUMN_NAME = 'tenant_id' OR (TABLE_NAME = 'tenants' AND COLUMN_NAME = 'id'))")
    .toString().trim().split(/\s+/);
  assert.deepEqual(tenantColumnTypes.slice(1), ["bigint"]);
  if (legacyAttachment) {
    const pending = mysqlCommand("SELECT object_id FROM " + target + ".conversation_attachments " +
      "WHERE legacy_object_key = '" + pendingObjectKey + "' AND message_seq IS NULL").toString().trim().split(/\s+/);
    assert.match(pending.at(-1), /^[1-9][0-9]{0,18}$/);
  }
  await withReplica(target, async (url) => {
    assert.equal((await api(url, "/readyz")).status, "ready");
    const { guest, path, body, first, ticket, updatedTicket, ticketEvents, attachment, content } = seed;
    const restoredRooms = await api(url, "/v1/conversations", { token: guest.token });
    assert.equal(restoredRooms.length, 1);
    const restoredRoom = restoredRooms[0];
    assert.equal(typeof restoredRoom.id, "string");
    assert.match(restoredRoom.id, /^[1-9][0-9]{0,18}$/);
    const history = await api(url, path + "/messages", { token: guest.token });
    assert.deepEqual(await api(url, "/v1/conversations/" + restoredRoom.id + "/messages", { token: guest.token }), history);
    assert.equal(history.length, attachment ? 2 : 1);
    assert.match(history[0].id, /^[1-9][0-9]{0,18}$/);
    assert.equal(history[0].sequence, first.sequence);
    assert.equal(history[0].body, first.body);
    if (attachment) {
      assert.equal(history[1].attachment.name, "restore.bin");
      const [attachmentID, objectKey] = execFileSync(mysql, [...connection,
        "--batch", "--skip-column-names", "--database=" + target,
        "--execute=SELECT object_id, COALESCE(legacy_object_key, CAST(object_id AS CHAR)) FROM conversation_attachments WHERE message_seq IS NOT NULL"
      ], { ...cli, encoding: "utf8" }).trim().split("\t");
      assert.match(attachmentID, /^[1-9][0-9]{0,18}$/);
      assert.equal(objectKey, originalObjectKey);
      const downloadPath = path + "/attachments/" + attachment.sequence;
      for (const [session, code] of [[guest, 200], [agent, 200], [outsider, 404]]) {
        const response = await fetch(url + downloadPath, {
          headers: { Authorization: "Bearer " + session.token }, signal: AbortSignal.timeout(5000),
        });
        assert.equal(response.status, code);
        if (code === 200) assert.deepEqual(Buffer.from(await response.arrayBuffer()), content);
      }
    }
    const oldTicketPath = "/v1/tickets/" + ticket.id;
    const restoredTicket = await api(url, oldTicketPath, { token: agent.token });
    assert.equal(typeof restoredTicket.id, "string");
    assert.match(restoredTicket.id, /^[1-9][0-9]{0,18}$/);
    assert.equal(restoredTicket.conversation_id, restoredRoom.id);
    assert.equal(restoredTicket.revision, updatedTicket.revision);
    assert.equal(restoredTicket.status, updatedTicket.status);
    assert.deepEqual(await api(url, "/v1/tickets/" + restoredTicket.id, { token: agent.token }), restoredTicket);
    assert.deepEqual(await api(url, oldTicketPath + "/events", { token: agent.token }),
      ticketEvents.map((event) => event.actor_id === agent.actor_id ? { ...event, actor_id: sessionActor } : event));
    const oldSchedule = "/v1/staff/" + agent.actor_id + "/schedule";
    assert.deepEqual(await api(url, oldSchedule, { token: agent.token }),
      await api(url, "/v1/staff/" + sessionActor + "/schedule", { token: agent.token }));
    const guestIdentity = await api(url, "/v1/session", { token: guest.token });
    assert.match(guestIdentity.actor_id, /^[1-9][0-9]{0,18}$/);
    assert.equal(history[0].author_id, guestIdentity.actor_id);
    assert.equal(restoredRoom.requester_id, guestIdentity.actor_id);
    await api(url, oldTicketPath, { token: outsider.token, status: 404 });
    if (legacyQueue) {
      const queues = await api(url, "/v1/queues", { token: guest.token });
      assert.equal(queues.length, 1);
      const queueID = queues[0].id;
      assert.match(queueID, /^[1-9][0-9]{0,18}$/);
      assert.equal(restoredTicket.queue_id, queueID);
      assert.deepEqual(await api(url, "/v1/queues?after=" + legacyQueueKey, { token: guest.token }), []);
      const migrated = mysqlCommand("USE " + target + "; SELECT COUNT(*) FROM support_queues q " +
        "JOIN conversations c ON c.tenant_id = q.tenant_id AND c.queue_id = q.id " +
        "JOIN support_queue_members m ON m.tenant_id = q.tenant_id AND m.queue_id = q.id AND m.agent_id = c.agent_id " +
        "JOIN ticket_sla_policies p ON p.tenant_id = q.tenant_id AND p.queue_key = q.id AND p.resolution_minutes = 45 " +
        "JOIN ticket_sla_policies d ON d.tenant_id = q.tenant_id AND d.queue_key = 0 AND d.resolution_minutes = 90")
        .toString().trim().split(/\s+/);
      assert.equal(migrated.at(-1), "1");
      if (legacyRequesterScope) {
        const scope = mysqlCommand("SELECT requester_queue_id FROM " + target + ".chat_sessions WHERE token_hash = UNHEX('" +
          createHash("sha256").update(guest.token).digest("hex") + "')").toString().trim().split(/\s+/);
        assert.equal(scope.at(-1), queueID);
      }
      await api(url, "/v1/queues?after=" + legacyQueueKey, { token: outsider.token, status: 404 });
    }
    await api(url, path + "/messages", { token: outsider.token, status: 404 });
    const duplicate = await api(url, path + "/messages", { method: "POST", token: guest.token, body });
    assert.equal(duplicate.id, history[0].id);
    assert.equal(duplicate.sequence, first.sequence);
    const newMessage = await api(url, path + "/messages", {
      method: "POST", token: agent.token, body: { body: "恢复后新消息", request_key: randomUUID() },
    });
    const previous = attachment?.sequence ?? first.sequence;
    assert.match(newMessage.id, /^[1-9][0-9]{0,18}$/);
    assert.notEqual(newMessage.id, history[0].id);
    assert.equal(newMessage.sequence, previous + 1);
    const latest = await api(url, path + "/messages?after=" + previous, { token: guest.token });
    assert.deepEqual(latest.map((message) => message.body), [newMessage.body]);
    if (legacyCall) {
      const latestCall = await api(url, path + "/calls/latest", { token: agent.token });
      assert.equal(typeof latestCall.id, "string");
      assert.match(latestCall.id, /^[1-9][0-9]{0,18}$/);
      assert.equal(latestCall.state, "ringing");
      const queued = mysqlCommand("SELECT call_id FROM " + target + ".push_outbox WHERE call_id IS NOT NULL")
        .toString().trim().split(/\s+/);
      assert.equal(queued.at(-1), latestCall.id);
      const legacyState = path + "/calls/" + legacyCallKey + "/state";
      await api(url, legacyState, { method: "POST", token: outsider.token, body: { action: "end" }, status: 404 });
      const ended = await api(url, legacyState, { method: "POST", token: guest.token, body: { action: "end" } });
      assert.equal(ended.id, latestCall.id);
      assert.equal(ended.state, "ended");
    }
    if (legacyKnowledge) {
      const articles = "/v1/knowledge/articles/";
      const article = await api(url, articles + legacyArticleKey, { token: agent.token });
      assert.equal(typeof article.id, "string");
      assert.match(article.id, /^[1-9][0-9]{0,18}$/);
      assert.ok(BigInt(article.id) <= 9223372036854775807n);
      assert.equal(article.body, "Published answer");
      assert.equal(article.revision, 7);
      assert.deepEqual(await api(url, articles + article.id, { token: agent.token }), article);
      const outsideArticle = await api(url, articles + legacyArticleKey, { token: outsider.token });
      assert.notEqual(outsideArticle.id, article.id);
      await api(url, articles + article.id, { token: outsider.token, status: 404 });
      const numericArticle = await api(url, articles + numericArticleID, { token: agent.token });
      assert.equal(numericArticle.id, numericArticleID);
      assert.equal(numericArticle.body, "Numeric answer");
      const columnType = mysqlCommand(
        "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '" + target +
        "' AND TABLE_NAME = 'knowledge_articles' AND COLUMN_NAME = 'id'"
      ).toString().split(/\s+/);
      assert.ok(columnType.includes("bigint"));
    }
    if (sourceBinary !== binary) {
      const created = await api(url, "/v1/conversations", {
        method: "POST", token: guest.token, body: { subject: "After upgrade", request_key: randomUUID() },
      });
      assert.equal(typeof created.id, "string");
      assert.match(created.id, /^[1-9][0-9]{0,18}$/);
      assert.ok(BigInt(created.id) <= 9223372036854775807n);
      const conversations = await api(url, "/v1/conversations", { token: guest.token });
      assert.ok(conversations.some((room) => room.id === created.id));
      assert.ok(conversations.some((room) => room.id === restoredRoom.id));
    }
  });
  console.log(`PASS: restored ${backup.length} bytes in ${Math.round(performance.now() - began)} ms with sessions, messages, tickets, isolation and idempotency`);
  if (sourceBinary !== binary) console.log("PASS: previous-version database restored and upgraded by the current binary");
  if (legacyQueue) console.log("PASS: queue references, requester scope, and SLA policies upgraded");
  if (legacyCall) console.log("PASS: call and queued push IDs upgraded with legacy call URLs");
  if (legacyKnowledge) console.log("PASS: knowledge article IDs upgraded with legacy URLs and tenant isolation");
  if (objectPath) console.log("PASS: restored private attachment from a separate S3 bucket with tenant isolation");
} finally {
  mysqlCommand(`DROP DATABASE IF EXISTS \`${source}\`; DROP DATABASE IF EXISTS \`${target}\`;`);
  for (const bucket of buckets) {
    if (objectPath) objectRequest("DELETE", bucket, objectPath);
    objectRequest("DELETE", bucket);
  }
}
