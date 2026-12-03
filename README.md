# docker-portier

[![CI](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml)
[![Release bundles](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Docker Engine](https://img.shields.io/badge/Docker%20Engine-Compose%20Plugin%20v2-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/install/)

`docker-portier` packages one Docker Compose deployment into a portable,
checksum-verified archive and restores it on another Linux Docker host.
Archives can contain the Compose project, build context, images, named volumes,
bind-mount data and deployment metadata.

Portier is a migration and verified-restore tool, not an incremental backup
system such as Restic or Borg. Database consistency still requires a
database-native dump, snapshot or explicit export hook.

Русская документация: [README.ru.md](README.ru.md) · עברית: [README.he.md](README.he.md)

## Practical niche

Use Portier when a Compose deployment already works and you need to hand that
deployment to another Docker host as one inspectable, verifiable bundle:

- migrate a self-hosted application to a new server without rebuilding the
  deployment by hand;
- deliver an application to an air-gapped or registry-less environment;
- promote a tested Compose deployment between staging and production hosts;
- rehearse disaster recovery by deleting the disposable source and restoring
  into a separate target;
- preserve the Compose files, selected images, volumes, bind-mounted data and
  deployment metadata together instead of moving them as unrelated files.

Portier sits between a volume-only backup and a full backup platform. It keeps
the deployment boundary explicit, verifies the archive before import and
protects the target during rollback. It does not replace database-native
backup, image scanning, monitoring or long-term incremental retention.

Its value is operational: the archive is inspectable, its contents are
verified before mutation, and high-risk failure paths are exercised rather
than left to an ad-hoc script. This is a migration and restore tool for a
Compose deployment, not a claim that every application-level consistency
property can be inferred from Docker alone.

## Positioning

| Approach | Good at | What it does not provide |
|---|---|---|
| `docker run`/tar scripts | Quickly copying a volume or bind mount | Compose intent, image inventory, preflight, verification and rollback |
| Restic/Borg and similar tools | Incremental file backup and retention | Docker relationships, Compose semantics and image delivery |
| Kubernetes, Swarm and Nomad | Desired state and fleet orchestration | A lightweight way to move one Compose deployment |
| Portier | One Compose project → one portable, verified archive → safe restore | Incremental retention, multi-host orchestration and application-native DB backup |

In one sentence: Portier is a safe way to move one Docker Compose deployment
between Linux hosts. It is not a backup platform, an orchestrator or a smarter
`tar` command.

## Q&A

### If I already have `compose.yaml`, what does Portier add?

Compose files describe the intended deployment: services, images, mounts and
configuration. They do not normally contain the current contents of named
volumes or bind-mounted data, locally available image layers, a verified
archive manifest, or a rollback procedure for a partially failed restore.

Portier moves the deployment together with its selected state:

```text
Compose files and configuration
+ selected images
+ named-volume and bind-mounted data
+ manifest and checksums
+ preflight, staged restore and rollback protection
```

The result is a portable, inspectable deployment bundle rather than a copy of
the Compose YAML alone.

### When do I not need Portier?

If the project is stateless, every image is available from a registry, and no
persistent data must move, copying the Compose files and running `docker
compose up` may be sufficient. Portier is useful when the deployment's state
must move with it and the restore must be verified and protected against
partial failure.

### Is Portier a database backup tool?

No. Portier can capture database files as deployment data, but application-level
consistency still requires a native database dump, a consistent snapshot or an
explicit export hook. Portier provides the deployment transfer and restore
safety around that data; it does not infer database transaction semantics from
Docker.

## Quick start

```bash
docker-portier now
docker-portier plan myapp --project-dir /opt/myapp
docker-portier export myapp --project-dir /opt/myapp \
  --include-images --output /tmp/myapp.portier.tar.zst
docker-portier verify /tmp/myapp.portier.tar.zst
docker-portier preflight /tmp/myapp.portier.tar.zst --target /srv/myapp
docker-portier import /tmp/myapp.portier.tar.zst --target /srv/myapp
```

Use `docker-portier COMMAND --help` for command-specific options and examples.
The most important commands are:

| Command | Purpose |
|---|---|
| `now` | Inventory Compose deployments known to the current Docker daemon. |
| `plan` | Inspect the project, images, mounts, volumes and target requirements. |
| `export` | Create and verify a portable archive. |
| `inspect` | Display a validated archive manifest without changing the host. |
| `verify` | Validate archive structure, sizes and SHA-256 checksums. |
| `preflight` | Check target compatibility and collisions without changing it. |
| `import` | Restore the project and optionally start Compose. |
| `status` | Inspect an interrupted export or import journal. |

## Safety defaults

- Running Compose projects are stopped for export unless `--no-stop` is used.
- Export restarts a project that Portier stopped, including after a failure when
  possible.
- Import verifies the complete archive before changing the target.
- Existing directories, Compose projects, networks and volumes are not silently
  replaced. Existing volumes require explicit snapshot mode; `--clone-volumes`
  restores into new volumes instead.
- Missing non-embedded images are not pulled unless `--allow-pull` is explicit.
- External volumes and bind mounts are refused rather than guessed or replaced.
- Journals remain available after interruption; Portier never resumes or
  overwrites an unfinished operation silently.

Portier must run on the host that owns the Docker daemon and project
filesystem. Export through a remote Docker context is rejected because bind
mount paths would refer to a different machine. See
[Limitations.md](Limitations.md) for filesystem metadata, SELinux, rootless,
storage-driver, network and database limitations.

## Compose projects and data

`export` requires the original Compose files. Compose describes the intended
deployment, while Docker provides the runtime inventory of containers, images,
volumes, mounts and networks. Portier does not reconstruct a misleading
Compose file from `docker inspect`.

`.env` and referenced environment/config files are copied by default. Ordinary
values are preserved; secret-like values are redacted in plaintext archives.
Use `--include-secrets` only with an encrypted archive, and prefer an
interactive passphrase or protected `--passphrase-file`. Never pass passphrases
on the command line. Portier never generates or stores the passphrase: an
operator supplies it at the prompt, or a CI secret manager supplies it through
the protected file. The same passphrase is required for later `verify`,
`inspect`, `preflight` and `import` operations.

Application images are omitted by default. Use `--include-images` for an
offline restore. The helper image `busybox:1.38.0` is always embedded or must
be available locally so volumes can be restored without a registry.

Images are exported from Docker's local image store, not Buildx cache. With a
non-`docker` Buildx driver, use `docker buildx build --load` first. The
`--platform` option accepts Docker identifiers such as `linux/amd64` and
`linux/arm64` and requires Docker Engine API 1.48 or newer.

## Archive and compatibility

The stable archive contract is documented in [FORMAT.md](FORMAT.md). It uses a
Zstandard-compressed TAR container with `manifest.json` and
`checksums.sha256`; encrypted archives wrap the compressed stream with `age`.

Target requirements:

- Docker Engine, Docker CLI and Docker Compose Plugin v2 or newer;
- access to the target Docker daemon;
- Linux `amd64` or `arm64` for the Portier binary;
- a local or embedded `busybox:1.38.0` helper image.

The exact Engine/CLI/Compose combination, storage driver, security mode and
image platform must be checked with `preflight` and the relevant smoke profile.
Portier does not claim universal compatibility across Docker versions or
security models.

## Testing and release evidence

Run the short disposable-host smoke:

```bash
./SMOKE-TEST.sh
```

The heavy PostgreSQL/Redis/Nginx recovery procedure is documented in
[SMOKE-TEST.md](SMOKE-TEST.md), with [Russian](SMOKE-TEST.ru.md) and
[Hebrew](SMOKE-TEST.he.md) versions. The release-gate matrix covers rootless,
SELinux, `userns-remap` and an isolated Docker-daemon loss/restart boundary;
its evidence and reproducible commands are in the smoke document.

The current 0.4 gate passed all four prepared-host profiles and the 34-step
high-risk smoke. ARM64 runtime validation, transaction resume and recovery
from Docker metadata remain deliberately deferred; see [TODO.md](TODO.md).

The reliability claims above are backed by automated tests, fault injection and
prepared-host smoke evidence. They are not a formal proof of correctness, and
archive checksums provide integrity against corruption rather than
authentication of the publisher. Optional manifest signatures are tracked as
future work.

For dependency and license information, see [Thirdparties.md](Thirdparties.md).
For pipeline behavior, permissions and CI examples, see [CI.md](CI.md).

## Development

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/docker-portier
```

Release bundles are built separately for Linux `amd64` and `arm64`:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags='-s -w' \
  -o dist/docker-portier-linux-amd64 ./cmd/docker-portier

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -trimpath -ldflags='-s -w' \
  -o dist/docker-portier-linux-arm64 ./cmd/docker-portier
```

The English project overview is this file. Russian and Hebrew translations are
kept in `README.ru.md` and `README.he.md`.
