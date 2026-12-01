# docker-portier — русская документация

`docker-portier` упаковывает Docker Compose-развёртывание в переносимый архив
с проверяемым восстановлением. В архив могут войти Compose-файлы, образы,
именованные тома, bind mounts, метаданные и контрольные хеши.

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

По сравнению с обычными скриптами резервного копирования томов Portier
переносит не только данные, но и описание Compose-проекта. По сравнению с
Restic или Borg он не пытается быть системой долгосрочного инкрементального
backup: его сильная сторона — понятная миграция и проверяемое восстановление
одного развёртывания.

| Задача | Portier | Скрипт для томов | Restic/Borg |
|---|---|---|---|
| Перенос одного Compose-проекта | Да | Частично | Не основная задача |
| Compose-файлы и метаданные | Да | Обычно нет | Файлы — да, Docker-связи — нет |
| Образы приложения | Опционально | Обычно нет | Не как Docker inventory |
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

## Опциональный YAML-профиль

YAML не заменяет Compose и не обязателен. Без него CLI полностью работоспособен.
Профиль подключается только явно через `--config`:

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

CLI-флаги имеют приоритет над YAML. Неизвестные поля отклоняются. Секреты не
следует хранить в этом файле.

Образы приложения по умолчанию в архив не включаются. В манифест записываются
их ссылки, digest и источник (`registry` или `build`). Небольшой helper image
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

Справка и версия:

```bash
docker-portier -h
docker-portier -V
```

Версия задаётся на этапе сборки, например:

```bash
go build -ldflags='-X main.version=0.2' -o docker-portier .
```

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

External networks и external volumes не заменяются молча: их нужно подготовить
на целевом хосте. Для баз данных может потребоваться application-native backup
даже после остановки Compose-проекта.

Подробные ограничения переносимости, прав, SELinux, сетей и storage drivers
описаны в [Limitations.md](Limitations.md).

Сведения о Go-библиотеках и лицензиях находятся в
[Thirdparties.md](Thirdparties.md).

## Поддерживаемое окружение

- Docker Engine 24 или новее;
- Docker Compose Plugin v2 или новее;
- legacy-команда `docker-compose` v1 не поддерживается;
- Linux `amd64` или `arm64`;
- доступ к Docker daemon;
- helper image `busybox:1.38.0` — локально или из release bundle.

Фильтрация образов по `--platform` требует Docker Engine API 1.48 или новее.
Без этого флага Portier может переносить варианты платформ, уже находящиеся в
локальном image store.

Release bundles собираются отдельно для `amd64` и `arm64`. В каждый входят
соответствующий бинарник, BusyBox helper tar и `SHA256SUMS`. На хосте без
доступа к registry helper загружается так:

```bash
docker load -i helper/busybox-amd64.tar
```

## Техническая основа и источники

- [Docker volumes: backup, restore и migration](https://docs.docker.com/engine/storage/volumes/);
- [Compose `config`: каноническая модель проекта](https://docs.docker.com/reference/cli/docker/compose/config/);
- [NIST FIPS 180-4: Secure Hash Standard](https://csrc.nist.gov/pubs/fips/180-4/upd1/final) — основа SHA-256;
- [C2SP age specification](https://c2sp.org/age@v1.0.0) — формат опционального шифрования;
- [RFC 8439](https://www.rfc-editor.org/rfc/rfc8439.html) — ChaCha20-Poly1305 AEAD;
- [NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf) — проверка восстановления на альтернативной платформе.
