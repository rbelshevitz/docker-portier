# Тяжёлый smoke-тест

Сценарий проверяет перенос полноценного Compose-развёртывания. За основу
взяты официальные примеры Docker для Compose и именованных томов (named
volumes); стенд дополнен PostgreSQL, Redis и Nginx. Это позволяет проверить
данные базы, данные Redis в режиме append-only, bind mount, healthcheck и общую
сеть Compose.

Источники:

- [модель приложения Docker Compose](https://docs.docker.com/compose/intro/compose-application-model/);
- [тома Docker](https://docs.docker.com/engine/storage/volumes/);
- [примеры Docker Compose](https://github.com/docker/awesome-compose).

Методика восстановления опирается на принцип из [NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf):
нужно проверять восстановление в отдельной целевой среде, а не только создание
архива. Это инженерная методика, а не сертификация NIST.

## Что проверяется

- `plan` видит три сервиса, два именованных тома (named volumes) и один bind mount;
- `export` останавливает проект для согласованного снимка файловой системы;
- образы приложения и helper image можно встроить для восстановления без registry;
- данные PostgreSQL и Redis переживают перенос томов;
- данные из bind mount переносятся вместе с Compose-проектом;
- манифест и SHA-256 проверяются до изменения Docker при `import`;
- после импорта восстанавливаются сеть, зависимости и healthcheck;
- на крупном payload работают сжатие и ограниченный параллелизм томов.

## Доказательства release-gate smoke-тестов

Проверки надёжности были выполнены на отдельном Docker-хосте под управлением
RHEL 9. Его существующий rootful daemon и рабочие deployment’ы в тестах не
использовались. Smoke-runner требовал явно указать Docker endpoint и отказывался
работать с обычным `unix:///var/run/docker.sock`.

| Профиль | Что проверялось | Результат |
| --- | --- | --- |
| Rootless Docker | Полный 34-шаговый smoke: export/import, шифрованный и обычный архивы, проверка checksum и отказ на truncated archive, исчерпание места и inode, SIGTERM recovery, snapshot и clone restore, rollback после health timeout, external bind safety, fault injection после восстановления каждого volume и journal inspection | Пройден |
| SELinux | Тот же полный smoke на daemon, сообщающем SELinux security options; bind-mount и restore проверялись явно, автоматический relabeling не выполнялся | Пройден |
| `userns-remap` | Тот же полный smoke на отдельном daemon с `--userns-remap=default`; проверялись UID/GID mapping и доступ non-root к bind mount. Архив с правами `0600` был корректно отклонён; затем временный входной файл сделали читаемым и проверили целевую inode boundary | Пройден |
| Изолированный жизненный цикл daemon | Отдельный Engine со своими socket, data root и exec root был остановлен во время restore volume, перезапущен, после чего проверен import journal. Ресурсы, оставшиеся недоступными во время потери daemon, удалялись только после проверки journal | Пройден |

Итог release gate: пройдены все четыре проверки. Тест жизненного цикла не
останавливал, не перезапускал и не чистил ресурсы обычного Docker daemon
оператора. Остальные пункты TODO относятся к последующей совместимости,
аутентичности, политике секретов и recovery-функциям, а не к release blocker’ам.

### Объём и ограничения результатов

Эта матрица представляет собой короткий release-gate smoke на BusyBox.
Тяжёлый сценарий восстановления PostgreSQL/Redis/Nginx мы также выполнили
отдельно; он описан в этом документе, но не повторялся для каждого Docker
security profile. Результаты не подтверждают совместимость с несколькими
архитектурами: `linux/arm64` и смешанные image inventories требуют отдельной
проверки на реальном arm64-хосте. Они также не являются сертификацией
production deployment и не заменяют application-native backup/restore для баз
данных.

Воспроизводимые точки запуска:

```bash
PORTIER_SMOKE_DOCKER_HOST=unix:///run/user/1000/docker.sock \
PORTIER_PORTABILITY_PROFILE=rootless ./SMOKE-TEST-RH-SAFE.sh

PORTIER_SMOKE_DOCKER_HOST=unix:///run/user/1000/docker.sock \
PORTIER_PORTABILITY_PROFILE=selinux ./SMOKE-TEST-RH-SAFE.sh

PORTIER_SMOKE_DOCKER_HOST=unix:///var/run/docker-portier-userns.sock \
PORTIER_PORTABILITY_PROFILE=userns-remap ./SMOKE-TEST-RH-SAFE.sh

sudo env PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1 \
  PORTIER_SMOKE_BIN="$PWD/docker-portier" \
  PORTIER_ISOLATED_IMAGE_TAR=/tmp/portier-busybox.tar \
  ./SMOKE-TEST-ISOLATED-DAEMON.sh
```

Если на smoke-хосте нет Go, `PORTIER_SMOKE_BIN` указывает на готовый бинарник
Linux/amd64, собранный на машине разработки. Скрипты используют временное имя
проекта и проверяют коллизии перед созданием Docker-ресурсов.

### Системная зависимость smoke-скрипта

Сам бинарник Portier не требует системной команды `zstd`: сжатие и распаковка
архивов выполняются через Go-библиотеку. Smoke-скрипты дополнительно используют
`tar --zstd` для создания fixtures с ограничением ресурсов, поэтому до создания
Docker-ресурсов проверяют наличие команды `zstd` и выводят команду установки для
обнаруженного дистрибутива:

| Семейство дистрибутивов | Команда установки |
| --- | --- |
| RHEL, Rocky, AlmaLinux, Fedora | `sudo dnf install -y zstd` |
| Debian, Ubuntu | `sudo apt-get update && sudo apt-get install -y zstd` |
| Alpine | `sudo apk add zstd` |

Для короткой повторяемой проверки на небольшой BusyBox-фикстуре запустите
`./SMOKE-TEST.sh` из корня репозитория. Он также проверяет target-side
`preflight`, отказ на усечённом архиве, шифрование архива и секретов,
безопасный отказ заменять существующий volume без snapshot, snapshot
replacement, rollback после ошибки запуска Compose и чтение journal. Этот
тест также проверяет rollback после health-check timeout и SIGTERM во время
export, а также ограничение записи output-архива. Этот документ остаётся
описанием тяжёлого сценария восстановления базы и многосервисного deployment.

Release-gate сценарии запускаются отдельно: на временной машине выполните
`PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1 ./SMOKE-TEST-ISOLATED-DAEMON.sh` для
проверки restart/loss отдельного Engine. На соответствующей подготовленной
машине выполните `PORTIER_PORTABILITY_PROFILE=rootless ./SMOKE-TEST-PORTABILITY.sh`
(или укажите профиль `userns-remap`/`selinux`).

Стенд временный: тестовые файлы и большие данные в репозиторий не добавляются.

English: [SMOKE-TEST.md](SMOKE-TEST.md) · עברית: [SMOKE-TEST.he.md](SMOKE-TEST.he.md).

## Ход теста

Создайте временный каталог с Compose-файлом из [английской версии](SMOKE-TEST.md)
этого документа и добавьте `bind-data/index.html`. Запустите стенд:

```bash
docker compose -p portier-heavy up -d --wait
```

Заполните данные:

```bash
docker compose -p portier-heavy exec -T postgres psql -U portier -d portier -v ON_ERROR_STOP=1 \
  -c "CREATE TABLE smoke_data (id bigint PRIMARY KEY, payload text NOT NULL); \
      INSERT INTO smoke_data SELECT g, md5(g::text) || repeat('x', 256) \
      FROM generate_series(1, 100000) AS g;"

docker compose -p portier-heavy exec -T redis redis-cli set smoke:marker heavy-portier-smoke
```

Выполните планирование, экспорт и проверку:

```bash
docker-portier plan portier-heavy --project-dir .
docker-portier export portier-heavy \
  --project-dir . \
  --output /tmp/portier-heavy.tar.zst \
  --include-images \
  --workers 2 \
  --compression-threads 2
docker-portier verify /tmp/portier-heavy.tar.zst
```

Удалите исходный проект вместе с томами, импортируйте архив в новый каталог и
дождитесь healthcheck:

```bash
docker compose -p portier-heavy down -v --remove-orphans
docker-portier import /tmp/portier-heavy.tar.zst \
  --target /tmp/portier-heavy-restored \
  --wait-timeout 180
```

После восстановления проверьте количество строк PostgreSQL, marker Redis и
страницу Nginx из bind mount:

```bash
cd /tmp/portier-heavy-restored
docker compose -p portier-heavy exec -T postgres psql -U portier -d portier -Atc \
  'SELECT count(*) FROM smoke_data;'
docker compose -p portier-heavy exec -T redis redis-cli get smoke:marker
curl -fsS http://127.0.0.1:18080/
```

В конце удалите восстановленный проект, его тома, архив и временный каталог.

## Результат прогона

В проверочном релизном прогоне использовались 100 000 строк PostgreSQL и 20 000
ключей Redis. Исходный payload занял 572,7 MiB, сжатый архив — 158,2 MiB. Архив прошёл
проверку: 9 контрольных сумм и 8 файлов манифеста. После восстановления
PostgreSQL вернул 100 000 строк, Redis — маркер, Nginx отдал страницу из bind
mount, а все три сервиса перешли в состояние `healthy`.

Размеры зависят от хоста и не являются лимитами совместимости.

Архив с внешними bind mount или external volumes намеренно вызывает safety
stop. Команда выводит точные каталоги хоста или имена volumes, которые нужно
подготовить вручную; она не создаёт угаданные точки монтирования и не
подключает молча другой ресурс.
