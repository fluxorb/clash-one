#!/bin/sh
# Run in a Linux container with --network none, cached modules and embedded UI.
set -eu
: "${MIHOMO_TEST_BIN:?missing core}" "${GEO_TEST_ARCHIVE:?missing Geo archive}"
test -x "$MIHOMO_TEST_BIN"
test -s "$GEO_TEST_ARCHIVE"
go mod verify
go vet -buildvcs=false ./...
report=$(mktemp)
trap 'rm -f "$report"' EXIT
# Live upstream checks are separate. Every other test must run without skips.
if ! go test -buildvcs=false -count=1 -v -skip '^TestLiveOfficialAssets$' ./... >"$report" 2>&1; then
  cat "$report"
  exit 1
fi
if grep -E -- '--- SKIP:' "$report"; then
  echo "Unexpected skipped test" >&2
  exit 1
fi
for name in TestImageArchive TestMihomoRelease TestProxyAuthMihomo TestProxyHostNoReload TestProxyUsers TestProxyUsersUpgrade TestProxyUsersTraffic TestFirstActivationAfterGuestAddress TestTrafficPersistence; do
  grep -F -- "--- PASS: $name (" "$report" || exit 1
done
grep '^ok' "$report"
grep -c '^--- PASS:' "$report"
