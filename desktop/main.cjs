const { app, BrowserWindow, dialog, session } = require("electron");

function configuredURL() {
  const url = new URL(process.env.IM_DESKTOP_URL || "http://127.0.0.1:5173");
  const local = ["127.0.0.1", "localhost", "[::1]"].includes(url.hostname);
  if ((url.protocol !== "https:" && !(local && url.protocol === "http:")) || url.username || url.password) {
    throw new Error("IM_DESKTOP_URL must use HTTPS or a loopback development address");
  }
  return url;
}

function openWorkbench(url) {
  const profile = session.fromPartition("sevenlink-support");
  const trusted = (value) => URL.canParse(value) && new URL(value).origin === url.origin;
  const hasMicrophone = (permission, types) => permission === "media" && types?.length === 1 && types[0] === "audio";
  let microphoneApproved = false;
  let microphonePrompt;
  profile.setPermissionCheckHandler((_contents, permission, origin, details) =>
    microphoneApproved && trusted(origin) && permission === "media" && details.mediaType === "audio");
  profile.setPermissionRequestHandler((contents, permission, callback, details) => {
    if (!details.isMainFrame || !trusted(details.requestingUrl) || !hasMicrophone(permission, details.mediaTypes)) {
      callback(false);
      return;
    }
    if (microphoneApproved) { callback(true); return; }
    const owner = BrowserWindow.fromWebContents(contents);
    if (!owner) { callback(false); return; }
    microphonePrompt ??= dialog.showMessageBox(owner, {
      message: "Allow microphone access for support calls?",
      detail: url.origin,
      buttons: ["Allow", "Deny"],
      cancelId: 1,
      defaultId: 1
    }).then(({ response }) => microphoneApproved = response === 0).catch(() => false).finally(() => {
      microphonePrompt = undefined;
    });
    void microphonePrompt.then(callback);
  });

  const workbench = new BrowserWindow({
    width: 1280,
    height: 840,
    minWidth: 360,
    minHeight: 480,
    title: "7link-IM",
    show: process.env.IM_DESKTOP_HEADLESS !== "1",
    webPreferences: {
      session: profile,
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false
    }
  });
  const restrictNavigation = (event, destination) => {
    if (!trusted(destination)) event.preventDefault();
  };
  workbench.webContents.on("will-navigate", restrictNavigation);
  workbench.webContents.on("will-redirect", restrictNavigation);
  workbench.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
  void workbench.loadURL(url.href).catch((error) => {
    if (!workbench.isDestroyed()) dialog.showErrorBox("7link-IM", `Could not load ${url.origin}.\n${error.message}`);
  });
}

app.whenReady().then(() => {
  const url = configuredURL();
  openWorkbench(url);
  app.on("activate", () => {
    if (!BrowserWindow.getAllWindows().length) openWorkbench(url);
  });
}).catch((error) => {
  dialog.showErrorBox("7link-IM", error.message);
  app.exit(1);
});

app.on("window-all-closed", () => {
  if (process.platform !== "darwin") app.quit();
});
