export default {
  worker: {
    name: "nowen-reader-demo",
    entrypoint: "./worker.mjs",
    assets: { runWorkerFirst: ["/api/demo/session"] },
    compatibilityDate: "2026-12-11",
    workersDev: false,
    previewUrls: false,
    triggers: [{ type: "fetch", pattern: "reader.nowen.cn/*", zone: "nowen.cn" }],
  },
};
