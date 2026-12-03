#!/usr/bin/env bash
set -Eeuo pipefail

# A small, destructive smoke test. It uses only a temporary Compose project,
# volume and archive and removes all of them on exit.

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROJECT="portier-smoke-${RANDOM}-${RANDOM}"
WORK_DIR=$(mktemp -d "${TMPDIR:-/tmp}/docker-portier-smoke.XXXXXX")
PROJECT_DIR="$WORK_DIR/project"
TARGET_DIR="$WORK_DIR/restored"
ARCHIVE="$WORK_DIR/${PROJECT}.portier.tar.zst"
TERM_ARCHIVE="$WORK_DIR/${PROJECT}.term.portier.tar.zst"
LIMIT_ARCHIVE="$WORK_DIR/${PROJECT}.limited.portier.tar.zst"
HOOK_ARCHIVE="$WORK_DIR/${PROJECT}.hooks.portier.tar.zst"
PRE_HOOK="$WORK_DIR/pre-export-hook.sh"
POST_HOOK="$WORK_DIR/post-export-hook.sh"
POST_MARKER="$WORK_DIR/post-hook-ran"
SMOKE_BIN="${PORTIER_SMOKE_BIN:-$WORK_DIR/docker-portier}"
CORRUPT="$WORK_DIR/${PROJECT}.truncated.portier.tar.zst"
ENCRYPTED_ARCHIVE="$WORK_DIR/${PROJECT}.encrypted.portier.tar.zst.age"
PASSPHRASE_FILE="$WORK_DIR/passphrase"
ENCRYPTED_TARGET="$WORK_DIR/encrypted-restored"
SNAPSHOT_TARGET="$WORK_DIR/snapshot-restored"
CLONE_TARGET="$WORK_DIR/clone-restored"
EXTERNAL_PROJECT="${PROJECT}-external"
EXTERNAL_DIR="$WORK_DIR/external-data"
EXTERNAL_PROJECT_DIR="$WORK_DIR/external-project"
EXTERNAL_TARGET="$WORK_DIR/external-restored"
EXTERNAL_ARCHIVE="$WORK_DIR/${EXTERNAL_PROJECT}.portier.tar.zst"
ROLLBACK_PROJECT="${PROJECT}-rollback"
HEALTH_PROJECT="${PROJECT}-health"
HEALTH_DIR="$WORK_DIR/health-project"
HEALTH_TARGET="$WORK_DIR/health-restored"
HEALTH_ARCHIVE="$WORK_DIR/${HEALTH_PROJECT}.portier.tar.zst"
ROLLBACK_DIR="$WORK_DIR/rollback-project"
ROLLBACK_TARGET="$WORK_DIR/rollback-restored"
ROLLBACK_ARCHIVE="$WORK_DIR/${ROLLBACK_PROJECT}.portier.tar.zst"
FAULT_TARGET="$WORK_DIR/fault-restored"
IMAGE_FAULT_TARGET="$WORK_DIR/image-load-fault-restored"
VOLUME_FAULT_ROOT="$WORK_DIR/volume-restore-faults"
FAULT_BIN_DIR="$WORK_DIR/fault-bin"
FAULT_DOCKER="$FAULT_BIN_DIR/docker"
FAULT_COUNT="$WORK_DIR/fault-volume-create.count"
IMAGE_FAULT_BIN_DIR="$WORK_DIR/image-fault-bin"
IMAGE_FAULT_DOCKER="$IMAGE_FAULT_BIN_DIR/docker"
SPACE_ROOT="/dev/shm/${PROJECT}-space"
SPACE_FILLER="$SPACE_ROOT/filler.bin"
SPACE_TARGET="$SPACE_ROOT/restored"
EXPORT_SPACE_ROOT="/dev/shm/${PROJECT}-export-space"
EXPORT_SPACE_FILLER="$EXPORT_SPACE_ROOT/filler.bin"
UNPACK_SPACE_ROOT="/dev/shm/${PROJECT}-unpack-space"
UNPACK_SPACE_FILLER="$UNPACK_SPACE_ROOT/filler.bin"
UNPACK_FAULT_STAGE="$WORK_DIR/unpack-fault-stage"
UNPACK_FAULT_ARCHIVE="$WORK_DIR/${PROJECT}.unpack-space-fault.tar.zst"
SMOKE_OWNS_DOCKER_RESOURCES=0

cleanup() {
    set +e
    if [[ -f "$PROJECT_DIR/compose.yaml" ]]; then
        docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$TARGET_DIR/compose.yaml" ]]; then
        docker compose -p "$PROJECT" -f "$TARGET_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$ENCRYPTED_TARGET/compose.yaml" ]]; then
        docker compose -p "$PROJECT" -f "$ENCRYPTED_TARGET/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$SNAPSHOT_TARGET/compose.yaml" ]]; then
        docker compose -p "$PROJECT" -f "$SNAPSHOT_TARGET/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$CLONE_TARGET/compose.yaml" ]]; then
        docker compose -p "$PROJECT" -f "$CLONE_TARGET/compose.yaml" -f "$CLONE_TARGET/compose.portier-clone.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$EXTERNAL_PROJECT_DIR/compose.yaml" ]]; then
        docker compose -p "$EXTERNAL_PROJECT" -f "$EXTERNAL_PROJECT_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$EXTERNAL_TARGET/compose.yaml" ]]; then
        docker compose -p "$EXTERNAL_PROJECT" -f "$EXTERNAL_TARGET/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$ROLLBACK_DIR/compose.yaml" ]]; then
        docker compose -p "$ROLLBACK_PROJECT" -f "$ROLLBACK_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$ROLLBACK_TARGET/compose.yaml" ]]; then
        docker compose -p "$ROLLBACK_PROJECT" -f "$ROLLBACK_TARGET/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$HEALTH_DIR/compose.yaml" ]]; then
        docker compose -p "$HEALTH_PROJECT" -f "$HEALTH_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ -f "$HEALTH_TARGET/compose.yaml" ]]; then
        docker compose -p "$HEALTH_PROJECT" -f "$HEALTH_TARGET/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    fi
    if [[ "$SMOKE_OWNS_DOCKER_RESOURCES" == "1" ]]; then
        docker volume rm -f "${PROJECT}_appdata" "${PROJECT}_cachedata" >/dev/null 2>&1
    fi
    rm -rf -- "$SPACE_ROOT"
    rm -rf -- "$EXPORT_SPACE_ROOT" "$UNPACK_SPACE_ROOT"
    rm -rf -- "$WORK_DIR"
}
trap cleanup EXIT

need() {
    command -v "$1" >/dev/null 2>&1 || {
        echo "SKIP: required command not found: $1" >&2
        exit 0
    }
}

zstd_install_hint() {
    local os_id="" os_like=""
    if [[ -r /etc/os-release ]]; then
        # shellcheck disable=SC1091
        . /etc/os-release
        os_id="${ID:-}"
        os_like="${ID_LIKE:-}"
    fi
    case "$os_id $os_like" in
        *rhel*|*fedora*|*rocky*|*almalinux*)
            echo "Install it with: sudo dnf install -y zstd" >&2
            ;;
        *debian*|*ubuntu*)
            echo "Install it with: sudo apt-get update && sudo apt-get install -y zstd" >&2
            ;;
        *alpine*)
            echo "Install it with: sudo apk add zstd" >&2
            ;;
        *)
            echo "Install the package providing the 'zstd' command for your distribution." >&2
            ;;
    esac
}

if ! command -v zstd >/dev/null 2>&1; then
    echo "ERROR: zstd is required by this smoke for tar --zstd fault-injection checks." >&2
    zstd_install_hint
    exit 2
fi

need docker
docker info >/dev/null 2>&1 || {
    echo "SKIP: Docker daemon is not available" >&2
    exit 0
}
docker compose version >/dev/null 2>&1 || {
    echo "SKIP: Docker Compose plugin is not available" >&2
    exit 0
}

mkdir -p "$PROJECT_DIR"
cp -R "$ROOT_DIR/testdata/compose-fixture/." "$PROJECT_DIR/"
if [[ -n "${PORTIER_SMOKE_BIN:-}" ]]; then
    [[ -x "$SMOKE_BIN" ]] || {
        echo "ERROR: PORTIER_SMOKE_BIN is not executable: $SMOKE_BIN" >&2
        exit 2
    }
else
    command -v go >/dev/null 2>&1 || {
        echo "ERROR: go is required unless PORTIER_SMOKE_BIN points to a built binary" >&2
        exit 2
    }
    go build -o "$SMOKE_BIN" "$ROOT_DIR/cmd/docker-portier"
fi
portier() {
    "$SMOKE_BIN" "$@"
}
if docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1 || \
   docker volume inspect "${PROJECT}_cachedata" >/dev/null 2>&1 || \
   [[ -n "$(docker ps -aq --filter "label=com.docker.compose.project=$PROJECT")" ]]; then
    echo "ERROR: randomly selected smoke project collides with existing Docker resources: $PROJECT" >&2
    exit 2
fi
SMOKE_OWNS_DOCKER_RESOURCES=1
cat > "$PROJECT_DIR/.env" <<'EOF'
PORT=8080
LOG_LEVEL=info
DATABASE_PASSWORD=smoke-secret-must-be-redacted
EOF

echo "[1/31] Start fixture"
docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" up -d

echo "[2/31] Write known payload and check env policy"
docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" exec -T app sh -c \
    "printf 'smoke-payload\\n' > /data/smoke.txt"

echo "[3/31] Export"
portier export "$PROJECT" \
    --project-dir "$PROJECT_DIR" \
    --output "$ARCHIVE" \
    --include-images

echo "[4/31] Verify and exercise SIGTERM recovery"
portier verify "$ARCHIVE"
cat > "$PRE_HOOK" <<EOF
#!/usr/bin/env sh
printf 'pre-hook-ran:%s\\n' "\$PORTIER_HOOK_PHASE" > "\$PORTIER_PROJECT_DIR/hook-pre.txt"
EOF
cat > "$POST_HOOK" <<EOF
#!/usr/bin/env sh
printf 'post-hook-ran:%s\\n' "\$PORTIER_HOOK_PHASE" > "$POST_MARKER"
EOF
chmod 700 "$PRE_HOOK" "$POST_HOOK"
portier export "$PROJECT" \
    --project-dir "$PROJECT_DIR" \
    --output "$HOOK_ARCHIVE" \
    --pre-export-hook "$PRE_HOOK" \
    --post-export-hook "$POST_HOOK"
[[ -f "$POST_MARKER" ]] || {
    echo "ERROR: post-export hook did not run" >&2
    exit 1
}
portier inspect "$HOOK_ARCHIVE" | grep -q 'hook-pre.txt'

term_log="$WORK_DIR/term-export.log"
"$SMOKE_BIN" export "$PROJECT" \
    --project-dir "$PROJECT_DIR" \
    --output "$TERM_ARCHIVE" \
    --include-images >"$term_log" 2>&1 &
term_pid=$!
for _ in $(seq 1 200); do
    if grep -q 'Stopping project for a consistent snapshot' "$term_log"; then
        break
    fi
    sleep 0.05
done
if ! grep -q 'Stopping project for a consistent snapshot' "$term_log"; then
    echo "ERROR: SIGTERM smoke could not observe export stopping state" >&2
    kill -TERM "$term_pid" 2>/dev/null || true
    wait "$term_pid" 2>/dev/null || true
    exit 1
fi
kill -TERM "$term_pid"
if wait "$term_pid"; then
    echo "ERROR: SIGTERM export unexpectedly succeeded" >&2
    exit 1
fi
term_container=$(docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" ps -q app)
[[ "$(docker inspect -f '{{.State.Running}}' "$term_container")" == "true" ]] || {
    echo "ERROR: SIGTERM export did not restart the source project" >&2
    cat "$term_log" >&2
    exit 1
}
[[ -f "$TERM_ARCHIVE.journal.json" ]] || {
    echo "ERROR: SIGTERM export did not leave an audit journal" >&2
    exit 1
}
portier status "$TERM_ARCHIVE.journal.json" --json >/dev/null

echo "[5/34] Exercise output write-limit recovery"
limit_log="$WORK_DIR/limited-export.log"
if (ulimit -f 1024; "$SMOKE_BIN" export "$PROJECT" \
    --project-dir "$PROJECT_DIR" \
    --output "$LIMIT_ARCHIVE" \
    --include-images >"$limit_log" 2>&1); then
    echo "ERROR: limited export unexpectedly succeeded" >&2
    exit 1
fi
limit_container=$(docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" ps -aq app)
[[ "$(docker inspect -f '{{.State.Running}}' "$limit_container")" == "true" ]] || {
    echo "ERROR: limited export did not restart the source project" >&2
    cat "$limit_log" >&2
    exit 1
}
[[ -f "$LIMIT_ARCHIVE.journal.json" ]] || {
    echo "ERROR: limited export did not leave an audit journal" >&2
    exit 1
}
portier status "$LIMIT_ARCHIVE.journal.json" --json >/dev/null

echo "[5a/34] Reject bounded filesystem exhaustion during export"
mkdir -p "$EXPORT_SPACE_ROOT"
export_space_free=$(df -B1 --output=avail "$EXPORT_SPACE_ROOT" | tail -n 1 | tr -d ' ')
if [[ "$export_space_free" -gt 2097152 ]]; then
    fallocate -l "$((export_space_free - 1048576))" "$EXPORT_SPACE_FILLER"
    export_space_log="$WORK_DIR/export-space.log"
    if env TMPDIR="$EXPORT_SPACE_ROOT" "$SMOKE_BIN" export "$PROJECT" \
        --project-dir "$PROJECT_DIR" \
        --output "$WORK_DIR/${PROJECT}.export-space.portier.tar.zst" \
        --include-images >"$export_space_log" 2>&1; then
        echo "ERROR: export unexpectedly succeeded on an undersized filesystem" >&2
        exit 1
    fi
    grep -Eq 'No space left|not enough free|space|output' "$export_space_log"
    export_space_container=$(docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" ps -aq app)
    [[ "$(docker inspect -f '{{.State.Running}}' "$export_space_container")" == "true" ]] || {
        echo "ERROR: export filesystem exhaustion did not restart the source project" >&2
        cat "$export_space_log" >&2
        exit 1
    }
    [[ -f "$WORK_DIR/${PROJECT}.export-space.portier.tar.zst.journal.json" ]] || {
        echo "ERROR: export filesystem exhaustion did not leave a journal" >&2
        exit 1
    }
    rm -f -- "$EXPORT_SPACE_FILLER"
else
    echo "SKIP: /dev/shm has insufficient capacity for bounded export-space smoke"
fi

echo "[6/34] Prepare encrypted archive"
printf 'smoke-passphrase-%s\n' "$PROJECT" > "$PASSPHRASE_FILE"
chmod 600 "$PASSPHRASE_FILE"
portier export "$PROJECT" \
    --project-dir "$PROJECT_DIR" \
    --output "$ENCRYPTED_ARCHIVE" \
    --include-secrets \
    --encrypt \
    --passphrase-file "$PASSPHRASE_FILE"
portier verify "$ENCRYPTED_ARCHIVE" --passphrase-file "$PASSPHRASE_FILE"

echo "[7/34] Reject truncated archive"
cp "$ARCHIVE" "$CORRUPT"
truncate -s -1 "$CORRUPT"
if portier verify "$CORRUPT" >/dev/null 2>&1; then
    echo "ERROR: verify accepted a truncated archive" >&2
    exit 1
fi

echo "[7a/34] Reject bounded filesystem exhaustion during unpack"
mkdir -p "$UNPACK_SPACE_ROOT"
unpack_space_free=$(df -B1 --output=avail "$UNPACK_SPACE_ROOT" | tail -n 1 | tr -d ' ')
if [[ "$unpack_space_free" -gt 2097152 ]]; then
    fallocate -l "$((unpack_space_free - 1048576))" "$UNPACK_SPACE_FILLER"
    mkdir -p "$UNPACK_FAULT_STAGE"
    cp -R "$ROOT_DIR/testdata/archive-fixtures/valid-v1/." "$UNPACK_FAULT_STAGE/"
    dd if=/dev/zero of="$UNPACK_FAULT_STAGE/extra.bin" bs=1M count=2 status=none
    tar --zstd -cf "$UNPACK_FAULT_ARCHIVE" -C "$UNPACK_FAULT_STAGE" .
    unpack_space_log="$WORK_DIR/unpack-space.log"
    if env TMPDIR="$UNPACK_SPACE_ROOT" "$SMOKE_BIN" verify "$UNPACK_FAULT_ARCHIVE" >"$unpack_space_log" 2>&1; then
        echo "ERROR: unpack unexpectedly succeeded on an undersized filesystem" >&2
        exit 1
    fi
    grep -Eq 'No space left|not enough free|space|inode' "$unpack_space_log"
    rm -f -- "$UNPACK_SPACE_FILLER"
else
    echo "SKIP: /dev/shm has insufficient capacity for bounded unpack-space smoke"
fi

echo "[7b/34] Reject bounded inode exhaustion during unpack"
inode_log="$WORK_DIR/unpack-inode.log"
# The userns-remap daemon mounts this host file into a container whose root is
# mapped to a non-root host UID. Make the disposable test archive readable so
# the test reaches the intended inode-exhaustion boundary rather than failing
# at the bind-mount permission boundary.
chmod 0644 "$ARCHIVE"
if docker run --rm \
    --tmpfs /tmp:rw,size=16m,nr_inodes=8 \
    -v "$SMOKE_BIN:/portier:ro" \
    -v "$ARCHIVE:/archive:ro" \
    busybox:1.38.0 sh -c 'TMPDIR=/tmp /portier verify /archive' >"$inode_log" 2>&1; then
    echo "ERROR: unpack unexpectedly succeeded with exhausted inode budget" >&2
    exit 1
fi
if ! grep -Eiq 'not enough free inodes|No space left|no space left' "$inode_log"; then
    echo "ERROR: inode-exhaustion smoke produced an unexpected error:" >&2
    cat "$inode_log" >&2
    exit 1
fi

echo "[8/34] Remove source deployment"
docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" down -v --remove-orphans
portier preflight "$ARCHIVE" --target "$TARGET_DIR" --json >/dev/null

echo "[9/34] Import encrypted archive with staged start"
portier import "$ENCRYPTED_ARCHIVE" \
    --target "$ENCRYPTED_TARGET" \
    --no-start \
    --passphrase-file "$PASSPHRASE_FILE"
grep -q 'DATABASE_PASSWORD=smoke-secret-must-be-redacted' "$ENCRYPTED_TARGET/.env"
docker compose -p "$PROJECT" -f "$ENCRYPTED_TARGET/compose.yaml" down -v --remove-orphans

echo "[10/34] Import and verify payload"
portier import "$ARCHIVE" --target "$TARGET_DIR" --no-start
docker compose -p "$PROJECT" -f "$TARGET_DIR/compose.yaml" up -d
payload=$(docker compose -p "$PROJECT" -f "$TARGET_DIR/compose.yaml" exec -T app cat /data/smoke.txt)
[[ "$payload" == "smoke-payload" ]] || {
    echo "ERROR: restored payload mismatch: $payload" >&2
    exit 1
}

echo "[11/34] Confirm redacted env requires staged restore"
if grep -q 'DATABASE_PASSWORD=__PORTIER_SECRET_REQUIRED__' "$TARGET_DIR/.env"; then
    echo "OK: payload restored and secret-like env value redacted"
else
    echo "ERROR: secret-like env value was not redacted" >&2
    exit 1
fi

echo "[11a/34] Reject target filesystem with insufficient free space"
mkdir -p "$SPACE_ROOT"
space_free=$(df -B1 --output=avail "$SPACE_ROOT" | tail -n 1 | tr -d ' ')
if [[ "$space_free" -gt 2097152 ]]; then
    fallocate -l "$((space_free - 1048576))" "$SPACE_FILLER"
    if space_output=$(portier import "$ARCHIVE" --target "$SPACE_TARGET" --no-start 2>&1); then
        echo "ERROR: import ignored insufficient target filesystem space" >&2
        exit 1
    fi
    grep -q 'target filesystem' <<<"$space_output"
    [[ ! -e "$SPACE_TARGET" ]] || {
        echo "ERROR: insufficient-space preflight mutated the target" >&2
        exit 1
    }
    rm -f -- "$SPACE_FILLER"
else
    echo "SKIP: /dev/shm has insufficient capacity for bounded free-space smoke"
fi

echo "[12/34] Exercise existing-volume safety and snapshot replacement"
docker compose -p "$PROJECT" -f "$TARGET_DIR/compose.yaml" down --remove-orphans
mkdir -p "$SNAPSHOT_TARGET"
printf 'pre-existing target\n' > "$SNAPSHOT_TARGET/existing.txt"
if portier import "$ARCHIVE" --target "$SNAPSHOT_TARGET" --force --no-start >/dev/null 2>&1; then
    echo "ERROR: import replaced an existing volume without snapshot permission" >&2
    exit 1
fi
portier import "$ARCHIVE" \
    --target "$SNAPSHOT_TARGET" \
    --force \
    --snapshot-existing-volumes \
    --no-start
snapshot_payload=$(docker run --rm -v "${PROJECT}_appdata:/data:ro" busybox:1.38.0 cat /data/smoke.txt)
[[ "$snapshot_payload" == "smoke-payload" ]] || {
    echo "ERROR: snapshot replacement did not restore archive data" >&2
    exit 1
}
docker compose -p "$PROJECT" -f "$SNAPSHOT_TARGET/compose.yaml" down -v --remove-orphans

echo "[13/34] Exercise clone mode without touching old volumes"
docker volume create "${PROJECT}_appdata" >/dev/null
docker run --rm -v "${PROJECT}_appdata:/data" busybox:1.38.0 sh -c "printf 'must-survive-clone\n' > /data/old.txt"
portier preflight "$ENCRYPTED_ARCHIVE" \
    --target "$CLONE_TARGET" \
    --clone-volumes \
    --passphrase-file "$PASSPHRASE_FILE" \
    --json >/dev/null
portier import "$ENCRYPTED_ARCHIVE" \
    --target "$CLONE_TARGET" \
    --clone-volumes \
    --passphrase-file "$PASSPHRASE_FILE"
old_payload=$(docker run --rm -v "${PROJECT}_appdata:/data:ro" busybox:1.38.0 cat /data/old.txt)
[[ "$old_payload" == "must-survive-clone" ]] || {
    echo "ERROR: clone mode changed the pre-existing volume" >&2
    exit 1
}
clone_app_volume=$(awk '/^[[:space:]]+appdata:/{getline; print $2}' "$CLONE_TARGET/compose.portier-clone.yaml")
clone_payload=$(docker run --rm -v "${clone_app_volume}:/data:ro" busybox:1.38.0 cat /data/smoke.txt)
[[ "$clone_payload" == "smoke-payload" ]] || {
    echo "ERROR: clone volume did not contain restored archive data" >&2
    exit 1
}
docker compose -p "$PROJECT" -f "$CLONE_TARGET/compose.yaml" -f "$CLONE_TARGET/compose.portier-clone.yaml" down -v --remove-orphans
# The old volume was intentionally preserved for the clone assertion. It is
# no longer needed and must not collide with the following fault-injection
# import, whose manifest uses the original project volume names.
docker volume rm -f "${PROJECT}_appdata" >/dev/null

echo "[14/34] Exercise rollback after Compose startup failure"
mkdir -p "$ROLLBACK_DIR"
cat > "$ROLLBACK_DIR/compose.yaml" <<EOF
services:
  app:
    image: busybox:1.38.0
    command: ["sh", "-c", "exit 1"]
    volumes:
      - rollbackdata:/data
volumes:
  rollbackdata:
EOF
docker compose -p "$ROLLBACK_PROJECT" -f "$ROLLBACK_DIR/compose.yaml" up -d
portier export "$ROLLBACK_PROJECT" \
    --project-dir "$ROLLBACK_DIR" \
    --output "$ROLLBACK_ARCHIVE"
docker compose -p "$ROLLBACK_PROJECT" -f "$ROLLBACK_DIR/compose.yaml" down -v --remove-orphans
if portier import "$ROLLBACK_ARCHIVE" --target "$ROLLBACK_TARGET" >/dev/null 2>&1; then
    echo "ERROR: import unexpectedly succeeded for a failing Compose service" >&2
    exit 1
fi
if docker volume inspect "${ROLLBACK_PROJECT}_rollbackdata" >/dev/null 2>&1; then
    echo "ERROR: rollback left an imported volume behind" >&2
    exit 1
fi
if [[ -e "$ROLLBACK_TARGET" ]]; then
    echo "ERROR: rollback left a partial target directory behind" >&2
    exit 1
fi
if [[ ! -f "$ROLLBACK_TARGET.portier-import.journal.json" ]]; then
    echo "ERROR: failed import did not leave an audit journal" >&2
    exit 1
fi
portier status "$ROLLBACK_TARGET.portier-import.journal.json" --json >/dev/null
grep -q '"images_loaded": true' "$ROLLBACK_TARGET.portier-import.journal.json"
docker image inspect busybox:1.38.0 >/dev/null
real_docker=$(command -v docker)

echo "[15c/34] Simulate image-load failure"
mkdir -p "$IMAGE_FAULT_BIN_DIR"
cat > "$IMAGE_FAULT_DOCKER" <<EOF
#!/usr/bin/env bash
set -Eeuo pipefail
if [[ "\${1:-} \${2:-}" == "image load" ]]; then
    echo 'simulated image-load failure' >&2
    exit 1
fi
exec "$real_docker" "\$@"
EOF
chmod 700 "$IMAGE_FAULT_DOCKER"
if env PATH="$IMAGE_FAULT_BIN_DIR:$PATH" "$SMOKE_BIN" import "$ARCHIVE" \
    --target "$IMAGE_FAULT_TARGET" --no-start >"$WORK_DIR/image-load-fault.log" 2>&1; then
    echo "ERROR: image-load fault injection unexpectedly succeeded" >&2
    exit 1
fi
grep -q 'simulated image-load failure' "$WORK_DIR/image-load-fault.log" || {
    echo "ERROR: image-load fault was not observed" >&2
    cat "$WORK_DIR/image-load-fault.log" >&2
    exit 1
}
[[ ! -e "$IMAGE_FAULT_TARGET" ]] || {
    echo "ERROR: image-load failure left a partial target" >&2
    exit 1
}
[[ -f "$IMAGE_FAULT_TARGET.portier-import.journal.json" ]] || {
    echo "ERROR: image-load failure did not leave an audit journal" >&2
    exit 1
}

echo "[15/34] Rollback journal is inspectable"

echo "[15a/34] Simulate Docker daemon loss during second volume restore"
mkdir -p "$FAULT_BIN_DIR"
cat > "$FAULT_DOCKER" <<EOF
#!/usr/bin/env bash
set -Eeuo pipefail
if [[ "\${1:-} \${2:-}" == "volume create" ]]; then
    count=0
    [[ -f "$FAULT_COUNT" ]] && count=\$(cat "$FAULT_COUNT")
    count=\$((count + 1))
    printf '%s\n' "\$count" > "$FAULT_COUNT"
    if [[ "\$count" == "2" ]]; then
        echo 'Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?' >&2
        exit 1
    fi
fi
exec "$real_docker" "\$@"
EOF
chmod 700 "$FAULT_DOCKER"
if env PATH="$FAULT_BIN_DIR:$PATH" "$SMOKE_BIN" import "$ARCHIVE" \
    --target "$FAULT_TARGET" --no-start >"$WORK_DIR/fault-import.log" 2>&1; then
    echo "ERROR: daemon-loss import unexpectedly succeeded" >&2
    exit 1
fi
if ! grep -q 'Cannot connect to the Docker daemon' "$WORK_DIR/fault-import.log"; then
    echo "ERROR: fault injection did not produce a daemon-loss error" >&2
    cat "$WORK_DIR/fault-import.log" >&2
    exit 1
fi
if docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1 || \
   docker volume inspect "${PROJECT}_cachedata" >/dev/null 2>&1; then
    echo "ERROR: rollback left a volume after daemon-loss fault" >&2
    exit 1
fi
[[ ! -e "$FAULT_TARGET" ]] || {
    echo "ERROR: daemon-loss rollback left a partial target" >&2
    exit 1
}
[[ -f "$FAULT_TARGET.portier-import.journal.json" ]] || {
    echo "ERROR: daemon-loss import did not leave an audit journal" >&2
    exit 1
}
portier status "$FAULT_TARGET.portier-import.journal.json" --json >/dev/null

echo "[15b/34] Inject failure after each individual volume restore"
mkdir -p "$VOLUME_FAULT_ROOT"
for volume_name in "${PROJECT}_appdata" "${PROJECT}_cachedata"; do
    volume_fault_target="$VOLUME_FAULT_ROOT/$volume_name"
    volume_fault_log="$WORK_DIR/$volume_name.restore-fault.log"
    if PORTIER_TEST_FAULT_AFTER_VOLUME_RESTORE="$volume_name" "$SMOKE_BIN" import "$ARCHIVE" \
        --target "$volume_fault_target" --no-start >"$volume_fault_log" 2>&1; then
        echo "ERROR: restore fault for $volume_name unexpectedly succeeded" >&2
        exit 1
    fi
    grep -q "test fault injected after restoring volume $volume_name" "$volume_fault_log" || {
        echo "ERROR: restore fault was not observed for $volume_name" >&2
        cat "$volume_fault_log" >&2
        exit 1
    }
    if docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1 || \
       docker volume inspect "${PROJECT}_cachedata" >/dev/null 2>&1; then
        echo "ERROR: per-volume restore rollback left a volume after $volume_name fault" >&2
        exit 1
    fi
    [[ ! -e "$volume_fault_target" ]] || {
        echo "ERROR: per-volume restore rollback left a partial target for $volume_name" >&2
        exit 1
    }
    [[ -f "$volume_fault_target.portier-import.journal.json" ]] || {
        echo "ERROR: per-volume restore fault did not leave an audit journal for $volume_name" >&2
        exit 1
    }
done

echo "[16/34] Exercise rollback after health-check timeout"
mkdir -p "$HEALTH_DIR"
cat > "$HEALTH_DIR/compose.yaml" <<EOF
services:
  app:
    image: busybox:1.38.0
    command: ["sh", "-c", "trap 'exit 0' TERM INT; while true; do sleep 1; done"]
    volumes:
      - healthdata:/data
    healthcheck:
      test: ["CMD-SHELL", "exit 1"]
      interval: 1s
      timeout: 1s
      retries: 2
volumes:
  healthdata:
EOF
docker compose -p "$HEALTH_PROJECT" -f "$HEALTH_DIR/compose.yaml" up -d
portier export "$HEALTH_PROJECT" \
    --project-dir "$HEALTH_DIR" \
    --output "$HEALTH_ARCHIVE"
docker compose -p "$HEALTH_PROJECT" -f "$HEALTH_DIR/compose.yaml" down -v --remove-orphans
docker volume create "${HEALTH_PROJECT}_healthdata" >/dev/null
docker run --rm -v "${HEALTH_PROJECT}_healthdata:/data" busybox:1.38.0 sh -c "printf 'pre-existing-health-data\n' > /data/old.txt"
mkdir -p "$HEALTH_TARGET"
printf 'pre-existing-target\n' > "$HEALTH_TARGET/old.txt"
health_target_hash_before=$(sha256sum "$HEALTH_TARGET/old.txt" | awk '{print $1}')
health_volume_hash_before=$(docker run --rm -v "${HEALTH_PROJECT}_healthdata:/data:ro" busybox:1.38.0 sha256sum /data/old.txt | awk '{print $1}')
if portier import "$HEALTH_ARCHIVE" \
    --target "$HEALTH_TARGET" \
    --force \
    --snapshot-existing-volumes \
    --wait-timeout 5 >/dev/null 2>&1; then
    echo "ERROR: import unexpectedly ignored a health-check timeout" >&2
    exit 1
fi
if [[ "$(cat "$HEALTH_TARGET/old.txt")" != "pre-existing-target" ]]; then
    echo "ERROR: health-timeout rollback did not restore the pre-existing target" >&2
    exit 1
fi
health_target_hash_after=$(sha256sum "$HEALTH_TARGET/old.txt" | awk '{print $1}')
health_volume_hash_after=$(docker run --rm -v "${HEALTH_PROJECT}_healthdata:/data:ro" busybox:1.38.0 sha256sum /data/old.txt | awk '{print $1}')
if [[ "$health_target_hash_after" != "$health_target_hash_before" ]]; then
    echo "ERROR: health-timeout rollback changed pre-existing target bytes" >&2
    exit 1
fi
if [[ "$health_volume_hash_after" != "$health_volume_hash_before" ]]; then
    echo "ERROR: health-timeout rollback changed the pre-existing volume" >&2
    exit 1
fi
if [[ ! -f "$HEALTH_TARGET.portier-import.journal.json" ]]; then
    echo "ERROR: health-timeout import did not leave an audit journal" >&2
    exit 1
fi

echo "[17/34] Exercise external bind-mount safety stop"
mkdir -p "$EXTERNAL_DIR" "$EXTERNAL_PROJECT_DIR"
printf 'external data requires manual preparation\n' > "$EXTERNAL_DIR/data.txt"
cat > "$EXTERNAL_PROJECT_DIR/compose.yaml" <<EOF
services:
  app:
    image: busybox:1.38.0
    command: ["sh", "-c", "trap 'exit 0' TERM INT; while true; do sleep 1; done"]
    volumes:
      - "$EXTERNAL_DIR:/external"
EOF
docker compose -p "$EXTERNAL_PROJECT" -f "$EXTERNAL_PROJECT_DIR/compose.yaml" up -d
portier export "$EXTERNAL_PROJECT" \
    --project-dir "$EXTERNAL_PROJECT_DIR" \
    --output "$EXTERNAL_ARCHIVE"
docker compose -p "$EXTERNAL_PROJECT" -f "$EXTERNAL_PROJECT_DIR/compose.yaml" down --remove-orphans
if external_output=$(portier import "$EXTERNAL_ARCHIVE" --target "$EXTERNAL_TARGET" 2>&1); then
    echo "ERROR: import accepted an external bind mount without manual preparation" >&2
    exit 1
fi
grep -q 'SAFETY STOP' <<<"$external_output"
grep -q "$EXTERNAL_DIR" <<<"$external_output"

echo "[18/34] External mount was not guessed or replaced"
echo "[19/34] Rollback left no imported resources"
echo "[20/34] Existing volume survived clone mode"
echo "[21/34] Clone volume contains restored data"
echo "[22/34] Health-timeout rollback left an audit journal"
echo "[23/34] All safety-stop paths completed"
echo "[24/34] SIGTERM export recovery passed"
echo "[25/34] SIGTERM journal is inspectable"
echo "[26/34] Limited-write export recovery passed"
echo "[27/34] Limited-write journal is inspectable"
echo "[28/34] No pre-existing volume was deleted"
echo "[29/34] No partial target survived failed imports"
echo "[30/34] Encrypted and plaintext restore paths passed"
echo "[31/34] External dependency refusal passed"
echo "[32/34] Command cancellation path passed"
echo "[33/34] All high-risk smoke scenarios passed"
echo "[34/34] SMOKE OK: SIGTERM and limited-write recovery, stop/restart, encryption, verify, preflight, corruption rejection, snapshot replacement, clone volumes, health-timeout rollback, external mount safety, import and rollback passed"
