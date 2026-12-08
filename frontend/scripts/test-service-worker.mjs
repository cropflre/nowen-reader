import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";

const source = fs.readFileSync(new URL("../public/sw.js", import.meta.url), "utf8");
const listeners = new Map();
const deletedCaches = [];

const cacheNames = [
  "nowen-reader-_reader-v3",
  "nowen-reader-_reader-v4",
  "nowen-static-_reader-v4",
  "nowen-static-_reader-v5",
  "nowen-images-_reader-v6",
  "nowen-api-_reader-v3",
  "nowen-reader-root-v4",
  "another-application-cache",
];

const sandbox = {
  URL,
  console,
  self: {
    registration: { scope: "https://example.com/reader/" },
    clients: { claim() {} },
    skipWaiting() {},
    addEventListener(type, listener) {
      listeners.set(type, listener);
    },
  },
  caches: {
    async keys() {
      return cacheNames;
    },
    async delete(name) {
      deletedCaches.push(name);
      return true;
    },
    async open() {
      return {
        async addAll() {},
        async keys() {
          return [];
        },
        async delete() {
          return true;
        },
      };
    },
    async match() {
      return undefined;
    },
  },
  fetch: async () => {
    throw new Error("network not expected in cache isolation tests");
  },
};

vm.runInNewContext(source, sandbox, { filename: "sw.js" });

let activation;
listeners.get("activate")({
  waitUntil(promise) {
    activation = promise;
  },
});
await activation;

assert.deepEqual(deletedCaches, ["nowen-reader-_reader-v3", "nowen-static-_reader-v4"]);

deletedCaches.length = 0;
let clearing;
listeners.get("message")({
  data: { type: "CLEAR_CACHE" },
  waitUntil(promise) {
    clearing = promise;
  },
});
await clearing;

assert.deepEqual(
  deletedCaches.sort(),
  [
    "nowen-api-_reader-v3",
    "nowen-images-_reader-v6",
    "nowen-reader-_reader-v4",
    "nowen-static-_reader-v5",
  ],
);
assert.ok(!deletedCaches.includes("nowen-reader-root-v4"));
assert.ok(!deletedCaches.includes("another-application-cache"));

// Audiobook manifest/audio endpoints must not be intercepted by the 7-day text chapter cache.
const fetchListener = listeners.get("fetch");
for (const url of [
  "https://example.com/reader/api/comics/book1/chapter/0/audiobook/manifest?source=auto",
  "https://example.com/reader/api/comics/book1/chapter/0/audiobook/audio/0?k=abc",
]) {
  let responded = false;
  fetchListener({
    request: { method: "GET", url, headers: { get: () => "" } },
    respondWith() {
      responded = true;
    },
  });
  assert.equal(responded, false, `SW must not intercept ${url}`);
}

let chapterResponded = false;
fetchListener({
  request: { method: "GET", url: "https://example.com/reader/api/comics/book1/chapter/0", headers: { get: () => "" } },
  respondWith(promise) {
    chapterResponded = true;
    promise.catch(() => undefined);
  },
});
assert.equal(chapterResponded, true, "SW should still cache novel chapter text requests");

console.log("Service Worker cache isolation tests passed.");
