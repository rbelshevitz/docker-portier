# Release notes

## 0.4 — reliability gate

### Archive format v1

- Defined a stable Zstandard-compressed TAR container with `manifest.json` and
  `checksums.sha256`.
- Added independent archive verification before import mutation.
- Added payload size and SHA-256 validation, duplicate-path rejection and
  protection against traversal, unsupported TAR entries and unlisted files.
- Archive output is written transactionally through a synced `.partial` file.

### Safe export and import

- Added persistent export and import journals with read-only status inspection.
- Failed imports roll back the target directory and resources created by the
  operation; existing volumes can be replaced only through explicit snapshot
  mode.
- Added snapshot and clone volume modes, image identity/platform verification,
  collision checks and rollback after Compose startup or health-check failure.
- Rollback failures are joined with the original error and persisted in the
  journal instead of being hidden.

### Validation evidence

- The RH release-gate matrix passed on separate rootless, SELinux and
  `userns-remap` Docker daemons.
- An isolated Docker Engine was stopped during volume restore, restarted and
  recovered through its import journal without touching the operator daemon.
- The smoke suite passed archive corruption, bounded disk/inode exhaustion,
  SIGTERM recovery, per-volume restore fault injection, image-load fault
  injection, snapshot/clone restore, external bind safety and pre-existing
  resource byte-preservation checks.
- These results are engineering evidence from automated tests, fault injection
  and prepared-host smoke profiles. They establish the documented reliability
  behavior; they are not a formal proof, publisher-authentication mechanism or
  replacement for application-native database backups.

### Compatibility

- Docker Compose Plugin v2 or newer is required; legacy `docker-compose` v1 is
  not supported.
- The helper image `busybox:1.38.0` must be available locally or embedded.
- The target Engine/CLI/Compose combination, storage driver, security mode and
  platform must be validated with `preflight` and the relevant smoke profile.
- `--platform` image filtering requires Docker Engine API 1.48 or newer.

Known follow-up work, including resume workflows, multi-architecture validation,
expanded secret-file policy, authenticity signatures and runtime metadata
recovery, remains tracked in `TODO.md`.

CI/CD behavior, runner requirements and release-bundle workflow details are
documented in `CI.md`.
