import { test } from "node:test";
import assert from "node:assert/strict";
import { keyState, listSongs, writeToKey, removeSong } from "./key.js";

// fakeDir mimics a FileSystemDirectoryHandle. files maps names to string
// contents; dirs lists sub-folder names.
function fakeDir(files = {}, { dirs = [], permission = "granted", failWrite = false } = {}) {
  const store = new Map(Object.entries(files));
  return {
    async queryPermission() {
      return permission;
    },
    async *entries() {
      for (const name of dirs) yield [name, { kind: "directory" }];
      for (const [name, data] of store) {
        yield [name, { kind: "file", getFile: async () => ({ size: data.length }) }];
      }
    },
    async getFileHandle(name, { create } = {}) {
      if (!store.has(name)) {
        if (!create) throw new Error("NotFoundError");
        store.set(name, "");
      }
      return {
        async createWritable() {
          let buf = "";
          return {
            async write(data) {
              if (failWrite) throw new Error("NoModificationAllowedError");
              buf += data;
            },
            async close() {
              store.set(name, buf);
            },
            async abort() {},
          };
        },
      };
    },
    async removeEntry(name) {
      if (!store.delete(name)) throw new Error("NotFoundError");
    },
  };
}

test("keyState", async () => {
  assert.equal(await keyState(null), "none");
  assert.equal(await keyState(fakeDir({}, { permission: "prompt" })), "needs-permission");
  assert.equal(await keyState(fakeDir()), "ready");
});

test("listSongs keeps only root mp3 files, sorted", async () => {
  const dir = fakeDir({ "b.mp3": "xx", "x.txt": "y", "A.MP3": "z" }, { dirs: ["Musique"] });
  assert.deepEqual(await listSongs(dir), [
    { name: "A.MP3", size: 1 },
    { name: "b.mp3", size: 2 },
  ]);
});

test("writeToKey never overwrites", async () => {
  const dir = fakeDir({ "Song.mp3": "old" });
  assert.equal(await writeToKey(dir, "Song.mp3", "new"), "Song (2).mp3");
  assert.deepEqual(await listSongs(dir), [
    { name: "Song (2).mp3", size: 3 },
    { name: "Song.mp3", size: 3 },
  ]);
});

test("writeToKey leaves nothing behind on failure", async () => {
  const dir = fakeDir({}, { failWrite: true });
  await assert.rejects(writeToKey(dir, "Song.mp3", "data"));
  assert.deepEqual(await listSongs(dir), []);
});

test("removeSong", async () => {
  const dir = fakeDir({ "a.mp3": "x" });
  await removeSong(dir, "a.mp3");
  assert.deepEqual(await listSongs(dir), []);
});

test("concurrent writes of the same name get distinct names", async () => {
  const dir = fakeDir();
  const names = await Promise.all([writeToKey(dir, "Song.mp3", "a"), writeToKey(dir, "Song.mp3", "b")]);
  assert.deepEqual(names.sort(), ["Song (2).mp3", "Song.mp3"]);
  assert.equal((await listSongs(dir)).length, 2);
});
