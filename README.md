# lekalo-go

Языковой адаптер [Lekalo](https://github.com/ichinya/lekalo) для Go-сервисов (рабочее имя адаптера — lekalo-target-go-service).

- Протокол к ядру — lekalo.target process/JSON protocol.
- Задача создания адаптера — [#1](https://github.com/ichinya/lekalo-go/issues/1).
- Общий план отделения — [ichinya/lekalo#241](https://github.com/ichinya/lekalo/issues/241).

## Учебный проект Laravel и Vue

В `tests/fixtures/php-laravel/routes/ui/generated/` хранится клиент планировщика.
Проверить сборку можно командой `go build ./...` из этого каталога. При подготовке
интеграционного теста ядро объединяет клиент с экраном из `lekalo-typescript`.

## Распознавание проектов для `init --adopt`

`crates/discovery` владеет языковыми правилами обнаружения, перенесёнными из
`lekalo-core/src/init/detect.rs`. Эта небольшая Rust-библиотека принимает
байты/значения; обход каталогов, no-follow чтение, проверка путей и ограничения
остаются в хосте. Команды build/test являются предложениями и не исполняются.

```sh
cargo test --locked --manifest-path crates/discovery/Cargo.toml
```

Ядро вызывает самостоятельный процесс `lekalo-go-discovery` по `lekalo/runtime/v1`; копий и Cargo-зависимости на этот пакет в ядре нет. Формат существующего adoption receipt сохраняется.

Полноценного service runtime пока нет: его реализация остаётся в issue #1.

## Установка discovery-сервиса

```sh
cargo install --locked --path crates/discovery --root /your/tools
```

Добавьте `/your/tools/bin` в PATH, укажите `services.discovery/go: {command: [lekalo-go-discovery]}` в `lekalo.yaml` и выполните `lekalo runtime lock`. Операции: `describe`, `discovery.describe`, `discovery.inspect`; входные файлы передаются как данные, процесс не читает проект. [Контракт сервиса](https://github.com/ichinya/lekalo/blob/feat/external-services-241/docs/external-services.md). Сборка сервиса использует `debug=0`, `incremental=false`.

## Нативная проверка контрактов

`lekalo-go-check` получает исходники и правила по протоколу
`lekalo/runtime/v1`. Он использует грамматику Tree-sitter Go 0.25.0 и общий
[модуль SDK](https://github.com/ichinya/lekalo-adapter-sdk/tree/main/sdk/syntax-runtime).
Поддерживает `describe`, `target.version` и `check`, включая факты
`source.declarations/v1` и запросы `lekalo-go.queries/v1` для `source.matches/v1`.

```sh
cargo test --locked --manifest-path crates/runtime/Cargo.toml
cargo install --locked --path crates/runtime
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

The `source.declarations/v1` result lists syntactic declarations with path, kind and name. Rule-specific `source.matches/v1` bindings under `lekalo-go.queries/v1` map each check ID to a Tree-sitter query. Syntax errors produce incomplete evidence. Grammar from tree-sitter-go 0.25.0 (see `runtime/LICENSE.grammar`).

Install the expression generator with `cargo install --locked --path crates/expressions`. Select `services.expressions/go.command: [lekalo-expressions-go]` in the project configuration, lock it, then run `lekalo expressions render FILE --target go`.
