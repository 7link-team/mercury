# Desktop demo and TypeScript SDK

[简体中文](README.zh-CN.md)

The Electron demo loads the deployed Web workbench. Package on the target platform with `npm run package`. The Windows x64 build has passed packaging and local message and reconnect tests against Go, MySQL, and Redis.

Serve the built Web files, `/v1`, and `/connection` on the same HTTPS origin. Set `IM_DESKTOP_URL` to that origin. In development, Electron defaults to `http://127.0.0.1:5173` and Vite proxies HTTP and WebSocket traffic.

~~~powershell
$env:IM_DESKTOP_URL = 'https://support.example.com'
Set-Location desktop
npm ci
npm start
~~~

The window uses Chromium sandboxing and context isolation. For voice calls, enable RTC for the tenant and grant microphone access.

To package the SDK, run `npm ci`, `npm run build`, and `npm run build:sdk` under `web`, then run `npm pack` under `web/sdk`. Install the resulting tarball in your renderer application.

~~~typescript
import { SupportClient } from "@sevenlink/support-sdk";

const api = new SupportClient(undefined, window.location.origin);
const session = await api.openGuest("example-shop");
const client = new SupportClient(session.token, window.location.origin);
const conversations = await client.conversations();
~~~

After building Web, run `npm test` under `desktop` to verify keyboard sign-in, popup blocking, and renderer isolation. Set `IM_TEST_DESKTOP_EXE` to exercise a packaged executable.

For full message and reconnect tests, migrate a dedicated MySQL test database, set `IM_TEST_BINARY`, `IM_TEST_MYSQL_DSN`, and `IM_TEST_REDIS_URL`, then run `npm run test:integration` under `desktop`. Set `IM_TEST_BROWSER` to Edge or Chromium and run `node --test test/voice-browser.cjs` to verify call signaling and simulated media.
