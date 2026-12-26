// Page wiring: what the user sees and clicks.
import { formatDuration, formatSize, isSupported, songCount } from "./lib.js";
import { grant, keyState, listSongs, loadKey, pickKey, removeSong, writeToKey } from "./key.js";

const $ = (id) => document.getElementById(id);

const MSG = {
  copyFailed: "La copie a échoué. Vérifiez que la clé est bien branchée.",
  refused: "Chrome ne permet pas d'utiliser cet emplacement. Créez un dossier « Musique » sur la clé et choisissez-le.",
  keyLost: "Impossible de lire la clé. Vérifiez qu'elle est bien branchée.",
  denied: "Pour continuer, cliquez sur « Autoriser l'accès à ma clé », puis acceptez dans la fenêtre de Chrome.",
  network: "Pas de connexion. Vérifiez Internet et réessayez.",
  server: "Le serveur n'a pas répondu. Réessayez dans un instant.",
  searching: "Recherche en cours…",
  noResult: "Aucun résultat. Essayez avec d'autres mots.",
  preparing: "Préparation… (cela peut prendre une minute)",
  copying: "Copie sur la clé…",
  done: "✔ Sur la clé",
};

let key = null;

function show(section) {
  for (const id of ["unsupported", "pick", "permission", "app"]) $(id).hidden = id !== section;
}

function showKeyError(message) {
  $("key-error").textContent = message;
  $("key-error").hidden = !message;
}

// Expired is thrown once the page is reloading to go through the login again.
class Expired extends Error {}

// api calls the server. The auth proxy answers an expired session with a
// redirect to the identity provider (or 401/403): reload to log in again.
async function api(path, options = {}) {
  let res;
  try {
    res = await fetch(path, {
      credentials: "same-origin",
      redirect: "manual",
      ...options,
      headers: { Accept: "application/json", ...options.headers },
    });
  } catch (err) {
    if (err.name === "AbortError") throw err;
    throw new Error(MSG.network);
  }
  if (res.type === "opaqueredirect" || res.status === 401 || res.status === 403) {
    location.reload();
    throw new Expired();
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || (res.status >= 500 ? MSG.server : MSG.network));
  }
  return res;
}

// read consumes a response body; a cut connection becomes a French message.
async function read(promise) {
  try {
    return await promise;
  } catch {
    throw new Error(MSG.network);
  }
}

async function refresh() {
  const state = await keyState(key);
  if (state === "none") return show("pick");
  if (state === "needs-permission") return show("permission");
  show("app");
  await renderSongs();
}

async function safeRefresh() {
  try {
    await refresh();
  } catch {
    show("pick");
    showKeyError(MSG.keyLost);
  }
}

async function choose() {
  showKeyError("");
  try {
    key = await pickKey();
  } catch (err) {
    if (err.name !== "AbortError") showKeyError(MSG.refused);
    return;
  }
  await safeRefresh();
}

// ensureAccess makes sure the key may be written; it must run inside a click.
async function ensureAccess() {
  try {
    if ((await keyState(key)) === "ready" || (await grant(key))) return true;
  } catch {
    // The handle is no longer usable (key unplugged, permission prompt refused).
  }
  await safeRefresh();
  showKeyError(MSG.denied);
  return false;
}

async function renderSongs() {
  let songs;
  try {
    songs = await listSongs(key);
  } catch {
    showKeyError(MSG.keyLost);
    return;
  }
  const total = songs.reduce((sum, s) => sum + s.size, 0);
  $("songs-title").textContent = `Sur ma clé (${songCount(songs.length)}, ${formatSize(total)})`;
  $("songs-empty").hidden = songs.length > 0;
  const list = $("songs");
  list.replaceChildren();
  for (const song of songs) {
    const item = $("song-template").content.cloneNode(true);
    item.querySelector(".song-name").textContent = song.name.replace(/\.mp3$/i, "");
    item.querySelector(".remove").addEventListener("click", () => confirmRemove(song.name));
    list.append(item);
  }
}

function confirmRemove(name) {
  const dialog = $("confirm");
  $("confirm-text").textContent = `Retirer « ${name.replace(/\.mp3$/i, "")} » de la clé ?`;
  dialog.returnValue = "";
  dialog.addEventListener(
    "close",
    async () => {
      if (dialog.returnValue !== "yes") return;
      showKeyError("");
      if (!(await ensureAccess())) return;
      try {
        await removeSong(key, name);
      } catch {
        showKeyError(MSG.keyLost);
      }
      await renderSongs();
    },
    { once: true },
  );
  dialog.showModal();
}

function setStatus(el, text, kind = "") {
  el.textContent = text;
  el.className = `result-status ${kind}`;
}

async function addToKey(video, button, status) {
  // Disable at once: a double click must not start a second copy.
  if (button.disabled) return;
  button.disabled = true;
  showKeyError("");
  try {
    // Ask for access while the click is still fresh: the browser requires it.
    if (!(await ensureAccess())) {
      setStatus(status, "");
      return;
    }
    setStatus(status, MSG.preparing);
    const res = await api("/api/audio", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id: video.id }),
    });
    const name = decodeURIComponent(res.headers.get("X-File-Name") || `${video.id}.mp3`);
    const blob = await read(res.blob());
    setStatus(status, MSG.copying);
    try {
      await writeToKey(key, name, blob);
    } catch {
      throw new Error(MSG.copyFailed);
    }
    setStatus(status, MSG.done, "ok");
    button.hidden = true;
    await renderSongs();
  } catch (err) {
    if (err instanceof Expired) return;
    setStatus(status, err.message || MSG.server, "error");
  } finally {
    button.disabled = false;
  }
}

function renderResults(videos) {
  const list = $("results");
  list.replaceChildren();
  for (const video of videos) {
    const item = $("result-template").content.cloneNode(true);
    const img = item.querySelector("img");
    if (video.thumbnail) img.src = video.thumbnail;
    else img.remove();
    item.querySelector(".result-title").textContent = video.title;
    item.querySelector(".result-meta").textContent = `${video.channel} · ${formatDuration(video.duration)}`;
    const button = item.querySelector(".add");
    const status = item.querySelector(".result-status");
    button.addEventListener("click", () => addToKey(video, button, status));
    list.append(item);
  }
}

// Only the latest search may fill the list.
let searching = null;

async function search(event) {
  event.preventDefault();
  const q = $("q").value.trim();
  if (!q) return;
  searching?.abort();
  const current = new AbortController();
  searching = current;
  const status = $("search-status");
  status.textContent = MSG.searching;
  $("results").replaceChildren();
  try {
    const res = await api(`/api/search?q=${encodeURIComponent(q)}`, { signal: current.signal });
    const videos = await read(res.json());
    if (searching !== current) return;
    status.textContent = videos.length ? "" : MSG.noResult;
    renderResults(videos);
  } catch (err) {
    if (err.name === "AbortError" || err instanceof Expired || searching !== current) return;
    status.textContent = err.message || MSG.server;
  }
}

async function init() {
  if (!isSupported(window)) return show("unsupported");
  $("pick-button").addEventListener("click", choose);
  $("repick-button").addEventListener("click", choose);
  $("change-button").addEventListener("click", choose);
  $("grant-button").addEventListener("click", async () => {
    showKeyError("");
    if (await ensureAccess()) {
      showKeyError("");
      await safeRefresh();
    }
  });
  $("search-form").addEventListener("submit", search);
  try {
    key = await loadKey();
  } catch {
    key = null;
  }
  await safeRefresh();
}

init();
