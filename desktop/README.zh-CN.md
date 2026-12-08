# 7link-IM 桌面示例

[English](README.md)

桌面示例使用 Electron 加载同一部署地址的客服工作台，复用 Web、H5 和桌面共用的 TypeScript SDK。Windows、macOS 和 Linux 均可在对应的平台执行 `npm run package` 生成桌面包。Windows x64 已通过打包、冒烟测试和真实 Go、MySQL、Redis 环境的文本会话测试。

部署的工作台入口应通过同一个 HTTPS origin 提供 Web 构建产物、`/v1` 和 `/connection`。设置 `IM_DESKTOP_URL` 指向该入口，再启动示例。开发模式默认访问本机 Vite 的 `http://127.0.0.1:5173`，由 Vite 代理 Go API 与 WebSocket。

```powershell
$env:IM_DESKTOP_URL = 'https://support.example.com'
Set-Location desktop
npm ci
npm start
```

桌面窗口开启 Chromium 沙箱和上下文隔离。麦克风由桌面权限提示授权，连接地址取自 `IM_DESKTOP_URL`。真实通话需在租户中启用 RTC，并在系统设置允许麦克风访问。

先在 `web` 下运行 `npm ci`、`npm run build` 和 `npm run build:sdk`，然后在 `web/sdk` 运行 `npm pack`。消费端安装得到的 `.tgz`，在工作台渲染进程使用 SDK。

```typescript
import { SupportClient } from "@sevenlink/support-sdk";

const api = new SupportClient(undefined, window.location.origin);
const session = await api.openGuest("example-shop");
const client = new SupportClient(session.token, window.location.origin);
const conversations = await client.conversations();
```

Web 构建完成后，在 `desktop` 下运行 `npm test`。测试使用本地 HTTP 测试服务启动实际 Electron 窗口，验证键盘登录、弹窗拦截和渲染进程隔离。设置 `IM_TEST_DESKTOP_EXE` 可对打包后的可执行文件运行同一测试。

运行 `npm run test:integration` 可测试真实消息收发及断线补拉。提供 `IM_TEST_BINARY`、`IM_TEST_MYSQL_DSN` 和 `IM_TEST_REDIS_URL`，先对专用测试库执行 `7link-im migrate`。测试在随机租户中启动独立 Go 实例，验证坐席与访客双向收发，主动断开 WebSocket 并检查重连时历史消息只显示一次。

通过相同测试环境运行 `node --test test/voice-browser.cjs` 可复验 Web 通话。设置 `IM_TEST_BROWSER` 为本机 Edge 或 Chromium 可执行文件。测试使用真实 Go 信令、MySQL 和 Redis，以及模拟媒体，覆盖接听、静音、续签、语言切换、挂断和拒接。
