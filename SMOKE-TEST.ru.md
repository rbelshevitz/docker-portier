# Тяжёлый smoke-тест

Сценарий проверяет перенос полноценного Compose-развёртывания. За основу
взяты официальные примеры Docker для Compose и именованных томов (named
volumes); стенд дополнен PostgreSQL, Redis и Nginx. Это позволяет проверить
данные базы, данные Redis в режиме append-only, bind mount, healthcheck и общую
Compose-сеть.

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

В проверочном прогоне релиза использовались 100 000 строк PostgreSQL и 20 000
ключей Redis. Исходный payload занял 572,7 MiB, сжатый архив — 158,2 MiB. Архив прошёл
проверку: 9 контрольных сумм и 8 файлов манифеста. После восстановления
PostgreSQL вернул 100 000 строк, Redis — маркер, Nginx отдал страницу из bind
mount, а все три сервиса перешли в состояние `healthy`.

Размеры зависят от хоста и не являются лимитами совместимости.
