services:
  nowen-reader:
    image: {{IMAGE}}
    container_name: nowen-reader
    restart: unless-stopped
    network_mode: bridge
    ports:
      # Default: bind IPv4 only (no public IPv6 exposure). render_compose drops the
      # "0.0.0.0:" prefix only if the user opts in to IPv6 listening.
      - "0.0.0.0:${TRIM_SERVICE_PORT:-6680}:3000"
    volumes:
      - "${TRIM_PKGVAR:?fnOS application data directory is required}/data:/data"
      - "${TRIM_PKGVAR:?fnOS application data directory is required}/cache:/app/.cache"
      # Exactly one data-share is declared in config/resource.
      - "${TRIM_DATA_SHARE_PATHS:?fnOS shared book directory is required}:/library"
      # __ACCESSIBLE_VOLUMES__
    environment:
      ENABLE_IPV6: "false"
      GIN_MODE: release
      PORT: "3000"
      DATABASE_URL: /data/nowen-reader.db
      COMICS_DIR: /library/comics
      NOVELS_DIR: /library/novels
      DATA_DIR: /app/.cache
      NOWEN_ACCESSIBLE_PATHS: ""
      PUID: "${TRIM_UID:?fnOS application UID is required}"
      PGID: "${TRIM_GID:?fnOS application GID is required}"
      UMASK: "0002"
      PERMISSION_FIX_MODE: auto
      TZ: Asia/Shanghai
