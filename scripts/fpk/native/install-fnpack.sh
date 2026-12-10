#!/usr/bin/env bash
set -euo pipefail
dest=${1:?Specify the path for the Linux amd64 fnpack binary}
url=https://static2.fnnas.com/fnpack/fnpack-1.3.4-linux-amd64
sha=f1c8579c161b4dea79cbe193343a32a52b238a77312c73ade7672880408a0269
curl --fail --silent --show-error --location --retry 3 "$url" --output "$dest"
printf '%s  %s\n' "$sha" "$dest" | sha256sum --check
chmod 700 "$dest"
