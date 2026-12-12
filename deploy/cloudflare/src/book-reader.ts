import { unzipSync } from "fflate";
import type { PDFDocumentProxy } from "pdfjs-dist";
import type { Format } from "./model";

export type ReaderPage = { text: string; label?: string } | { image: string } | { pdf: PDFDocumentProxy; number: number };

const pictureTypes: Record<string, string> = {
  jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", webp: "image/webp",
  gif: "image/gif", avif: "image/avif",
};
const order = new Intl.Collator(undefined, { numeric: true });
const MiB = 1024 * 1024;

function decodeText(bytes: Uint8Array) {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return new TextDecoder("utf-16le").decode(bytes);
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return new TextDecoder("utf-16be").decode(bytes);
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("gb18030").decode(bytes);
  }
}

function textPages(text: string, label?: string): ReaderPage[] {
  const value = text.trim();
  const pages: ReaderPage[] = [];
  for (let start = 0; start < value.length;) {
    let end = Math.min(start + 3200, value.length);
    if (end < value.length) {
      const lineBreak = value.lastIndexOf("\n", end);
      if (lineBreak > start + 1500) end = lineBreak + 1;
      if (/[\uD800-\uDBFF]/.test(value[end - 1])) end -= 1;
    }
    pages.push({ text: value.slice(start, end), label });
    start = end;
    if (pages.length >= 10000) throw new Error("正文超出阅读器支持的长度");
  }
  return pages;
}

function readArchive(bytes: Uint8Array, keep: (name: string) => boolean) {
  let total = 0;
  let count = 0;
  return unzipSync(bytes, {
    filter(entry) {
      if (!keep(entry.name)) return false;
      total += entry.originalSize;
      count++;
      if (entry.originalSize > 16 * MiB || total > 96 * MiB || count > 3000) {
        throw new Error("书籍解压后超过在线阅读限制，可下载原文件阅读");
      }
      return true;
    },
  });
}

function archivePath(base: string, href: string) {
  const clean = href.split(/[?#]/)[0];
  if (!clean || /^(?:[a-z]+:|\/\/)/i.test(clean)) return "";
  const url = new URL(clean, `https://book.invalid/${base}`);
  return decodeURIComponent(url.pathname.slice(1));
}

function xmlDoc(file?: Uint8Array) {
  if (!file) throw new Error("EPUB 缺少目录文件");
  const doc = new DOMParser().parseFromString(decodeText(file), "application/xml");
  if (doc.getElementsByTagName("parsererror").length) throw new Error("EPUB 目录无法解析");
  return doc;
}

function textFromMarkup(root: DocumentFragment) {
  root.querySelectorAll("script, style, iframe, object, svg, head, title, template").forEach((node) => node.remove());
  root.querySelectorAll("p, h1, h2, h3, li, section, article, blockquote, div, br").forEach((node) => node.after("\n\n"));
  return (root.textContent || "").replace(/\n[\t \r]*\n(?:[\t \r\n])*/g, "\n\n");
}

function epubPages(bytes: Uint8Array): ReaderPage[] {
  const zip = readArchive(bytes, (name) => /(?:META-INF\/container\.xml|\.(?:opf|xhtml|html|htm))$/i.test(name));
  const container = xmlDoc(zip["META-INF/container.xml"]);
  const manifestPath = container.getElementsByTagNameNS("*", "rootfile")[0]?.getAttribute("full-path");
  if (!manifestPath) throw new Error("EPUB 缺少阅读顺序");
  const manifest = xmlDoc(zip[manifestPath]);
  const files = new Map(Array.from(manifest.getElementsByTagNameNS("*", "item"), (item) => [item.getAttribute("id"), item.getAttribute("href")]));
  const spine = Array.from(manifest.getElementsByTagNameNS("*", "itemref"));
  const pages: ReaderPage[] = [];
  for (const chapter of spine) {
    const href = files.get(chapter.getAttribute("idref"));
    const file = href ? zip[archivePath(manifestPath, href)] : undefined;
    if (!file) continue;
    const template = document.createElement("template");
    template.innerHTML = decodeText(file);
    const title = template.content.querySelector("h1, h2")?.textContent?.trim();
    pages.push(...textPages(textFromMarkup(template.content), title));
    if (pages.length > 10000) throw new Error("EPUB 章节过多");
  }
  return pages;
}

export function readBook(format: Format, bytes: Uint8Array): ReaderPage[] {
  if (format === "txt") return textPages(decodeText(bytes));
  if (format === "epub") return epubPages(bytes);
  if (format === "html" || format === "htm") {
    const template = document.createElement("template");
    template.innerHTML = decodeText(bytes);
    return textPages(textFromMarkup(template.content));
  }
  const mime = (name: string) => pictureTypes[name.split(".").at(-1)?.toLowerCase() || ""];
  const zip = readArchive(bytes, (name) => !name.startsWith("__MACOSX/") && Boolean(mime(name)));
  return Object.keys(zip).sort(order.compare).map((name) => ({
    image: URL.createObjectURL(new Blob([new Uint8Array(zip[name])], { type: mime(name) })),
  }));
}

export function releasePages(pages: ReaderPage[]) {
  for (const page of pages) if ("image" in page) URL.revokeObjectURL(page.image);
}
