# grpc-health-dashboard

[![CI](https://github.com/yutaqqq/grpc-health-dashboard/actions/workflows/test.yml/badge.svg)](https://github.com/yutaqqq/grpc-health-dashboard/actions/workflows/test.yml)

Веб-дашборд для мониторинга здоровья gRPC-сервисов в Kubernetes. Визуализирует Liveness/Readiness пробы, latency и error rates в реальном времени.

---

## Проблема каскадных рестартов

Этот инструмент появился после разбора production-инцидента, когда неправильно настроенные k8s-пробы запустили цепную реакцию рестартов, положившую целый уровень сервисов.

Паттерн обманчиво прост:

```
Пик трафика
     │
     ▼
[Сервис под нагрузкой] ──── время ответа растёт
     │
     │ Liveness-проба использует тот же эндпоинт что и Readiness
     │ → liveness timeout
     ▼
Kubernetes убивает под
     │
     │ Новый под ещё не готов
     │ → readiness-проба не проходит
     ▼
Меньше подов в ротации
     │
     └──── оставшиеся поды получают БОЛЬШЕ трафика ────┐
                                                         │
                          ◄──── цикл повторяется ────────┘
```

**Почему это происходит:** когда Liveness и Readiness проверяют один эндпоинт, медленный-но-живой сервис выглядит мёртвым. Kubernetes его убивает. Замена ещё не готова — нагрузка концентрируется на меньшем числе подов, они тормозят сильнее, и цикл повторяется.

**Решение:** разделить семантику проб.

| Проба      | Поле service в gRPC | Что проверяет                                | Падает при                               |
|------------|---------------------|----------------------------------------------|------------------------------------------|
| Liveness   | `""`                | Жив ли процесс?                              | Deadlock, OOM, неустранимая паника       |
| Readiness  | `"readiness"`       | Может ли сервис принимать запросы прямо сейчас? | БД недоступна, зависимости не готовы |

Протокол [`grpc.health.v1`](https://github.com/grpc/grpc/blob/master/doc/health-checking.md) поддерживает несколько именованных сервисов в одном сервере — используйте это.

---

## Архитектура

```
┌─────────────────────────────────────────────┐
│  grpc-health-dashboard                      │
│                                             │
│  ┌─────────────┐    ┌──────────────────┐    │
│  │  Discoverer │───►│  health.Checker  │    │
│  │  (k8s API)  │    │  (gRPC-клиенты)  │    │
│  └─────────────┘    └────────┬─────────┘    │
│                              │ pub/sub       │
│  ┌───────────────────────────▼────────────┐ │
│  │  HTTP-сервер                           │ │
│  │  GET /              → UI (SSE)         │ │
│  │  GET /api/services  → текущий снимок   │ │
│  │  GET /api/stream    → SSE поток        │ │
│  │  GET /metrics       → Prometheus       │ │
│  └────────────────────────────────────────┘ │
└─────────────────────────────────────────────┘
```

---

## Быстрый старт (Docker Compose)

```bash
git clone https://github.com/yutaqqq/grpc-health-dashboard
cd grpc-health-dashboard
docker compose up --build
```

Откройте [http://localhost:8080](http://localhost:8080). Example gRPC-сервис на `:50051` появится сразу.

---

## Деплой в Kubernetes (Helm)

```bash
helm install ghd ./helm/grpc-health-dashboard \
  --namespace monitoring \
  --create-namespace \
  --set dashboard.interval=15s
```

Chart создаёт `ClusterRole` с доступом на чтение `services` и `endpoints` для автодискавери по всем неймспейсам.

### Дискавери сервисов

**Автоматически (по имени порта):**
```yaml
# Любой Service с портом named: "grpc" подхватывается автоматически.
ports:
  - name: grpc
    port: 50051
```

**Явное включение (аннотация):**
```yaml
metadata:
  annotations:
    grpc-health-dashboard/enabled: "true"
```

---

## Запуск локально (без Kubernetes)

```bash
go run ./cmd/dashboard \
  -services payment-svc:default:localhost:50051,order-svc:default:localhost:50052 \
  -interval 5s
```

Формат: `name:namespace:host:port,...`

---

## Конфигурация

| Флаг          | По умолчанию | Описание                                              |
|---------------|--------------|-------------------------------------------------------|
| `-addr`       | `:8080`      | Адрес HTTP-сервера                                    |
| `-kubeconfig` | `""`         | Путь к kubeconfig (пусто = in-cluster)                |
| `-namespace`  | `""`         | Kubernetes namespace для наблюдения (пусто = все)     |
| `-interval`   | `10s`        | Интервал проверки здоровья                            |
| `-services`   | `""`         | Статический список; пропускает k8s-дискавери          |

---

## Prometheus-метрики

| Метрика                         | Тип       | Метки                                     |
|---------------------------------|-----------|-------------------------------------------|
| `grpc_health_checks_total`      | Counter   | `service`, `namespace`, `probe`, `status` |
| `grpc_health_check_latency_ms`  | Histogram | `service`, `namespace`, `probe`           |

Доступны по адресу `/metrics`.

---

## Лицензия

MIT
