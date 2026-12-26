# Деплой в Kubernetes (Argo CD, IPv6-only, Cilium)

- `helm/flower-marketplace` — чарт: сервисы, фронтенд, embedder, миграции (Argo Sync-hook, goose),
  Postgres (CloudNativePG), Valkey, RabbitMQ, SereneDB, Silo (S3), Ollama, Gateway API (Cilium,
  cert-manager), CiliumNetworkPolicy, секреты через Vault Secrets Operator.
- `argocd/flower.yaml` — Application для репозитория veter2005/argocd.

Все Service создаются с `ipFamilies: [IPv6]`, сервисы слушают `::`.

## Перед первым sync

1. Операторы в кластере: CloudNativePG, Vault Secrets Operator, cert-manager, Cilium с Gateway API.
2. Vault kv-v2 `kv/k8s/flower/app` с ключами: `JWT_SECRET`, `INTERNAL_API_TOKEN`, `DB_PASSWORD`,
   `RABBITMQ_USER`, `RABBITMQ_PASSWORD`, `RABBITMQ_URL` (`amqp://user:pass@flower-rabbitmq:5672/`),
   `VALKEY_PASSWORD`, `SERENEDB_PASSWORD`, `SERENEDB_URL`
   (`postgres://postgres:pass@flower-serenedb:7890/postgres?sslmode=disable`),
   `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `SMTP_USER`, `SMTP_PASSWORD`.
3. Vault kubernetes-роль `flower` (mount `k0s`) для SA `flower` в namespace `flower`, audience `vault`.
4. DNS `flower-market.online` на адрес Cilium Gateway (AAAA; для IPv4-клиентов нужен NAT46/прокси).
5. `kubectl apply -f deploy/argocd/flower.yaml`.

## Не автоматизировано пока

- Инициализация SereneDB из `scripts/setup.sh` (схема поиска, FDW-сервер, секрет `llm`), бакет в Silo,
  загрузка модели в Ollama (`ollama pull qwen2.5:3b`).
- `TRUSTED_PROXIES` в api-gateway — подставить podCIDR кластера.
