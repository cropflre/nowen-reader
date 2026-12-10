#!/usr/bin/env bash
set -euo pipefail

arch=${1:?usage: build-runtime.sh amd64|arm64 output.tar.gz}
case "$arch" in
  amd64|arm64) ;;
  *) echo "Unsupported Linux architecture: $arch" >&2; exit 1 ;;
esac
out=${2:?Specify the output archive}
mkdir -p "$(dirname "$out")"
archive=$(mktemp "$out.XXXXXX")
trap 'rm -f "$archive"' EXIT

# Alpine is used only on the build machine. The FPK launches the reader directly
# and invokes packaged media tools through their own musl loader.
image=alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
docker run --rm -i --platform "linux/$arch" "$image" sh -s >"$archive" <<'ALPINE'
set -eu
apk add --no-cache \
  7zip poppler-utils mupdf-tools libwebp-tools ffmpeg font-dejavu poppler-data >&2

bundle=$(mktemp -d)
for name in 7zz pdfinfo pdftoppm mutool cwebp ffmpeg ffprobe; do
  executable=$(command -v "$name")
  mkdir -p "$bundle$(dirname "$executable")"
  cp -pL "$executable" "$bundle$executable"
  ldd "$executable" > /tmp/nowen-libraries
  awk '$1 ~ /^\// { print $1 } $2 == "=>" && $3 ~ /^\// { print $3 }' \
    /tmp/nowen-libraries | sort -u > /tmp/nowen-library-paths
  while IFS= read -r library; do
    mkdir -p "$bundle$(dirname "$library")"
    cp -pL "$library" "$bundle$library"
  done < /tmp/nowen-library-paths
done
test -x "$bundle/lib/ld-musl-$(uname -m).so.1"

mkdir -p "$bundle/usr/share"
cp -rL /usr/share/fonts /usr/share/poppler /usr/share/licenses "$bundle/usr/share/"
cat > "$bundle/fonts.conf" <<'FONTCONFIG'
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig>
  <dir prefix="relative">usr/share/fonts</dir>
  <cachedir prefix="xdg">fontconfig</cachedir>
</fontconfig>
FONTCONFIG
# Include versions, licensing fields, and aports source revisions for the
# distribution packages used to assemble the media runtime.
cp /lib/apk/db/installed "$bundle/alpine-packages.txt"
printf '%s\n' 'Alpine Linux v3.23 binary packages, source recipes and revisions:' \
  'https://gitlab.alpinelinux.org/alpine/aports/-/tree/3.23-stable' \
  'https://distfiles.alpinelinux.org/distfiles/v3.23/' > "$bundle/SOURCES.txt"
tar -czf - -C "$bundle" .
ALPINE
mv -f "$archive" "$out"
