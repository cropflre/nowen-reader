import { apiClient } from "@/lib/apiClient";
import { apiPath } from "@/lib/base-path";

export const GITHUB_LATEST_RELEASE_API_URL =
  "https://api.github.com/repos/cropflre/nowen-reader/releases/latest";

export interface ReleaseAsset {
  name: string;
  size: number;
  contentType: string;
  browserDownloadUrl: string;
}

export interface LatestReleaseAvailable {
  available: true;
  tag: string;
  version: string;
  name: string;
  htmlUrl: string;
  publishedAt: string;
  prerelease: boolean;
  draft: boolean;
  assets: ReleaseAsset[];
}

export interface LatestReleaseUnavailable {
  available: false;
  reason: string;
}

export type LatestReleasePayload = LatestReleaseAvailable | LatestReleaseUnavailable;

interface GitHubReleaseResponse {
  tag_name?: string;
  name?: string;
  html_url?: string;
  published_at?: string;
  prerelease?: boolean;
  draft?: boolean;
  assets?: Array<{
    name?: string;
    size?: number;
    content_type?: string;
    browser_download_url?: string;
  }>;
}

function errorMessageOf(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "object" && err !== null && "message" in err) {
    return String((err as { message?: unknown }).message);
  }
  return String(err);
}

async function fetchLatestReleaseFromGitHubDirect(signal?: AbortSignal): Promise<LatestReleaseAvailable> {
  const res = await fetch(apiPath(GITHUB_LATEST_RELEASE_API_URL), {
    signal,
    headers: {
      Accept: "application/vnd.github+json",
    },
  });
  if (!res.ok) {
    throw new Error(`GitHub API HTTP ${res.status}`);
  }
  const data = (await res.json()) as GitHubReleaseResponse;
  const tag = (data.tag_name || "").trim();
  const assets: ReleaseAsset[] = (data.assets || [])
    .filter((asset): asset is Required<Pick<typeof asset, "name" | "browser_download_url">> & typeof asset =>
      Boolean(asset.name && asset.browser_download_url),
    )
    .map((asset) => ({
      name: asset.name,
      size: typeof asset.size === "number" ? asset.size : 0,
      contentType: asset.content_type || "application/octet-stream",
      browserDownloadUrl: asset.browser_download_url,
    }));

  return {
    available: true,
    tag,
    version: tag.replace(/^v/, ""),
    name: (data.name || tag).trim(),
    htmlUrl: (data.html_url || "").trim(),
    publishedAt: (data.published_at || "").trim(),
    prerelease: Boolean(data.prerelease),
    draft: Boolean(data.draft),
    assets,
  };
}

/**
 * 优先请求后端 /api/releases/latest 代理（含服务端缓存、ETag 与限流页面兜底）；
 * 当后端尚未重启/未提供该路由（404）或服务端网络无法直连 GitHub 时，
 * 自动回退为浏览器直连 GitHub Releases API。
 */
export async function fetchLatestRelease(signal?: AbortSignal): Promise<LatestReleasePayload> {
  let backendReason = "";
  try {
    const payload = await apiClient.get<LatestReleasePayload>("/api/releases/latest", { signal });
    if (payload.available) {
      return payload;
    }
    backendReason = payload.reason || "unavailable";
  } catch (err) {
    if (signal?.aborted) throw err;
    backendReason = errorMessageOf(err);
  }

  try {
    return await fetchLatestReleaseFromGitHubDirect(signal);
  } catch (directErr) {
    if (signal?.aborted) throw directErr;
    const directReason = errorMessageOf(directErr);
    return {
      available: false,
      reason: backendReason ? `${backendReason} (${directReason})` : directReason,
    };
  }
}
