const [token, other] = process.argv.slice(2);
const ws = new WebSocket("ws://127.0.0.1:18282/connection/websocket");
const out = [];
ws.onopen = () => ws.send(JSON.stringify({ id: 1, connect: { token, name: "audit" } }));
ws.onmessage = (ev) => {
  for (const line of String(ev.data).split("\n").filter(Boolean)) {
    const msg = JSON.parse(line);
    if (msg.id === 1) {
      const subs = Object.keys(msg.connect?.subs ?? {});
      console.log("connect:", msg.error ? JSON.stringify(msg.error) : "ok subs=" + JSON.stringify(subs));
      if (msg.error) { ws.close(); return; }
      const tenant = subs[0].split(":")[1];
      ws.send(JSON.stringify({ id: 2, subscribe: { channel: "queue:" + tenant } }) + "\n" +
        JSON.stringify({ id: 3, subscribe: { channel: "user:" + tenant + ":" + other } }) + "\n" +
        JSON.stringify({ id: 4, rpc: { method: "x", data: {} } }) + "\n" +
        JSON.stringify({ id: 5, publish: { channel: subs[0], data: { type: "sync" } } }) + "\n" +
        JSON.stringify({ id: 6, presence: { channel: subs[0] } }) + "\n" +
        JSON.stringify({ id: 7, history: { channel: subs[0], limit: 10 } }));
    } else if (msg.id) {
      console.log("reply", msg.id, msg.error ? JSON.stringify(msg.error) : JSON.stringify(msg).slice(0, 150));
      if (msg.id === 7) ws.close();
    }
  }
};
ws.onclose = (e) => { console.log("closed", e.code, e.reason); };
setTimeout(() => { ws.close(); process.exit(0); }, 4000);
