#!/usr/bin/env bash
# Usage: test-gate-run.sh — self-test of gate-run.sh against a bare origin and a clone of it in a temp directory.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
gr="$here/gate-run.sh"
unset GATE_LOCK_HELD XDG_STATE_HOME
export GATE_LOCK="$tmp/lock"
# Neither the global nor the system git config reaches the test: a commit.gpgsign there would fail every commit.
export HOME="$tmp/home" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
mkdir -p "$HOME"

fails=0
ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; fails=$((fails + 1)); }
expect() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$2', got '$3')"; fi; }
run() { out=$("$@" 2>"$tmp/err") && rc=0 || rc=$?; }
g() { git -C "$tmp/clone" -c user.name=t -c user.email=t@example.com "$@"; }

git init --quiet --bare "$tmp/origin.git"
git clone --quiet "$tmp/origin.git" "$tmp/clone" 2>/dev/null
g checkout --quiet -b master
cat > "$tmp/clone/gate.sh" <<'GATE'
#!/usr/bin/env bash
echo "gate marker line"
echo "gate args=$*"
exit "$(cat "$GATE_EXIT")"
GATE
chmod +x "$tmp/clone/gate.sh"
echo '/logs/' > "$tmp/clone/.gitignore"
g add -A
g commit --quiet -m "chore: the gate"
g push --quiet origin master 2>/dev/null
g checkout --quiet -b feature
echo x > "$tmp/clone/x.txt"
g add -A
g commit --quiet -m "feat: x"
g push --quiet origin feature 2>/dev/null

g checkout --quiet master
echo y > "$tmp/clone/y.txt"
g add -A
g commit --quiet -m "chore: master moves"
g push --quiet origin master 2>/dev/null
g checkout --quiet feature

logs="$tmp/logs"
wts="$tmp/clone/.claude/worktrees"

run env GATE_LOG_DIR="$logs" "$gr" "$tmp/clone" feature
[ "$rc" -ne 0 ] && ok "a branch without master merged in is refused" \
  || bad "a branch without master merged in is refused"
grep -q "merge master first" "$tmp/err" && ok "it says to merge master first" || bad "it says to merge master first"
[ ! -e "$logs" ] && ok "no gate ran, no log" || bad "no gate ran, no log"

g merge --quiet --no-edit master
g push --quiet origin feature 2>/dev/null
sha=$(g rev-parse --short HEAD)

echo 0 > "$tmp/exit"
export GATE_EXIT="$tmp/exit"
run env GATE_LOG_DIR="$logs" "$gr" "$tmp/clone" feature
expect "a passing gate exits 0" 0 "$rc"
echo 7 > "$tmp/exit"
run env GATE_LOG_DIR="$logs" "$gr" "$tmp/clone" feature
expect "the gate's own exit code is returned" 7 "$rc"
grep -q " exit=7 " <<< "$out" && ok "the summary carries the exit code" || bad "the summary carries the exit code"

log=$(sed -n 's/.* log=\([^ ]*\) sha256=.*/\1/p' <<< "$out")
hash=$(sed -n 's/.* sha256=\([0-9a-f]*\)$/\1/p' <<< "$out")
case "$log" in
  "$logs"/clone-"$sha"-*.log) ok "the summary names a log in GATE_LOG_DIR" ;;
  *) bad "log path '$log'" ;;
esac
[ -f "$log" ] && grep -q "gate marker line" "$log" && ok "the log holds the gate's output" \
  || bad "the log holds the gate's output"
if command -v shasum > /dev/null 2>&1; then actual=$(shasum -a 256 "$log" | cut -d' ' -f1)
else actual=$(sha256sum "$log" | cut -d' ' -f1); fi
expect "the summary's sha256 matches the file" "$actual" "$hash"

run env -u GATE_LOG_DIR "$gr" "$tmp/clone" feature
expect "the default log dir run exits with the gate's code" 7 "$rc"
n=$( (find "$HOME/.local/state/gate/gate-logs" -name "clone-$sha-*.log" 2>/dev/null || true) | wc -l | tr -d ' ')
expect "the default log dir is \$HOME/.local/state/gate/gate-logs" 1 "$n"

run env GATE_LOG_DIR="$logs" "$gr" "$tmp/clone" feature --quick
qlog=$(sed -n 's/.* log=\([^ ]*\) sha256=.*/\1/p' <<< "$out")
grep -q "gate args=--quick" "$qlog" && ok "--quick runs ./gate.sh --quick" || bad "--quick runs ./gate.sh --quick"
grep -q " exit=7 quick " <<< "$out" && ok "the summary marks the quick run" || bad "the summary marks the quick run"
grep -q "gate args=$" "$log" && ok "without --quick the gate gets no argument" \
  || bad "without --quick the gate gets no argument"

left=("$wts"/gate-*)
[ ! -e "${left[0]}" ] && ok "the temporary worktree is removed" \
  || bad "the temporary worktree is removed"
[ -z "$(g worktree list | grep "gate-$sha" || true)" ] && ok "git no longer lists it" || bad "git no longer lists it"

run env GATE_LOG_DIR="$logs" "$gr" "$tmp/clone" feature --keep
[ -d "$wts/gate-$sha" ] && ok "--keep leaves the worktree" || bad "--keep leaves the worktree"

if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
