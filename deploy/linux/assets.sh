#!/usr/bin/env bash
# Only the startup resources pinned in the public data submodule. Never use the live data tree.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
rev=$(git -C "$here" rev-parse HEAD:data)
[[ $rev =~ ^[0-9a-f]{40}$ ]]
dest=${1:?Provide a new directory for public resources}
mkdir "$dest"
cd "$dest"
while read -r checksum file; do
  [[ $checksum =~ ^[0-9a-f]{64}$ && $file =~ ^(Control|Font|McFish)/[a-zA-Z0-9.\ _-]+$ ]]
  mkdir -p "$(dirname "$file")"
  curl --proto '=https' --fail --silent --show-error --retry 3 --max-time 60 \
    "https://raw.githubusercontent.com/FloatTech/zbpdata/$rev/${file// /%20}" -o "$file"
done < "$here/assets.sha256"
sha256sum --check --strict "$here/assets.sha256"
