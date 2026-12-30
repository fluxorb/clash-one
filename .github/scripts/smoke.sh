#!/bin/sh
# Executed inside a disposable offline candidate container on both CPU architectures.
set -eu
phase=$1
base=http://127.0.0.1:7893
retry() {
  n=0
  until "$@"; do
    n=$((n+1))
    if [ "$n" -ge 90 ]; then echo "Timed out waiting for $1" >&2; exit 1; fi
    sleep 1
  done
}
get() { wget -T 3 -qO- "$1"; }
ready() { get "$base/api/auth/status" | grep -q '"authRequired":true'; }
running() { get http://127.0.0.1:9090/version | grep -q '"version"'; }
retry ready
retry running
get "$base/" | grep -q '/assets/index-'
test -s /config/traffic.db
test -s /config/config.yaml
grep -q '^mixed-port: 17890$' /config/config.yaml
if get "$base/api/settings?proxyDetails=1" >/dev/null; then
  echo "Settings endpoint allowed anonymous access" >&2
  exit 1
fi
if [ "$phase" = first ]; then
  get "$base/api/auth/status" | grep -q '"setup":true'
  pass=$(cat /proc/sys/kernel/random/uuid)
  wget -T 30 -qO- --header='Content-Type: application/json' \
    --post-data="{\"username\":\"ci\",\"password\":\"$pass\"}" "$base/api/auth/setup" >/dev/null
  test -s /config/auth.json
  sha256sum /config/auth.json > /config/ci.sha256
else
  sha256sum -c /config/ci.sha256
fi
get "$base/api/auth/status" | grep -q '"setup":false'
