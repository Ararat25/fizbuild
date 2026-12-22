# ФизBuild

ФизBuild предназначен для приёма и проверки студенческих работ. Студент отправляет архив, система сохраняет файл, синхронно проверяет его и возвращает отчёт. Преподаватель получает сводку по заданию. Авторизации нет, роли студента и преподавателя условные.

## Оглавление

1. [Требования](#требования)
2. [Запуск](#запуск)
3. [Архитектура](#архитектура)
4. [Сценарий](#сценарий)
5. [Сбои](#сбои)
6. [Алгоритм](#алгоритм)
7. [API](#api)
8. [Проверка](#проверка)
9. [UI](#ui)
10. [Postman](#postman)
11. [Тесты](#тесты)
12. [Стек](#стек)
13. [ИИ](#ии)

## Требования

* Go 1.26.1 или новее.
* Свободные порты 8080, 8081 и 8082.
* Windows, Linux или macOS.
* Docker не нужен.
* Внешние базы и сервисы не нужны. SQLite и каталоги данных создаются автоматически.

## Запуск

Открой три терминала в корне проекта.

Терминал 1
```powershell
go run ./cmd/store
```

Терминал 2
```powershell
go run ./cmd/analyze
```

Терминал 3
```powershell
go run ./cmd/gateway
```

Store и Analyze можно запускать в любом порядке. Gateway лучше запускать последним. Без переменных окружения сервисы слушают порты 8081, 8082 и 8080. Данные пишутся в `data/store`, `data/gateway.db` и `data/analyze.db`. Каталог `data` исключён из git.

При первом запуске Go скачает зависимости. Остановка сервисов выполняется сочетанием Ctrl+C.

При необходимости настройки меняются переменными окружения `STORE_ADDR`, `ANALYZE_ADDR`, `GATEWAY_ADDR`, `STORE_DATA_DIR`, `GATEWAY_DB_PATH`, `ANALYZE_DB_PATH`, `STORE_URL`, `ANALYZE_URL`, `MAX_UPLOAD_BYTES` и `LOG_LEVEL`. Значения по умолчанию подходят для локального запуска.

## Архитектура

Проект состоит из трёх процессов.

* Store хранит и выдаёт файлы по ID. Он не знает о студентах, заданиях и проверках.
* Analyze проверяет архивы и хранит отчёты по `submission_id`. Он не знает о Store и реестре сдач.
* Gateway принимает запросы клиентов, ведёт реестр сдач, вызывает Store и Analyze и собирает сводку.

У Gateway и Analyze свои базы SQLite. Store хранит файлы на диске. Сервис не читает чужую базу. Общение идёт только по HTTP, синхронно, в формате JSON. Gateway не хранит статус проверки, его выводят по наличию отчёта.

Store пишет файл атомарно через временный файл и переименование, считает размер и SHA256. SQLite работает в режиме WAL с одним соединением. Логи пишутся в JSON через `log/slog`, в логах запросов есть идентификатор запроса.

Внутри каждого сервиса код разделён на слои `domain`, `usecase`, `adapter` и `cmd`. Зависимости направлены внутрь.

Обмен между сервисами

* Сохранение файла. Gateway вызывает `POST /artifacts` в Store и получает `id`, `size_bytes` и `sha256`.
* Проверка. Gateway вызывает `PUT /reports/{submission_id}` в Analyze и передаёт байты файла.
* Сводка. Gateway вызывает `GET /reports?submission_id=...` в Analyze пачками до 100 ID.
* Повторная проверка. Gateway вызывает `GET /artifacts/{id}` в Store и `PUT /reports/{submission_id}` в Analyze.
* Компенсация. При ошибке записи в реестр Gateway вызывает `DELETE /artifacts/{id}` в Store.

Контракты API лежат в `api/gateway.yaml`, `api/store.yaml` и `api/analyze.yaml`.

## Сценарий

1. Студент отправляет `POST /submissions` с полями `student_id`, `assignment_id` и файлом.
2. Gateway проверяет поля и размер файла. По умолчанию файл не больше 10 MiB.
3. Gateway вызывает Store и сохраняет файл. Store возвращает `artifact_id`.
4. Gateway создаёт запись в реестре сдач.
5. Gateway передаёт те же байты в Analyze через `PUT /reports/{submission_id}`.
6. Analyze выполняет проверки и сохраняет отчёт.
7. Gateway возвращает 201 с объектами `submission` и `report`.

Преподаватель вызывает `GET /assignments/{assignment_id}/reports`. Gateway берёт сдачи из реестра, запрашивает отчёты у Analyze и собирает сводку. Новые сдачи идут первыми. Флаг `latest_only=true` оставляет последнюю сдачу каждого студента, студенты сравниваются по `student_id`. Счётчики `total`, `passed`, `failed` и `pending` согласованы, `total` равен сумме трёх остальных.

Статус проверки не хранится в реестре. Если отчёт в Analyze есть, сдача получает статус `analyzed`. Если отчёта нет, статус `analysis_pending`. Поэтому реестр и Analyze не расходятся по статусу. Повторная отправка создаёт новую сдачу. Повторная проверка идемпотентна, Analyze заменяет отчёт по `submission_id`.

## Сбои

* Store недоступен при сдаче. Gateway возвращает 503 `store_unavailable`, запись в реестр не создаётся.
* Analyze недоступен после сохранения. Файл и запись остаются. Gateway возвращает 503 `analysis_unavailable` и передаёт `submission_id` и статус `analysis_pending`. Повторная проверка запускается через `POST /submissions/{id}/analysis`.
* Analyze недоступен при запросе отчёта или сводки. Gateway возвращает 503 `analysis_unavailable` без частичного ответа.
* Store недоступен при повторной проверке. Gateway возвращает 503 `store_unavailable`.
* Файл сдачи не найден в Store при повторной проверке. Gateway возвращает 500 `internal`, подробности пишет в лог.
* Не удалось записать сдачу в реестр после сохранения файла. Gateway пытается удалить файл и возвращает 500 `internal`.

Таймауты вызовов Store и Analyze равны 5 и 10 секундам. Автоматических повторов и circuit breaker нет. Клиент повторяет запрос явно.

## Алгоритм

Analyze не запускает чужой код и не распаковывает архив на диск. Он читает zip в память и выполняет шесть проверок по порядку. Все проверки обязательны. Поле `success` истинно только если прошли все шесть.

1. `non_empty_file` проверяет, что размер файла больше нуля.
2. `valid_zip` проверяет, что архив открывается и содержит хотя бы один файл.
3. `safe_archive` проверяет пути и лимиты. Запрещены пути с `..` и абсолютные пути. Записей не больше 5000. Суммарный распакованный размер не больше 100 MiB.
4. `has_sources` ищет файл с исходным кодом. Поддерживаются `.go`, `.py`, `.java`, `.kt`, `.c`, `.cc`, `.cpp`, `.cxx`, `.h`, `.hpp`, `.cs`, `.js`, `.ts`, `.rs`, `.rb`, `.php`, `.swift` и `.scala`.
5. `has_readme` ищет README в корне архива или в каталоге первого уровня. Подходят `README`, `README.md`, `README.txt` и `README.rst` без учёта регистра.
6. `readme_not_empty` проверяет, что в README не меньше 10 непробельных символов. Читается не больше 64 KiB.

Каталоги, `__MACOSX/` и файлы с именем на точку не учитываются.

Проверки дешёвые и детерминированные. Код студента не выполняется, поэтому проверка безопасна. Архив не распаковывается на диск, поэтому zip slip и zip bomb ограничены лимитами. Пустой файл допустим и получает красный отчёт. Красный отчёт не считается ошибкой HTTP.

## API

Публичный API Gateway

* `POST /submissions` принимает сдачу и сразу запускает проверку.
* `GET /submissions/{id}` отдаёт факты о сдаче.
* `GET /submissions/{id}/report` отдаёт отчёт о проверке.
* `POST /submissions/{id}/analysis` повторяет проверку.
* `GET /assignments/{assignment_id}/reports` отдаёт сводку по заданию.
* `GET /healthz` проверяет живость Gateway.

Внутренний API Store

* `POST /artifacts` сохраняет файл.
* `GET /artifacts/{id}` отдаёт файл.
* `DELETE /artifacts/{id}` удаляет файл.
* `GET /healthz` проверяет живость Store.

Внутренний API Analyze

* `PUT /reports/{submission_id}` проверяет файл и сохраняет отчёт.
* `GET /reports/{submission_id}` отдаёт отчёт.
* `GET /reports?submission_id=...` отдаёт пачку отчётов.
* `GET /healthz` проверяет живость Analyze.

Любая ошибка приходит в JSON с полями `error`, `code`, `message` и `details`. Код ошибки стабилен, сообщение понятно клиенту. Для 500 `internal` внутренние детали пишутся только в лог.

Сущности задания нет, поэтому сводка по неизвестному заданию возвращает 200 с пустым списком `items`.

## Проверка

Запусти сервисы и выполни команды в отдельном терминале. Команды даны для PowerShell. На Linux и macOS используй `curl` вместо `curl.exe`.

Проверка живости
```powershell
curl.exe http://localhost:8080/healthz
curl.exe http://localhost:8081/healthz
curl.exe http://localhost:8082/healthz
```
Каждый сервис должен вернуть `{"status":"ok"}`.

Подготовь архив с README и исходником.
```powershell
New-Item -ItemType Directory -Force src | Out-Null
Set-Content src/README.md "Homework project for the FizBuild demo."
Set-Content src/main.go "package main`n`nfunc main() {}"
Compress-Archive -Path src/* -DestinationPath work.zip -Force
```

Зелёная сдача
```powershell
curl.exe -F "student_id=ivanov.ia" -F "assignment_id=hw2" -F "file=@work.zip" http://localhost:8080/submissions
```
Ответ 201 содержит `submission` и `report`. У зелёного отчёта все шесть проверок имеют `passed=true`, а `success=true`.

Дальше подставь `submission.id` из ответа.
```powershell
curl.exe http://localhost:8080/submissions/<id>
curl.exe http://localhost:8080/submissions/<id>/report
curl.exe "http://localhost:8080/assignments/hw2/reports"
curl.exe "http://localhost:8080/assignments/hw2/reports?latest_only=true"
```

Красная сдача с пустым файлом
```powershell
New-Item -ItemType File empty.zip -Force | Out-Null
curl.exe -F "student_id=petrova.ma" -F "assignment_id=hw2" -F "file=@empty.zip" http://localhost:8080/submissions
```
Ответ 201 содержит `success=false`. Проверки `non_empty_file` и `valid_zip` не проходят, остальные получают `passed=false` и `details` с текстом `пропущено: архив не открыт`.

Проверка недоступности Analyze
1. Останови Analyze.
2. Отправь новую сдачу. Gateway вернёт 503 `analysis_unavailable` и `details.submission_id`.
3. Запусти Analyze снова.
4. Выполни повторную проверку.
```powershell
curl.exe -X POST http://localhost:8080/submissions/<id>/analysis
```

Проверка недоступности Store
1. Останови Store.
2. Отправь новую сдачу. Gateway вернёт 503 `store_unavailable`.
3. Запусти Store снова.
4. Убедись, что сводка по заданию не содержит отклонённую сдачу.

## UI

В Gateway встроена простая веб-страница для ручной проверки. Она доступна на `http://localhost:8080/` после запуска Gateway. Страница не заменяет API и сделана только как дополнение для удобства проверки.

На странице можно

* отправить сдачу и сразу увидеть отчёт;
* посмотреть сдачу и отчёт по ID;
* повторить проверку;
* открыть сводку по заданию, в том числе с `latest_only=true`;
* выбрать готовый тестовый файл, например зелёный архив, пустой файл или архив с опасным путём.

В ответах видны HTTP-статус, `X-Request-ID`, проверки и JSON. Все запросы идут в тот же публичный API Gateway, поэтому ответы и коды ошибок совпадают с `curl` и Postman.

## Postman

Коллекция лежит в `postman/fizbuild.postman_collection.json`. Импортируй её в Postman. В трёх запросах с полем `file` выбери `work.zip` вручную. Postman не хранит файлы в коллекции. Коллекция проверяет статусы, формат ошибок, порядок проверок и счётчики сводки.

## Тесты

Из корня проекта.
```powershell
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
```
`gofmt -l .` ничего не печатает, если форматирование в порядке. Остальные команды должны завершиться без ошибок. Сквозные сценарии лежат в `internal/e2e` и проверяют зелёную и красную сдачу, недоступность Analyze и Store, повторную проверку и сводку. Для `go test -race` нужен компилятор C. Если его нет, достаточно `go test ./...`.

## Стек

* Go 1.26.1
* Стандартная библиотека `net/http`, `log/slog`, `archive/zip` и `database/sql`
* SQLite через `modernc.org/sqlite` без CGO
* `github.com/google/uuid` для идентификаторов
* Postman для демонстрации API
* `go test` для модульных, интеграционных и сквозных тестов

Docker, фреймворки для веба, ORM, брокеры сообщений и внешние базы не используются.

## ИИ

При подготовке проекта ИИ использовался для: 
* написания простого UI
* написания тестов 
* создания коллекции Postman 
* оформления README файла