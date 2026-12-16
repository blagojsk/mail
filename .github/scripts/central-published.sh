#!/usr/bin/env bash
# Which of the three Java artifacts Maven Central already has at VERSION, on stdout: `deploy=true` (none) or
# `deploy=false` (all). Some of them, or any answer but 200 and 404, is an error on stderr and exit 1.
# CURL is replaced by the test.
set -euo pipefail

curl_cmd="${CURL:-curl}"
version="${VERSION:?}"

present=()
missing=()
for artifact in mail mail-core mail-smtp; do
  pom="https://repo1.maven.org/maven2/net/simonovski/${artifact}/${version}/${artifact}-${version}.pom"
  status=$("$curl_cmd" --silent --output /dev/null --write-out '%{http_code}' "$pom") || status=000
  case "$status" in
    200) present+=("net.simonovski:${artifact}") ;;
    404) missing+=("net.simonovski:${artifact}") ;;
    *)
      echo "::error::Maven Central answered HTTP ${status} for ${pom}." >&2
      exit 1
      ;;
  esac
done
if [ "${#present[@]}" -gt 0 ] && [ "${#missing[@]}" -gt 0 ]; then
  echo "::error::${version} is partially published: ${present[*]} have it, ${missing[*]} do not." \
    "Maven Central refuses to overwrite a version, so release the next one." >&2
  exit 1
fi
if [ "${#missing[@]}" -eq 0 ]; then
  echo "All three artifacts are on Maven Central at ${version}: skipping the deploy." >&2
  echo "deploy=false"
else
  echo "deploy=true"
fi
