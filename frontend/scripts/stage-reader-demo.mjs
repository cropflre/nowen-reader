import { copyFile, cp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import demoConfig from "../reader-demo/cloudflare.config.ts";

const root = new URL("../../", import.meta.url);
const out = new URL("dist/reader-demo/", root);
const catalog = JSON.parse(await readFile(new URL("../src/shelf-preview/catalog.json", import.meta.url), "utf8"));

await mkdir(new URL("covers/", out), { recursive: true });
await Promise.all(catalog.map(({ id }) =>
  copyFile(new URL(`.cache/reader-demo/covers/${id}.webp`, root), new URL(`covers/${id}.webp`, out)),
));
await cp(new URL("../public/shelf-preview/", import.meta.url), new URL("shelf-preview/", out), { recursive: true });
await copyFile(new URL("../public/icons/icon-192.png", import.meta.url), new URL("favicon.png", out));
await writeFile(new URL("_headers", out), `/*
  X-Robots-Tag: noindex
  X-Content-Type-Options: nosniff
/assets/*
  Cache-Control: public, max-age=31536000, immutable
/covers/*
  Cache-Control: public, max-age=86400
`);
await writeFile(new URL("robots.txt", out), "User-agent: *\nDisallow: /\n");


// Build Output for cf deploy --prebuilt. The Vite assets and session Worker use the same version.
const buildOutput = new URL("../reader-demo/.cloudflare/output/v1/", import.meta.url);
const workerOutput = new URL("workers/default/", buildOutput);
const bundle = new URL("bundle/", workerOutput);
const assetOutput = new URL("assets/", workerOutput);
const { entrypoint, ...worker } = demoConfig.worker;
const { version } = JSON.parse(await readFile(new URL("../package.json", import.meta.url), "utf8"));
await rm(buildOutput, { recursive: true, force: true });
await mkdir(bundle, { recursive: true });
await Promise.all([
  cp(out, assetOutput, { recursive: true }),
  copyFile(new URL(entrypoint, new URL("../reader-demo/", import.meta.url)), new URL("worker.mjs", bundle)),
  writeFile(new URL("config.json", buildOutput), JSON.stringify({
    producer: { name: "nowen-reader-demo", version },
    buildContext: { isPreview: false },
  })),
  writeFile(new URL("worker.config.json", workerOutput), JSON.stringify({
    ...worker,
    manifest: { type: "partial", mainModule: "worker.mjs", modules: {} },
  })),
]);
