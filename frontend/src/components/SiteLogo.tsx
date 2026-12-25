"use client";

import { useEffect, useState } from "react";
import { apiPath, appPath } from "@/lib/base-path";

interface SiteLogoProps {
  siteIcon?: string;
  iconVersion?: number;
  alt?: string;
  className?: string;
  customClassName?: string;
  defaultClassName?: string;
}

export function getDefaultSiteLogoUrl(): string {
  return appPath("/icons/icon-192.png");
}

export default function SiteLogo({
  siteIcon,
  iconVersion,
  alt = "",
  className = "h-8 w-8 rounded-lg",
  customClassName = "object-contain",
  defaultClassName = "object-cover",
}: SiteLogoProps) {
  const [customFailed, setCustomFailed] = useState(false);

  useEffect(() => {
    setCustomFailed(false);
  }, [siteIcon, iconVersion]);

  const useCustom = Boolean(siteIcon) && !customFailed;
  const src = useCustom
    ? apiPath(iconVersion ? `/api/site-settings/icon?t=${iconVersion}` : "/api/site-settings/icon")
    : getDefaultSiteLogoUrl();

  return (
    <img
      src={src}
      alt={alt}
      className={`${className} ${useCustom ? customClassName : defaultClassName}`.trim()}
      onError={useCustom ? () => setCustomFailed(true) : undefined}
    />
  );
}
