import { test } from "node:test";
import assert from "node:assert/strict";
import { uniqueName, formatDuration, formatSize, songCount, isSupported } from "./lib.js";

test("uniqueName keeps a free name", () => {
  assert.equal(uniqueName(new Set(["b.mp3"]), "A.mp3"), "A.mp3");
});

test("uniqueName avoids collisions case-insensitively", () => {
  assert.equal(uniqueName(new Set(["a.mp3"]), "A.mp3"), "A (2).mp3");
  assert.equal(uniqueName(new Set(["a.mp3", "a (2).mp3"]), "A.mp3"), "A (3).mp3");
});

test("formatDuration", () => {
  assert.equal(formatDuration(187), "3 min 07");
  assert.equal(formatDuration(45), "45 s");
  assert.equal(formatDuration(600), "10 min 00");
});

test("formatSize and songCount", () => {
  assert.equal(formatSize(0), "0 Mo");
  assert.equal(formatSize(4_496_624), "4,5 Mo");
  assert.equal(formatSize(54_000_000), "54 Mo");
  assert.equal(songCount(1), "1 chanson");
  assert.equal(songCount(12), "12 chansons");
});

test("isSupported", () => {
  assert.equal(isSupported({}), false);
  assert.equal(isSupported({ showDirectoryPicker() {} }), true);
});
