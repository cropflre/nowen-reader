#!/bin/sh
set -e

# ============================================================
# NowenReader Go Docker Entrypoint
# ============================================================

echo "========================================="
echo "  NowenReader - Starting up..."
echo "========================================="

# ============================================================
# PUID/PGID 支持：允许用户指定容器内运行的 UID/GID
# 用法：在 docker-compose.yml 中设置：
#   environment:
#     - PUID=1000
#     - PGID=1000
# 默认值：1001（与 Dockerfile 中创建的 appuser 一致）
# ============================================================
PUID=${PUID:-1001}
PGID=${PGID:-1001}
UMASK=${UMASK:-0002}
PERMISSION_FIX_MODE=${PERMISSION_FIX_MODE:-auto}

echo "[init] Running with UID=${PUID}, GID=${PGID}"
echo "[init] Permission fix mode: ${PERMISSION_FIX_MODE}, umask: ${UMASK}"

if ! umask "${UMASK}" 2>/dev/null; then
    echo "[init] ⚠️  Invalid UMASK=${UMASK}; keeping the default shell umask"
fi

# 如果 PUID/PGID 与默认 appuser(1001) 不同，修改 appuser 的 UID/GID
if [ "$PUID" != "1001" ] || [ "$PGID" != "1001" ]; then
    echo "[init] Adjusting appuser UID/GID to ${PUID}:${PGID}..."
    # 修改 group GID
    if [ "$PGID" != "1001" ]; then
        sed -i "s/^appgroup:x:1001:/appgroup:x:${PGID}:/" /etc/group 2>/dev/null || true
    fi
    # 修改 user UID 和 GID
    sed -i "s/^appuser:x:1001:1001:/appuser:x:${PUID}:${PGID}:/" /etc/passwd 2>/dev/null || true
fi

# Set defaults
export DATABASE_URL="${DATABASE_URL:-/data/nowen-reader.db}"
export COMICS_DIR="${COMICS_DIR:-/app/comics}"
export NOVELS_DIR="${NOVELS_DIR:-/app/novels}"
export DATA_DIR="${DATA_DIR:-/app/.cache}"
export PORT="${PORT:-3000}"
export BASE_PATH="${BASE_PATH:-/}"
export GIN_MODE="${GIN_MODE:-release}"

# Ensure top-level directories exist (volumes may be empty on first run).
# Do NOT pre-create DATA_DIR subdirectories as root before fixing DATA_DIR permissions,
# otherwise auto mode's parent-dir check leaves them owned by root:root (0755).
DB_PATH="${DATABASE_URL#file:}"
DB_PATH="${DB_PATH%%\?*}"
DB_DIR=$(dirname "${DB_PATH}")

mkdir -p /data 2>/dev/null || true
if [ -n "${DB_DIR}" ] && [ "${DB_DIR}" != "." ] && [ "${DB_DIR}" != "/" ] && [ "${DB_DIR}" != "/data" ]; then
    mkdir -p "${DB_DIR}" 2>/dev/null || true
fi
mkdir -p "${DATA_DIR}" 2>/dev/null || true
mkdir -p "${COMICS_DIR}" 2>/dev/null || true
mkdir -p "${NOVELS_DIR}" 2>/dev/null || true

# ============================================================
# 权限修复函数
# PERMISSION_FIX_MODE:
#   auto              - 默认：仅在根目录不可写时尝试修复，避免大书库每次启动递归扫盘
#   relaxed           - auto 失败后回退到 a+rwX（适合无法 chown 的 NAS/SMB）
#   recursive         - 强制递归修复现有文件。适合“旧文件正常、后来新增文件 permission denied”
#   recursive-relaxed - recursive + a+rwX 回退。适合 NAS/SMB/NFS 无法 chown 的场景
#   off               - 不修复权限，只做根目录可写性检测
#
# recursive 模式可能遍历大量文件，建议只在修复权限时临时开启；修好后切回 auto。
# ============================================================
user_can_write() {
    local dir="$1"
    su-exec appuser sh -c 'test -d "$1" && touch "$1/.nowen-reader-write-test" && rm -f "$1/.nowen-reader-write-test"' sh "$dir" >/dev/null 2>&1
}

ensure_appuser_dir() {
    local dir="$1"
    if [ -d "$dir" ]; then
        return
    fi
    su-exec appuser mkdir -p "$dir" 2>/dev/null || mkdir -p "$dir" 2>/dev/null || true
}

# Verify a runtime/cache directory and (optionally) its immediate files or subdirs
# are writable by appuser. Keeps large directories like thumbnails/ O(1) via scope="none".
runtime_dir_writable() {
    local dir="$1"
    local scope="${2:-none}"
    if ! user_can_write "$dir"; then
        return 1
    fi
    if [ "$scope" = "none" ]; then
        return 0
    fi
    su-exec appuser sh -c '
        dir="$1"
        scope="$2"
        if [ "$scope" = "dirs-only" ]; then
            for entry in "$dir"/*/; do
                [ -d "$entry" ] || continue
                [ -w "$entry" ] || exit 1
            done
            exit 0
        fi
        for entry in "$dir"/*; do
            [ -e "$entry" ] || continue
            if [ "$scope" = "files-only" ] && [ ! -f "$entry" ]; then
                continue
            fi
            [ -w "$entry" ] || exit 1
        done
    ' sh "$dir" "$scope" >/dev/null 2>&1
}

is_recursive_mode() {
    case "$PERMISSION_FIX_MODE" in
        recursive|recursive-relaxed|recursive-permissive) return 0 ;;
        *) return 1 ;;
    esac
}

is_relaxed_mode() {
    case "$PERMISSION_FIX_MODE" in
        relaxed|permissive|recursive-relaxed|recursive-permissive) return 0 ;;
        *) return 1 ;;
    esac
}

recursive_fix_permissions() {
    local dir="$1"

    echo "[init] Recursively fixing permissions for $dir..."
    echo "[init]    This may take a while on large NAS libraries."

    if chown -R "${PUID}:${PGID}" "$dir" 2>/dev/null; then
        echo "[init] ✅ recursive owner set to ${PUID}:${PGID}: $dir"
    else
        echo "[init] ⚠️  recursive chown failed for $dir (common on NAS/NFS/CIFS/SMB mounts)"
    fi

    if chmod -R u+rwX,g+rwX "$dir" 2>/dev/null; then
        echo "[init] ✅ recursive user/group permissions applied: $dir"
    else
        echo "[init] ⚠️  recursive chmod u+rwX,g+rwX failed for $dir"
    fi

    if user_can_write "$dir"; then
        echo "[init] ✅ writable by appuser after recursive repair: $dir"
        return
    fi

    if is_relaxed_mode; then
        echo "[init] ⚠️  trying recursive relaxed chmod a+rwX for $dir"
        if chmod -R a+rwX "$dir" 2>/dev/null && user_can_write "$dir"; then
            echo "[init] ✅ recursive relaxed permissions applied: $dir"
            return
        fi
    fi

    echo "[init] ❌ appuser still cannot write after recursive repair: $dir"
    echo "[init]    Check the host/NAS ACL and set PUID/PGID to the owner of the media files."
    if ! is_relaxed_mode; then
        echo "[init]    For NAS/SMB/NFS mounts that reject chown, try PERMISSION_FIX_MODE=recursive-relaxed."
    fi
}

fix_permissions() {
    local dir="$1"
    if [ ! -d "$dir" ]; then
        return
    fi

    # recursive 模式必须绕过“根目录可写就直接返回”的快速路径。
    # 否则后来新增且权限不同的媒体文件永远不会被修复。
    if is_recursive_mode; then
        recursive_fix_permissions "$dir"
        return
    fi

    if user_can_write "$dir"; then
        echo "[init] ✅ writable by appuser: $dir"
        return
    fi

    if [ "$PERMISSION_FIX_MODE" = "off" ]; then
        echo "[init] ⚠️  not writable by appuser: $dir"
        echo "[init]    Permission fixing is disabled. Set PUID/PGID or enable PERMISSION_FIX_MODE=auto."
        return
    fi

    echo "[init] Fixing permissions for $dir..."

    # Fast path for empty/new bind mounts: adjust only the directory itself first.
    chown "${PUID}:${PGID}" "$dir" 2>/dev/null || true
    chmod u+rwx,g+rwx "$dir" 2>/dev/null || true
    if user_can_write "$dir"; then
        echo "[init] ✅ fixed directory owner/mode: $dir"
        return
    fi

    # 根目录仍不可写时，再递归修复已有文件。
    if chown -R "${PUID}:${PGID}" "$dir" 2>/dev/null; then
        chmod -R u+rwX,g+rwX "$dir" 2>/dev/null || true
        if user_can_write "$dir"; then
            echo "[init] ✅ chown -R ${PUID}:${PGID} $dir"
            return
        fi
    else
        echo "[init] ⚠️  chown failed for $dir (common on NAS/NFS/CIFS/SMB mounts)"
    fi

    # If ownership cannot be changed but group mapping is correct, group write is enough.
    if chmod -R u+rwX,g+rwX "$dir" 2>/dev/null; then
        if user_can_write "$dir"; then
            echo "[init] ✅ chmod group-writable $dir"
            return
        fi
    fi

    # Some NAS/SMB mounts map container users to a guest/nobody identity. Make the
    # broad fallback explicit so operators can opt in instead of silently using 777.
    if is_relaxed_mode; then
        echo "[init] ⚠️  trying relaxed chmod a+rwX for $dir"
        if chmod -R a+rwX "$dir" 2>/dev/null && user_can_write "$dir"; then
            echo "[init] ✅ relaxed permissions allow writes: $dir"
            return
        fi
    fi

    echo "[init] ❌ appuser still cannot write: $dir"
    echo "[init]    Set PUID/PGID to the host file owner (check with ls -ln),"
    echo "[init]    or set PERMISSION_FIX_MODE=relaxed for NAS/SMB mounts that cannot chown."
}

# 修复应用内部状态与缓存目录（/data、${DATA_DIR}、pages、thumbnails 等）。
# 与媒体书库不同，内部运行目录不可写时不能只改父目录就提前返回，否则
# 已有的 SQLite 文件或升级时新建的 pages/thumbnails 子目录仍会保留 root 归属。
fix_runtime_dir() {
    local dir="$1"
    local scope="${2:-none}"
    if [ ! -d "$dir" ]; then
        return
    fi

    if is_recursive_mode; then
        recursive_fix_permissions "$dir"
        return
    fi

    if runtime_dir_writable "$dir" "$scope"; then
        echo "[init] ✅ writable by appuser: $dir"
        return
    fi

    if [ "$PERMISSION_FIX_MODE" = "off" ]; then
        echo "[init] ⚠️  not writable by appuser: $dir"
        echo "[init]    Permission fixing is disabled. Set PUID/PGID or enable PERMISSION_FIX_MODE=auto."
        return
    fi

    echo "[init] Fixing runtime directory permissions for $dir..."

    if [ "$scope" = "files-only" ]; then
        # DATA_DIR 根目录只修自身与顶层配置文件，避免误递归 organized-library 等可选大目录；
        # 已知缓存子目录会在后面逐个精确校验与修复。
        chown "${PUID}:${PGID}" "$dir" 2>/dev/null || true
        chmod u+rwx,g+rwx "$dir" 2>/dev/null || true
        for entry in "$dir"/*; do
            if [ -f "$entry" ]; then
                chown "${PUID}:${PGID}" "$entry" 2>/dev/null || true
                chmod u+rw,g+rw "$entry" 2>/dev/null || true
            fi
        done
        if runtime_dir_writable "$dir" "$scope"; then
            echo "[init] ✅ fixed runtime directory owner/mode: $dir"
            return
        fi
        if is_relaxed_mode; then
            echo "[init] ⚠️  trying relaxed chmod a+rwX for $dir"
            chmod a+rwX "$dir" 2>/dev/null || true
            for entry in "$dir"/*; do
                if [ -f "$entry" ]; then
                    chmod a+rw "$entry" 2>/dev/null || true
                fi
            done
            if runtime_dir_writable "$dir" "$scope"; then
                echo "[init] ✅ relaxed permissions allow writes: $dir"
                return
            fi
        fi
        echo "[init] ❌ appuser still cannot write: $dir"
        echo "[init]    Set PUID/PGID to the host file owner (check with ls -ln),"
        echo "[init]    or set PERMISSION_FIX_MODE=relaxed for NAS/SMB mounts that cannot chown."
        return
    fi

    if chown -R "${PUID}:${PGID}" "$dir" 2>/dev/null; then
        chmod -R u+rwX,g+rwX "$dir" 2>/dev/null || true
        if runtime_dir_writable "$dir" "$scope"; then
            echo "[init] ✅ chown -R ${PUID}:${PGID} $dir"
            return
        fi
    else
        echo "[init] ⚠️  chown failed for $dir (common on NAS/NFS/CIFS/SMB mounts)"
    fi

    if chmod -R u+rwX,g+rwX "$dir" 2>/dev/null; then
        if runtime_dir_writable "$dir" "$scope"; then
            echo "[init] ✅ chmod group-writable $dir"
            return
        fi
    fi

    if is_relaxed_mode; then
        echo "[init] ⚠️  trying relaxed chmod a+rwX for $dir"
        if chmod -R a+rwX "$dir" 2>/dev/null && runtime_dir_writable "$dir" "$scope"; then
            echo "[init] ✅ relaxed permissions allow writes: $dir"
            return
        fi
    fi

    echo "[init] ❌ appuser still cannot write: $dir"
    echo "[init]    Set PUID/PGID to the host file owner (check with ls -ln),"
    echo "[init]    or set PERMISSION_FIX_MODE=relaxed for NAS/SMB mounts that cannot chown."
}

# 修复核心目录权限
echo "[init] Ensuring directory permissions..."
fix_runtime_dir /data all
if [ -n "${DB_DIR}" ] && [ "${DB_DIR}" != "." ] && [ "${DB_DIR}" != "/" ] && [ "${DB_DIR}" != "/data" ]; then
    fix_runtime_dir "${DB_DIR}" all
fi
if [ "${DATA_DIR}" != "/data" ]; then
    fix_runtime_dir "${DATA_DIR}" files-only
fi

# 在 DATA_DIR 可写后再以 appuser 创建缓存子目录，并兜底校验/自愈已有子目录权限
ensure_appuser_dir "${DATA_DIR}/thumbnails"
ensure_appuser_dir "${DATA_DIR}/pages"
if ! is_recursive_mode; then
    fix_runtime_dir "${DATA_DIR}/thumbnails" none
    fix_runtime_dir "${DATA_DIR}/pages" dirs-only
    for cache_subdir in converted audiobook tts; do
        if [ -d "${DATA_DIR}/${cache_subdir}" ]; then
            fix_runtime_dir "${DATA_DIR}/${cache_subdir}" dirs-only
        fi
    done
fi

# 修复漫画目录权限
fix_permissions "${COMICS_DIR}"

# 修复小说目录权限
fix_permissions "${NOVELS_DIR}"

# 修复额外挂载目录权限（通过 EXTRA_DIRS 环境变量指定，逗号分隔）
# 用法：EXTRA_DIRS=/mnt/manga,/mnt/novels2
if [ -n "${EXTRA_DIRS}" ]; then
    echo "[init] Fixing permissions for extra directories: ${EXTRA_DIRS}"
    OLD_IFS="$IFS"
    IFS=','
    for extra_dir in ${EXTRA_DIRS}; do
        extra_dir=$(echo "$extra_dir" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
        if [ -n "$extra_dir" ] && [ -d "$extra_dir" ]; then
            fix_permissions "$extra_dir"
        fi
    done
    IFS="$OLD_IFS"
fi

# 检测常见的自定义挂载点并修复权限（/mnt 下的目录）
for mount_dir in /mnt/*/; do
    if [ -d "$mount_dir" ]; then
        fix_permissions "$mount_dir"
    fi
done

# First run detection
if [ ! -f "${DATABASE_URL}" ]; then
    echo "[init] First run detected - database will be created automatically"
fi

echo "[init] Database: ${DATABASE_URL}"
echo "[init] Comics:   ${COMICS_DIR}"
echo "[init] Novels:   ${NOVELS_DIR}"
echo "[init] Cache:    ${DATA_DIR}"
echo "[init] Port:     ${PORT}"
echo "[init] User:     ${PUID}:${PGID}"
echo "[init] Umask:    ${UMASK}"
echo "========================================="

# Start the server (drop privileges to appuser via su-exec)
echo "[init] Starting server as appuser (${PUID}:${PGID})..."
exec su-exec appuser ./nowen-reader
