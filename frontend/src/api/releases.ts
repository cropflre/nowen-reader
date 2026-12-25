import { apiClient } from "@/lib/apiClient";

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

export function fetchLatestRelease(signal?: AbortSignal): Promise<LatestReleasePayload> {
  return apiClient.get<LatestReleasePayload>("/api/releases/latest", { signal });
}
