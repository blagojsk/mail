#!/usr/bin/env bash
# Usage: test-central-published.sh — self-test of central-published.sh against a fake curl.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
script="$here/central-published.sh"

# The fake answers the status in $tmp/status.<artifact>, default 404; the last argument is the URL.
cat > "$tmp/curl" <<'FAKE'
#!/usr/bin/env bash
url="${*: -1}"
artifact=$(basename "$(dirname "$(dirname "$url")")")
echo "$url" >> "$FAKE_DIR/urls"
if [ -f "$FAKE_DIR/status.$artifact" ]; then cat "$FAKE_DIR/status.$artifact"; else printf 404; fi
FAKE
chmod +x "$tmp/curl"
export FAKE_DIR="$tmp" CURL="$tmp/curl"

fails=0
ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; fails=$((fails + 1)); }
expect() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$2', got '$3')"; fi; }
run() { rm -f "$tmp"/status.* "$tmp/urls"; out=$(env "$@" "$script" 2>"$tmp/err") && rc=0 || rc=$?; }
status() { printf '%s' "$2" > "$tmp/status.$1"; }
run_with() { out=$(VERSION=1.2.3 "$script" 2>"$tmp/err") && rc=0 || rc=$?; }

run VERSION=1.2.3
expect "none present: deploy" "0 deploy=true" "$rc $out"

rm -f "$tmp"/status.*
status mail 200; status mail-core 200; status mail-smtp 200
run_with
expect "all present: skip the deploy" "0 deploy=false" "$rc $out"
grep -q "skipping the deploy" "$tmp/err" && ok "says it skips" || bad "says it skips"

rm -f "$tmp"/status.*
status mail 200; status mail-smtp 200
run_with
expect "some present: exit 1, nothing on stdout" "1 " "$rc $out"
grep -q "net.simonovski:mail net.simonovski:mail-smtp have it, net.simonovski:mail-core do not" "$tmp/err" \
  && ok "names both sets" || bad "names both sets: $(cat "$tmp/err")"
grep -q "^::error::1.2.3 is partially published" "$tmp/err" && ok "is a workflow error" || bad "is a workflow error"

rm -f "$tmp"/status.*
status mail 200; status mail-core 500
run_with
expect "a 500: exit 1" "1 " "$rc $out"
grep -qF "HTTP 500 for https://repo1.maven.org/maven2/net/simonovski/mail-core/1.2.3/mail-core-1.2.3.pom" "$tmp/err" \
  && ok "names the status and the URL" || bad "names the status and the URL: $(cat "$tmp/err")"

rm -f "$tmp"/status.*
status mail 000
run_with
expect "a 000: exit 1" "1 " "$rc $out"
grep -q "HTTP 000" "$tmp/err" && ok "names the 000" || bad "names the 000"

rm -f "$tmp/urls" "$tmp"/status.*
run_with
expect "the three poms are asked, in order" \
  "https://repo1.maven.org/maven2/net/simonovski/mail/1.2.3/mail-1.2.3.pom
https://repo1.maven.org/maven2/net/simonovski/mail-core/1.2.3/mail-core-1.2.3.pom
https://repo1.maven.org/maven2/net/simonovski/mail-smtp/1.2.3/mail-smtp-1.2.3.pom" "$(cat "$tmp/urls")"

out=$(env -u VERSION "$script" 2>"$tmp/err") && rc=0 || rc=$?
[ "$rc" -ne 0 ] && ok "VERSION unset fails" || bad "VERSION unset fails"
grep -q "VERSION" "$tmp/err" && ok "names VERSION" || bad "names VERSION"

if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
