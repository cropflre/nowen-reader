import type DOMPurifyType from "dompurify";

type DOMPurifyInstance = typeof DOMPurifyType;

interface NativeSanitizerConfig {
  elements?: string[];
  attributes?: string[];
  removeElements?: string[];
  removeAttributes?: string[];
}

interface ElementWithSetHTML extends HTMLElement {
  setHTML?: (html: string, options?: { sanitizer?: NativeSanitizerConfig }) => void;
}

interface DocumentConstructorWithParseHTML {
  parseHTML?: (html: string, options?: { sanitizer?: NativeSanitizerConfig }) => Document;
}

const SAFE_HTML_ELEMENTS = [
  "p", "div", "span", "h1", "h2", "h3", "h4", "h5", "h6",
  "em", "strong", "b", "i", "u", "s", "del", "ins", "br", "hr",
  "img", "figure", "figcaption", "ul", "ol", "li", "dl", "dt", "dd",
  "blockquote", "pre", "code", "sup", "sub", "ruby", "rt", "rp",
  "a", "table", "caption", "colgroup", "col", "thead", "tbody", "tfoot", "tr", "th", "td",
  "section", "article", "aside", "header", "footer", "main", "nav", "details", "summary",
  "small", "mark", "abbr", "cite", "q", "kbd", "dfn", "bdi", "bdo", "wbr", "var", "samp",
  "time", "address", "center", "font", "big", "tt", "strike",
];

const SAFE_HTML_ATTRIBUTES = [
  "href", "src", "alt", "title", "width", "height",
  "colspan", "rowspan", "dir", "lang", "start",
];

const SAFE_SVG_ELEMENTS = ["svg", "image"];
const SAFE_SVG_ATTRIBUTES = ["viewBox", "preserveAspectRatio", "x", "y", "xlink:href"];

const FORBIDDEN_ELEMENTS = [
  "script", "style", "iframe", "object", "embed",
  "form", "input", "button", "select", "textarea",
  "base", "meta", "link", "noscript", "template", "foreignObject",
];

const SAFE_URL_SCHEME = /^(?:https?:|mailto:|#|\.{0,2}\/(?!\/))/i;
const SAFE_IMG_DATA_URI = /^data:image\/(?:png|jpe?g|gif|webp|avif|bmp|ico);base64,/i;

let cachedDOMPurify: DOMPurifyInstance | null = null;
let domPurifyPromise: Promise<DOMPurifyInstance> | null = null;

function loadDOMPurify(): Promise<DOMPurifyInstance> {
  if (cachedDOMPurify) return Promise.resolve(cachedDOMPurify);
  domPurifyPromise ??= import("dompurify")
    .then((mod) => {
      const instance = (mod.default ?? mod) as DOMPurifyInstance;
      cachedDOMPurify = instance;
      return instance;
    })
    .catch((err) => {
      domPurifyPromise = null;
      throw err;
    });
  return domPurifyPromise;
}

function isSafeHref(raw: string): boolean {
  const val = raw.trim();
  if (!val || val.startsWith("//")) return false;
  if (/^(?:javascript|vbscript|data):/i.test(val)) return false;
  return SAFE_URL_SCHEME.test(val) || !val.includes(":");
}

function isSafeMediaSrc(raw: string): boolean {
  const val = raw.trim();
  if (!val || val.startsWith("//")) return false;
  if (SAFE_IMG_DATA_URI.test(val)) return true;
  if (/^(?:javascript|vbscript|data):/i.test(val)) return false;
  return SAFE_URL_SCHEME.test(val) || !val.includes(":");
}

function hardenSanitizedSubtree(root: HTMLElement): void {
  root.querySelectorAll<HTMLAnchorElement>("a[href]").forEach((anchor) => {
    const href = anchor.getAttribute("href") ?? "";
    if (!isSafeHref(href)) {
      anchor.removeAttribute("href");
      return;
    }
    if (/^https?:/i.test(href.trim())) {
      anchor.setAttribute("rel", "noopener noreferrer");
      anchor.setAttribute("target", "_blank");
    }
  });

  root.querySelectorAll<HTMLImageElement>("img").forEach((img) => {
    const src = img.getAttribute("src") ?? "";
    if (src && !isSafeMediaSrc(src)) {
      img.removeAttribute("src");
    }
    if (!img.hasAttribute("loading")) {
      img.setAttribute("loading", "lazy");
    }
    if (!img.hasAttribute("decoding")) {
      img.setAttribute("decoding", "async");
    }
  });

  root.querySelectorAll("image").forEach((svgImg) => {
    for (const attr of ["href", "xlink:href"]) {
      const val = svgImg.getAttribute(attr);
      if (val && !isSafeMediaSrc(val)) {
        svgImg.removeAttribute(attr);
      }
    }
  });
}

function sanitizeWithDOMPurify(DOMPurify: DOMPurifyInstance, html: string): string {
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: [...SAFE_HTML_ELEMENTS, ...SAFE_SVG_ELEMENTS, "#text"],
    ALLOWED_ATTR: [...SAFE_HTML_ATTRIBUTES, ...SAFE_SVG_ATTRIBUTES],
    ALLOW_ARIA_ATTR: false,
    ALLOW_DATA_ATTR: false,
    // Keep inner prose when stripping unknown benign EPUB/MOBI tags;
    // DOMPurify still strips dangerous FORBID_TAGS elements (script/style/etc.).
    KEEP_CONTENT: true,
    FORBID_TAGS: FORBIDDEN_ELEMENTS,
    FORBID_ATTR: ["style", "class", "id"],
  });
}

/**
 * Synchronously sanitizes and inserts HTML when native `Element.prototype.setHTML`
 * is available (for non-SVG HTML) or DOMPurify is already loaded.
 * Returns `true` if applied synchronously, `false` if async fallback is required.
 */
export function trySafeSetHTMLSync(el: HTMLElement, html: string): boolean {
  const hasSvg = /<svg\b/i.test(html);
  const elWithSetHTML = el as ElementWithSetHTML;

  if (!hasSvg && typeof elWithSetHTML.setHTML === "function") {
    try {
      // Uses the browser's XSS-safe default sanitizer plus explicit removal of
      // interactive/embedded/style elements so legacy EPUB tags keep their prose.
      elWithSetHTML.setHTML(html, {
        sanitizer: {
          removeElements: FORBIDDEN_ELEMENTS,
          removeAttributes: ["style", "class", "id"],
        },
      });
      hardenSanitizedSubtree(el);
      return true;
    } catch {
      // Fall through to DOMPurify if a browser implements an incompatible draft config.
    }
  }

  if (cachedDOMPurify) {
    el.innerHTML = sanitizeWithDOMPurify(cachedDOMPurify, html);
    hardenSanitizedSubtree(el);
    return true;
  }

  return false;
}

/**
 * Sanitizes untrusted EPUB/MOBI HTML using the native Sanitizer API when supported,
 * lazily code-splitting DOMPurify only as a fallback when native support is missing
 * or when safe EPUB2 SVG cover markup is present.
 */
export async function safeSetHTML(el: HTMLElement, html: string): Promise<void> {
  if (trySafeSetHTMLSync(el, html)) return;
  const DOMPurify = await loadDOMPurify();
  el.innerHTML = sanitizeWithDOMPurify(DOMPurify, html);
  hardenSanitizedSubtree(el);
}

/**
 * Extracts plain text from untrusted HTML without touching live DOM `innerHTML`
 * (preventing script execution and detached-element image fetches).
 */
export function extractPlainTextFromHTML(html: string): string {
  if (!html) return "";
  const DocCtor = Document as unknown as DocumentConstructorWithParseHTML;
  if (typeof DocCtor.parseHTML === "function") {
    try {
      const doc = DocCtor.parseHTML(html);
      return doc.body?.textContent ?? "";
    } catch {
      // Fall back to inert DOMParser below.
    }
  }
  const doc = new DOMParser().parseFromString(html, "text/html");
  doc.querySelectorAll("script, style, noscript").forEach((node) => node.remove());
  return doc.body?.textContent ?? "";
}
