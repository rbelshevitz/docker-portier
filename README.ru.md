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
`import` по умолчанию проверяет архив, восстанавливает и запускает
развёртывание в каталоге `./<project-name>`, ожидая состояния `running` или
`healthy`. Флаг `--target` меняет каталог, `--no-start` оставляет развёртывание
остановленным, а лимит ожидания задаётся через `--wait-timeout`.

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
go build -ldflags='-X main.version=0.2' -o docker-portier .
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

Архив с `--include-secrets` необходимо хранить и передавать как резервную
копию паролей.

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
