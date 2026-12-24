# Thragg Access Manager

Сервис хранит организации, членство, роли и назначения в PostgreSQL. Субъектом назначения служит UUID Principal из User Manager. Данные IAM, профили и поиск по email принадлежат User Manager. Существование внешнего объекта и его принадлежность организации проверяет владелец ресурса.

## Запуск и API

Один процесс обслуживает [публичный API](api/openapi.yml) на 8000, [внутренний API](api/internal.yml) на 8001 и пробы `/livez`, `/readyz` на 8081. Для локального просмотра двух контрактов запустите `make docs` и откройте [Swagger UI](http://127.0.0.1:8080/).

Используйте **пустую базу**. Начальная миграция заменена, автоматического переноса с v1 нет. Скопируйте [.env.template](.env.template) в `.env`, укажите URL PostgreSQL и UUID администратора из конфигурации User Manager.

```sh
set -a
. ./.env
set +a
go run ./cmd/migrate
go run ./cmd/server
```

| Переменная | Значение |
|---|---|
| `DATABASE_URL` | URL PostgreSQL. Альтернатива — `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_USERNAME`, `POSTGRES_PASSWORD`, `POSTGRES_DATABASE`, `POSTGRES_SSLMODE` |
| `SERVER_HOST`, `SERVER_API_PORT`, `SERVER_INTERNAL_PORT`, `SERVER_HEALTHCHECK_PORT` | Адрес и порты HTTP |
| `LOGGER_LEVEL` | Уровень структурированных логов |
| `BOOTSTRAP_PRINCIPAL_ID` | UUID субъекта, которому разрешено создание организаций. Совпадает с заранее выделенным UUID в User Manager |
| `ALLOW_ORGANIZATION_CREATION` | При true создавать организации может любой прошедший проверку шлюза субъект. По умолчанию false |
| `PERMISSION_FILES` | Пути к доверенным JSON-декларациям через запятую. Без них доступны только встроенные операции |

## Граница доверия

На 8000 допускайте только шлюз. Он удаляет клиентские заголовки идентичности, проверяет вход, вызывает `POST /internal/v1/principals/resolve` в User Manager и подставляет полученный UUID в `X-Principal-Id`. При отказе или сбое шлюз должен остановить запрос. Access Manager получает готовый UUID и проверяет активное членство и назначения. Отключение Principal учитывается при следующем resolve.

На 8001 допускайте только доверенные сервисы. Запись привязок к ресурсу разрешайте только владельцу типа. За mTLS и ограничение доступа к портам и маршрутам отвечает Istio. Прямой доступ к приложению позволяет подменить инициатора.

## Каталог прав

Владелец API объявляет свои операции в `api/permissions.json` как массив строк. Например, User Manager объявляет `organization.users.search` и `organization.users.read`. Первая часть кода задаёт тип ресурса. Владелец вызывает проверку перед операцией. Неизвестный код не даёт доступа. Некорректная декларация или дублирование кода прерывают запуск.

Локальный пример читает файлы из соседних репозиториев. Для независимой сборки Kustomize выполните `make sync-permissions` и включите обновлённые копии в `deploy/catalog` в релиз. При добавлении сервиса укажите его файл в цели Makefile, генераторе ConfigMap и `PERMISSION_FILES` в Deployment. Системные роли создаются по каталогу в момент создания организации. Новые права в существующих организациях назначайте явно.

## Как выдавать доступ

1. Создайте организацию через `POST /api/v1/organizations`. Создатель получит роль owner. Относительные пути ниже начинаются с `/api/v1/organizations/{organizationId}`.
2. Добавьте участника через `POST /members` по `principal_id`. Access Manager не проверяет существование UUID в User Manager. Список `GET /members` содержит только сведения о членстве. Поиск по подтверждённому адресу через `POST /users/search` в User Manager ограничен действующими участниками организации.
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

- `POST /internal/v1/organizations/{organizationId}/members/filter` проверяет право инициатора в организации и оставляет только UUID активных участников из переданного списка до 100 записей. User Manager использует этот вызов для поиска и чтения карточек.

## Аудит и деплой

`audit_log` хранит инициатора, время, сущность, операцию, организацию, UUID участника и снимки до и после изменения. Триггеры захватывают каскадные удаления.

[База Kustomize](deploy/kustomization.yaml) содержит API, Service, каталог и Job миграций приложения. Оверлей задаёт образ `access-manager-image`, Secret `access-manager-postgres` и ConfigMap `access-manager-config`. Перед выпуском новой версии удалите из старого оверлея патчи для relay и миграции outbox. Событие создания человека публикует User Manager. Для проверки выполните `kubectl kustomize deploy`.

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

В CI и при `make test` запускаются только модульные тесты. Для локальных интеграционных тестов укажите `TEST_DATABASE_URL` и запустите `make integration`. Эта команда включает тег `integration` и race detector. `make gen` обновляет код из SQL и OpenAPI. Для проверки перед коммитом есть `make format`, `make lint` и `make build`.
