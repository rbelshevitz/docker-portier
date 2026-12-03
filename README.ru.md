# docker-portier — русская документация

[![CI](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml)
[![Release bundles](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Docker Engine](https://img.shields.io/badge/Docker%20Engine-Compose%20Plugin%20v2-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/install/)

`docker-portier` упаковывает один Docker Compose-проект в переносимый архив с
проверяемым восстановлением и переносит его на другой Linux-хост с Docker.
Архив может содержать Compose-проект, build context, образы, именованные тома,
данные bind mount и метаданные развёртывания.

Portier предназначен для миграции и проверяемого восстановления, а не для
долгосрочного инкрементального резервного копирования вроде Restic или Borg.
Согласованность базы данных по-прежнему требует нативного дампа, snapshot или
явно заданного export hook.

English: [README.md](README.md) · עברית: [README.he.md](README.he.md)

## Практическая ниша

Portier нужен, когда работающий Compose-проект требуется передать на другой
Docker-хост единым проверяемым пакетом развёртывания:

- перенести self-hosted-приложение на новый сервер без ручного воссоздания
  развёртывания;
- доставить приложение в изолированную среду без registry;
- перенести проверенный Compose-проект из staging в production;
- провести тренировку disaster recovery, удалив временный исходный проект и
  восстановив его в отдельный целевой каталог;
- сохранить вместе Compose-файлы, выбранные образы, volumes, данные bind mount
  и метаданные развёртывания, а не переносить их разрозненными файлами.

Portier занимает место между резервным копированием отдельных volumes и
полноценной системой резервного копирования: сохраняет границы одного
развёртывания, проверяет архив до import и защищает целевую систему при rollback.
Он не заменяет нативный backup базы данных, image scanning, мониторинг или
долгосрочное инкрементальное хранение.

## Позиционирование

| Подход | Сильная сторона | Чего не хватает |
|---|---|---|
| Скрипты `docker run`/tar | Быстрое копирование volume или bind mount | Контекста Compose, inventory образов, preflight, verify и rollback |
| Restic/Borg и подобные системы | Инкрементальные файловые backup и retention | Связей Docker, семантики Compose и доставки образов |
| Kubernetes, Swarm и Nomad | Desired state и оркестрация fleet | Лёгкого переноса одного Compose-развёртывания |
| Portier | Один Compose-проект → один переносимый проверяемый архив → безопасное восстановление | Incremental retention, multi-host orchestration и native backup базы данных |

Одной фразой: Portier — это безопасный перенос одного Docker Compose-
развёртывания между Linux-хостами. Это не backup-платформа, не оркестратор и
не «умный `tar`».

## Вопросы и ответы

### Если у меня уже есть `compose.yaml`, зачем нужен Portier?

Compose-файлы описывают задуманный способ развёртывания: сервисы, образы,
монтирования и конфигурацию. Обычно в них нет текущего содержимого именованных
volumes и данных bind mount, локальных слоёв образов, проверяемого манифеста
архива и процедуры отката после частично неудачного восстановления.

Portier переносит развёртывание вместе с выбранным состоянием:

```text
Compose-файлы и конфигурация
+ выбранные образы
+ данные именованных volumes и bind mount
+ манифест и контрольные суммы
+ preflight, поэтапное восстановление и защита от rollback
```

В результате получается переносимый проверяемый пакет развёртывания, а не
просто копия Compose YAML.

### Когда Portier не нужен?

Если проект stateless, все образы доступны в registry и переносить постоянные
данные не требуется, может быть достаточно скопировать Compose-файлы и выполнить
`docker compose up`. Portier нужен, когда состояние развёртывания требуется
перенести вместе с ним, а восстановление — проверить и защитить от частичного
сбоя.

### Является ли Portier инструментом резервного копирования базы данных?

Нет. Portier может захватить файлы базы данных как данные развёртывания, но
согласованность на уровне приложения по-прежнему требует нативного дампа,
согласованного snapshot или явного export hook. Portier обеспечивает перенос
развёртывания и безопасность восстановления этих данных, но не выводит
транзакционную семантику базы данных из Docker.

## Быстрый старт

```bash
docker-portier now
docker-portier plan myapp --project-dir /opt/myapp
docker-portier export myapp --project-dir /opt/myapp \
  --include-images --output /tmp/myapp.portier.tar.zst
docker-portier verify /tmp/myapp.portier.tar.zst
docker-portier preflight /tmp/myapp.portier.tar.zst --target /srv/myapp
docker-portier import /tmp/myapp.portier.tar.zst --target /srv/myapp
```

Подробные флаги и примеры доступны через `docker-portier COMMAND --help`.

| Команда | Назначение |
|---|---|
| `now` | Показать Compose-развёртывания текущего Docker daemon. |
| `plan` | Проверить проект, образы, mounts, volumes и требования хоста. |
| `export` | Создать и проверить переносимый архив. |
| `inspect` | Показать проверенный манифест без изменения хоста. |
| `verify` | Проверить структуру, размеры и SHA-256 архива. |
| `preflight` | Проверить совместимость и конфликты перед import. |
| `import` | Восстановить проект и при необходимости запустить Compose. |
| `status` | Просмотреть журнал прерванного export или import. |

## Безопасность по умолчанию

- Работающий Compose-проект перед export останавливается, если не указан
  `--no-stop`.
- Проект, остановленный Portier, перезапускается после export — в том числе
  после ошибки, если это возможно.
- Перед изменением target `import` проверяет весь архив.
- Существующие каталоги, Compose-проекты, сети и volumes не заменяются молча.
  Для существующих volumes нужен явный snapshot mode; `--clone-volumes`
  восстанавливает данные в новые volumes.
- Отсутствующие не встроенные образы не загружаются без явного `--allow-pull`.
- Внешние volumes и bind mounts отклоняются, а не угадываются и не заменяются.
- После прерывания журналы сохраняются; Portier не возобновляет и не
  перезаписывает незавершённую операцию молча.

Portier нужно запускать на хосте, где работает Docker daemon и находится
файловая система проекта. Export через удалённый Docker context отклоняется:
пути bind mount иначе относились бы к другой машине. Подробные ограничения
SELinux, rootless, storage drivers, сетей, метаданных и баз данных описаны в
[Limitations.md](Limitations.md).

## Compose-проект и данные

Для `export` нужны исходные Compose-файлы. Compose описывает задуманное
развёртывание, а Docker предоставляет фактический список контейнеров, образов,
volumes, mounts и сетей. Portier не генерирует вводящий в заблуждение Compose
файл по данным `docker inspect`.

`.env` и подключённые env/config-файлы копируются по умолчанию. Обычные значения
сохраняются, а похожие на секреты заменяются маркером в незашифрованном архиве.
Используйте `--include-secrets` только для зашифрованного архива; пароль вводит
оператор интерактивно, а в CI его передаёт secret manager через защищённый
`--passphrase-file`. Не указывайте пароль в аргументах командной строки.
Portier не генерирует и не хранит пароль. Тот же пароль нужен для последующих
операций `verify`, `inspect`, `preflight` и `import`.

Образы приложения по умолчанию не встраиваются. Для автономного восстановления
используйте `--include-images`. Helper image `busybox:1.38.0` встраивается
всегда либо должен быть доступен локально, чтобы volumes можно было восстановить
без registry.

Portier экспортирует образы из локального Docker image store, а не из кэша
Buildx. При использовании драйвера Buildx, отличного от `docker`, сначала
выполните `docker buildx build --load`. Флаг `--platform` принимает нейтральные
идентификаторы Docker, например `linux/amd64` и `linux/arm64`, и требует Docker
Engine API 1.48 или новее.

## Архив и совместимость

Стабильный контракт архива описан в [FORMAT.md](FORMAT.md). Это TAR-контейнер,
сжатый Zstandard, с `manifest.json` и `checksums.sha256`; при шифровании
сжатый поток дополнительно защищается форматом `age`.

Требования к target-хосту:

- Docker Engine, Docker CLI и Docker Compose Plugin v2 или новее;
- доступ к Docker daemon;
- Linux `amd64` или `arm64` для бинарника Portier;
- локальный или встроенный helper image `busybox:1.38.0`.

Точную комбинацию Engine/CLI/Compose, storage driver, security mode и платформу
образов нужно проверять через `preflight` и соответствующий smoke-профиль.
Portier не заявляет универсальную совместимость между версиями Docker и
моделями безопасности.

## Тесты и доказательства релизных проверок

Короткий smoke на отдельном временном Docker-хосте запускается так:

```bash
./SMOKE-TEST.sh
```

Тяжёлый сценарий восстановления PostgreSQL/Redis/Nginx описан в
[SMOKE-TEST.ru.md](SMOKE-TEST.ru.md); доступны также [английская](SMOKE-TEST.md)
и [ивритская](SMOKE-TEST.he.md) версии. Release-gate включает rootless, SELinux,
`userns-remap` и потерю/перезапуск изолированного Docker daemon. Доказательства
и воспроизводимые команды приведены в smoke-документации.

Release gate 0.4 прошёл на четырёх подготовленных профилях и включал все
34 сценария повышенного риска. Проверка runtime на ARM64, возобновление
транзакций и восстановление из Docker metadata намеренно отложены; см.
[TODO.md](TODO.md).

Сведения о зависимостях и лицензиях находятся в [Thirdparties.md](Thirdparties.md).
Правила работы в CI/CD, требования к runner и примеры pipeline описаны в
[CI.md](CI.md).

## Разработка

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/docker-portier
```

Release bundles собираются отдельно для Linux `amd64` и `arm64`:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags='-s -w' \
  -o dist/docker-portier-linux-amd64 ./cmd/docker-portier

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -trimpath -ldflags='-s -w' \
  -o dist/docker-portier-linux-arm64 ./cmd/docker-portier
```

Английский обзор находится в `README.md`, русская и ивритская версии — в
`README.ru.md` и `README.he.md`.
