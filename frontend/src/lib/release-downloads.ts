import type { ReleaseAsset } from "@/api/releases";

export interface MirrorSource {
  id: string;
  label: string;
  prefix: string;
}

export const MIRROR_SOURCES: readonly MirrorSource[] = [
  { id: "ghproxy", label: "ghproxy.net", prefix: "https://ghproxy.net/" },
  { id: "llkk", label: "gh.llkk.cc", prefix: "https://gh.llkk.cc/" },
  { id: "mirror", label: "mirror.ghproxy.com", prefix: "https://mirror.ghproxy.com/" },
];

export const GITHUB_RELEASE_URL = "https://github.com/cropflre/nowen-reader/releases/latest";

export const DOCKER_RUN_COMMAND =
  "docker run -d --name nowen-reader -p 6680:3000 -v ~/nowen-reader/data:/data -v ~/nowen-reader/comics:/app/comics -v ~/nowen-reader/novels:/app/novels -v ~/nowen-reader/cache:/app/.cache cropflre/nowen-reader:latest";

export type AssetCategory =
  | "android-arm64"
  | "android-armv7"
  | "android-x86_64"
  | "android"
  | "android-aab"
  | "ios"
  | "win-setup"
  | "win-portable"
  | "mac-arm64"
  | "mac-x64"
  | "mac"
  | "linux-app"
  | "linux-deb"
  | "linux-rpm"
  | "linux-tar"
  | "fpk"
  | "upk"
  | "other";

export type PlatformCategory = "android" | "ios" | "windows" | "macos" | "linux" | "nas" | "other";

export const BASE_PLATFORM_ORDER: readonly PlatformCategory[] = [
  "android",
  "ios",
  "windows",
  "macos",
  "linux",
  "nas",
  "other",
];

const CATEGORY_PRIORITY: readonly AssetCategory[] = [
  "android-arm64",
  "android",
  "android-armv7",
  "android-x86_64",
  "android-aab",
  "ios",
  "win-setup",
  "win-portable",
  "mac-arm64",
  "mac-x64",
  "mac",
  "linux-app",
  "linux-deb",
  "linux-rpm",
  "linux-tar",
  "fpk",
  "upk",
  "other",
];

/** Filter out release metadata, checksums, and auto-update descriptor files. */
export function isUserDownloadAsset(name: string): boolean {
  const lower = name.trim().toLowerCase();
  if (!lower) return false;
  if (lower.endsWith(".blockmap")) return false;
  if (/^latest(?:-[a-z0-9-]+)?\.ya?ml$/.test(lower)) return false;
  if (lower === "sha256sums" || lower === "sha256sums.txt" || lower === "checksums.txt") return false;
  if (lower === "release-info.json" || lower === "manifest.json" || lower === "package-info.json") return false;
  if (lower.endsWith(".sha256") || lower.endsWith(".sha256sum") || lower.endsWith(".sig") || lower.endsWith(".asc")) {
    return false;
  }
  return true;
}

export function categorizeAsset(name: string): AssetCategory {
  const lower = name.toLowerCase();
  if (lower.endsWith(".apk")) {
    if (/(?:arm64|aarch64)/.test(lower)) return "android-arm64";
    if (/(?:armeabi|armv7)/.test(lower)) return "android-armv7";
    if (/(?:x86_64|x64|amd64)/.test(lower)) return "android-x86_64";
    return "android";
  }
  if (lower.endsWith(".aab")) return "android-aab";
  if (lower.endsWith(".ipa") || (lower.includes("ios") && lower.endsWith(".zip"))) return "ios";
  if (lower.endsWith(".exe") || lower.endsWith(".msi")) {
    if (lower.includes("portable")) return "win-portable";
    return "win-setup";
  }
  if ((lower.includes("win") || lower.includes("windows")) && lower.endsWith(".zip")) {
    return "win-portable";
  }
  if (
    lower.endsWith(".dmg") ||
    lower.endsWith(".pkg") ||
    ((lower.includes("mac") || lower.includes("darwin") || lower.includes("osx")) && lower.endsWith(".zip"))
  ) {
    if (/(?:arm64|aarch64|apple[._ -]?silicon)/.test(lower)) return "mac-arm64";
    if (/(?:x64|x86_64|amd64|intel)/.test(lower)) return "mac-x64";
    return "mac";
  }
  if (lower.endsWith(".appimage")) return "linux-app";
  if (lower.endsWith(".deb")) return "linux-deb";
  if (lower.endsWith(".rpm")) return "linux-rpm";
  if (lower.endsWith(".tar.gz") || lower.endsWith(".tgz")) return "linux-tar";
  if (lower.endsWith(".fpk")) return "fpk";
  if (lower.endsWith(".upk")) return "upk";
  return "other";
}

export function platformOfCategory(category: AssetCategory): PlatformCategory {
  if (category.startsWith("android")) return "android";
  if (category === "ios") return "ios";
  if (category === "win-setup" || category === "win-portable") return "windows";
  if (category === "mac-arm64" || category === "mac-x64" || category === "mac") return "macos";
  if (category.startsWith("linux-")) return "linux";
  if (category === "fpk" || category === "upk") return "nas";
  return "other";
}

export function detectCurrentPlatform(userAgent?: string, platform?: string): PlatformCategory | null {
  const uaSource =
    userAgent !== undefined
      ? `${userAgent} ${platform || ""}`
      : typeof navigator !== "undefined"
        ? `${navigator.userAgent || ""} ${navigator.platform || ""}`
        : "";
  const ua = uaSource.toLowerCase();
  if (!ua.trim()) return null;
  if (ua.includes("android")) return "android";
  if (ua.includes("iphone") || ua.includes("ipad") || ua.includes("ipod")) return "ios";
  if (ua.includes("mac")) return "macos";
  if (ua.includes("win")) return "windows";
  if (ua.includes("linux")) return "linux";
  return null;
}

export function formatFileSize(bytes: number): string {
  if (!bytes || bytes <= 0) return "";
  const units = ["B", "KB", "MB", "GB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${value.toFixed(value >= 100 || index === 0 ? 0 : 1)} ${units[index]}`;
}

export function resolveDownloadUrl(originalUrl: string, mirror: MirrorSource | null): string {
  return mirror ? `${mirror.prefix}${originalUrl}` : originalUrl;
}

export interface CategorizedAsset {
  asset: ReleaseAsset;
  category: AssetCategory;
  recommended: boolean;
}

export function groupReleaseAssets(assets: ReleaseAsset[]): Map<PlatformCategory, CategorizedAsset[]> {
  const grouped = new Map<PlatformCategory, CategorizedAsset[]>();
  for (const asset of assets) {
    if (!isUserDownloadAsset(asset.name)) continue;
    const category = categorizeAsset(asset.name);
    const platform = platformOfCategory(category);
    const list = grouped.get(platform) ?? [];
    list.push({
      asset,
      category,
      recommended: category === "android-arm64",
    });
    grouped.set(platform, list);
  }

  for (const items of grouped.values()) {
    items.sort((left, right) => {
      const priority = CATEGORY_PRIORITY.indexOf(left.category) - CATEGORY_PRIORITY.indexOf(right.category);
      if (priority !== 0) return priority;
      return left.asset.name.localeCompare(right.asset.name, undefined, {
        numeric: true,
        sensitivity: "base",
      });
    });
  }

  return grouped;
}

export function orderPlatforms(
  grouped: Map<PlatformCategory, CategorizedAsset[]>,
  currentPlatform: PlatformCategory | null,
): PlatformCategory[] {
  const present = BASE_PLATFORM_ORDER.filter((platform) => (grouped.get(platform)?.length ?? 0) > 0);
  if (!currentPlatform || !present.includes(currentPlatform)) return present;
  return [currentPlatform, ...present.filter((platform) => platform !== currentPlatform)];
}
