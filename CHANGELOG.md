# Changelog

Все значимые изменения документируются здесь.
Формат основан на [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

---

## [0.1.0] — 2026-04-22

### Добавлено

- **Проверка здоровья** (`health.Checker`) — опрашивает `grpc.health.v1.Health/Check` для Liveness (`""`) и Readiness (`"readiness"`); injectable dialer для юнит-тестов через `bufconn`
- **Kubernetes-дискавери** (`discovery.KubeDiscoverer`) — находит сервисы по имени порта `grpc` или аннотации `grpc-health-dashboard/enabled: "true"`; поддержка in-cluster и kubeconfig
- **Статический дискавери** — флаг `-services name:namespace:host:port,...` для локального запуска без Kubernetes
- **SSE-стриминг** — real-time push результатов в браузер через Server-Sent Events; авто-переподключение при разрыве
- **Dashboard UI** — однофайловый HTML/JS фронтенд без фреймворков; цветовые карточки сервисов, latency, live-индикатор соединения
- **Prometheus-метрики** — `grpc_health_checks_total` (counter) и `grpc_health_check_latency_ms` (histogram) по service/namespace/probe/status
- **Example-сервис** (`cmd/example`) — минимальный gRPC-сервер реализующий `grpc.health.v1` для локальной демонстрации
- **Docker Compose** — `docker compose up` запускает dashboard + example одной командой
- **Helm-chart** — деплой в Kubernetes с RBAC (ClusterRole на чтение `services`/`endpoints`), настраиваемый namespace и интервал
- **GitHub Actions CI** — `go test -race` + golangci-lint на каждый push
