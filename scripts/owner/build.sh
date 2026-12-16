#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp=${OWNER_BUILD:?}
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
for cmd in kavalan pgmigrate pgbackup verification; do
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -o "$tmp/$cmd" "./cmd/$cmd"
done
mv "$tmp/kavalan" "$tmp/api"
npm --prefix web run build:owner
mkdir -p "$tmp/web"
cp web/dist/private/{index.html,app.js,app.css,login.html,login.js,login.css,app-icon.svg} "$tmp/web/"
