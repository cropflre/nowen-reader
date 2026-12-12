import { bindings, defineConfig, exports as workerExports } from "cf/config";
import * as entrypoint from "./src/worker.ts" with { type: "cf-worker" };

export default defineConfig(({ mode }) => ({
  worker: {
    name: mode === "showcase" ? "nowen-reader-demo" : "nowen-reader-cloud",
    compatibilityDate: "2026-12-11",
    entrypoint,
    workersDev: mode !== "showcase",
    previewUrls: false,
    assets: { runWorkerFirst: ["/api", "/api/*"] },
    // The public deploy button cannot prompt for secrets. A new Worker stays locked
    // until its owner adds ADMIN_PASSWORD in the Cloudflare dashboard.
    env: mode === "showcase" ? { DEMO_MODE: bindings.text("public") }
      : mode === "development" ? { ADMIN_PASSWORD: bindings.secret() } : {},
    exports: { Library: workerExports.durableObject({ storage: "sqlite" }) },
  },
}));
