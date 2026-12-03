# Portier in CI/CD

This document describes what Portier can and cannot safely do in automated
pipelines. Portier is designed to make a Docker Compose deployment portable;
it is not a general-purpose database backup system or a transaction-resume
engine.

## Command capability matrix

| Command | Docker required | Changes Docker or target files | Typical CI use |
|---|---:|---:|---|
| `now` | Yes | No | Inventory a Docker host. |
| `plan` | Yes | No | Inspect an export before running it. |
| `export` | Yes, local daemon | Creates an archive and may stop/restart the project | Build a deployment artifact. |
| `inspect` | No for plaintext archives | No | Read archive metadata. |
| `verify` | No for plaintext archives | No | Gate publication of an archive. |
| `preflight` | Yes | No | Check the destination before import. |
| `import` | Yes | Yes | Restore on a deployment host. |
| `status` | No | No | Inspect an operation journal. |

`inspect` and `verify` can process encrypted archives only when the passphrase
is supplied through a protected `--passphrase-file`. Do not expect an
interactive prompt in a headless runner.

All commands return a non-zero exit status on failure. Use `--json` where the
command provides it for machine-readable reports; do not use human-readable
warnings as the success condition.

## Where Portier fits in a pipeline

Portier is useful at four CI/CD boundaries:

1. **Artifact build** — run `export` after the Compose project and images have
   been prepared. Publish the archive as a deployment artifact.
2. **Integrity gate** — run `verify` in a clean job before the artifact is
   published, promoted or handed to a deployment system.
3. **Target gate** — run `preflight` on the destination before import. It
   reports platform, storage, capacity, image and resource problems without
   changing the target.
4. **Deployment restore** — run `import` only in the protected deployment job
   that is authorized to modify the target Docker host.

Portier is not needed for ordinary unit tests, does not replace image scanning
or application health checks, and should not be used as the database backup
mechanism. Those concerns belong to the surrounding CI/CD and application
tooling.

The practical benefit in CI is a deployment artifact with explicit contents
and a verification gate: the pipeline can promote the same Compose project,
images and persistent data without rebuilding the migration procedure from
shell fragments on every target host.

## Recommended pipeline

Use separate jobs with least-privilege permissions:

1. Build or prepare the Compose project and required images on the source host.
2. Run `plan` and `export` against that same source Docker daemon and host. The
   project filesystem, bind-mount paths and local image store must describe the
   same machine.
3. Save the resulting archive as a protected pipeline artifact.
4. Run `verify` in a clean job before publishing or deploying the artifact.
5. Run `preflight` on the target host before `import`.
6. Run `import` only in the deployment job with explicit target permissions.
7. Run post-deployment health checks owned by the application or deployment
   system.

For an encrypted artifact, use the same passphrase for every archive operation:
`export` → `verify` → `preflight` → `import`. Store the passphrase separately
from the archive; do not publish them through the same artifact or log stream.

Example artifact flow:

```bash
docker-portier plan myapp --project-dir ./deploy
docker-portier export myapp \
  --project-dir ./deploy \
  --include-images \
  --output dist/myapp.portier.tar.zst
docker-portier verify dist/myapp.portier.tar.zst
```

On the destination host:

```bash
docker-portier preflight \
  dist/myapp.portier.tar.zst \
  --target /srv/myapp \
  --json

docker-portier import \
  dist/myapp.portier.tar.zst \
  --target /srv/myapp \
  --wait-timeout 180
```

## What CI must provide

### For `export`

The runner must provide:

- Docker Engine and Docker Compose Plugin v2 or newer;
- a local Docker daemon and a local Docker context;
- the original Compose files and all required build contexts;
- read access to the project and bind-mount sources;
- all images that are to be exported in the local Docker image store;
- the helper image `busybox:1.38.0` in the local Docker image store;
- enough temporary space for the project copy, image tar and volume archives.

Portier refuses export through a remote Docker context. Docker bind-mount paths
are resolved by the daemon host, so running the CLI on one machine while using
the filesystem of another machine would produce an unsafe archive.

By default, export stops a running Compose project and restarts it after the
archive is verified. This is a filesystem-consistency measure, not a
database-consistent backup. Use a database-native dump or an explicit
`--pre-export-hook`/`--post-export-hook` when application consistency matters.
Do not point export at a shared CI runner with live services unless stopping and
restarting that project is explicitly allowed. Use an isolated runner or
`--no-stop` only when the application provides its own consistency guarantee.

### For `verify` and `inspect`

Docker is not required. The job needs only the Portier binary, the archive and,
for encrypted archives, a protected passphrase file. These commands do not
create Docker resources, modify the target filesystem or contact a registry.

### For `preflight`

The runner must be on the target host, or have access to the exact target Docker
daemon and target filesystem. `preflight` checks archive integrity, platform,
storage information, target access, free space, free inodes, helper/image
availability and resource collisions. It does not create volumes, load images,
copy files or start Compose.

Use `--allow-pull` only when the deployment policy permits registry access. It
turns missing registry images into planned pulls; it does not make a registry
available and does not pull anything itself.

### For `import`

The deployment job needs:

- write access to the target project directory;
- access to the target Docker daemon;
- enough target disk space and inodes;
- embedded images, or local images already loaded on the target;
- registry access only when `--allow-pull` is explicitly used;
- any external resources prepared in advance.

Import changes Docker and the target filesystem. Use a protected deployment
environment, serialize deployments for the same project, and run `preflight`
first. Existing directories, projects, networks and volumes are not silently
replaced.

## Secrets and passphrases

Portier never generates, stores or retrieves the passphrase. The person running
an interactive command supplies it at the hidden terminal prompt. In CI, the
pipeline's secret manager supplies it to the job, which writes it to a protected
temporary file and passes that file with `--passphrase-file`.

The same passphrase must be available to every later operation on the encrypted
archive: `export` uses it to create the archive, while `verify`, `inspect`,
`preflight` and `import` use it to read the archive. The passphrase is not
stored in the archive, manifest or operation journal.

Do not put passphrases in command arguments, CI logs or ordinary repository
variables. Use a protected secret/file mechanism and create a temporary file
with restrictive permissions for `--passphrase-file`.

```bash
umask 077
passphrase_file="$RUNNER_TEMP/portier.passphrase"
trap 'rm -f "$passphrase_file"' EXIT
printf '%s' "$PORTIER_PASSPHRASE" > "$passphrase_file"
docker-portier export myapp \
  --project-dir ./deploy \
  --include-secrets \
  --encrypt \
  --passphrase-file "$passphrase_file" \
  --output dist/myapp.portier.tar.zst.age
```

Treat an archive created with `--include-secrets` as a credential backup. Keep
the archive and passphrase in separate protected channels. Portier redacts
secret-like values in plaintext archives; exact inclusion of sensitive values
requires encryption.

Do not print `.env` contents, passphrases or secret files in CI diagnostics.
Use filenames and journal state for troubleshooting, not secret values.

## Images, Buildx and registries

Portier exports images from the local Docker image store, not from a Buildx
cache. With a non-`docker` Buildx driver, load the image first:

```bash
docker buildx build --load -t myapp:ci .
```

`--include-images` is required for an offline restore of application images.
Without it, non-embedded images must already exist on the target or be pulled
with explicit `--allow-pull`.

Pin image tags or use digests in release pipelines. Verify the archive before
publishing it, and keep the image inventory and archive checksums with the
artifact metadata.

## Failure, cancellation and journals

Export and import write journals for auditable state transitions. On ordinary
failure, Portier attempts to restore the source project's running state when it
was stopped by Portier. On import failure, resources created by the operation
are rolled back where possible; pre-existing resources are protected.

After cancellation, daemon loss or a forced process kill, inspect the journal:

```bash
docker-portier status /srv/myapp.portier-import.journal.json --json
```

Portier does not silently resume an unfinished operation. Do not delete a
journal until the recorded state and any remaining Docker resources have been
reviewed. A failed export archive is not a valid artifact; publish only after
`verify` succeeds.

Journals provide an inspectable audit trail and a clear recovery boundary; they
are intentionally not treated as proof that an interrupted transaction can be
resumed safely. Automatic resume remains future work until every resource
transition is demonstrably idempotent.

## Appendix: repository CI and release bundles

This section describes Portier's own repository workflows, not the requirements
for integrating Portier into an application pipeline.

The repository CI workflow runs normal tests and cross-builds Linux `amd64` and
`arm64` binaries. Documentation-only changes are excluded from the normal
build/test trigger; maintainers can still use `workflow_dispatch`.

Pushing a `v*` tag starts the release-bundles workflow. It builds separate
Linux `amd64` and `arm64` bundles, embeds an architecture-specific BusyBox
helper tar and writes `SHA256SUMS`. ARM64 bundle compilation is not the same as
ARM64 Docker runtime validation; the latter requires a real ARM64 target.

## What Portier does not do in CI

- It does not provide application-consistent database backups by stopping a
  container.
- It does not silently pull images, replace external resources or overwrite
  existing volumes.
- It does not resume interrupted export/import transactions automatically.
- It does not reconstruct an original Compose source from Docker metadata.
- It does not make a remote Docker context safe for host-specific bind mounts.
- It does not authenticate archive origin; SHA-256 detects corruption, while
  manifest signatures remain future work.

This distinction is intentional: the 0.4 reliability gate establishes strong
integrity and rollback behavior for the supported deployment scope. It does
not overstate that boundary as formal verification, publisher authentication,
or an application-level database backup guarantee.

See [FORMAT.md](FORMAT.md), [Limitations.md](Limitations.md),
[SMOKE-TEST.md](SMOKE-TEST.md) and [TODO.md](TODO.md) for the archive contract,
platform limitations, release-gate evidence and deferred work.
