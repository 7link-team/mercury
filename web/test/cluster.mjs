import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { generateKeyPairSync, randomUUID, sign } from "node:crypto";
import { createServer } from "node:http";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { createConnection } from "node:net";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { Centrifuge } from "centrifuge";

const exe = process.env.IM_TEST_BINARY;
const dsn = process.env.IM_TEST_MYSQL_DSN;
const redis = process.env.IM_TEST_REDIS_URL;
const redisServer = process.env.IM_TEST_REDIS_SERVER;
if (!exe || !dsn || !redis) {
  throw new Error("Set IM_TEST_BINARY, IM_TEST_MYSQL_DSN and IM_TEST_REDIS_URL.");
}
const env = {
  ...process.env, IM_MYSQL_DSN: dsn, IM_REDIS_URL: redis,
  IM_REDIS_PREFIX: "im-test-" + randomUUID(), IM_HTTP_ADDR: "127.0.0.1:0",
  IM_S3_ENDPOINT: process.env.IM_TEST_S3_ENDPOINT ?? "",
  IM_S3_BUCKET: process.env.IM_TEST_S3_BUCKET ?? "",
  IM_S3_REGION: process.env.IM_TEST_S3_REGION ?? "",
  IM_S3_ACCESS_KEY: process.env.IM_TEST_S3_ACCESS_KEY ?? "",
  IM_S3_SECRET_KEY: process.env.IM_TEST_S3_SECRET_KEY ?? "",
  IM_S3_SESSION_TOKEN: "",
  ...(redisServer ? { IM_METRICS_ADDR: "127.0.0.1:0" } : {}),
};
const processes = [];
const replicas = new Map();
const metrics = new Map();
const sockets = [];
const slug = "cluster-" + randomUUID();

function provision(tenant) {
  return JSON.parse(execFileSync(exe, ["provision", tenant, "Cluster validation"], { env, windowsHide: true }));
}

async function startNode() {
  const child = spawn(exe, { env, stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
  processes.push(child);
  return new Promise((resolve, reject) => {
    let metricsAddress;
    const timer = setTimeout(() => reject(new Error("IM node startup timed out")), 10000);
    child.once("error", reject);
    child.once("exit", (code) => reject(new Error("IM node exited: " + code)));
    createInterface({ input: child.stderr }).on("line", (line) => {
      if (!line.startsWith("{")) return;
      const log = JSON.parse(line);
      if (log.metrics_address) metricsAddress = log.metrics_address;
      if (log.address) {
        clearTimeout(timer);
        const url = "http://" + log.address;
        replicas.set(url, child);
        if (metricsAddress) metrics.set(url, "http://" + metricsAddress + "/metrics");
        resolve(url);
      } else if (log.level === "ERROR") {
        reject(new Error(log.msg + ": " + log.error));
      }
    }).on("close", () => clearTimeout(timer));
  });
}

let managedRedis;
const redisPort = redisServer ? Number(new URL(redis).port) : 0;

function redisPortOpen() {
  return new Promise((resolve) => {
    const socket = createConnection({ host: "127.0.0.1", port: redisPort });
    socket.once("connect", () => { socket.destroy(); resolve(true); });
    socket.once("error", () => resolve(false));
    socket.setTimeout(1000, () => { socket.destroy(); resolve(false); });
  });
}

async function waitFor(check, message, timeout = 15000) {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (await check()) return;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(message);
}

async function startRedis() {
  assert.match(redis, /^redis:\/\/127\.0\.0\.1:[0-9]+$/);
  assert.ok(!(await redisPortOpen()), "The managed Redis test port must be unused");
  managedRedis = spawn(redisServer, ["--bind", "127.0.0.1", "--port", String(redisPort), "--save", "", "--appendonly", "no"],
    { windowsHide: true, stdio: "ignore" });
  await once(managedRedis, "spawn");
  await waitFor(redisPortOpen, "Test Redis did not start", 5000);
  assert.equal(managedRedis.exitCode, null);
}

async function stopRedis() {
  if (managedRedis?.pid && managedRedis.exitCode === null && managedRedis.signalCode === null) {
    const exited = once(managedRedis, "exit", { signal: AbortSignal.timeout(5000) });
    managedRedis.kill();
    await exited;
  }
}

async function testRedisOutage(left, right, path, guest, agent, socket) {
  const before = (await http(right, path + "/messages", { session: guest })).at(-1).sequence;
  const scrape = async () => {
    const res = await fetch(metrics.get(right), { signal: AbortSignal.timeout(3000) });
    assert.equal(res.status, 200);
    return res.text();
  };
  await stopRedis();
  assert.ok(!(await redisPortOpen()), "Redis was still reachable");
  const body = { request_key: randomUUID(), body: "Message committed during Redis outage" };
  const sent = await http(left, path + "/messages", { method: "POST", session: agent, body });
  assert.equal(sent.sequence, before + 1);
  const offline = await http(right, path + "/messages?after=" + before, { session: guest });
  assert.deepEqual(offline.map((message) => message.sequence), [sent.sequence]);
  await waitFor(async () => {
    const sample = await scrape();
    return /^im_dependency_up\{dependency="redis"\} 0$/m.test(sample) &&
      /^im_realtime_outbox_pending [1-9][0-9]*$/m.test(sample);
  }, "Expected Redis outage and a retained MySQL outbox", 25000);
  await startRedis();
  await waitFor(async () => {
    const sample = await scrape();
    return /^im_dependency_up\{dependency="redis"\} 1$/m.test(sample) &&
      /^im_realtime_outbox_pending 0$/m.test(sample);
  }, "Redis did not recover and drain the outbox", 30000);
  socket.disconnect();
  const resumed = await connect(right, guest);
  const history = await http(right, path + "/messages?after=" + before, { session: guest });
  assert.deepEqual(history.map((message) => message.sequence), [sent.sequence]);
  const replay = await http(right, path + "/messages", { method: "POST", session: agent, body });
  assert.equal(replay.sequence, sent.sequence);
  await Promise.all([
    nextSync(resumed),
    http(left, path + "/messages", {
      method: "POST", session: agent, body: { request_key: randomUUID(), body: "Realtime restored" },
    }),
  ]);
  console.log("PASS: Redis outage, durable MySQL outbox, restart, deduplicated catch-up and resumed realtime");
  return resumed;
}

async function testRedisClusterFailover(left, right, path, guest, agent, socket) {
  const port = process.env.IM_TEST_REDIS_FAILOVER_PORT;
  assert.match(port, /^[0-9]+$/);
  const cli = process.env.IM_TEST_REDIS_CLI || "redis-cli";
  const run = (...args) => execFileSync(cli, ["-h", "127.0.0.1", "-p", port, "--raw", ...args],
    { encoding: "utf8", timeout: 5000, windowsHide: true }).trim();
  assert.match(run("ROLE"), /^(slave|replica)\b/);
  assert.equal(run("CLUSTER", "FAILOVER"), "OK");
  await waitFor(() => /^master\b/.test(run("ROLE")), "Redis replica was not promoted", 20000);
  const before = (await http(right, path + "/messages", { session: guest })).at(-1).sequence;
  const [_, sent] = await Promise.all([
    nextSync(socket),
    http(left, path + "/messages", {
      method: "POST", session: agent,
      body: { request_key: randomUUID(), body: "Realtime after Redis Cluster promotion" },
    }),
  ]);
  const history = await http(right, path + "/messages?after=" + before, { session: guest });
  assert.deepEqual(history.map(({ sequence }) => sequence), [sent.sequence]);
  console.log("PASS: Redis Cluster replica promotion and cross-replica realtime on the existing socket");
}

async function http(node, path, { method = "GET", session, body, status } = {}) {
  const headers = body ? { "Content-Type": "application/json" } : {};
  if (session) headers.Authorization = "Bearer " + session.token;
  const reply = await fetch(node + path, {
    method, headers, body: body ? JSON.stringify(body) : undefined,
    signal: AbortSignal.timeout(5000),
  });
  if (status === undefined) {
    assert.ok(reply.ok, method + " " + path + " returned " + reply.status);
  } else {
    assert.equal(reply.status, status, method + " " + path);
  }
  return reply.json();
}

// startPlatform stands in for the integrating backend: it signs assertions with
// an Ed25519 key and serves the public half as JWKS on a loopback address.
async function startPlatform() {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const jwks = JSON.stringify({ keys: [{ ...publicKey.export({ format: "jwk" }), kid: "k1", use: "sig" }] });
  const server = createServer((_, response) => { response.setHeader("Content-Type", "application/json"); response.end(jwks); });
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url");
  return {
    url: "http://127.0.0.1:" + server.address().port + "/jwks.json",
    close: () => server.close(),
    sign(claims) {
      const now = Math.floor(Date.now() / 1000);
      const input = encode({ alg: "EdDSA", typ: "JWT", kid: "k1" }) + "." +
        encode({ aud: "7link-im", iat: now, exp: now + 60, jti: randomUUID(), ...claims });
      return input + "." + sign(null, Buffer.from(input), privateKey).toString("base64url");
    },
  };
}

async function testRequesterRevocation(left, right, platform, claims) {
  const issue = (node, extra) => http(node, "/v1/platform/sessions", {
    method: "POST", body: { assertion: platform.sign({ act: "requester", tenant: { id: slug }, ...claims, ...extra }) },
  });
  const first = await issue(left);
  const second = await issue(right);
  const otherShop = await issue(right, { org: "other-shop" });
  assert.equal(first.actor_id, second.actor_id);
  const [firstSocket, secondSocket, otherSocket] = await Promise.all([
    connect(right, first), connect(right, second), connect(right, otherShop),
  ]);
  const disconnected = Promise.all([firstSocket, secondSocket].map((socket) =>
    once(socket, "disconnected", { signal: AbortSignal.timeout(45000) })));
  await http(left, "/v1/platform/revocations", {
    method: "POST", body: { assertion: platform.sign({ act: "revoke", target: "requester", tenant: { id: slug }, ...claims }) },
  });
  await Promise.all([
    http(right, "/v1/session", { session: first, status: 401 }),
    http(right, "/v1/session", { session: second, status: 401 }),
    http(right, "/v1/session", { session: otherShop }),
  ]);
  await disconnected;
  assert.equal(otherSocket.state, "connected");
  console.log("PASS: requester revocation across replicas invalidated both device sessions and preserved the other shop");
}

async function connect(node, session) {
  const client = new Centrifuge(node.replace("http:", "ws:") + "/connection/websocket", { token: session.token });
  sockets.push(client);
  client.connect();
  await client.ready(5000);
  return client;
}

function nextSync(client) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      client.off("publication", receive);
      reject(new Error("No realtime sync event received"));
    }, 5000);
    function receive({ data }) {
      clearTimeout(timer);
      client.off("publication", receive);
      if (data?.type !== "sync" || Object.keys(data).length !== 1) {
        reject(new Error("Unexpected realtime payload"));
      } else {
        resolve();
      }
    }
    client.on("publication", receive);
  });
}

async function stopNode(node) {
  const child = replicas.get(node);
  const exited = once(child, "exit", { signal: AbortSignal.timeout(12000) });
  assert.ok(child.kill("SIGTERM"), "Could not stop test replica");
  const [code] = await exited;
  if (process.platform !== "win32") assert.equal(code, 0, "Replica did not shut down cleanly");
  await assert.rejects(fetch(node + "/livez", { signal: AbortSignal.timeout(3000) }));
}

async function testGateway(left, right, guest, agent, base) {
  const config = readFileSync(new URL("../../deploy/nginx.conf", import.meta.url), "utf8")
    .replace(/^\s*resolver .*;\r?\n/m, "\n")
    .replace("im-a:8080 resolve", new URL(left).host)
    .replace("im-b:8080 resolve", new URL(right).host)
    .replace("listen 8080;", "listen 127.0.0.1:18081;");
  const dir = realpathSync.native(mkdtempSync(join(tmpdir(), "im-nginx-")));
  mkdirSync(join(dir, "logs"));
  mkdirSync(join(dir, "temp"));
  const configPath = join(dir, "nginx.conf");
  writeFileSync(configPath, `daemon off;\npid nginx.pid;\nerror_log stderr;\nevents {}\nhttp { ${config} }\n`);
  let gateway;
  try {
    const nginx = process.env.IM_TEST_NGINX;
    const prefix = dir.replaceAll("\\", "/") + "/";
    const args = ["-p", prefix, "-c", "nginx.conf"];
    execFileSync(nginx, ["-t", ...args], { windowsHide: true, stdio: "pipe" });
    gateway = spawn(nginx, args, { windowsHide: true, stdio: "ignore" });
    const origin = "http://127.0.0.1:18081";
    for (let attempt = 0; ; attempt++) {
      try {
        assert.equal((await http(origin, "/readyz")).status, "ready");
        break;
      } catch (error) {
        if (attempt === 39) throw error;
        await new Promise((resolve) => setTimeout(resolve, 100));
      }
    }
    await stopNode(left);
    const connection = await connect(origin, guest);
    try {
      const published = nextSync(connection);
      const sent = await http(origin, base + "/messages", {
        method: "POST", session: agent, body: { request_key: randomUUID(), body: "Gateway reached the surviving replica" },
      });
      await published;
      const messages = await http(origin, base + "/messages", { session: guest });
      assert.equal(messages.at(-1).sequence, sent.sequence);
      console.log("PASS: Nginx routes readiness, HTTP and WebSocket to the surviving replica");
    } finally {
      connection.disconnect();
    }
  } finally {
    if (gateway && gateway.exitCode === null) {
      const exited = once(gateway, "exit", { signal: AbortSignal.timeout(5000) });
      execFileSync(process.env.IM_TEST_NGINX, ["-p", dir.replaceAll("\\", "/") + "/", "-c", "nginx.conf", "-s", "quit"],
        { windowsHide: true, stdio: "pipe" });
      await exited;
    }
    rmSync(dir, { recursive: true, force: true });
  }
}

async function messageLoad(left, right) {
  const roomCount = Number(process.env.IM_TEST_LOAD_ROOMS ?? 8);
  const messagesPerRoom = 100;
  assert.ok(Number.isInteger(roomCount) && roomCount >= 1 && roomCount <= 24, "IM_TEST_LOAD_ROOMS must be between 1 and 24");
  const agents = Array.from({ length: Math.ceil(roomCount / 8) }, () => provision(slug));
  const rooms = await Promise.all(Array.from({ length: roomCount }, async (_, index) => {
    const agent = agents[Math.floor(index / 8)];
    const guest = await http(left, "/v1/tenants/" + slug + "/guest-sessions", { method: "POST" });
    const room = await http(left, "/v1/conversations", {
      method: "POST", session: guest,
      body: { request_key: randomUUID(), subject: "Load room " + index },
    });
    const path = "/v1/conversations/" + room.id;
    const socket = await connect(index % 2 === 0 ? right : left, guest);
    const claimed = nextSync(socket);
    await http(right, path + "/claim", { method: "POST", session: agent });
    await claimed;
    const notices = { count: 0, invalid: false };
    socket.on("publication", ({ data }) => {
      if (data?.type === "sync" && Object.keys(data).length === 1) notices.count++;
      else notices.invalid = true;
    });
    return { guest, agent, path, notices };
  }));
  const latencies = [];
  const began = performance.now();
  await Promise.all(rooms.map(async ({ guest, path }, roomIndex) => {
    for (let sequence = 1; sequence <= messagesPerRoom; sequence++) {
      const node = (roomIndex + sequence) % 2 === 0 ? left : right;
      const before = performance.now();
      const message = await http(node, path + "/messages", {
        method: "POST", session: guest, body: { request_key: randomUUID(), body: "Load message " + sequence },
      });
      latencies.push(performance.now() - before);
      assert.equal(message.sequence, sequence);
    }
  }));
  const seconds = (performance.now() - began) / 1000;
  const deliveryStarted = performance.now();
  const deadline = deliveryStarted + 120000;
  while (rooms.some(({ notices }) => notices.count < messagesPerRoom) && performance.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  const deliverySeconds = (performance.now() - deliveryStarted) / 1000;
  await Promise.all(rooms.map(async ({ path, agent, notices }) => {
    assert.ok(notices.count >= messagesPerRoom && !notices.invalid,
      `Unexpected WebSocket publications for ${path}: ${notices.count}, invalid=${notices.invalid}`);
    const persisted = await http(right, path + "/messages?limit=" + messagesPerRoom, { session: agent });
    assert.deepEqual(persisted.map(({ body }) => body),
      Array.from({ length: messagesPerRoom }, (_, index) => "Load message " + (index + 1)));
  }));
  latencies.sort((a, b) => a - b);
  const percentile = (p) => latencies[Math.ceil(latencies.length * p) - 1].toFixed(1);
  console.log(`PASS: ${roomCount} concurrent rooms, ${latencies.length} writes, ${(latencies.length / seconds).toFixed(1)} writes/s, p50=${percentile(0.5)}ms, p95=${percentile(0.95)}ms, p99=${percentile(0.99)}ms`);
  console.log(`PASS: ${rooms.reduce((sum, { notices }) => sum + notices.count, 0)} sync publications across ${roomCount} WebSocket sessions, ${deliverySeconds.toFixed(1)}s after final write`);
}

const platform = await startPlatform();
try {
  env.IM_PLATFORM_JWKS_URL = platform.url;
  if (redisServer) await startRedis();
  execFileSync(exe, ["migrate"], { env, windowsHide: true });
  const agent = provision(slug);
  const unrelated = provision("other-" + randomUUID());
  const left = await startNode(), right = await startNode();
  // With a platform, anonymous chat is open only where an administrator opened it.
  const admin = await http(left, "/v1/platform/sessions", {
    method: "POST", body: { assertion: platform.sign({ act: "staff", tenant: { id: slug }, sub: "cluster-admin", role: "admin" }) },
  });
  await http(left, "/v1/console/guest-access", { method: "PUT", session: admin, body: { open: true } });
  const guest = await http(left, "/v1/tenants/" + slug + "/guest-sessions", { method: "POST" });
  const agentSocket = await connect(right, agent);
  const guestSocket = await connect(left, guest);
  const otherSocket = await connect(left, unrelated);
  let unrelatedNotifications = 0;
  otherSocket.on("publication", () => unrelatedNotifications++);
  const queued = Promise.all([nextSync(agentSocket), nextSync(guestSocket)]);
  const room = await http(left, "/v1/conversations", {
    method: "POST", session: guest,
    body: { request_key: randomUUID(), subject: "Cross-node acceptance" },
  });
  await queued;
  const base = "/v1/conversations/" + room.id;
  const claimed = Promise.all([nextSync(guestSocket), nextSync(agentSocket)]);
  await http(right, base + "/claim", { method: "POST", session: agent });
  await claimed;

  const live = Promise.all([nextSync(guestSocket), nextSync(agentSocket)]);
  const first = await http(right, base + "/messages", {
    method: "POST", session: agent, body: { request_key: randomUUID(), body: "Live on the other node" },
  });
  await live;
  const liveHistory = await http(left, base + "/messages", { session: guest });
  assert.equal(liveHistory.at(-1).sequence, first.sequence);

  guestSocket.disconnect();
  const offline = nextSync(agentSocket);
  await http(right, base + "/messages", {
    method: "POST", session: agent, body: { request_key: randomUUID(), body: "Sent while disconnected" },
  });
  await offline;
  const reconnected = await connect(right, guest);
  const catchup = await http(right, base + "/messages?after=" + first.sequence, { session: guest });
  assert.deepEqual(catchup.map((message) => message.body), ["Sent while disconnected"]);
  const replied = nextSync(agentSocket);
  const guestReply = await http(left, base + "/messages", {
    method: "POST", session: guest, body: { request_key: randomUUID(), body: "Guest response" },
  });
  await replied;
  assert.ok(reconnected.state === "connected");
  assert.equal(guestReply.sequence, first.sequence + 2);
  if (env.IM_S3_ENDPOINT) {
    const attachmentEvent = nextSync(agentSocket);
    const attachmentPath = base + "/attachments";
    const content = Buffer.from("Private attachment across nodes");
    const upload = await fetch(left + attachmentPath + "?name=cluster.txt&kind=file", {
      method: "POST",
      headers: { Authorization: "Bearer " + guest.token, "Idempotency-Key": randomUUID(), "Content-Type": "application/octet-stream" },
      body: content, signal: AbortSignal.timeout(5000),
    });
    assert.equal(upload.status, 200);
    const message = await upload.json();
    await attachmentEvent;
    const history = await http(right, base + "/messages?after=" + guestReply.sequence, { session: agent });
    assert.equal(history[0].attachment.name, "cluster.txt");
    const download = await fetch(right + attachmentPath + "/" + message.sequence, {
      headers: { Authorization: "Bearer " + agent.token }, signal: AbortSignal.timeout(5000),
    });
    assert.equal(download.status, 200);
    assert.deepEqual(Buffer.from(await download.arrayBuffer()), content);
    console.log("PASS: attachment upload, realtime notification and download across replicas");
  }
  assert.equal(unrelatedNotifications, 0);
  const cursor = (await http(right, base + "/messages", { session: agent })).at(-1).sequence;
  const replacement = await startNode();
  assert.equal((await http(replacement, "/readyz")).status, "ready");
  const interrupted = once(reconnected, "connecting", { signal: AbortSignal.timeout(12000) });
  await stopNode(right);
  await interrupted;
  reconnected.disconnect();
  const duringFailover = await http(left, base + "/messages", {
    method: "POST", session: agent, body: { request_key: randomUUID(), body: "Committed after replica exit" },
  });
  let resumed = await connect(replacement, guest);
  const recovered = await http(replacement, base + "/messages?after=" + cursor, { session: guest });
  assert.deepEqual(recovered.map(({ sequence }) => sequence), [duringFailover.sequence]);
  const afterReplacement = nextSync(resumed);
  await http(left, base + "/messages", {
    method: "POST", session: agent, body: { request_key: randomUUID(), body: "Live on the replacement replica" },
  });
  await afterReplacement;
  console.log("PASS: replica exit, standby readiness, missed messages and realtime delivery after replacement");

  if (redisServer) resumed = await testRedisOutage(left, replacement, base, guest, agent, resumed);
  if (process.env.IM_TEST_REDIS_FAILOVER_PORT) {
    await testRedisClusterFailover(left, replacement, base, guest, agent, resumed);
  }
  if (process.env.IM_TEST_NGINX) await testGateway(left, replacement, guest, agent, base);

  const revoked = new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("Logged-out socket remained connected")), 45000);
    resumed.on("disconnected", () => { clearTimeout(timer); resolve(); });
  });
  const otherReplica = process.env.IM_TEST_NGINX ? await startNode() : left;
  await Promise.all([
    (async () => {
      await http(otherReplica, "/v1/session/logout", { method: "POST", session: guest });
      await revoked;
    })(),
    testRequesterRevocation(otherReplica, replacement, platform, { sub: "merchant-member", org: "revoked-shop" }),
  ]);
  console.log("PASS: two IM nodes, Redis delivery, tenant isolation, reconnect catch-up and cross-node logout");
  if (process.env.IM_TEST_CLUSTER_LOAD === "1") {
    await messageLoad(otherReplica, replacement);
  }
} finally {
  for (const client of sockets) client.disconnect();
  for (const child of processes) child.kill();
  await stopRedis();
  platform.close();
}
