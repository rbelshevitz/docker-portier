# Portier archive format v1

This document defines the stable, portable contract for a Portier archive.
The format version is the `format_version` integer in `manifest.json`.

## Container

The outer container is a tar stream compressed with Zstandard. When encryption
is requested, age scrypt encryption wraps the compressed stream. The archive is
written to a temporary `.partial` file and renamed only after the stream has
closed and been synced.

The archive contains these control files:

- `manifest.json` — deployment metadata and the complete payload inventory;
- `checksums.sha256` — SHA-256 records for every payload file and
  `manifest.json` itself.

Payloads are stored below `project/`, `images/`, `volumes/`, `bind-mounts/`,
and `metadata/`.

## Manifest and integrity

Every `manifest.files` entry contains:

```json
{
  "path": "project/compose.yaml",
  "size": 1234,
  "sha256": "<64 lowercase hexadecimal characters>"
}
```

For source discovery, v1 may also include `source_project_dir` and
`source_files`. `source_project_dir` is the absolute source project directory.
Each `source_files` item records a `kind` (`compose` or `env`), the absolute
`source_path` on the export host, and its relative `archive_path`. These are
provenance hints only: import never reads from or writes to those source paths.
They may reveal host filesystem layout and should be protected with archive
encryption when that information is sensitive.

The following rules are mandatory:

- paths are relative, normalized, and must not escape the archive root;
- `manifest.json` and `checksums.sha256` are control files and cannot appear
  as payload records;
- payload paths and logical volume/bind archive paths must be unique;
- every payload file must appear exactly once in both `manifest.files` and
  `checksums.sha256`;
- every listed payload must exist, have the declared size, and match its
  SHA-256 digest;
- `manifest.json` must have its own checksum record;
- the Compose file, embedded image tar, volume archives, and bind-mount
  payloads declared by the manifest must be present.

`checksums.sha256` does not contain a checksum for itself, because that would
be recursive. SHA-256 provides integrity detection, not authenticity. A
future format may add a signature over `manifest.json` without changing the
meaning of v1 archives.

## Compatibility policy

Readers must reject an unsupported `format_version` rather than guessing. New
fields may be added only in a future format version; v1 readers ignore unknown
JSON fields but enforce all rules above for fields they understand. A v1
writer must continue producing the directory layout and checksum semantics
documented here.

Archive compatibility is also bounded by the target runtime contract:

- Docker Engine and Docker CLI must be installed on the target host;
- Docker Compose Plugin v2 or newer is required; legacy `docker-compose` v1 is
  not supported;
- the helper image `busybox:1.38.0` must be available locally or embedded in
  the archive;
- the exact Engine/CLI/Compose combination, storage driver, security mode and
  target platform must be checked with `preflight` and the integration smoke
  before production restore;
- `--platform` image filtering requires Docker Engine API 1.48 or newer
  (Docker Engine 28.0.0 or newer). Without that option, Portier uses platform
  variants already present in the Docker image store.

There is deliberately no universal minimum Docker Engine version for all
operations: Compose behavior, image-store support and security modes are part
of the target host contract. A release should record the output of `docker
version`, `docker compose version` and `docker info` alongside its smoke result.

Verification is independent of Docker: `verify` only unpacks and validates
the archive. Importers must verify the complete archive before changing the
target filesystem or Docker state.

Capture metadata is deliberately weaker than an application-consistency
claim. `stop_observed_without_force` means that Portier did not observe a
running container, OOM kill, or exit code 137 after requesting stop. It does
not prove that a database flushed transactions. `application_consistency` is
therefore `unknown` unless a future database-native hook explicitly proves
otherwise.
