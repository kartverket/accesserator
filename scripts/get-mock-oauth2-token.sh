#!/usr/bin/env bash
# Prints an access token issued by mock-oauth2 in the local cluster, for the claims configured in
# config/local/mock-oauth2/config.json. Reaches mock-oauth2 through a temporary port-forward, using the current context
# of the kubeconfig (Chainsaw sets it to the cluster under test).
set -euo pipefail

log="$(mktemp)"
kubectl port-forward -n auth svc/mock-oauth2 :8080 >"$log" 2>&1 &
forward=$!
trap 'kill "$forward" 2>/dev/null || true; rm -f "$log"' EXIT

port=""
for _ in $(seq 50); do
  port="$(sed -nE 's/^Forwarding from 127\.0\.0\.1:([0-9]+) .*/\1/p' "$log" | head -n1)"
  [ -z "$port" ] || break
  kill -0 "$forward" 2>/dev/null || { echo "❌  kubectl port-forward to mock-oauth2 failed:" >&2; cat "$log" >&2; exit 1; }
  sleep 0.2
done
[ -n "$port" ] || { echo "❌  kubectl port-forward to mock-oauth2 did not start" >&2; exit 1; }

# The Host header makes mock-oauth2 issue the token for the issuer the workloads in the cluster see
curl -fsS "http://127.0.0.1:$port/accesserator/token" -H "Host: mock-oauth2.auth:8080" \
  --data-urlencode grant_type=client_credentials \
  --data-urlencode scope=accesserator \
  --data-urlencode client_id=something \
  --data-urlencode client_secret=something |
  jq -er .access_token
