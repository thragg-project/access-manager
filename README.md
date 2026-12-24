# Thragg Access Manager

Сервис хранит организации, Principal, членство, роли и назначения в PostgreSQL. Для внешнего объекта ему нужны только тип и строковый ID в конкретной организации. Существование, принадлежность и бизнес-правила проверяет сервис-владелец.

## Документация API

Запустите `make docs` и откройте [Swagger UI](http://127.0.0.1:8080/). В верхнем списке **Select a definition** выберите нужный API. Просмотр работает локально без базы данных и запущенного Access Manager. Отправка запросов из документации отключена.

- [Публичный API](api/openapi.yml) — `/api/v1`. Например, `GET /me` соответствует `GET /api/v1/me`.
- [Внутренний API](api/internal.yml) — `/internal/v1`. Например, `POST /permissions/check` соответствует `POST /internal/v1/permissions/check`. Общие модели подключены через `$ref` из соседнего файла `openapi.yml`.
- [Событие создания Principal для Profiles](api/asyncapi.yml)

## Запуск тестов

Нужны Go 1.27 и PostgreSQL. Тесты создают временные схемы со случайными именами и удаляют их после выполнения. Тесты запускают HTTP-серверы локально. Внешние сервисы не нужны.

```sh
docker run --rm -d --name access-test-db -p 127.0.0.1:55432:5432 \
  -e POSTGRES_PASSWORD=local-test -e POSTGRES_DB=access_test postgres:16
until docker exec access-test-db pg_isready -U postgres -d access_test; do sleep 1; done
export TEST_DATABASE_URL='postgres://postgres:local-test@127.0.0.1:55432/access_test?sslmode=disable'
make integration
docker stop access-test-db
```

`make test` запускает все пакеты. Без `TEST_DATABASE_URL` интеграционные тесты пропускаются. `make integration` требует URL и включает race detector. `make gen` обновляет код из SQL, OpenAPI и AsyncAPI. Для проверки перед коммитом есть `make format`, `make lint` и `make build`.

## Запуск сервиса

Скопируйте [.env.template](.env.template) в локальный файл `.env`. Задайте URL базы, доверенные источники и внешний идентификатор администратора. Для примеров ниже задайте BOOTSTRAP_EXTERNAL_SUBJECT=demo-admin и RESOURCE_TYPES=project.

```sh
set -a
. ./.env
set +a
go run ./cmd/migrate -with-outbox
go run ./cmd/server
```

Локально приложение слушает HTTP на 127.0.0.1. На отдельном HTTP-порту 8081 доступны `GET /livez` и `GET /readyz`. Readiness проверяет доступ к таблицам приложения и поле `outbox.published_at`. Логи пишутся в JSON. В журнал запросов попадают шаблоны маршрутов без значений заголовков и поисковых строк.

| Переменная | Значение |
|---|---|
| `DATABASE_URL` | URL PostgreSQL. Альтернатива — `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_USERNAME`, `POSTGRES_PASSWORD`, `POSTGRES_DATABASE`, `POSTGRES_SSLMODE` (по умолчанию require). |
| `SERVER_API_PORT`, `SERVER_INTERNAL_PORT` | Порты HTTP для gateway и внутренних клиентов. По умолчанию 8000 и 8001. |
| `IDENTITY_SOURCES` | Список доверенных источников через запятую без пробелов. |
| `BOOTSTRAP_IDENTITY_SOURCE`, `BOOTSTRAP_EXTERNAL_SUBJECT` | Обязательная пара для одного human-администратора. Внешний ID должен быть стабильным. |
| `ALLOW_ORGANIZATION_CREATION` | По умолчанию false. При true любой включённый Principal может создать организацию. |
| `RESOURCE_TYPES` | Типы внешних ресурсов через запятую. При пустом списке разрешены только операции с организациями. Имена соответствуют `^[a-z][a-z0-9_-]{0,63}$`. Имя organization зарезервировано. |

## Граница доверия

Приложение принимает HTTP. В кластере за mTLS и допуск конкретных вызывающих сервисов отвечает инфраструктура Istio. Базовые манифесты не устанавливают эти политики. Перед подключением к сети ограничьте доступ к портам и маршрутам. Любой клиент с прямым доступом к порту gateway может передать заголовки от имени администратора.

| Порт | Разрешённые вызовы |
|---|---|
| 8000 | Только gateway. Маршруты `/api/v1/*` и `POST /internal/v1/principals/resolve`. |
| 8001 | Доверенные бизнес-сервисы. Проверки и список назначений. На запись в `/internal/v1/organizations/{org}/resources/{resourceType}/bindings` и дочерних маршрутах допускайте только владельца соответствующего типа. |
| 8081 | Пробы `/livez` и `/readyz`. |

Gateway удаляет входящие заголовки identity, `X-Actor-Id` и `X-Principal-Id`. После аутентификации он выставляет по одному `X-Identity-Source`, `X-External-Subject` и `X-Principal-Kind` (human либо machine). Внутренний сервис берёт UUID инициатора из доверенного контекста. Приложение проверяет формат identity, доверенный источник, статус Principal, членство и полномочия.

Первый запрос gateway атомарно создаёт Principal или возвращает существующего по паре source и subject. Изменение kind и запросы отключённого Principal отклоняются. Bootstrap применяется только при совпадении настроенной пары с human. Администратор может создавать организации, регистрировать субъектов заранее через `POST /api/v1/principals` и переключать их статус через `PATCH /api/v1/principals/{id}`. Глобального обхода проверок внутри организаций нет.

Пример локального запроса от имени gateway.

```sh
curl \
  -H 'X-Identity-Source: local' -H 'X-External-Subject: demo-admin' \
  -H 'X-Principal-Kind: human' --json '{"name":"Demo"}' \
  http://127.0.0.1:8000/api/v1/organizations
```

## Как выдавать доступ

1. Создатель организации получает членство и роль owner в одной транзакции. Получить собственный UUID можно через `GET /api/v1/me`.
2. В `/api/v1/organizations/{organizationId}` добавьте известного субъекта через `POST /members` с полем `principal_id`. Участие само по себе не выдаёт ролей. Для поиска есть `GET /members?q=...&limit=50&offset=0` по external_subject или точному UUID, до 100 записей.
3. Выберите роль через `GET /roles` или создайте свою через `POST /roles` с полями `name` и `permissions`. Каталог доступен через `GET /api/v1/permissions`. Права одной роли относятся к одному типу ресурса. При создании организации сервис добавляет owner, member и роли reader и editor с префиксом каждого настроенного типа. Для типа, добавленного позже, создайте пользовательскую роль в существующих организациях.
4. Через `POST /bindings` назначайте роли на организацию. Укажите `principal_id`, `role_id`, `resource_type=organization` и UUID этой организации в `resource_id`. Изменение роли доступно через PUT, отзыв через DELETE по ID назначения.
5. Для внешнего объекта сервис-владелец получает организацию из своей базы. Он вызывает `POST /internal/v1/organizations/{organizationId}/resources/{resourceType}/bindings` на порту 8001 с теми же полями и заголовком `X-Actor-Id` с UUID инициатора. Тип ресурса в пути должен совпадать с типом в привязке. Для PUT и DELETE к пути добавляется `/{bindingId}`. При переносе или удалении объекта владелец отзывает старые назначения и исключает повторное использование ID до очистки.
6. `PATCH /members/{principalId}` с `{"enabled":false}` приостанавливает членство. `DELETE /members/{principalId}` удаляет все назначения в этой организации. Повторное добавление начинает с пустого списка.

Владелец организации может управлять назначениями. Само владение не даёт положительного результата при проверке операции над внешним объектом. Для делегирования другим участником нужны `<type>.members.manage` и все выдаваемые права на тот же объект. Системное право `organization.owner` нельзя включить в пользовательскую роль.

## Внутренние проверки

Бизнес-сервис проверяет существование ресурса, сам определяет организацию и решает, как объединять результаты. Например, rag-manager может проверить владение организацией и прямое право на чтение проекта одним запросом. Каждая проверка выполняется в своей области. Для пары Principal и организация в одном пакете используется один снимок назначений.

```sh
curl http://127.0.0.1:8001/internal/v1/permissions/batch \
  -H 'Content-Type: application/json' --data-binary @- <<EOF
{"checks":[
  {"principal_id":"$PRINCIPAL_ID","organization_id":"$ORG_ID","resource_type":"organization","resource_id":"$ORG_ID","permission":"organization.owner"},
  {"principal_id":"$PRINCIPAL_ID","organization_id":"$ORG_ID","resource_type":"project","resource_id":"123","permission":"project.read"}
]}
EOF
```

У владельца организации без прямой привязки на чтение ответ будет `{"allowed":[true,false]}`. Выбор между AND и OR делает вызывающий сервис. Access Manager не вызывает владельца ресурса и не строит иерархию объектов.

- `POST /internal/v1/permissions/check` проверяет одно действие. Для разрешения требуется HTTP 200 и `{"allowed":true}`. Ошибка, таймаут или отсутствие ответа означают запрет.
- `POST /internal/v1/permissions/batch` принимает от 1 до 100 проверок и сохраняет порядок результатов. Если пакет не удалось проверить полностью, отклоните его целиком.
- `POST /internal/v1/resources/accessible` принимает те же поля, что и check, кроме `resource_id`. Возвращает уникальные ID прямых назначений с запрошенным правом. Владелец пересекает их со своими актуальными объектами и применяет собственные правила.
- `GET /internal/v1/organizations/{organizationId}/members/{principalId}/grants` перечисляет назначения и права ролей активного участника. Для решения о доступе используйте check или batch.

## События, аудит и деплой

Для каждого нового human в той же транзакции записывается событие в GoBoX. Отдельный relay публикует в `access-manager.principal` с ключом UUID и заголовком `type=created`. GoBoX v0.0.1 передаёт JSON-строку с сериализованным объектом `{"principal_id":"..."}`. Обработчик Profiles должен идемпотентно создавать профиль по UUID. Доставка и наличие профиля не блокируют авторизацию.

`audit_log` хранит actor_id, время, сущность, операцию, organization_id, principal_id и снимки до и после изменения. Триггеры захватывают и каскадные удаления. Для назначения снимок содержит роль, тип и ID ресурса. При JIT инициатором считается созданный Principal.

База [Kustomize](deploy/kustomization.yaml) содержит API, Service, Job миграций приложения и GoBoX, отдельные Deployment и PodMonitor для relay. Оверлей должен заменить `access-manager-image`, предоставить Secret `access-manager-postgres` с ключами host, port, database, username, password, uri и ConfigMap `access-manager-config` с настройками источников, bootstrap и типов ресурсов. Проверить сборку можно через `kubectl kustomize deploy`.
