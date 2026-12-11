import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";

const binary = process.env.IM_TEST_BINARY;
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
const command = (database, args) => execFileSync(binary, args,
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
  const child = spawn(binary, { env: environment(database), stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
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
  const seed = await withReplica(source, async (url) => {
    const guest = await api(url, "/v1/tenants/" + tenants[0] + "/guest-sessions", { method: "POST" });
    const room = await api(url, "/v1/conversations", {
      method: "POST", token: guest.token, body: { subject: "恢复演练", request_key: randomUUID() },
    });
    assert.equal(room.agent_id, "");
    const path = "/v1/conversations/" + room.id;
    await api(url, path + "/claim", { method: "POST", token: agent.token });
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
    const history = await api(url, path + "/messages", { token: guest.token });
    return { guest, path, body, first, ticket, updatedTicket, ticketEvents, attachment, content, history };
  });

  const tenantID = mysqlCommand("SELECT id FROM " + source + ".tenants WHERE slug = '" + tenants[0] + "'")
    .toString().trim().split(/\s+/).at(-1);
  assert.match(tenantID, /^[1-9][0-9]{0,18}$/);
  assert.match(agent.actor_id, /^[1-9][0-9]{0,18}$/);
  mysqlCommand("INSERT INTO " + source + ".realtime_outbox (channel_name) VALUES ('queue:" + tenantID +
    "'), ('user:" + tenantID + ":" + agent.actor_id + "')");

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
  command(target, ["migrate"]);
  const restoredChannels = mysqlCommand("SELECT DISTINCT channel_name FROM " + target + ".realtime_outbox")
    .toString().trim().split(/\s+/);
  assert.ok(restoredChannels.includes("queue:" + tenantID));
  assert.ok(restoredChannels.includes("user:" + tenantID + ":" + agent.actor_id));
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
    assert.deepEqual(history, seed.history);
    const restoredFirst = history.find(message => message.sequence === first.sequence);
    assert.match(restoredFirst.id, /^[1-9][0-9]{0,18}$/);
    assert.equal(restoredFirst.body, first.body);
    if (attachment) {
      assert.equal(history.find(message => message.sequence === attachment.sequence).attachment.name, "restore.bin");
      const attachmentID = execFileSync(mysql, [...connection,
        "--batch", "--skip-column-names", "--database=" + target,
        "--execute=SELECT object_id FROM conversation_attachments WHERE message_seq IS NOT NULL"
      ], { ...cli, encoding: "utf8" }).trim();
      assert.match(attachmentID, /^[1-9][0-9]{0,18}$/);
      assert.equal(attachmentID, originalObjectKey);
      const downloadPath = path + "/attachments/" + attachment.sequence;
      for (const [session, code] of [[guest, 200], [agent, 200], [outsider, 404]]) {
        const response = await fetch(url + downloadPath, {
          headers: { Authorization: "Bearer " + session.token }, signal: AbortSignal.timeout(5000),
        });
        assert.equal(response.status, code);
        if (code === 200) assert.deepEqual(Buffer.from(await response.arrayBuffer()), content);
      }
    }
    const ticketPath = "/v1/tickets/" + ticket.id;
    const restoredTicket = await api(url, ticketPath, { token: agent.token });
    assert.equal(restoredTicket.id, ticket.id);
    assert.equal(restoredTicket.conversation_id, restoredRoom.id);
    assert.equal(restoredTicket.revision, updatedTicket.revision);
    assert.equal(restoredTicket.status, updatedTicket.status);
    assert.deepEqual(await api(url, ticketPath + "/events", { token: agent.token }), ticketEvents);
    const guestIdentity = await api(url, "/v1/session", { token: guest.token });
    assert.match(guestIdentity.actor_id, /^[1-9][0-9]{0,18}$/);
    assert.equal(restoredFirst.author_id, guestIdentity.actor_id);
    assert.equal(restoredRoom.requester_id, guestIdentity.actor_id);
    await api(url, ticketPath, { token: outsider.token, status: 404 });
    await api(url, path + "/messages", { token: outsider.token, status: 404 });
    const duplicate = await api(url, path + "/messages", { method: "POST", token: guest.token, body });
    assert.equal(duplicate.id, restoredFirst.id);
    assert.equal(duplicate.sequence, first.sequence);
    const newMessage = await api(url, path + "/messages", {
      method: "POST", token: agent.token, body: { body: "恢复后新消息", request_key: randomUUID() },
    });
    const previous = history.at(-1).sequence;
    assert.match(newMessage.id, /^[1-9][0-9]{0,18}$/);
    assert.notEqual(newMessage.id, restoredFirst.id);
    assert.equal(newMessage.sequence, previous + 1);
    const latest = await api(url, path + "/messages?after=" + previous, { token: guest.token });
    assert.deepEqual(latest.map((message) => message.body), [newMessage.body]);
  });
  console.log(`PASS: restored ${backup.length} bytes in ${Math.round(performance.now() - began)} ms with sessions, messages, tickets, isolation and idempotency`);
  if (objectPath) console.log("PASS: restored private attachment from a separate S3 bucket with tenant isolation");
} finally {
  mysqlCommand(`DROP DATABASE IF EXISTS \`${source}\`; DROP DATABASE IF EXISTS \`${target}\`;`);
  for (const bucket of buckets) {
    if (objectPath) objectRequest("DELETE", bucket, objectPath);
    objectRequest("DELETE", bucket);
  }
}
