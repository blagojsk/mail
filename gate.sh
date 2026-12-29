#!/usr/bin/env bash
# Every gate, as GitHub runs only the release and its own security checks:
#   mkdir -p logs && ./gate.sh > logs/check.log 2>&1
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
mkdir -p logs
step() { printf '\n==> %s\n' "$*"; }

JAVA_HOME=$(/usr/libexec/java_home -v 25 2>/dev/null || true)
if [ -z "$JAVA_HOME" ] || ! "$JAVA_HOME/bin/java" -version 2>&1 | grep -qE 'version "25[."]'; then
  echo "JDK 25 not found: /usr/libexec/java_home -v 25 must resolve to a JDK 25; the gate does not fall back." >&2
  exit 1
fi
export JAVA_HOME

if [ "${1:-}" != --heavy ]; then
  step "gofmt, vet, staticcheck"
  unformatted=$(cd golang && "$(go env GOROOT)/bin/gofmt" -l .)
  if [ -n "$unformatted" ]; then echo "gofmt would rewrite:"; echo "$unformatted"; exit 1; fi
  (cd golang && go vet ./... && go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...)

  step "java formatting"
  (cd java && ./mvnw -B -ntp -q spotless:check)

  step "shell scripts and workflows"
  scripts=()
  while IFS= read -r f; do
    if [[ "$f" == *.sh ]] || head -n 1 "$f" | grep -qE '^#!(/usr/bin/env )?(/bin/)?(ba)?sh( |$)'; then
      scripts+=("$f")
    fi
  done < <(git ls-files)
  shellcheck -x -S warning "${scripts[@]}"
  actionlint -shellcheck="shellcheck -S warning"

  step "release decision and the gate scripts"
  .github/scripts/test-release-tag.sh
  .github/scripts/test-central-published.sh
  scripts/test-next-version.sh
  scripts/test-check-columns.sh
  scripts/test-gate-lock.sh
  scripts/test-gate-run.sh

  step "line length"
  scripts/check-columns.sh

  if [ "${1:-}" = --quick ]; then exit 0; fi
  exec scripts/gate-lock.sh ./gate.sh --heavy
fi

step "go test -race with the coverage floor"
(cd golang && RACE=-race scripts/coverage-floor.sh)

step "java build, tests and the JaCoCo floors (whole reactor)"
(cd java && ./mvnw -B -ntp verify)

step "govulncheck"
(cd golang && go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...)

step "every gate passed"
