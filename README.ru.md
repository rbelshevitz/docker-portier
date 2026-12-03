# docker-portier — русская документация

[![CI](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml)
[![Release bundles](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Docker Engine](https://img.shields.io/badge/Docker%20Engine-Compose%20Plugin%20v2-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/install/)

*Носильщик ваших Docker-развёртываний.*

`docker-portier` упаковывает Docker Compose-развёртывание в переносимый архив
с проверяемым восстановлением. В архив могут войти Compose-файлы, образы,
именованные тома, bind mounts, метаданные и контрольные хеши.

English: [README.md](README.md) · עברית: [README.he.md](README.he.md).

Для запускаемого smoke-теста на отдельном или временном хосте используйте
`./SMOKE-TEST.sh`. Он создаёт временный Compose-проект, выполняет export,
`verify` и target-side `preflight`, проверяет отказ на усечённом архиве,
импортирует данные и проверяет redaction env. При отсутствии Docker или
Compose plugin сценарий корректно пропускается.

Для отдельных reliability-gate проверок запускайте на временной машине
`PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1 ./SMOKE-TEST-ISOLATED-DAEMON.sh`: скрипт
поднимает отдельный Docker Engine и проверяет потерю daemon с последующим
restart. На подготовленных машинах rootless, `userns-remap` или SELinux
запускайте `./SMOKE-TEST-PORTABILITY.sh` с соответствующим профилем, например:

```bash
PORTIER_PORTABILITY_PROFILE=rootless ./SMOKE-TEST-PORTABILITY.sh
```

Эти сценарии opt-in и не перезапускают общий рабочий daemon оператора.

Если README недоступен на рабочем хосте, используйте встроенную справку:
`docker-portier --help`, `docker-portier export --help` и
`docker-portier import --help`. В ней перечислены безопасные значения по
умолчанию для env-файлов, остановки сервисов, проверки архива, существующих
томов и загрузки образов. Для проверки прерванной операции есть
`docker-portier status JOURNAL`.

Его задача — перенести один Compose-проект на другой Linux-хост, восстановить
его без ручной сборки Docker-команд и заранее показать, чего не хватает для
успешного запуска.

## Чем Portier хорош

Portier занимает узкую, но полезную нишу между «сделать tar каталога проекта»
и полноценной системой резервного копирования:

- показывает запущенные Compose-проекты текущего Docker Engine (`now`);
- перед экспортом проверяет проект, тома, bind mounts, образы, свободное
  место, inode и внешние зависимости (`plan`);
- хранит манифест и SHA-256-хеши, а `import` сначала проверяет архив и только
  потом меняет состояние Docker;
- по умолчанию не раздувает архив образами приложения: их можно включить
  отдельно через `--include-images`;
- всегда переносит небольшой вспомогательный образ (helper image), необходимый
  для работы с томами;
- поставляется одним статическим бинарником для Linux `amd64` и `arm64`.
- обрабатывает данные потоково, ограничивает параллелизм и показывает размер
  исходного payload и готового архива;
- подходит для обычного терминала, CI/CD и переноса через air-gapped-среду.

По сравнению с обычными скриптами резервного копирования томов Portier
переносит не только данные, но и описание Compose-проекта. По сравнению с
Restic или Borg он не пытается быть системой долгосрочного инкрементального
резервного копирования: его сильная сторона — понятная миграция и проверяемое
восстановление одного развёртывания.

| Задача | Portier | Скрипт для томов | Restic/Borg |
|---|---|---|---|
| Перенос одного Compose-проекта | Да | Частично | Не основная задача |
| Compose-файлы и метаданные | Да | Обычно нет | Файлы — да, Docker-связи — нет |
| Образы приложения | Опционально | Обычно нет | Не как инвентаризация Docker-образов |
| Проверка перед восстановлением | Да | Зависит от скрипта | Проверка backup, но не Compose-проекта |
| Инкрементальные резервные копии | Нет | Обычно нет | Да |

## Команды

```bash
docker-portier now
docker-portier now --all --json
docker-portier plan myapp
docker-portier export myapp -o myapp.portier.tar.zst
docker-portier inspect myapp.portier.tar.zst
docker-portier verify myapp.portier.tar.zst
docker-portier preflight myapp.portier.tar.zst --target /opt/myapp
docker-portier import myapp.portier.tar.zst
docker-portier export myapp -o myapp.portier.tar.zst.age --encrypt
```

Для `export` нужны исходные файлы Compose. Если команда запускается не из
каталога проекта, укажите каталог с `compose.yaml` (или поддерживаемым
`docker-compose*.yml`) через `--project-dir`:

```bash
docker-portier export protectionmap \
  --project-dir /opt/protectionmap \
  --output protectionmap.portier.tar.zst
```

Portier не пытается молча превратить произвольный набор работающих контейнеров
в сгенерированный Compose-файл: при таком подходе можно потерять build context,
файлы окружения, profiles и внешние ресурсы.

Начинать работу стоит с `now`: команда показывает запущенные Compose-проекты
текущего Docker Engine — их состояние, контейнеры, healthcheck, тома, bind
mounts и сети. Флаг `--all` добавляет остановленные проекты, а `--json` выдаёт
данные для скриптов и CI.

Команда `plan myapp` выполняет предварительную проверку перед экспортом. Она
показывает Compose-файл, Docker-хост, архитектуру, storage driver, свободное
место, свободные inode, найденные образы и тома, bind mounts, предупреждения и
планируемое дерево архива.

`verify` проверяет структуру архива и SHA-256 всех файлов до восстановления.
Перед изменением целевого хоста можно выполнить read-only проверку:
`preflight ARCHIVE --target DIR`. Она проверяет Docker-платформу, storage
driver, свободное место, образы и конфликты ресурсов, но ничего не создаёт и
не меняет. Для автоматизации используйте `--json`.
`import` по умолчанию проверяет архив, восстанавливает и запускает
развёртывание в каталоге `./<project-name>`, ожидая состояния `running` или
`healthy`. Флаг `--target` меняет каталог, `--no-start` оставляет развёртывание
остановленным, а лимит ожидания задаётся через `--wait-timeout`.
Если уже существуют целевой каталог, Compose-проект, сеть или volume, Portier
останавливается с явным safety warning. Он не переименовывает, не переиспользует
и не перезаписывает существующий volume. Продолжать можно только на чистом
target либо явно указав `--force --snapshot-existing-volumes` после проверки
старых данных.
Внешние bind mount — отдельная safety stop: `preflight`/`import` выводит точные
каталоги хоста, которые нужно вручную создать и заполнить данными. Portier не
создаёт угаданные точки монтирования и не заменяет их содержимое.
Если сохранность существующих volumes важнее исходных имён, используйте
`--clone-volumes`. Portier восстановит данные в новые volumes и создаст
`compose.portier-clone.yaml`; запускайте staged deployment с обоими Compose-файлами
и удаляйте старые volumes только после проверки нового deployment.

Не встроенные в архив образы должны быть доступны локально. Флаг
`--allow-pull` явно разрешает Compose загрузить отсутствующие registry-образы
при запуске; встроенные образы всегда проверяются по ID и платформе до
восстановления.

Если обычный `import` завершается ошибкой после начала восстановления,
Portier удаляет созданные этой операцией тома и новый каталог назначения.
При `--force` исходный каталог назначения временно сохраняется и
восстанавливается при ошибке. `--force` не заменяет содержимое уже
существующих Docker-томов. Для транзакционной замены используйте
`--snapshot-existing-volumes`: Portier сначала архивирует старые данные и
восстанавливает snapshot при ошибке import.
Образы, загруженные до последующей ошибки import, намеренно сохраняются и
отмечаются в journal. Portier не выгружает образ автоматически, потому что его
тег мог существовать до начала операции.

Состояние `import` записывается в `<target>.portier-import.journal.json`.
После прерывания журнал остаётся для проверки; Portier не возобновляет и не
перезаписывает такую операцию молча.

Import отказывается использовать имя проекта, для которого уже существуют
Compose-контейнеры. Если Compose не смог запуститься после создания части
контейнеров или сетей, Portier пытается выполнить `compose down
--remove-orphans` без удаления томов, а затем откатывает каталог и созданные
тома.

Проверить прерванную операцию без изменения Docker и файловой системы можно
командой:

```bash
docker-portier status /opt/myapp.portier-import.journal.json
docker-portier status /opt/myapp.portier-import.journal.json --json
```

### Для `export` нужен Compose-проект

`export` работает именно с Compose-развёртыванием и требует исходные файлы
проекта. Они нужны, чтобы сохранить build context, env-файлы, profiles,
описания mounts и внешние ресурсы. Набор работающих контейнеров без исходного
Compose-проекта нельзя надёжно экспортировать как полноценное развёртывание.

Portier использует оба источника: Compose-файлы описывают задуманное
развёртывание, а Docker daemon предоставляет фактическое состояние —
контейнеры, образы, тома, mounts, сети и Docker-метаданные. Одного каталога
проекта недостаточно; одного Docker runtime тоже недостаточно.

Portier намеренно не генерирует Compose-файл молча по данным `docker inspect`:
при такой реконструкции можно потерять смысл развёртывания и получить вводящий
в заблуждение архив. Без исходного проекта используйте `inspect` или `verify`
для уже созданных архивов либо сначала подготовьте Compose-проект вручную.

## Опциональный YAML-профиль

YAML не заменяет Compose и не обязателен для разового запуска. Без него CLI
полностью работоспособен. Профиль хранит только правила формирования архива и
подключается явно через `--config`; источником истины остаётся Compose-файл:

```yaml
version: 1
project_dir: /opt/myapp
output: dist/myapp.portier.tar.zst
include_secrets: false
include_images: false
no_stop: false
stop_timeout: 120
public_env: []
sensitive_env: []
strict_env: false
helper_image: busybox:1.38.0
compression: default
compression_threads: 1
workers: 1
platform: linux/arm64
```

```bash
docker-portier export myapp --config .portier.yaml
```

Поддерживается формат профиля `version: 1`. CLI-флаги имеют приоритет над
значениями из YAML, неизвестные поля отклоняются. Профиль без секретов можно
хранить в репозитории. Файлы с паролями и `.env` в репозиторий помещать не
следует.
Дополнительные ключи профиля: `stop_timeout`, `public_env`, `sensitive_env` и
`strict_env`. Последний классифицирует каждое включённое значение как
чувствительное; списки задают имена или шаблоны env-переменных.

`.env` и указанные Compose env/config-файлы копируются по умолчанию, чтобы
проект можно было найти и восстановить после переноса. При этом Portier
классифицирует отдельные значения: обычные параметры сохраняются, а похожие
на секреты заменяются маркером. Выбранные секреты можно сохранить только при
явном указании (`sensitive_env` или `--sensitive-env`), с
`--include-secrets` и шифрованием архива через `--encrypt`. Если в архиве есть
замаскированные значения, импортируйте его с `--no-start`, внесите секреты на
целевой стороне и запустите Compose вручную.

Образы приложения по умолчанию в архив не включаются. В манифесте фиксируются
их ссылки, digest и источник (`registry` или `build`).
Небольшой helper image
для работы с томами включается всегда, поэтому восстановление томов не требует
доступа к registry на целевом хосте. Для полностью автономного восстановления
самого приложения добавьте `--include-images`:

```bash
docker-portier export myapp \
  --include-images \
  -o myapp.portier.tar.zst
```

В этом режиме сохраняются все необходимые слои образов, включая большие
родительские слои.

### Нюанс с Buildx

Portier сохраняет образы из локального image store Docker, а не из кэша Buildx.
Если используется не `docker`-драйвер Buildx, перед экспортом загрузите образ
в локальное хранилище через `--load`:

```bash
docker buildx build --load -t myapp:local .
docker-portier export myapp --include-images -o myapp.portier.tar.zst
```

Флаг `--push` отправляет результат в registry, но не делает его доступным для
локального экспорта Portier. Результат cache-only сборки сначала нужно загрузить
в image store Docker.

Справка и версия:

```bash
docker-portier -h
docker-portier -V
```

Версия задаётся на этапе сборки, например:

```bash
go build -ldflags='-X main.version=0.4' -o docker-portier .
```

## CI/CD

В CI/CD Portier удобно использовать как последовательность из трёх шагов:

1. `export` создаёт архив и сохраняет его как artifact pipeline;
2. отдельный шаг запускает `verify` и блокирует публикацию повреждённого
   архива;
3. deploy-job передаёт проверенный архив на целевой хост и запускает `import`.

Команда `verify` не требует Docker и не изменяет состояние хоста. Для
восстановления Docker-доступ нужен только deploy-job. Секреты не следует
включать в обычный pipeline через `--include-secrets`, если это отдельно не
разрешено правилами хранения секретов.

Пример для GitHub Actions:

```yaml
- name: Export deployment archive
  run: docker-portier export myapp --config .portier.yaml
- name: Verify deployment archive
  run: docker-portier verify dist/myapp.portier.tar.zst
- uses: actions/upload-artifact@v4
  with:
    name: myapp-portier
    path: dist/myapp.portier.tar.zst
- name: Restore on the deployment host
  run: docker-portier import dist/myapp.portier.tar.zst --target /opt/myapp
```

В GitLab CI укажите архив в `artifacts:paths`, а в следующем job запустите
`docker-portier verify` до восстановления или публикации. Для `export` нужны
Compose-проект и образы, для `import` — Docker Engine на целевом хосте.

Подробный тяжёлый сценарий с PostgreSQL, Redis, Nginx, named volumes и bind
mount описан в [SMOKE-TEST.ru.md](SMOKE-TEST.ru.md) ·
[English](SMOKE-TEST.md) · [עברית](SMOKE-TEST.he.md).

## Что попадает в архив

```text
manifest.json
checksums.sha256
project/
images/images.tar
volumes/<name>.tar
bind-mounts/
metadata/
```

Перед экспортом работающий Compose-проект по умолчанию останавливается, чтобы
получить согласованный снимок данных. Флаг `--no-stop` используйте только
если приложение само обеспечивает согласованность данных.

По умолчанию Portier ждёт graceful stop до 120 секунд; timeout меняется через
`--stop-timeout`. Если контейнер остался запущенным, был убит из-за OOM или
завершился типичным кодом принудительной остановки `137`, экспорт завершается
ошибкой и не объявляет снимок выполненным без признаков принудительного
завершения.

Состояние `export` также записывается в `<архив>.journal.json`. После
прерывания этот журнал остаётся для проверки, а следующий запуск не перезапишет
его молча.

⚡ Остановленный контейнер не означает application-consistent backup базы.
Portier архивирует файлы томов, а не транзакции базы данных. Для PostgreSQL,
MySQL и других stateful-сервисов используйте native dump, явные pre/post-export
hooks или проверенный storage snapshot и отдельно тестируйте восстановление.

Hooks запускаются только явно: `--pre-export-hook` — перед остановкой и
снятием снимка Compose-проекта, `--post-export-hook` — только после проверки
архива и перезапуска исходного проекта. Portier не запускает shell и не
угадывает команды базы данных. В hook передаются `PORTIER_PROJECT_DIR`,
`PORTIER_PROJECT_NAME` и `PORTIER_HOOK_PHASE`; ненулевой код завершения
прерывает операцию и записывается в journal.

Архивы томов сохраняют числовые UID/GID и режимы файлов, если это позволяет
helper и модель безопасности Docker на целевом хосте. Rootless Docker,
`userns-remap` и SELinux могут изменить применение этих ID и labels, поэтому
в целевом окружении нужно отдельно проверить владельцев и метки.

При распаковке Portier проверяет свободное место перед записью каждого
архивного файла. При нехватке места или inode операция прерывается до
завершения восстановления; неполный архив не считается пригодным.

## Шифрование

Шифрование — опциональная функция. Для конкретного архива его можно включить
отдельно:

```bash
docker-portier export myapp -o myapp.portier.tar.zst.age --encrypt
docker-portier verify myapp.portier.tar.zst.age
docker-portier import myapp.portier.tar.zst.age
```

Используется открытый формат `age` и открытые криптографические библиотеки,
а не собственная криптография. В CI используйте `--passphrase-file`.

Не передавайте пароли и ключи в аргументах командной строки. Вводите пароль
интерактивно или передавайте его через защищённый механизм CI.

Portier не является сертифицированным средством защиты информации и не даёт
юридических гарантий. За хранение ключей, выбор режима защиты и соблюдение
требований своей юрисдикции отвечает пользователь.

Файлы `.env` включаются в архив по умолчанию. Обычные настройки вроде `PORT`
сохраняются, а обнаруженные пароли, токены и ключи в незашифрованном архиве
заменяются на `__PORTIER_SECRET_REQUIRED__`. Для точного включения секретных
значений нужны `--include-secrets` и `--encrypt`. Такой архив необходимо
хранить и передавать как резервную копию паролей.

## Ограничения

Не копируйте внутренние каталоги Docker (`/var/lib/docker`, `overlay2`,
`aufs`, `merged`, `upperdir`, `lowerdir`). Portier извлекает данные через
Docker volume mount или bind mount.

Внешние сети и тома не заменяются молча: их нужно подготовить
на целевом хосте. Для баз данных может потребоваться application-native backup
даже после остановки Compose-проекта.

Подробные ограничения переносимости, прав, SELinux, сетей и storage drivers
описаны в [Limitations.md](Limitations.md).

## Методическая основа проверки восстановления

Для быстрого запуска есть короткий smoke-сценарий:

```bash
./SMOKE-TEST.sh
```

Он использует временную BusyBox Compose-фикстуру и проверяет graceful stop,
export, `verify`, target-side `preflight`, отказ на усечённом архиве,
redaction env, шифрование секретов, безопасный отказ заменять существующий
volume без snapshot, snapshot replacement, восстановление volume и rollback
после ошибки запуска Compose, health-check timeout, SIGTERM или ограничения
записи output-архива с проверкой journal.
Запускайте его на отдельном Docker-хосте. Тяжёлый сценарий восстановления с
PostgreSQL/Redis/Nginx описан в [SMOKE-TEST.ru.md](SMOKE-TEST.ru.md), английская
версия — в [SMOKE-TEST.md](SMOKE-TEST.md).

Уровни имеют разное назначение: `go test ./...` проверяет формат и safety logic
без Docker, короткий smoke — обычный операторский путь на реальном daemon,
тяжёлый smoke — восстановление базы, health-check и multi-service deployment.
Одних unit-тестов недостаточно для доказательства Docker rollback или
переносимости rootless/SELinux.

Завершённая матрица RH-проверок release gate и воспроизводимые команды описаны
в разделе [доказательств smoke-проверок](SMOKE-TEST.ru.md#доказательства-release-gate-smoke-тестов).

Portier следует принципу проверки восстановления, описанному в [NIST SP 800-34
Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf):
успешное создание архива ещё не доказывает его пригодность. Архив нужно
проверить и восстановить в отдельной целевой среде. Поэтому тяжёлый smoke-тест
удаляет исходный Compose-проект и его тома, затем импортирует архив и проверяет
состояние сервисов и данные приложения.

Это инженерная методика проверки, а не сертификация NIST и не заявление о
соответствии нормативным требованиям.

Сведения о Go-библиотеках и лицензиях находятся в
[Thirdparties.md](Thirdparties.md).

## Поддерживаемое окружение

- Docker Compose Plugin v2 или новее;
- Docker Engine и Docker CLI;
- Linux с платформой `linux/amd64` или `linux/arm64`;
- legacy-команда `docker-compose` v1 не поддерживается;
- доступ к демону Docker;
- helper image `busybox:1.38.0` — локально или из release bundle.

В большинстве обычных установок Portier не требует запуска от root: достаточно
доступа пользователя к Docker daemon. В стандартной rootful-конфигурации
доступ к `/var/run/docker.sock`, в том числе через группу `docker`, даёт полный
доступ к Docker daemon; такой доступ следует считать эквивалентным root-доступу
к хосту. Это не универсальное правило: rootless Docker и authorization plugins
могут изменить эту модель доступа. Для `export` также нужны права на
чтение Compose-проекта и bind mounts, а для `import` — права на запись в
целевой каталог. Rootless Docker и `userns-remap` могут работать, но права на
файлы и сопоставление UID/GID нужно проверить на целевом хосте.

Portier не заявляет единую минимальную версию Engine: совместимость зависит
также от версий Docker CLI и Compose Plugin. Перед использованием в production
проверьте точное сочетание версий на целевом хосте с помощью integration
smoke-теста.

Фильтрация образов по `--platform` принимает нейтральные идентификаторы Docker
платформы, например `linux/amd64` и `linux/arm64`. Она требует Docker Engine
API 1.48 или новее; такая версия API появилась начиная с Docker Engine 28.0.0.
Без этого флага Portier может переносить варианты платформ, уже находящиеся в
локальном хранилище образов. Для старых сочетаний Engine, CLI и Compose перед
применением в production нужно прогнать smoke-тест на целевом хосте.

Релизные архивы собираются отдельно для `amd64` и `arm64`. В каждый входят
соответствующий бинарник, BusyBox helper tar и `SHA256SUMS`. На хосте без
доступа к registry helper загружается так:

```bash
docker load -i helper/busybox-amd64.tar
```

Для хоста с платформой `linux/arm64` используйте соответствующий release bundle
и helper:

```bash
docker load -i helper/busybox-arm64.tar
```

На изолированном хосте доступ к registry не нужен для helper image, если
загрузить его из release bundle. Образы приложения должны быть либо уже
загружены на целевой хост, либо включены через `--include-images`. Иначе их
нужно заранее перенести из другого доверенного источника и выполнить
`docker load`.

## Техническая основа и источники

- [Docker volumes: backup, restore и migration](https://docs.docker.com/engine/storage/volumes/);
- [Compose `config`: каноническая модель проекта](https://docs.docker.com/reference/cli/docker/compose/config/);
- [NIST FIPS 180-4: Secure Hash Standard](https://csrc.nist.gov/pubs/fips/180-4/upd1/final) — основа SHA-256;
- [C2SP age specification](https://c2sp.org/age@v1.0.0) — формат опционального шифрования;
- [RFC 8439](https://www.rfc-editor.org/rfc/rfc8439.html) — ChaCha20-Poly1305 AEAD;
- [NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf) — проверка восстановления на альтернативной платформе.
