// Pure helpers, kept free of DOM and browser APIs so they can be tested with node.

// uniqueName returns name, or "name (2).mp3", "name (3).mp3"… so that it does
// not collide (case-insensitively) with any of the existing names.
export function uniqueName(existing, name) {
  const taken = new Set([...existing].map((n) => n.toLowerCase()));
  if (!taken.has(name.toLowerCase())) return name;
  const dot = name.lastIndexOf(".");
  const base = dot > 0 ? name.slice(0, dot) : name;
  const ext = dot > 0 ? name.slice(dot) : "";
  for (let i = 2; ; i++) {
    const candidate = `${base} (${i})${ext}`;
    if (!taken.has(candidate.toLowerCase())) return candidate;
  }
}

// formatDuration renders seconds the way people say it: "3 min 07", "45 s".
export function formatDuration(seconds) {
  const s = Math.max(0, Math.round(seconds));
  if (s < 60) return `${s} s`;
  return `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, "0")}`;
}

// formatSize renders a byte count in megabytes, as shown on the key summary.
export function formatSize(bytes) {
  const mb = bytes / 1e6;
  if (mb === 0) return "0 Mo";
  if (mb < 10) return `${mb.toFixed(1).replace(".", ",")} Mo`;
  return `${Math.round(mb)} Mo`;
}

// songCount renders "1 chanson", "12 chansons".
export function songCount(n) {
  return n <= 1 ? `${n} chanson` : `${n} chansons`;
}

// isSupported tells whether the browser can write to a folder (Chrome, Edge).
export function isSupported(win) {
  return typeof win.showDirectoryPicker === "function";
}
