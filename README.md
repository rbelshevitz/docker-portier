# docker-portier

**A tool for exporting and restoring Docker Compose deployments as portable, checksum-verified archives.**

`docker-portier` packages a Compose deployment for transfer to another Linux server. Archives can contain the Compose project, build contexts, Docker images, named volumes, bind mounts, metadata and SHA-256 checksums.

Portier focuses on moving one Compose deployment safely and predictably. It is
not a replacement for Restic or Borg as a long-term incremental backup system.
Its practical advantage over a volume-only script is deployment scope: Compose
files, runtime data, optional images, manifest, preflight checks and verified
restore are handled as one workflow.

## Commands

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

Russian documentation: [README.ru.md](README.ru.md).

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
go build -ldflags='-X main.version=0.2' -o docker-portier .
```

Use `-h` for help and `-V` for the version and author.

Run the ARM64 binary on `aarch64`/`arm64` Linux with an ARM64-compatible
Docker Engine and Compose plugin. The Portier binary architecture does not
convert container images: the restored images must also support the target
platform.

## Export

```bash
docker-portier export myapp \
  --project-dir /opt/myapp \
  --output myapp.portier.tar.zst
```

For repeatable exports, use an optional YAML description. It contains archive
policy only; the Compose file remains the source of truth:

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

Run it with:

```bash
docker-portier export myapp --config .portier.yaml
```

Supported keys in format version `1` are `project_dir`, `output`,
`include_secrets`, `no_stop`, `helper_image`, `compression`,
`compression_threads`, `workers`, `platform`, and `include_images`. `workers`
limits concurrent volume archivers. `platform` selects an image variant such as
`linux/arm64`. Application images are excluded by default; the small helper
image needed for volume restore is embedded. Use `--include-images` when a
registry-free restore of the application itself is required. Image layers,
including required base layers, can be large.
CLI flags override YAML values; unknown keys are
rejected. Do not put secret values in this file.

In CI, keep the archive as a job artifact and run verification in a separate
step before restore:

```yaml
- run: docker-portier export myapp --config .portier.yaml
- uses: actions/upload-artifact@v4
  with:
    name: myapp-portier
    path: dist/myapp.portier.tar.zst
```

For GitLab CI, list the archive under `artifacts:paths`. Add a later job that
runs `docker-portier verify` before any restore or deployment.

By default, a running project is stopped while its data is captured. This gives databases and filesystems a consistent snapshot. Use `--no-stop` only when the application provides its own consistency guarantees.

Secrets are excluded by default. To include `.env` files explicitly:

```bash
docker-portier export myapp \
  --project-dir /opt/myapp \
  --include-secrets \
  --output myapp.portier.tar.zst
```

Treat an archive made with `--include-secrets` like a password backup.

To embed Docker images and all required parent layers:

```bash
docker-portier export myapp \
  --include-images \
  --output myapp.portier.tar.zst
```

## Verify and restore

Always verify an archive before restoring it:

```bash
docker-portier verify myapp.portier.tar.zst
docker-portier import myapp.portier.tar.zst --target /opt/myapp
```

`verify` validates the archive structure and every listed payload against SHA-256. `import` verifies before changing the target or Docker state and refuses a non-empty target unless `--force` is supplied.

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

`manifest.json` describes the format version, source project, consistency mode,
image inventory, volumes, bind mounts and every payload file. The image
inventory records whether each image is embedded, available locally, expected
from a registry or produced by a build. `checksums.sha256` covers all payload
files and the manifest itself; it does not include itself, avoiding a recursive
checksum.

## Requirements

- Linux host with Docker Engine and Docker Compose Plugin;
- Docker Engine 24 or newer;
- Docker Compose Plugin v2 or newer; legacy `docker-compose` v1 is not supported;
- permission to access the Docker daemon;
- the pinned `busybox:1.38.0` helper available locally or supplied in the release bundle;
- enough temporary disk space for the staging directory and image tar.

The `--platform` image filtering option requires a Docker Engine API that
supports platform-selective image save/load (API 1.48 or newer). Without that
option, Portier can still archive the platform variants already present in the
Docker image store.

Official release bundles are built for Linux `amd64` and `arm64`. Each bundle
contains the matching Portier binary, the matching BusyBox helper image tar and
`SHA256SUMS`. Load the helper on an offline host with:

```bash
docker load -i helper/busybox-amd64.tar
```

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
