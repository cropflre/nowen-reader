import { bindings, defineConfig, exports as workerExports } from "cf/config";
import * as entrypoint from "./src/worker.ts" with { type: "cf-worker" };

export default defineConfig(({ mode }) => ({
  worker: {
    name: "nowen-reader-cloud",
    compatibilityDate: "2026-12-11",
    entrypoint,
    workersDev: true,
    previewUrls: false,
    assets: { runWorkerFirst: ["/api", "/api/*"] },
    // The public deploy button cannot prompt for secrets. A new Worker stays locked
    // until its owner adds ADMIN_PASSWORD in the Cloudflare dashboard.
    env: mode === "development" ? { ADMIN_PASSWORD: bindings.secret() } : {},
    exports: { Library: workerExports.durableObject({ storage: "sqlite" }) },
  },
}));
