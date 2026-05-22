#!/usr/bin/env bash
set -euo pipefail

K8S_DIR="${K8S_DIR:-k8s}"
KUBECONFORM_IMAGE="${KUBECONFORM_IMAGE:-ghcr.io/yannh/kubeconform:latest}"

if command -v kubeconform >/dev/null 2>&1; then
  kubeconform -strict -summary "$K8S_DIR"
  exit 0
fi

if command -v docker >/dev/null 2>&1; then
  docker run --rm \
    -v "$PWD":/workspace \
    -w /workspace \
    "$KUBECONFORM_IMAGE" -strict -summary "$K8S_DIR"
  exit 0
fi

if command -v kubectl >/dev/null 2>&1; then
  kubectl apply --dry-run=client --validate=false -f "$K8S_DIR"
  exit 0
fi

echo "kubeconform is not installed and Docker is unavailable for validation fallback." >&2
exit 1
