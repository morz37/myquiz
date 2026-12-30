const { app, BrowserWindow, Tray, Menu, ipcMain, screen, session, nativeImage, dialog, shell } = require("electron");
const { spawn } = require("node:child_process");
const https = require("node:https");
const path = require("node:path");
const net = require("node:net");
const fs = require("node:fs");

const TRAY_ICON =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAYAAAAf8/9hAAAAI0lEQVR42mNgAIIXLif+k4MZKNEMN2TUgFEDRg2gkgGUZmcAmy3nUyMBPHcAAAAASUVORK5CYII=";

let apiProcess = null;
let apiPort = 0;
let mainWindow = null;
let boardWindow = null;
let tray = null;
let quitting = false;

function baseURL() {
  return `https://127.0.0.1:${apiPort}`;
}

// isLoopbackAppUrl reports whether a URL is exactly this app's loopback origin.
// A string prefix test would also match "127.0.0.1.evil.com" or
// "127.0.0.1@evil.com", so parse and compare host and port precisely.
function isLoopbackAppUrl(raw) {
  try {
    const u = new URL(raw);
    return u.protocol === "https:" && u.hostname === "127.0.0.1" && u.port === String(apiPort);
  } catch {
    return false;
  }
}

function resolveBinary() {
  const name = "myquiz-api";
  const candidates = [
    path.join(process.resourcesPath || "", name),
    path.join(__dirname, "resources", name),
    path.join(__dirname, "..", "api", name),
  ];
  for (const c of candidates) {
    try {
      if (c && fs.existsSync(c)) return c;
    } catch {
      /* ignore */
    }
  }
  return candidates[1];
}

function findFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}

function pingHealth(port) {
  return new Promise((resolve) => {
    const req = https.get(
      { host: "127.0.0.1", port, path: "/healthz", rejectUnauthorized: false, timeout: 2000 },
      (res) => {
        res.resume();
        resolve(res.statusCode === 200);
      },
    );
    req.on("error", () => resolve(false));
    req.on("timeout", () => {
      req.destroy();
      resolve(false);
    });
  });
}

async function waitForHealth(port, timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await pingHealth(port)) return true;
    await new Promise((r) => setTimeout(r, 200));
  }
  return false;
}

async function startApi() {
  apiPort = await findFreePort();
  const bin = resolveBinary();
  if (!fs.existsSync(bin)) {
    throw new Error(`API binary not found at ${bin}. Run "make desktop-bin" first.`);
  }

  const env = {
    ...process.env,
    PORT: String(apiPort),
    // Reachable from players' phones on the same network.
    BIND_ADDR: "0.0.0.0",
    APP_ENV: "production",
    MYQUIZ_DATA_DIR: app.getPath("userData"),
    // Serve HTTPS with the generated local CA so player cameras work.
    MYQUIZ_HTTPS: "1",
    SECURE_COOKIES: "1",
  };

  apiProcess = spawn(bin, [], { env, stdio: ["ignore", "pipe", "pipe"] });
  apiProcess.stdout.on("data", (d) => process.stdout.write(`[api] ${d}`));
  apiProcess.stderr.on("data", (d) => process.stderr.write(`[api] ${d}`));
  apiProcess.on("exit", (code) => {
    if (!quitting) {
      dialog.showErrorBox("myquiz", `Локальный сервер неожиданно завершился (код ${code}).`);
      quitting = true;
      app.quit();
    }
  });

  if (!(await waitForHealth(apiPort))) {
    throw new Error("Локальный сервер не запустился вовремя.");
  }
}

function createMainWindow() {
  mainWindow = new BrowserWindow({
    width: 1280,
    height: 860,
    minWidth: 960,
    minHeight: 640,
    title: "myquiz",
    backgroundColor: "#0b0b12",
    webPreferences: {
      preload: path.join(__dirname, "preload.js"),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });
  mainWindow.loadURL(`${baseURL()}/`);
  mainWindow.on("closed", () => {
    mainWindow = null;
  });
}

function boardTargetDisplay(displayId) {
  const displays = screen.getAllDisplays();
  if (typeof displayId === "number") {
    const found = displays.find((d) => d.id === displayId);
    if (found) return found;
  }
  // Prefer a secondary display: HDMI, projector or an AirPlay target the user
  // extended the desktop onto.
  const primary = screen.getPrimaryDisplay();
  return displays.find((d) => d.id !== primary.id) || primary;
}

function createBoardWindow(opts = {}) {
  const code = opts.code || "";
  const target = boardTargetDisplay(opts.displayId);
  const url = `${baseURL()}/rooms/${code}/screen`;

  if (boardWindow && !boardWindow.isDestroyed()) {
    boardWindow.loadURL(url);
    boardWindow.setBounds(target.bounds);
    boardWindow.setFullScreen(true);
    boardWindow.focus();
    return;
  }

  boardWindow = new BrowserWindow({
    width: 1280,
    height: 720,
    title: "myquiz · экран",
    backgroundColor: "#000000",
    webPreferences: {
      preload: path.join(__dirname, "preload.js"),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });
  boardWindow.loadURL(url);
  boardWindow.setBounds(target.bounds);
  boardWindow.setFullScreen(true);
  boardWindow.on("closed", () => {
    boardWindow = null;
  });
}

function buildTray() {
  try {
    tray = new Tray(nativeImage.createFromDataURL(TRAY_ICON));
  } catch {
    return;
  }
  tray.setToolTip("myquiz");
  tray.setContextMenu(
    Menu.buildFromTemplate([
      {
        label: "Открыть myquiz",
        click: () => {
          if (mainWindow) mainWindow.show();
          else createMainWindow();
        },
      },
      { label: "Открыть папку с данными", click: () => shell.openPath(app.getPath("userData")) },
      { label: "Настройки: Общий доступ", click: () => openSettings("sharing") },
      { type: "separator" },
      {
        label: "Выйти",
        click: () => {
          quitting = true;
          app.quit();
        },
      },
    ]),
  );
  tray.on("click", () => {
    if (mainWindow) mainWindow.show();
  });
}

function openSettings(pane) {
  const target =
    pane === "sharing"
      ? "x-apple.systempreferences:com.apple.Sharing-Settings.extension"
      : "x-apple.systempreferences:";
  return shell.openExternal(target);
}

function registerIpc() {
  ipcMain.handle("myquiz:server", () => ({ port: apiPort, dataDir: app.getPath("userData") }));

  ipcMain.handle("myquiz:list-displays", () => {
    const primaryId = screen.getPrimaryDisplay().id;
    return screen.getAllDisplays().map((d, i) => ({
      id: d.id,
      index: i + 1,
      label: d.label || `Дисплей ${i + 1}`,
      primary: d.id === primaryId,
      bounds: d.bounds,
    }));
  });

  ipcMain.handle("myquiz:open-board", (_e, opts) => {
    createBoardWindow(opts || {});
  });

  ipcMain.handle("myquiz:close-board", () => {
    if (boardWindow && !boardWindow.isDestroyed()) boardWindow.close();
  });

  ipcMain.handle("myquiz:open-settings", (_e, pane) => openSettings(pane));
}

// Accept the app's own self-signed certificate for the loopback origin only.
app.on("certificate-error", (event, _wc, url, _error, _cert, callback) => {
  if (isLoopbackAppUrl(url)) {
    event.preventDefault();
    callback(true);
  } else {
    callback(false);
  }
});

app.whenReady().then(async () => {
  // Trust the app's own self-signed certificate for the loopback server across
  // ALL requests — page loads, fetch/XHR and especially WebSocket handshakes.
  // `certificate-error` (above) only covers some navigations; a WebSocket to
  // wss://127.0.0.1 otherwise fails, which silently drops the host's live game
  // updates (players never appear). callback(0) accepts, callback(-3) defers to
  // Chromium's default verification for everything that is not our loopback host.
  session.defaultSession.setCertificateVerifyProc((request, callback) => {
    if (request.hostname === "127.0.0.1") {
      callback(0);
    } else {
      callback(-3);
    }
  });

  // Allow camera access (player selfies) for the local origin only.
  session.defaultSession.setPermissionRequestHandler((_wc, permission, cb, details) => {
    cb(permission === "media" && isLoopbackAppUrl(details?.requestingUrl || ""));
  });

  registerIpc();

  try {
    await startApi();
  } catch (err) {
    dialog.showErrorBox("myquiz", String(err?.message || err));
    quitting = true;
    app.quit();
    return;
  }

  buildTray();
  createMainWindow();

  app.on("activate", () => {
    if (!mainWindow) createMainWindow();
  });
});

app.on("window-all-closed", () => {
  quitting = true;
  app.quit();
});

app.on("before-quit", () => {
  quitting = true;
  if (apiProcess && !apiProcess.killed) apiProcess.kill();
});
