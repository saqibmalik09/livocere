#!/bin/sh
# Shared by pre-commit, pre-merge-commit and pre-push.
#
# The `maxlive` branch is the deployed backend + dashboard only. App client
# code (Android, iOS, native core, brand/store identity, release tooling)
# lives on `main`; it must never be committed to or pushed on `maxlive`.
#
# Install once per clone:  git config core.hooksPath .githooks

APP_PREFIX='client-apps/'
ALLOWED='client-apps/admin-web/ client-apps/.gitkeep'

# app_paths <newline-separated paths> -> prints the ones that are app code
app_paths() {
  while IFS= read -r p; do
    [ -z "$p" ] && continue
    case "$p" in
      "$APP_PREFIX"*) ;;
      *) continue ;;
    esac
    ok=0
    for a in $ALLOWED; do
      case "$p" in
        "$a"*) ok=1; break ;;
      esac
    done
    [ "$ok" = 0 ] && printf '%s\n' "$p"
  done
}

fail() {
  echo "" >&2
  echo "✗ maxlive is backend + dashboard only. App client code may not land here:" >&2
  printf '%s\n' "$1" | sed 's/^/    /' >&2
  echo "" >&2
  echo "  App code belongs on 'main'. Commit it there, or drop these paths from this change." >&2
  echo "  (client-apps/admin-web is the dashboard and is allowed.)" >&2
  echo "" >&2
  exit 1
}
