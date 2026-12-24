# Thragg User Manager

Сервис управляет Principal, связью с внешней идентичностью, профилями и настройками. Подтверждённый email можно использовать для поиска среди участников организации. Разрешения и членство проверяет Access Manager.

- [Публичный API](api/openapi.yml) слушает порт 8000 за доверенным шлюзом.
- [Внутренний API](api/internal.yml) слушает порт 8001, вызывать его может только шлюз идентификации.
- [Событие создания Principal](api/asyncapi.yml) публикуется в `user-manager.principal`.
- [Сценарии и границы доступа](docs/api-plan.md) дополняют контракты.

Оба API и пробы `/livez`, `/readyz` на 8081 работают в одном процессе. Для локальной разработки рядом с Access Manager файл `.env.template` задаёт порты 8100, 8101 и 8181. Команда `make docs` запускает Swagger UI на http://127.0.0.1:8080/ без базы данных.

## Локальный запуск

Нужны Go 1.27 и отдельная чистая база PostgreSQL. Пример использует тестовую идентичность. Генерируйте свой UUID и укажите этот же `BOOTSTRAP_PRINCIPAL_ID` в Access Manager до запуска, если этому субъекту разрешено создавать организации.

```sh
cp .env.template .env
set -a
. ./.env
set +a
export BOOTSTRAP_IDENTITY_SOURCE=local BOOTSTRAP_EXTERNAL_SUBJECT=demo-admin
export BOOTSTRAP_PRINCIPAL_ID="$(cat /proc/sys/kernel/random/uuid)"
echo "$BOOTSTRAP_PRINCIPAL_ID"
go run ./cmd/migrate -with-outbox
go run ./cmd/server
```

Для повторного запуска сохраните UUID в локальном `.env`. Первый вошедший пользователь не получает дополнительных прав. При пустой паре bootstrap администратор не назначается. При заданной паре без фиксированного UUID сервис выделит UUID при регистрации. Не подменяйте UUID существующей идентичности в конфигурации.

| Параметр | Назначение |
| --- | --- |
| `DATABASE_URL` | Подключение к PostgreSQL. Альтернатива — `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DATABASE`, `POSTGRES_USERNAME`, `POSTGRES_PASSWORD`, `POSTGRES_SSLMODE` |
| `IDENTITY_SOURCES` | Доверенные источники через запятую. Сопоставление с issuer выполняет шлюз |
| `BOOTSTRAP_IDENTITY_SOURCE`, `BOOTSTRAP_EXTERNAL_SUBJECT` | Необязательная явная пара для администратора human |
| `BOOTSTRAP_PRINCIPAL_ID` | Необязательный фиксированный UUID при первичном создании администратора |
| `ACCESS_MANAGER_URL` | Обязательный базовый адрес внутреннего порта Access Manager, без `/internal/v1` |
| `SERVER_HOST`, `SERVER_API_PORT`, `SERVER_INTERNAL_PORT`, `SERVER_HEALTHCHECK_PORT` | Адрес и порты HTTP |
| `LOGGER_LEVEL` | Уровень структурированных логов |

Вызов от имени тестового шлюза на локальной машине выглядит так.

```sh
curl -fsS -H 'X-Identity-Source: local' -H 'X-External-Subject: demo-admin' \
  -H 'X-Principal-Kind: human' --json '{"name":"Ada","email":"ada@example.org","email_verified":true}' \
  http://127.0.0.1:8101/internal/v1/principals/resolve
```

## Инфраструктура и проверки

В `deploy/` находятся Service, Deployment, Job миграции, отдельный GoBoX relay с префиксом `user-manager` и PodMonitor. Для сборки задайте образ `user-manager-image`, ConfigMap `user-manager-config` с доверенными источниками, Secret `user-manager-postgres` с ключами `host`, `port`, `database`, `username`, `password`, `uri` и адрес Kafka. Для миграции outbox используется контейнер GoBoX. Приложение работает по HTTP, mTLS и допуск по ServiceAccount настраиваются в Istio. Прямой доступ к заголовкам шлюза даёт возможность выдать себя за другого субъекта. Не открывайте порты в обход шлюза.

Скопируйте [декларацию прав](api/permissions.json) в конфигурацию Access Manager до создания организаций. Команда `make sync-permissions` в соседнем репозитории Access Manager обновляет копии для Kustomize.

```sh
make gen
make format
make lint
make test
TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/user_manager?sslmode=disable' make integration
make build
```

В CI и при `make test` запускаются только модульные тесты. Локальная команда `make integration` включает тег `integration` и требует `TEST_DATABASE_URL`. Интеграционные тесты создают одноразовые схемы в тестовой базе.
