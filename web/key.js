// Access to the USB key through the File System Access API (Chrome, Edge).
import { uniqueName } from "./lib.js";

const DB = "usb-tunes";
const STORE = "handles";
const KEY = "key";
const MODE = { mode: "readwrite" };

function db() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

// idb runs one request and resolves once its transaction has completed.
async function idb(mode, fn) {
  const conn = await db();
  try {
    return await new Promise((resolve, reject) => {
      const tx = conn.transaction(STORE, mode);
      const req = fn(tx.objectStore(STORE));
      tx.oncomplete = () => resolve(req.result);
      tx.onerror = tx.onabort = () => reject(tx.error ?? req.error);
    });
  } finally {
    conn.close();
  }
}

// loadKey returns the folder handle chosen on a previous visit, or null.
export async function loadKey() {
  try {
    return (await idb("readonly", (s) => s.get(KEY))) ?? null;
  } catch {
    return null;
  }
}

// pickKey asks the user to choose the key and remembers it.
export async function pickKey() {
  const handle = await window.showDirectoryPicker({ ...MODE, id: "usb-tunes" });
  await idb("readwrite", (s) => s.put(handle, KEY));
  return handle;
}

// keyState tells what the page must ask before using the key.
export async function keyState(handle) {
  if (!handle) return "none";
  return (await handle.queryPermission(MODE)) === "granted" ? "ready" : "needs-permission";
}

// grant asks the browser for access again; it must run inside a click.
export async function grant(handle) {
  return (await handle.requestPermission(MODE)) === "granted";
}

// listSongs returns the MP3 files at the root of the key, sorted by name.
export async function listSongs(handle) {
  const songs = [];
  for await (const [name, entry] of handle.entries()) {
    if (entry.kind !== "file" || !/\.mp3$/i.test(name)) continue;
    const file = await entry.getFile();
    songs.push({ name, size: file.size });
  }
  return songs.sort((a, b) => a.name.localeCompare(b.name, "fr", { sensitivity: "base" }));
}

// Writes run one after the other, so two songs with the same name never pick
// the same free name.
let writes = Promise.resolve();

// writeToKey copies blob onto the key under a free name and returns that name.
// On failure, it leaves no partial file behind.
export function writeToKey(handle, name, blob) {
  const run = writes.then(() => write(handle, name, blob));
  writes = run.catch(() => {});
  return run;
}

async function write(handle, name, blob) {
  const existing = new Set((await listSongs(handle)).map((s) => s.name));
  const finalName = uniqueName(existing, name);
  const file = await handle.getFileHandle(finalName, { create: true });
  let writable;
  try {
    writable = await file.createWritable();
    await writable.write(blob);
    await writable.close();
  } catch (err) {
    await writable?.abort().catch(() => {});
    await handle.removeEntry(finalName).catch(() => {});
    throw err;
  }
  return finalName;
}

// removeSong deletes one file from the key.
export async function removeSong(handle, name) {
  await handle.removeEntry(name);
}
