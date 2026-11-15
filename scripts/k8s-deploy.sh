#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

PATH="$PWD/bin:$PATH"
CLUSTER=potok
NS=potok
INGRESS_VERSION=controller-v1.15.1
SERVICES=(auth catalog media gateway)

if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  echo "== Создание кластера kind"
  kind create cluster --config deploy/k8s/kind-cluster.yaml --wait 120s
fi
KUBECTL=(kubectl --context "kind-$CLUSTER")

echo "== Ingress-контроллер"
"${KUBECTL[@]}" apply -f \
  "https://raw.githubusercontent.com/kubernetes/ingress-nginx/$INGRESS_VERSION/deploy/static/provider/kind/deploy.yaml" >/dev/null
"${KUBECTL[@]}" -n ingress-nginx rollout status deployment/ingress-nginx-controller --timeout=300s

echo "== Сборка образов и загрузка в кластер"
for svc in "${SERVICES[@]}"; do
  docker build -q -t "potok-$svc:latest" -f "services/$svc/Dockerfile" services >/dev/null
done
docker build -q -t potok-web:latest web >/dev/null
kind load docker-image --name "$CLUSTER" "${SERVICES[@]/#/potok-}" potok-web >/dev/null

echo "== Секрет с ключом подписи JWT"
"${KUBECTL[@]}" create namespace "$NS" --dry-run=client -o yaml | "${KUBECTL[@]}" apply -f - >/dev/null
if ! "${KUBECTL[@]}" -n "$NS" get secret auth-jwt >/dev/null 2>&1; then
  KEY="$(mktemp)"
  trap 'rm -f "$KEY"' EXIT
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$KEY" 2>/dev/null
  "${KUBECTL[@]}" -n "$NS" create secret generic auth-jwt --from-file=private.pem="$KEY"
fi

echo "== Применение манифестов"
"${KUBECTL[@]}" apply -k deploy/k8s
# Образы с тегом latest не перекачиваются автоматически — перезапускаем, чтобы взять свежую сборку.
"${KUBECTL[@]}" -n "$NS" rollout restart deployment "${SERVICES[@]}" web >/dev/null
for d in "${SERVICES[@]}" web; do
  "${KUBECTL[@]}" -n "$NS" rollout status "deployment/$d" --timeout=300s
done

echo
"${KUBECTL[@]}" -n "$NS" get pods
echo
echo "Готово: http://localhost:8088  (сквозная проверка: BASE_URL=http://localhost:8088 make e2e)"
