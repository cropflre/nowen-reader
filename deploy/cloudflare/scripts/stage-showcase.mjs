import { cp, mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";

const [catalogFile, coversDir, sampleDir] = process.argv.slice(2);
if (!catalogFile || !coversDir || !sampleDir) throw new Error("Usage: node scripts/stage-showcase.mjs catalog.json covers/ samples/");
const out = ".cloudflare/output/v1/workers/default/assets";
const catalog = JSON.parse(await readFile(catalogFile, "utf8"));
const counted = (type) => catalog.filter((entry) => entry.type === type).length;
if (counted("comic") < 100 || counted("novel") < 100 || new Set(catalog.map(({ id }) => id)).size !== catalog.length) {
  throw new Error("Showcase needs at least 100 distinct works of each type");
}
const books = catalog.map((item, index) => {
  const format = item.type === "comic" ? "cbz" : "epub";
  return {
    id: `bgm-${item.id}`, title: item.title, originalTitle: item.originalTitle,
    author: item.author, publisher: item.publisher, published: item.published,
    collection: item.genres[0] || "", description: item.description, type: item.type,
    rank: item.rank, score: item.score, source: `https://bgm.tv/subject/${item.id}`,
    cover: `/covers/${item.id}.webp`, filename: `${item.title}.${format}`, format,
    size: 0, page: index < 6 ? 1 : 0, favorite: Number(index < 2), created_at: 0,
  };
});
await mkdir(path.join(out, "showcase"), { recursive: true });
await mkdir(path.join(out, "covers"), { recursive: true });
await mkdir(path.join(out, "shelf-preview"), { recursive: true });
await Promise.all([
  writeFile(path.join(out, "showcase/catalog.json"), JSON.stringify(books)),
  ...catalog.map(({ id }) => cp(path.join(coversDir, `${id}.webp`), path.join(out, "covers", `${id}.webp`))),
  ...["shadow.jpg", "wanderer.jpg"].map((file) => cp(path.join(sampleDir, file), path.join(out, "shelf-preview", file))),
]);
