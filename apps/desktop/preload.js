const { contextBridge, ipcRenderer } = require("electron");

// Minimal, explicit bridge. The renderer stays a normal web app and only uses
// these helpers when running inside the desktop shell.
contextBridge.exposeInMainWorld("myquiz", {
  server: () => ipcRenderer.invoke("myquiz:server"),
  listDisplays: () => ipcRenderer.invoke("myquiz:list-displays"),
  openBoard: (opts) => ipcRenderer.invoke("myquiz:open-board", opts ?? {}),
  closeBoard: () => ipcRenderer.invoke("myquiz:close-board"),
  openSettings: (pane) => ipcRenderer.invoke("myquiz:open-settings", pane),
});
