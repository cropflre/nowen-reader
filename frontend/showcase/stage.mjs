import { copyFile, mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

const [catalogFile, coversDir, panelsDir, output = "dist-showcase"] = process.argv.slice(2);
if (!catalogFile || !coversDir || !panelsDir) {
  throw new Error("Usage: node showcase/stage.mjs CATALOG_JSON COVERS_DIR SAMPLE_IMAGES_DIR [OUTPUT_DIR]");
}

const catalog = JSON.parse(await readFile(catalogFile, "utf8"));
const ids = new Set(catalog.map(({ id }) => id));
if (ids.size !== catalog.length || ![...ids].every(Number.isSafeInteger) ||
    !["comic", "novel"].every((type) => catalog.filter((entry) => entry.type === type).length >= 100)) {
  throw new Error("The showcase requires at least 100 distinct comics and 100 distinct novels");
}

const originals = join(output, "showcase-assets");
const covers = join(output, "covers");
await Promise.all([mkdir(originals, { recursive: true }), mkdir(covers, { recursive: true })]);
await Promise.all([
  writeFile(join(originals, "catalog.json"), JSON.stringify(catalog)),
  ...catalog.map(({ id }) => copyFile(join(coversDir, `${id}.webp`), join(covers, `${id}.webp`))),
  ...["shadow", "wanderer", "northwind", "ember", "afterglow", "apothecary", "winter"].map((name) =>
    copyFile(join(panelsDir, `${name}.jpg`), join(originals, `${name}.jpg`))),
  writeFile(join(output, "_headers"), "/*\n  X-Robots-Tag: noindex\n  X-Content-Type-Options: nosniff\n"),
  writeFile(join(output, "robots.txt"), "User-agent: *\nDisallow: /\n"),
]);
