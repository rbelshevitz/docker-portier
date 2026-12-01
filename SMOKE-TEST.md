# Heavy smoke test

This scenario exercises a complete Compose deployment transfer. It is based
on Docker's Compose and volume examples, with PostgreSQL, Redis and Nginx added
to cover database data, append-only data, a bind mount, health checks and a
shared Compose network.

References:

- [Docker Compose application model](https://docs.docker.com/compose/intro/compose-application-model/);
- [Docker volumes](https://docs.docker.com/engine/storage/volumes/);
- [Docker Compose samples](https://github.com/docker/awesome-compose).

The recovery approach follows the principle in [NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf): test restoration in a separate target environment, not only archive creation. This is an engineering method, not NIST certification.

## What it proves

- `plan` identifies three services, two named volumes and one bind mount;
- `export` stops the project for a consistent filesystem snapshot;
- application images and the helper image can be embedded for offline restore;
- PostgreSQL and Redis data survive volume capture and restore;
- bind-mounted project data survives project copy and restore;
- the manifest and SHA-256 records are verified before `import` changes Docker;
- Compose networks, dependencies and health checks work after import;
- compression and bounded volume parallelism work on a large payload.

The test is temporary. It does not add a fixture or large data file to this
repository.

Русская версия: [SMOKE-TEST.ru.md](SMOKE-TEST.ru.md) · Hebrew: [SMOKE-TEST.he.md](SMOKE-TEST.he.md).

## Temporary Compose project

```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: portier
      POSTGRES_USER: portier
      POSTGRES_PASSWORD: portier-smoke
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U portier -d portier"]
      interval: 3s
      timeout: 3s
      retries: 20

  redis:
    image: redis:7-alpine
    command: ["redis-server", "--appendonly", "yes"]
    volumes:
      - redisdata:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 3s
      timeout: 3s
      retries: 20

  web:
    image: nginx:1.27-alpine
    ports:
      - "18080:80"
    volumes:
      - ./bind-data:/usr/share/nginx/html:ro
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1/"]
      interval: 3s
      timeout: 3s
      retries: 20

volumes:
  pgdata:
  redisdata:
```

Use pinned digests instead of mutable tags when the test is part of a formal
release gate.

## Test flow

Create the project in a temporary directory, add `bind-data/index.html`, then
start it with:

```bash
docker compose -p portier-heavy up -d --wait
```

Populate the services:

```bash
docker compose -p portier-heavy exec -T postgres psql -U portier -d portier -v ON_ERROR_STOP=1 \
  -c "CREATE TABLE smoke_data (id bigint PRIMARY KEY, payload text NOT NULL); \
      INSERT INTO smoke_data SELECT g, md5(g::text) || repeat('x', 256) \
      FROM generate_series(1, 100000) AS g;"

docker compose -p portier-heavy exec -T redis redis-cli set smoke:marker heavy-portier-smoke
```

Run the read-only plan, export and verify:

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

Remove the source project and its volumes, import into a new target directory,
and wait for health checks:

```bash
docker compose -p portier-heavy down -v --remove-orphans
docker-portier import /tmp/portier-heavy.tar.zst \
  --target /tmp/portier-heavy-restored \
  --wait-timeout 180
```

Verify the restored PostgreSQL row count, Redis marker and bind-mounted page:

```bash
cd /tmp/portier-heavy-restored
docker compose -p portier-heavy exec -T postgres psql -U portier -d portier -Atc \
  'SELECT count(*) FROM smoke_data;'
docker compose -p portier-heavy exec -T redis redis-cli get smoke:marker
curl -fsS http://127.0.0.1:18080/
```

Finally remove the restored project, its volumes, the archive and the temporary
directory.

## Observed run

The release smoke run used 100,000 PostgreSQL rows and 20,000 Redis keys. It
produced a 572.7 MiB uncompressed payload and a 158.2 MiB compressed archive.
The archive passed verification with 9 checksums and 8 manifest files. After
restore, PostgreSQL returned 100,000 rows, Redis returned the marker, Nginx
served the bind-mounted page, and all three services became healthy.

These sizes are measurements from one host, not compatibility limits.
