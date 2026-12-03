# Portier reliability roadmap

This is the implementation plan for the next reliability-focused phase. The
goal is not to add more deployment features. The goal is to preserve the three
fundamental invariants:

1. Never lose the source data.
2. Never accept a damaged or incomplete archive.
3. Never damage the destination server during a failed restore.

New user-facing features are lower priority until the small release gate below
is complete. Items in P2 and the recovery track are deliberately not release
blockers.

## Current status

The implemented baseline now covers archive v1 validation, independent verify,
atomic archive output, source/env provenance, secret redaction, stateful-service
warnings, stop timeout/observation, export/import journals, read-only journal
status, target/project/network/image collision checks, rollback of resources
created by import, image ID/platform verification, and negative archive tests.

The generic Docker smoke suite covers archive corruption, stop/restart,
SIGTERM, bounded disk/inode exhaustion, collisions, volume preservation, clone
mode, health-check rollback and external dependency refusal. The dedicated RH
smokes also cover per-volume restore failures, rootless Docker, userns-remap,
SELinux and an isolated Docker-daemon loss/restart boundary.

Current release gate: all four items passed on the prepared RH smoke host.
Everything else below is follow-up work or a separate optional capability.

## Recommended focus after 0.4

The next trust-critical work is the secret-handling policy, not transaction
resume. Complete the variable-level and file-level secret rules, encrypted
round-trip coverage and diagnostics redaction before adding more recovery
automation. Resume should wait until every journal transition has a validated
idempotent recovery procedure.

After the secret policy is complete, address archive authenticity with manifest
signatures and a documented key distribution/rotation model. ARM64 runtime
validation and Docker-metadata recovery remain separate compatibility and rescue
tracks.

The four completed release-gate items are:

1. [x] Failure injection after each individual volume restore.
2. [x] Explicit target UID/GID and bind-mount permission checks.
3. [x] Rootless Docker, `userns-remap` and SELinux smoke coverage.
4. [x] Docker-daemon restart/context switching in an isolated daemon.

## P0 — archive integrity and safe restore

### Archive format and manifest

- [x] Define archive format v1 in `FORMAT.md`.
- [x] Keep SHA-256 authoritative for project/config files, volume archives,
  bind-mount payload files, image tar and manifest.
- [x] Verify payload size and SHA-256 before import changes the target.
- [x] Reject path traversal, absolute paths, symlinks and unsupported TAR entry
  types during extraction.
- [x] Reject duplicate archive paths, duplicate manifest paths and duplicate
  logical volume/bind archive paths.
- [x] Reject files present in the archive but absent from both manifest and
  checksum records.
- [x] Require the Compose file and every manifest-declared payload to exist.
- [x] Make checksum comparison constant-time where it is used as a security
  boundary, and centralize digest parsing/validation.
- [x] Add a small committed valid-v1 fixture-stage under `testdata/`.
- [x] Add committed fixture archives under `testdata/` for truncated TAR,
  checksum disagreement, duplicate path and extra-file cases.
- [x] Document the v1 compatibility policy: reject unknown format versions;
  ignore unknown JSON fields only when all known invariants still hold.

### Export transaction

- [x] Write the final archive through a `.partial` file and rename only after
  compression/encryption streams close and the file is synced.
- [x] Add a persistent export journal for SIGKILL/daemon-failure auditing and
  safe refusal to overwrite an unfinished operation.
- [x] Add read-only status handling for unfinished export/import journals;
  never silently overwrite a journal from an interrupted operation.
- [x] On normal command failure, restore the original Compose project running
  state when Portier stopped it.
- [x] Make stop/capture/restart state transitions explicit and idempotent in
  the export journal; verify the sequence with the Docker smoke test.
- [x] Verify the completed archive before reporting export success.
- [x] Add smoke scenarios for interrupted output writes, SIGTERM and a
  truncated output archive.
- [x] Add target-filesystem free-space preflight before import mutation; the
  Docker smoke suite verifies that an undersized target is rejected untouched.
- [x] Add bounded, reproducible filesystem-space exhaustion smoke scenarios
  during export and archive unpack; target preflight is covered above.
- [x] Add a bounded inode-exhaustion variant using a dedicated Docker tmpfs
  with a limited `nr_inodes` budget.
- [x] Add a controlled Docker-daemon-loss smoke scenario during volume restore;
  verify the journal remains actionable, no partial target survives and already
  created volumes are removed.
- [x] Run the same scenario against a real Docker daemon restart or context
  switch in an isolated Docker Engine. Never restart the shared operator
  daemon from the normal smoke suite; behavior depends on `live-restore` and
  restart-policy configuration.

### Import transaction and rollback

- [x] Preflight all volume name conflicts before changing the target.
- [x] Roll back the target directory and volumes created by a failed normal
  import.
- [x] Temporarily preserve an existing target directory during `--force` so a
  failed filesystem restore can restore it.
- [x] Reject `--force` when it would replace an existing volume unless an
  explicit snapshot is requested; do not clear data without a snapshot.
- [x] Add snapshot/rollback mode for existing volumes before allowing their
  replacement.
- [x] Add a staging/clone volume mode that restores into newly named volumes,
  leaves existing volumes untouched, starts and validates the staged Compose
  project with a Compose override, and requires explicit confirmation before
  any cutover or cleanup.
- [x] Roll back containers, networks and Compose-created resources when
  startup fails, after refusing collisions with an existing Compose project.
- [x] Extend rollback verification to health-check timeout and partial Compose
  startup fault injection in the Docker smoke suite.
- [x] Ensure rollback never removes resources that existed before import; the
  Docker smoke suite verifies pre-existing target and volume data after a
  health-check failure.
- [x] Add a persistent import journal so an interrupted import can be audited;
  `defer` alone is not sufficient.
- [x] Add read-only `status JOURNAL` inspection for interrupted operations.
- [x] Define and test behavior when image loading succeeds but volume restore
  or Compose startup fails: loaded images are retained, recorded in the
  journal, and never unloaded automatically because tags may pre-exist.
- [x] Add fault-injection coverage for failure after an individual volume
  create; Compose startup and health-check failures are covered by the Docker
  smoke suite.
- [x] Add fault-injection coverage after the tar restore of each individual
  volume, and verify every previously created volume is removed or restored.
- [x] Add equivalent fault-injection coverage for image-load failure.
- [x] Make rollback errors visible without hiding the original failure by
  joining the rollback error with the original operation error and persisting
  the combined error in the journal.

### Restore safety

- [x] Keep `verify` independent of the Docker daemon.
- [x] Reject external volumes and external bind mounts instead of silently
  creating replacements.
- [x] Add a target-side preflight command that checks Docker version, platform,
  storage driver, helper image availability, free disk/inodes and required
  external resources before import.
- [x] Add explicit UID/GID capability and bind-mount permission checks to
  target-side preflight. Numeric IDs must be reported as host/container
  mappings, not treated as portable identities.
- [x] Detect likely stateful services and show a prominent warning that a
  graceful container stop is not an application-consistent database backup.
- [x] Add explicit pre/post-export hooks for database-native dumps and document
  that the hook itself must provide the application-consistent dump/snapshot.
- [x] Add an explicit collision check for existing Compose project containers
  before import.
- [x] Extend collision policy to project-scoped networks.
- [x] Extend collision policy to embedded image tags.
- [x] Test rootless Docker, `userns-remap`, SELinux labels and non-root bind
  mount permissions. Treat these as separate target capabilities; do not
  silently relabel or create host paths.
- [x] Preserve and validate numeric UID/GID and mode metadata where the tar
  restore permits it; document cases that cannot be reproduced across hosts.

## P1 — negative testing and portability

### Fault injection and safety tests

- [x] Add property tests for `safeRelative`, archive paths and manifest paths.
- [x] Test checksum disagreement between `manifest.json` and
  `checksums.sha256`.
- [x] Test missing required files, duplicate entries, extra entries, malformed
  SHA-256 values and invalid sizes.
- [x] Test truncated/corrupt zstd and age streams.
- [x] Test Docker daemon restart and context changes in an isolated daemon;
  the normal smoke suite must not restart the shared daemon.
- [x] Test bounded disk-space exhaustion during export and unpack; target
  filesystem shortage is covered by the P0 preflight smoke.
- [x] Test inode exhaustion during archive unpack; export inode exhaustion is
  not separately simulated because export staging uses the same filesystem
  primitives and the unpack guard is the destructive restore boundary.
- [x] Test command cancellation and SIGTERM recovery in smoke runs; document
  SIGKILL as an audit/recovery boundary rather than promising automatic repair.
- [x] Keep all failure tests safe: pre-existing volumes and directories must
  remain byte-for-byte unchanged.

### Image identity and platform

- [x] Record image digest, ID, platform and repository digests for each
  inspected application image.
- [x] Record and verify the helper image digest in the same inventory.
- [x] Verify embedded image identity after `docker load`.
- [x] Verify embedded image OS/architecture after `docker load`.
- [x] Detect missing or tag-only images before import; require explicit
  `--allow-pull` for non-embedded registry images.
- [x] Make architecture mismatch a clear preflight error, not a late Compose
  startup failure.
- [x] Document Docker Engine, CLI, Compose plugin and helper-image compatibility
  as part of the archive/preflight contract.

### Environment files and secrets

The policy should be flexible at variable level. A `.env` file is ordinary
Compose input and must remain available in every archive. Harmless deployment
settings should be preserved; secret-like values should be redacted unless the
user explicitly requests an encrypted exact copy. Secret handling must combine
conservative rules, redaction and explicit user overrides. This is a
deterministic classifier, not an LLM call: archive creation must be repeatable
and must not send environment values to an external service.

- [x] Include `.env` and `.env.*` by default.
- [x] Preserve ordinary env values and redact detected sensitive values in a
  plaintext archive.
- [ ] Parse included env files into variable-level records without writing
  values to logs, manifest summaries or error messages.
- [x] Classify obvious secret names as sensitive by default: `PASSWORD`,
  `PASS`, `TOKEN`, `SECRET`, `API_KEY`, `ACCESS_KEY`, `PRIVATE_KEY`,
  `CREDENTIAL`, `AUTH`, `COOKIE`, `SIGNING_KEY` and similar names.
- [x] Detect secret-shaped values conservatively: private-key headers,
  credential-bearing URLs, cloud key formats and high-entropy tokens. Use this
  only as a warning or encryption trigger, never as proof based on entropy
  alone.
- [x] Keep an explicit safe-name allowlist for common non-secret settings such
  as `PORT`, `HOST`, `LOG_LEVEL`, `TZ`, `NODE_ENV` and `PUBLIC_URL`.
- [x] Add per-project overrides such as `public_env` and `sensitive_env` in
  `.portier.yaml`; explicit sensitive declarations win over heuristics.
- [ ] Add explicit `secret_paths` support for secret files and payloads.
- [ ] Define the policy for uncertain variables: warn with the variable name
  only and require explicit confirmation or encryption before including values.
- [x] Make `--include-secrets` require `--encrypt` only when the selected
  variables/files are classified as sensitive; harmless env configuration may
  remain in a plaintext archive.
- [x] Provide a strict mode that treats every included env value as sensitive
  for regulated or high-security environments.
- [ ] Treat Compose `secrets` source files, `secrets/` payloads, private keys
  (`*.pem`, `*.key`, SSH keys) and explicitly configured secret paths as
  sensitive by default.
- [ ] Ensure secret values and environment contents do not appear in progress
  output, manifest summaries, error messages or recovery reports; expose
  filenames only when necessary for an actionable diagnostic.
- [ ] Record only classifications and counts, never secret contents.
- [x] Add tests proving harmless env values can be archived without encryption
  while sensitive values require encryption or are excluded.
- [ ] Add tests for encrypted round-trip restore of `.env` and secret payloads.
- [x] Document passphrase handling: never use command-line passphrases; use an
  interactive prompt or protected CI secret/file.
- [ ] Decide whether to support a deliberately unsafe escape hatch for
  air-gapped workflows. If added, require a long-form flag, print a warning,
  and never enable it through a profile by default.
- [ ] Consider a future envelope-key mode (age recipients/KMS) so CI does not
  need a shared passphrase.

### Archive observability

- [x] Keep human-readable warnings and machine-readable warning codes.
- [x] Report whether each image and volume is embedded, external, omitted or
  unavailable; keep config observability work explicit below.
- [x] Include archive creation host/context, platform and tool version without
  including secrets.
- [x] Add an archive payload/size estimate before export and a target free-space
  check before import mutation.

## P2 — authenticity and long-term compatibility

- [ ] Add optional Ed25519 or Minisign signature over canonical manifest data.
- [ ] Define trusted-key distribution and key rotation before implementing
  signature verification.
- [ ] Keep signatures separate from SHA-256: hashes detect corruption;
  signatures authenticate the publisher.
- [ ] Define compatibility tests across supported Docker Engine and Compose
  plugin versions.
- [ ] Define cross-host restore policy for filesystem ownership, SELinux labels,
  rootless mode, storage drivers and architecture changes.
- [ ] Consider a future archive format v2 only when v1 limitations require it;
  keep v1 verification and restore available for the documented support window.

## Code organization

This is a maintainability track supporting the reliability work:

- [x] Split the former monolithic `main.go` into focused modules for plan,
  export, archive format, verify and import/rollback.
- [x] Keep format v1 types and validation independent of Docker.
- [ ] Keep Docker operations behind small interfaces so fault injection does not
  require a live daemon for every unit test.
- [x] Use explicit journal-backed state transitions for export/import
  transactions instead of hiding cleanup in unrelated functions.
- [ ] Add table-driven tests for every state transition and rollback outcome.

## Deferred beyond 0.4 — resume, platform matrix and runtime recovery

These items are intentionally outside the 0.4 release scope. They require
additional state-machine design, hardware or a separate recovery contract and
must not reopen the closed production release gate.

### Transaction resume

- [ ] Add `export resume` handling only after every journal transition has a
  validated idempotent recovery procedure.
- [ ] Add a carefully validated `import resume`; do not automatically resume
  from a journal until every resource transition is verified.

### Platform matrix

- [ ] Test `linux/amd64` and `linux/arm64` archives and mixed-platform image
  inventories on a real arm64 target.

## Deferred beyond 0.4 — Recovery from Docker metadata

Runtime recovery is a rescue mechanism for a lost Compose source, not a
replacement for exact archive-based recovery.

- [ ] Define `docker-portier recover PROJECT -o recovered.compose.yaml`.
- [ ] Require an explicit project/container selector; never guess among
  similarly named or label-less deployments.
- [ ] Collect container, image, mount, volume, network, port, healthcheck and
  restart metadata through Docker APIs.
- [ ] Generate a visibly labelled recovery candidate, never claim it is the
  original Compose source.
- [ ] Redact environment values and likely secrets by default.
- [ ] Report what cannot be recovered: `.env` structure, profiles, build
  context, Dockerfile, comments, anchors, secrets intent and dependency
  semantics.
- [ ] Validate the candidate with `docker compose config` when available.
- [ ] Do not pull images, create resources or start containers during recovery.
- [ ] Add a separate recovery smoke test with web, PostgreSQL, worker, named
  volume, bind mount, custom network, published port and healthcheck.

## Documentation and release gates

- [x] Keep English project overview in `README.md` and Russian documentation in
  `README.ru.md`.
- [x] Document exact archive-based source recovery versus best-effort runtime
  recovery (runtime recovery remains a later capability).
- [x] Document secret-handling policy and encrypted archive requirements in
  README, Russian README and command help.
- [x] Add the archive format and rollback guarantees to release notes.
- [x] Require `go test ./...`, race tests, archive fixture tests and relevant
  integration smoke tests before changing format behavior.
- [x] Keep documentation-only changes excluded from normal CI while retaining
  `workflow_dispatch`.
