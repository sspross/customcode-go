#!/usr/bin/env bash
# An ast-grep-ignore switches ast-grep rules off for a line, and a bare one
# also silences any ast-grep rule that would flag the comment itself. The
# effect and timer ban and the comment ban both rest on ast-grep rules, so the
# frontend source carries no such comment at all.
set -euo pipefail
cd "$(dirname "$0")/.."

if git grep --untracked -n "ast-grep-ignore" -- 'web/src/*.ts' 'web/src/*.tsx' 'web/e2e/*.ts' 'web/playwright.config.ts'; then
  echo "ast-grep-ignore is not allowed in web/src and web/e2e: it is not a way around the effect and timer ban or the comment ban." >&2
  exit 1
fi
