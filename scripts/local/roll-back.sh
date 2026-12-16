# check.sh が作成した使い捨ての環境でだけ呼ぶ。
[[ "$LOCAL_PROJECT" == kavalan-check-* && "$LOCAL_BUILD" == "$tmp/build" ]] || exit 1
compose --profile restore config --format json | python3 -B scripts/local/readiness.py
previous=5128a7dae5f6fdd721a25a3e3cbd4fb9d48eb18a
git diff --exit-code "$previous" HEAD -- internal/postgres/migrations
mkdir "$tmp/previous"
git archive "$previous" -- go.mod go.sum cmd/demo internal consult forecast | tar -x -C "$tmp/previous"
arch=$(docker image inspect postgres:16-alpine --format '{{.Architecture}}')
(cd "$tmp/previous" && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPROXY=off go build -tags localstack -o "$tmp/old-api" ./cmd/demo)
cp "$LOCAL_BUILD/api" "$tmp/new-api"
probe() {
  curl --noproxy '*' --max-time 3 --cacert "$LOCAL_BUILD/root.crt" -sS -o /dev/null -w '%{http_code}' "https://127.0.0.1:19443/v1/$1"
}
test "$(probe healthz)" = 204
test "$(probe setup)" = 403
compose stop api
test "$(probe healthz)" = 502
for version in old new; do
  cp "$tmp/$version-api" "$LOCAL_BUILD/next"
  mv "$LOCAL_BUILD/next" "$LOCAL_BUILD/api"
  compose up --wait --force-recreate --pull never --no-deps api
  endpoint=healthz
  if [[ "$version" == old ]]; then endpoint=health; fi
  for n in {1..20}; do
    if [[ "$(probe "$endpoint")" == 204 ]]; then break; fi
    sleep 1
  done
  test "$(probe "$endpoint")" = 204
  node "$tmp/web.cjs" "$version"
done
echo "Rollback and return OK"
