# docker-portier

[![CI](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml)
[![Release bundles](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Docker Engine](https://img.shields.io/badge/Docker%20Engine-Compose%20Plugin%20v2-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/install/)

*The porter for your Docker deployments.*

**A tool for exporting and restoring Docker Compose deployments as portable, checksum-verified archives.**

`docker-portier` packages a Compose deployment for transfer to another Linux server. Archives can contain the Compose project, build contexts, Docker images, named volumes, bind mounts, metadata and SHA-256 checksums.

Portier focuses on moving one Compose deployment safely and predictably. It is
not a replacement for Restic or Borg as a long-term incremental backup system.
Its practical advantage over a volume-only script is deployment scope: Compose
files, runtime data, optional images, manifest, preflight checks and verified
restore are handled as one workflow.

## Why Portier

- It archives a deployment, not just a directory or a volume: Compose files,
  runtime data, image inventory and Docker metadata stay together.
- `plan` shows risks before export, including missing images, external resources,
  mounts, free space and free inodes.
- `verify` checks the archive manifest and SHA-256 records before `import` makes
  changes to the target host.
- Application images are optional, so routine archives stay smaller. The helper
  image is embedded for offline volume restore.
- Export and compression are streamed, with bounded parallelism for volumes and
  compression workers. Interrupted output is left as an invalid `.partial` file.
- The same archive works in a terminal, a simple CI/CD pipeline or an air-gapped
  transfer workflow. YAML is optional and keeps only repeatable archive policy.

## Commands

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

Start with `now` to inventory Compose deployments known to the Docker host.
It reports project status, containers, health, volumes, bind mounts and
networks. Use `--all` to include stopped projects and `--json` for scripts.
Use `plan` before export for a read-only preflight of one deployment and its
warnings. It also prints the planned archive tree, including images, named
volumes, bind mounts, checksums and restore metadata.
The same report includes free bytes and inodes on the project filesystem.
Archive extraction stops before writing an entry that cannot fit, instead of
silently producing a truncated restore.

`import` verifies, restores and starts the deployment by default. The target
defaults to `./<project-name>`, and startup waits for services to be running or
healthy. Use `--target` for another location, `--no-start` for a staged restore,
or `--wait-timeout` to change the health wait limit in seconds.
If the target directory, Compose project, network or volume already exists,
Portier stops with a prominent safety warning. It does not rename, reuse or
overwrite an existing volume. Continue only with a clean target or explicitly
use `--force --snapshot-existing-volumes` after verifying the old data.
External bind mounts are another safety stop: `preflight`/`import` prints the
exact host directories that must be created and populated manually. Portier
does not create guessed mount points or replace their data.
When preserving existing volumes is more important than keeping their names,
use `--clone-volumes`. Portier restores into new names and writes
`compose.portier-clone.yaml`; start the staged deployment with both Compose
files and keep the old volumes until the new deployment is verified.
Use read-only `preflight ARCHIVE --target DIR` on the destination first when
you need to check Docker platform, storage driver, free space, images and
resource collisions without creating or changing anything. Add `--json` for
automation.

### Compose files are required for export

`export` is intentionally a Compose-deployment operation. It requires the
original Compose project files so Portier can preserve build contexts, env
files, profiles, mount definitions and external resources. A running set of
containers without its Compose project cannot be exported as a complete Portier
deployment.

Portier uses both sources: the Compose files describe the intended deployment,
while the Docker daemon provides the actual runtime state — containers, images,
volumes, mounts, networks and Docker metadata. The project directory alone is
not enough, and the Docker runtime alone is not enough.

Portier does not silently generate a Compose file from `docker inspect` output:
that reconstruction can lose deployment intent and create a misleading archive.
Without the source Compose project, use `inspect` or `verify` for existing
archives, or prepare a Compose project explicitly before running `export`.

Documentation: [README.ru.md — Russian](README.ru.md) · [README.he.md — Hebrew](README.he.md).

For a runnable Docker smoke test on a disposable host, use
`./SMOKE-TEST.sh`. It creates a temporary Compose project, exports it, runs
`verify` and target-side `preflight`, rejects a truncated archive, imports the
deployment and checks restored data plus env redaction. The script skips itself
when Docker or the Compose plugin is unavailable.

For separate reliability gates, run `./SMOKE-TEST-ISOLATED-DAEMON.sh` with
`PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1` on a disposable host. It starts a
private Engine and tests daemon loss followed by restart. On prepared
rootless, `userns-remap` or SELinux hosts, set `PORTIER_PORTABILITY_PROFILE`
to the matching value and run `./SMOKE-TEST-PORTABILITY.sh`. These scripts
are opt-in and do not restart the operator's shared daemon.

## Build

The CLI is pure Go and can be cross-compiled without CGO:

```bash
mkdir -p dist

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags='-s -w' -o dist/docker-portier-linux-amd64 .

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -trimpath -ldflags='-s -w' -o dist/docker-portier-linux-arm64 .
```

Release builds inject the version at build time:

```bash
go build -ldflags='-X main.version=0.4' -o docker-portier .
```

Use `-h` for help and `-V` for the version and author.

If the repository documentation is not available, run `docker-portier --help`,
`docker-portier export --help` and `docker-portier import --help`. The help
output includes the safety defaults for environment files, stopping services,
archive verification, existing volumes and image pulls. `status JOURNAL` shows
the last durable state of an interrupted export or import.

Use the matching Linux binary on the target host. Release bundles use the
neutral Docker platform identifiers `linux/amd64` and `linux/arm64`. The
Portier binary does not convert container images: restored images must also
support the target platform.

## Export

```bash
docker-portier export myapp \
  --project-dir /opt/myapp \
  --output myapp.portier.tar.zst
```

`export` requires the original Compose project files. If the command is run
from another directory, pass the directory that contains `compose.yaml` (or a
supported `docker-compose*.yml` file) with `--project-dir`. Portier does not
silently turn an arbitrary set of running containers into a guessed Compose
file, because that can lose build contexts, environment files, profiles and
external resources.

For repeatable exports, use an optional YAML profile. It stores Portier's
archive policy only; it does not replace `compose.yaml` and is not required for
one-off commands. The Compose file remains the source of truth:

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

Run it with:

```bash
docker-portier export myapp --config .portier.yaml
```

Supported keys in profile format `1` are `project_dir`, `output`,
`include_secrets`, `no_stop`, `helper_image`, `compression`,
`compression_threads`, `workers`, `platform`, and `include_images`. `workers`
limits concurrent volume archivers. `platform` selects an image variant such as
`linux/arm64`. Application images are excluded by default; the small helper
image needed for volume restore is embedded. Use `--include-images` when a
registry-free restore of the application itself is required. Image layers,
including required base layers, can be large.
The remaining supported keys are `stop_timeout`, `public_env`, `sensitive_env`
and `strict_env`. `public_env` and `sensitive_env` accept environment key
patterns; `strict_env: true` classifies every included value as sensitive.
CLI flags override values from the YAML profile. Unknown keys are rejected.
The profile may be committed to a repository when it contains no secrets; keep
passphrase files and `.env` files outside version control.

`.env` and referenced environment/configuration files are copied by default so
the Compose project remains discoverable after transfer. Portier classifies
individual values: ordinary configuration is retained, while secret-like
values are replaced by a marker. To preserve selected secret values, list them
explicitly with `sensitive_env` (or `--sensitive-env`), use
`--include-secrets`, and encrypt the archive with `--encrypt`. On import, an
archive containing redacted values must be restored with `--no-start` until the
target values are supplied.

### CI/CD

Use Portier as a pipeline artifact: export the archive in one job, verify the
same file in a later job, and import it only in the deployment job. `verify`
does not need Docker and does not change the host, so it is suitable as a
release gate. Keep `--include-secrets` out of ordinary CI unless the secret
handling policy explicitly permits it.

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

In GitLab CI, publish the archive with `artifacts:paths`, then add a later job
that runs `docker-portier verify` before any restore or deployment. The target
job needs Docker access; the export and verify jobs need access to the Compose
project and its required images.

By default, a running project is stopped while its data is captured. This gives databases and filesystems a consistent snapshot. Use `--no-stop` only when the application provides its own consistency guarantees.

Portier waits up to 120 seconds for a graceful stop by default; change this
with `--stop-timeout`. If a container remains running, is OOM-killed, or exits
with the usual forced-stop code 137, export fails instead of claiming a
capture without forced-stop indicators.

Export progress is also recorded in `<archive>.journal.json`. An interrupted
export leaves this journal in place so the operation can be inspected; Portier
will not silently overwrite it on the next attempt.

⚡ A stopped container is not automatically an application-consistent database
backup. Portier archives volume files, not database transactions. For
PostgreSQL, MySQL and similar stateful services, use a native dump, an explicit
pre/post-export hook, or a tested storage snapshot workflow, and verify the
restore separately.

Hooks are opt-in executable files: `--pre-export-hook` runs before the Compose
project is stopped and captured; `--post-export-hook` runs only after archive
verification and source-project restart. Portier does not invoke a shell or
guess database commands. Hooks receive `PORTIER_PROJECT_DIR`,
`PORTIER_PROJECT_NAME` and `PORTIER_HOOK_PHASE`; a non-zero exit aborts the
operation and is recorded in the journal.

Volume archives preserve numeric UID/GID and file modes where the helper and
target Docker security model permit it. Rootless Docker, `userns-remap` and
SELinux can change how those IDs and labels apply on the destination; validate
ownership and labels in the target environment.

`.env` files are included by default. Ordinary settings are preserved, while
secret-like values are replaced with `__PORTIER_SECRET_REQUIRED__` in a
plaintext archive. To include exact secret values:

```bash
docker-portier export myapp \
  --project-dir /opt/myapp \
  --include-secrets \
  --encrypt \
  --output myapp.portier.tar.zst
```

Portier checks env files for secret-like variable names and values. Detected
secrets require `--encrypt` for exact inclusion. Treat any archive made with
`--include-secrets` like a password backup.

To embed Docker images and all required parent layers:

```bash
docker-portier export myapp \
  --include-images \
  --output myapp.portier.tar.zst
```

### Buildx note

Portier exports images from the Docker image store, not from the Buildx cache.
With a non-`docker` Buildx driver, use `--load` before export if the image must
be embedded:

```bash
docker buildx build --load -t myapp:local .
docker-portier export myapp --include-images -o myapp.portier.tar.zst
```

`--push` sends the result to a registry but does not make it available to
Portier's local image export. A cache-only build cannot be embedded until its
result is loaded into the Docker image store.

## Verify and restore

Always verify an archive before restoring it:

```bash
docker-portier verify myapp.portier.tar.zst
docker-portier import myapp.portier.tar.zst --target /opt/myapp
```

`verify` validates the archive structure and every listed payload against SHA-256. `import` verifies before changing the target or Docker state and refuses a non-empty target unless `--force` is supplied.

Non-embedded images must already exist locally. Use `--allow-pull` to
explicitly permit Compose to pull missing registry images during startup;
embedded images are always verified by image ID and platform before restore.

If a normal import fails after it has started, Portier removes volumes created
by that import and removes the newly created target directory. With `--force`,
the existing target directory is temporarily backed up so it can be restored
when the import fails. `--force` does not replace existing Docker volumes.
To replace them transactionally, add `--snapshot-existing-volumes`; Portier
first archives the old contents and restores those snapshots if import fails.
Images loaded before a later import failure are intentionally retained and
recorded in the journal. Portier never unloads an image automatically because
its tag may have existed before the operation.

Import progress is recorded in `<target>.portier-import.journal.json`. An
interrupted import leaves this journal for inspection; Portier does not
silently resume or overwrite it.

Import refuses a project name that already has Compose containers. If Compose
startup fails after creating containers or networks, Portier attempts
`compose down --remove-orphans` without removing volumes, then performs the
filesystem/created-volume rollback.

Inspect an interrupted operation without changing Docker or the filesystem:

```bash
docker-portier status /opt/myapp.portier-import.journal.json
docker-portier status /opt/myapp.portier-import.journal.json --json
```

Start explicitly when ready:

```bash
docker-portier import myapp.portier.tar.zst \
  --target /opt/myapp \
  --start
```

## Archive format

The outer archive is a Zstandard-compressed tar stream:

```text
manifest.json
checksums.sha256
project/
images/images.tar
volumes/<name>.tar
bind-mounts/<index>/
metadata/
```

`manifest.json` describes the format version, source project directory, source
Compose and `.env` paths, consistency mode, image inventory, volumes, bind
mounts and every payload file. The source paths are provenance metadata for
finding the original files; import does not access them. The image
inventory records whether each image is embedded, available locally, expected
from a registry or produced by a build. `checksums.sha256` covers all payload
files and the manifest itself; it does not include itself, avoiding a recursive
checksum.

## Requirements

- Docker Engine and Docker CLI;
- Docker Compose Plugin v2 or newer; legacy `docker-compose` v1 is not supported;
- permission to access the Docker daemon;
- the pinned `busybox:1.38.0` helper available locally or supplied in the release bundle;
- enough temporary disk space for the staging directory and image tar.

In most ordinary installations, Portier does not require root: a user with
access to the Docker daemon can run it. In the standard rootful configuration,
access to `/var/run/docker.sock` or membership in the `docker` group grants
full Docker daemon access and should be treated as host-root-equivalent. This
is not universal: rootless Docker and Docker authorization plugins can change
that access model.
Export also needs read access to the project and bind mounts; import needs
write access to the target directory. Rootless Docker and `userns-remap` can
work, but UID/GID mapping and host filesystem permissions must be tested.

Portier does not claim one universal minimum Engine version: compatibility also
depends on the installed Docker CLI and Compose plugin. Validate the exact
Engine/CLI/Compose combination on the target host with the integration smoke
test before production use.

The `--platform` image filtering option accepts Docker platform identifiers
such as `linux/amd64` and `linux/arm64`. It requires Docker Engine API 1.48 or
newer, available starting with Docker Engine 28.0.0. Without that option,
Portier can still archive the platform variants already present in
the Docker image store. For older Engine/CLI and Compose combinations, run the
smoke test on the exact target host before adopting Portier in production.

Official release bundles are built for Linux `amd64` and `arm64`. Each bundle
contains the matching Portier binary, the matching BusyBox helper image tar and
`SHA256SUMS`. Load the helper on an offline host with:

```bash
docker load -i helper/busybox-amd64.tar
```

For a host using `linux/arm64`, use the matching bundle and helper instead:

```bash
docker load -i helper/busybox-arm64.tar
```

An air-gapped host does not need registry access for the helper image when it is
loaded from the release bundle. Application images still need to be present on
the destination or included with `--include-images`; otherwise load them from
another trusted source before `import`.

The release workflow uploads these bundles as GitHub Actions artifacts; they
can be attached to a GitHub Release manually.

## Technical basis and references

- [Docker volumes: backup, restore and migration](https://docs.docker.com/engine/storage/volumes/);
- [Compose `config`: canonical project model](https://docs.docker.com/reference/cli/docker/compose/config/);
- [NIST FIPS 180-4: Secure Hash Standard](https://csrc.nist.gov/pubs/fips/180-4/upd1/final) for SHA-256;
- [C2SP age specification](https://c2sp.org/age@v1.0.0) for optional encryption;
- [RFC 8439](https://www.rfc-editor.org/rfc/rfc8439.html) for ChaCha20-Poly1305 AEAD;
- [NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf) for testing recovery on an alternate platform.

See [Thirdparties.md](Thirdparties.md) for library and license information.

See [Limitations.md](Limitations.md) for portability, metadata, SELinux,
external resource and consistency limitations.

## Recovery testing basis

Portier follows the recovery-testing principle described in [NIST SP 800-34
Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf):
an archive is not considered useful only because it was created successfully;
it must be verified and restored in a separate target environment. The heavy
smoke test therefore deletes the source Compose project and its volumes before
importing the archive and checking service health and application data.

This is an engineering test method, not a NIST certification or a claim of
regulatory compliance.

The helper image can be changed with `--helper-image`. It is embedded in
`images/images.tar` so volume restore does not require registry access on the
destination. It must be available locally on the source during export.

## Optional encryption

- Archives are not encrypted by default. Add `--encrypt` to protect the
  compressed archive with an interactive passphrase; use `--passphrase-file`
  for non-interactive CI. The encrypted form uses the open `age` format and
  open-source cryptographic libraries.
- Do not put passphrases in command-line arguments. Portier is not a certified
  information-security product and does not provide legal or regulatory
  guarantees.
- Secrets are opt-in with `--include-secrets`.
- Archive extraction rejects absolute paths, parent traversal and symlinks.
- External networks and external volumes are recorded only as deployment metadata; they are not silently replaced.
- Data written only to a container writable layer is not included; use a volume or bind mount for persistent data.

## Integration test

The Docker-backed integration test uses a Compose fixture with a named volume and bind mount:

```bash
go test ./...
go test -tags=integration -run TestExportVerifyImportAndChecksumFailure -v ./...
```

The integration test performs export, checksum verification, intentional archive corruption, image load, volume restore and payload verification.

See [SMOKE-TEST.md](SMOKE-TEST.md) for the heavier PostgreSQL/Redis/Nginx
deployment transfer scenario.

The short runnable smoke test is:

```bash
./SMOKE-TEST.sh
```

It uses a temporary BusyBox Compose fixture and checks graceful stop, export,
`verify`, target-side `preflight`, truncated-archive rejection, env redaction,
encrypted secret handling, safe refusal to replace an existing volume without
a snapshot, snapshot replacement, volume restoration and rollback after a
Compose startup failure, health-check timeout, SIGTERM or a bounded output-write
failure, including journal inspection.
Run it on a disposable
Docker host. The heavier database recovery procedure is documented
in [SMOKE-TEST.md](SMOKE-TEST.md); the Russian version is
[SMOKE-TEST.ru.md](SMOKE-TEST.ru.md).

The layers have different purposes: `go test ./...` checks format and safety
logic without Docker, the short smoke checks the normal operator path on a
real daemon, and the heavy smoke checks database, health-check and multi-service
recovery behavior. Unit tests alone do not establish Docker rollback or
rootless/SELinux portability.

The completed RH release-gate matrix and reproducible commands are documented
in the [release-gate smoke evidence](SMOKE-TEST.md#release-gate-smoke-evidence)
section.
