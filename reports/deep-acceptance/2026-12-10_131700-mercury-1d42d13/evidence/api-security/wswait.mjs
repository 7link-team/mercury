const [token] = process.argv.slice(2);
const ws = new WebSocket("ws://127.0.0.1:18282/connection/websocket");
const t0 = Date.now();
ws.onopen = () => ws.send(JSON.stringify({ id: 1, connect: { token } }));
ws.onmessage = (ev) => { for (const l of String(ev.data).split("\n").filter(Boolean)) { const m = JSON.parse(l); if (m.id === 1) console.log("connected", !m.error); else if (m.disconnect) console.log("disconnect push", JSON.stringify(m.disconnect)); } };
ws.onclose = (e) => { console.log("closed after", Date.now() - t0, "ms code", e.code, e.reason); process.exit(0); };
setTimeout(() => { console.log("still open after 8s"); process.exit(0); }, 8000);
