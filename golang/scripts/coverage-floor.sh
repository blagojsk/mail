#!/usr/bin/env bash
# Runs the tests with the race detector and fails when any package's statement coverage is below the
# floor. The floor is the one the Java library gated its line coverage at: 90%.
#
#   scripts/coverage-floor.sh            # from golang/, or from anywhere
#   FLOOR=90 scripts/coverage-floor.sh
#   RACE= scripts/coverage-floor.sh      # without -race, for a machine with no C compiler
#
# Every package is gated on its own number, deliberately: one merged figure would let a
# well-covered core hide an untested transport. Test-support packages (internal/mailtest) hold no
# product code and are outside the gate.
set -euo pipefail

cd "$(dirname "$0")/.."

FLOOR="${FLOOR:-90}"
RACE="${RACE--race}"
case "$RACE" in
  "" | -race) ;;
  *) echo "coverage-floor.sh: RACE must be empty or -race, got: $RACE" >&2; exit 2 ;;
esac

out="$(mktemp)"
trap 'rm -f "$out"' EXIT

# -cover prints one "coverage: N% of statements" line per package; -coverpkg is left alone so that a
# package is judged by its own tests, as Java judged each module on its own execution data.
# shellcheck disable=SC2086
go test $RACE -count=1 -cover ./... | tee "$out"

status=0
while read -r line; do
  case "$line" in
    ok*coverage:*)
      pkg="$(echo "$line" | awk '{print $2}')"
      pct="$(echo "$line" | sed -E 's/.*coverage: ([0-9.]+)% of statements.*/\1/')"
      case "$pkg" in */internal/mailtest) continue ;; esac
      if awk -v p="$pct" -v f="$FLOOR" 'BEGIN { exit !(p + 0 < f + 0) }'; then
        echo "FAIL coverage floor: $pkg is at $pct%, the floor is $FLOOR%" >&2
        status=1
      fi
      ;;
  esac
done < "$out"

if grep -qE '^(FAIL|---)' "$out"; then
  echo "FAIL: tests failed" >&2
  status=1
fi

if [ "$status" -eq 0 ]; then
  echo "All coverage checks have been met (floor $FLOOR%)."
fi
exit "$status"
