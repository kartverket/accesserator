#!/usr/bin/env bash
# Prints the environment for running accesserator locally (terminal or IDE). config/manager/base/.env is the single
# source of truth, shared with `mise run deploy` (kustomize configMapGenerator). Its values are taken literally, as
# kustomize does, so they can contain spaces and quotes (e.g. JSON), which `. .env` would break on.
#
#   Terminal:  eval "$(scripts/local-env.sh --export)"
#   IDE:       use this script as an executable env file (see .run/Run accesserator.run.xml)
set -euo pipefail

env_file="$(cd "$(dirname "${BASH_SOURCE[0]}")/../config/manager/base" && pwd)/.env"

while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in '' | '#'*) continue ;; esac
  key="${line%%=*}"
  value="${line#*=}"
  if [[ "${1:-}" == "--export" ]]; then
    printf 'export %s=%q\n' "$key" "$value"
  else
    printf '%s=%s\n' "$key" "$value"
  fi
done <"$env_file"
