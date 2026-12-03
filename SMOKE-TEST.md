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

## Release-gate smoke evidence

The reliability gate was executed on a separate RHEL 9 Docker host. The
host's existing rootful daemon and deployments were not used for the tests.
The smoke runner required an explicit Docker endpoint and refused the default
`unix:///var/run/docker.sock`.

| Profile | Coverage | Result |
| --- | --- | --- |
| Rootless Docker | Full 34-step smoke: export/import, encrypted and plaintext archives, checksum and truncation rejection, bounded disk/inode failures, SIGTERM recovery, snapshot and clone restore, health-timeout rollback, external bind safety, per-volume restore fault injection and journal inspection | Passed |
| SELinux | The same full smoke against a daemon reporting SELinux security options; bind-mount and restore paths remained explicit and no automatic relabeling was performed | Passed |
| `userns-remap` | The same full smoke against a separate daemon with `--userns-remap=default`; UID/GID mapping and non-root bind-mount access were exercised. A `0600` archive bind mount was correctly rejected, then the disposable test input was made readable and the intended inode boundary passed | Passed |
| Isolated daemon lifecycle | A private Engine with its own socket, data root and exec root was stopped during volume restore, restarted, and its import journal was inspected. Resources left unreachable during daemon loss were removed only after journal verification | Passed |

The release-gate result is four of four checks passed. The lifecycle test did
not stop, restart or clean up resources from the operator's normal Docker
daemon. The remaining TODO items are follow-up compatibility, authenticity,
secret-policy and recovery features rather than release-gate blockers.

### Scope and limits of this evidence

This matrix is the short BusyBox release-gate smoke. The heavy
PostgreSQL/Redis/Nginx recovery scenario was also executed separately; it is
documented in this file but was not repeated for every Docker security profile.
The results do not claim multi-architecture compatibility: `linux/arm64` and
mixed-platform image inventories still require a real arm64 target. They also
do not certify a production deployment or replace application-native database
backup and restore testing.

The reproducible entry points are:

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

When Go is unavailable on the smoke host, `PORTIER_SMOKE_BIN` points to a
Linux/amd64 binary built on the development machine. The scripts use a
temporary project name and verify resource collisions before creating Docker
resources.

### Host package prerequisite

The Portier binary does not require a system `zstd` executable: archive
compression and decompression use the Go library. The smoke scripts additionally
use `tar --zstd` to construct bounded-failure fixtures, so they check for the
`zstd` command before creating Docker resources and print the distribution-
specific installation command:

| Distribution family | Package command |
| --- | --- |
| RHEL, Rocky, AlmaLinux, Fedora | `sudo dnf install -y zstd` |
| Debian, Ubuntu | `sudo apt-get update && sudo apt-get install -y zstd` |
| Alpine | `sudo apk add zstd` |

For a short repeatable smoke with a small BusyBox fixture, run
`./SMOKE-TEST.sh` from the repository root. It additionally checks target-side
`preflight`, truncated-archive rejection, encrypted archive/secret handling,
safe refusal to replace an existing volume without a snapshot, snapshot
replacement, rollback after a Compose startup failure and journal inspection.

The release-gate scenarios are separate: run
`PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1 ./SMOKE-TEST-ISOLATED-DAEMON.sh` for a
private Engine restart/loss test, and run
`PORTIER_PORTABILITY_PROFILE=rootless ./SMOKE-TEST-PORTABILITY.sh` (or
`userns-remap`/`selinux`) on the matching prepared host. It also exercises
rollback after a health-check timeout and SIGTERM during export, plus a bounded
output-write failure. This document remains the heavier recovery procedure for
database and multi-service behavior.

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

An archive with external bind mounts or external volumes is intentionally a
safety stop. The command prints the exact host directories or volume names
that must be prepared manually; it never creates guessed mount points or
silently attaches a different resource.
