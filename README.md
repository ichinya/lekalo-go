# lekalo-go

Языковой адаптер [Lekalo](https://github.com/ichinya/lekalo) для Go-сервисов (рабочее имя адаптера — lekalo-target-go-service).

- Протокол к ядру — lekalo.target process/JSON protocol.
- Задача создания адаптера — [#1](https://github.com/ichinya/lekalo-go/issues/1).
- Общий план отделения — [ichinya/lekalo#241](https://github.com/ichinya/lekalo/issues/241).

## Учебный проект Laravel и Vue

В `tests/fixtures/php-laravel/routes/ui/generated/` хранится клиент планировщика.
Проверить сборку можно командой `go build ./...` из этого каталога. При подготовке
интеграционного теста ядро объединяет клиент с экраном из `lekalo-typescript`.

## Сборка и тесты

В корне репозитория выполните команды с Go 1.23 или новее.
Для сборки `lekalo-go-check` нужны cgo и компилятор C для Tree-sitter.

```sh
go mod verify
go test ./...
go install ./cmd/...
```

Добавьте каталог `GOBIN` в `PATH`. По умолчанию это `$(go env GOPATH)/bin`.
Готовые программы читают один запрос `lekalo/runtime/v1` со стандартного
ввода и возвращают один ответ. Им не нужен установленный Go для работы.

## Распознавание проектов для `init --adopt`

`lekalo-go-discovery` извлекает имя модуля из `go.mod` и до 64 участников
из одиночных и сгруппированных директив `use` в `go.work`. При ошибке разбора
`go.work` сервис пропускает сведения о рабочем пространстве.
Хост отвечает за обход каталогов, чтение файлов
и проверку путей. Сервис возвращает предложенные команды сборки и тестов
без запуска процессов. Формат результата `init --adopt` сохраняется.

Для установки только этого сервиса достаточно `go install ./cmd/lekalo-go-discovery`.
Сборка работает и при `CGO_ENABLED=0`.

В `lekalo.yaml` используйте блочный YAML. Если раздел `services` уже есть,
добавьте в него `discovery/go`.

```yaml
schema: lekalo/runtime-config/v1
services:
  discovery/go:
    command:
      - lekalo-go-discovery
```

Выполните `lekalo runtime lock` и `lekalo runtime check`. Сервис поддерживает `describe`, `discovery.describe` и `discovery.inspect`. Он получает входные файлы как данные и не читает проект. [Контракт сервиса](https://github.com/ichinya/lekalo/blob/main/docs/external-services.md).

## Нативная проверка контрактов

`lekalo-go-check` получает исходники и правила по протоколу
`lekalo/runtime/v1`. Он использует грамматику Tree-sitter Go 0.25.0 через Go-привязки.
Поддерживает `describe`, `target.version` и `check`, включая факты
`source.declarations/v1` и запросы `lekalo-go.queries/v1` для `source.matches/v1`.

```sh
go install ./cmd/lekalo-go-check
```

Добавьте бинарник в PATH и укажите команду в `lekalo.yaml`.

```yaml
schema: lekalo/runtime-config/v1
components:
  app:
    path: app
    runtime:
      command:
        - lekalo-go-check
    rules:
      - path:rules
```

Укажите каталог своего пакета правил. Выполните `lekalo runtime lock`,
затем `lekalo runtime check`.

## Git package

The Git source `gh/ichinya/lekalo-go` also selects `lekalo-go-check` from PATH. Install it as above before running `lekalo runtime lock`. Existing locks retain the old commit until you update them.

The `source.declarations/v1` result lists syntactic declarations with path, kind and name. Both defined types and type aliases use the kind `type`. Rule-specific `source.matches/v1` bindings under `lekalo-go.queries/v1` map each check ID to a Tree-sitter query. Syntax errors produce incomplete evidence. Grammar from tree-sitter-go 0.25.0 (see `runtime/LICENSE.grammar`).

## Генератор выражений

Установите `go install ./cmd/lekalo-expressions-go` и добавьте `expressions/go`
в раздел `services`. Генератор можно собрать с `CGO_ENABLED=0`.

```yaml
schema: lekalo/runtime-config/v1
services:
  expressions/go:
    command:
      - lekalo-expressions-go
```

Выполните `lekalo runtime lock`, `lekalo runtime check` и `lekalo expressions render FILE --target go`.
