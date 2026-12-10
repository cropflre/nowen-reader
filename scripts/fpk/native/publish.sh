#!/usr/bin/env bash
set -euo pipefail

directory=${1:?Specify the signed artifact directory}
version=${VERSION:?}
commit=${SOURCE_COMMIT:?}
repo=${GITHUB_REPOSITORY:?}
tag="v$version"
script=$(dirname "$0")/../build-native-fpk.py
[[ "$(gh api "repos/$repo/commits/$tag" --jq .sha)" == "$commit" ]]
release=$(gh release view "$tag" --repo "$repo" --json isDraft,isPrerelease,assets)
jq -e '.isDraft == false and .isPrerelease == false' <<<"$release" >/dev/null
temporary=$(mktemp -d)
trap 'rm -rf -- "$temporary"' EXIT

has_asset() {
  jq -e --arg name "$1" 'any(.assets[]; .name == $name)' <<<"$release" >/dev/null
}

pending=()
for arch in amd64 arm64; do
  name="nowen-reader-$version-fnos-native-$arch-signed.fpk"
  (cd "$directory" && sha256sum --check "$name.sha256")
  verify=(python3 -B "$script" --arch "$arch" --version "$version" --commit "$commit" verify)
  candidate=$("${verify[@]}" "$directory/$name" --signed)
  if has_asset "$name"; then
    # Keep the first published package on retries. fnpack contains build-time
    # metadata, so a new signed build need not have the same archive hash.
    gh release download "$tag" --repo "$repo" --pattern "$name" --dir "$temporary"
    installed=$("${verify[@]}" "$temporary/$name" --signed)
    [[ "$(jq -er .developer_certificate_sha256 <<<"$candidate")" ==
       "$(jq -er .developer_certificate_sha256 <<<"$installed")" ]]
  else
    cp "$directory/$name" "$temporary/$name"
    pending+=("$temporary/$name")
  fi
  (cd "$temporary" && sha256sum "$name" > "$name.sha256")
  if has_asset "$name.sha256"; then
    gh release download "$tag" --repo "$repo" --pattern "$name.sha256" \
      --output "$temporary/published-$name.sha256"
    cmp "$temporary/published-$name.sha256" "$temporary/$name.sha256"
  else
    pending+=("$temporary/$name.sha256")
  fi
done
if (( ${#pending[@]} > 0 )); then
  gh release upload "$tag" --repo "$repo" "${pending[@]}"
fi
