#!/usr/bin/env bash
set -Eeuo pipefail

# Opt-in smoke test for a private Docker Engine. It never touches the
# operator's default daemon. Starting dockerd requires the permissions and
# kernel features of the host; set PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1.
if [[ "${PORTIER_RUN_ISOLATED_DAEMON_SMOKE:-}" != "1" ]]; then
    echo "SKIP: set PORTIER_RUN_ISOLATED_DAEMON_SMOKE=1 to run the isolated daemon smoke" >&2
    exit 0
fi
IMAGE_TAR="${PORTIER_ISOLATED_IMAGE_TAR:-}"
if [[ -z "$IMAGE_TAR" || ! -r "$IMAGE_TAR" ]]; then
    echo "ERROR: set PORTIER_ISOLATED_IMAGE_TAR to a readable BusyBox image tar" >&2
    echo "Create it from the disposable source daemon with: docker save busybox:1.38.0 -o /tmp/portier-busybox.tar" >&2
    exit 2
fi

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
for command_name in docker dockerd; do
    command -v "$command_name" >/dev/null 2>&1 || {
        echo "SKIP: required command not found: $command_name" >&2
        exit 0
    }
done

WORK_DIR=$(mktemp -d "${TMPDIR:-/tmp}/docker-portier-isolated.XXXXXX")
SOCKET="$WORK_DIR/docker.sock"
DOCKER_ROOT="$WORK_DIR/docker-root"
EXEC_ROOT="$WORK_DIR/docker-exec"
PID_FILE="$WORK_DIR/dockerd.pid"
LOG_FILE="$WORK_DIR/dockerd.log"
PROJECT="portier-isolated-${RANDOM}-${RANDOM}"
PROJECT_DIR="$WORK_DIR/project"
TARGET_DIR="$WORK_DIR/restored"
ARCHIVE="$WORK_DIR/$PROJECT.tar.zst"
PORTIER_BIN="${PORTIER_SMOKE_BIN:-$WORK_DIR/docker-portier}"
mkdir -p "$PROJECT_DIR"
cp -R "$ROOT_DIR/testdata/compose-fixture/." "$PROJECT_DIR/"

cleanup() {
    set +e
    DOCKER_HOST="unix://$SOCKET" docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" down -v --remove-orphans >/dev/null 2>&1
    if [[ -f "$PID_FILE" ]]; then
        kill "$(cat "$PID_FILE")" >/dev/null 2>&1
    fi
    rm -rf -- "$WORK_DIR"
}
trap cleanup EXIT

start_daemon() {
    dockerd --data-root "$DOCKER_ROOT" --exec-root "$EXEC_ROOT" --pidfile "$PID_FILE" \
        --host "unix://$SOCKET" --storage-driver vfs --iptables=false --bridge=none \
        --ip-forward=false --ip-masq=false >"$LOG_FILE" 2>&1 &
    for _ in $(seq 1 60); do
        if DOCKER_HOST="unix://$SOCKET" docker info >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    cat "$LOG_FILE" >&2
    return 1
}

start_daemon
DOCKER_HOST="unix://$SOCKET" docker load -i "$IMAGE_TAR"
DOCKER_HOST="unix://$SOCKET" docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" up -d
if [[ -n "${PORTIER_SMOKE_BIN:-}" ]]; then
    [[ -x "$PORTIER_BIN" ]] || {
        echo "ERROR: PORTIER_SMOKE_BIN is not executable: $PORTIER_BIN" >&2
        exit 2
    }
else
    command -v go >/dev/null 2>&1 || {
        echo "ERROR: go is required unless PORTIER_SMOKE_BIN points to a built binary" >&2
        exit 2
    }
    go build -o "$PORTIER_BIN" "$ROOT_DIR/cmd/docker-portier"
fi
DOCKER_HOST="unix://$SOCKET" "$PORTIER_BIN" export "$PROJECT" --project-dir "$PROJECT_DIR" --output "$ARCHIVE"
DOCKER_HOST="unix://$SOCKET" docker compose -p "$PROJECT" -f "$PROJECT_DIR/compose.yaml" down -v --remove-orphans

# Kill the private daemon after the first volume has been created. This is a
# real daemon-loss boundary, followed by a real restart and journal inspection.
DOCKER_HOST="unix://$SOCKET" PORTIER_TEST_FAULT_AFTER_VOLUME_RESTORE="${PROJECT}_cachedata" \
    "$PORTIER_BIN" import "$ARCHIVE" --target "$TARGET_DIR" --no-start >"$WORK_DIR/import.log" 2>&1 &
import_pid=$!
for _ in $(seq 1 30); do
    if DOCKER_HOST="unix://$SOCKET" docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1; then
        daemon_pid=$(cat "$PID_FILE")
        kill "$daemon_pid"
        for _ in $(seq 1 10); do
            kill -0 "$daemon_pid" >/dev/null 2>&1 || break
            sleep 1
        done
        rm -f -- "$PID_FILE"
        break
    fi
    sleep 1
done
wait "$import_pid" || true
start_daemon
[[ -f "$TARGET_DIR.portier-import.journal.json" ]] || {
    echo "ERROR: isolated daemon-loss import left no journal" >&2
    cat "$WORK_DIR/import.log" >&2
    exit 1
}
grep -q "${PROJECT}_appdata" "$TARGET_DIR.portier-import.journal.json" || {
    echo "ERROR: isolated daemon-loss journal did not record the created volume" >&2
    cat "$TARGET_DIR.portier-import.journal.json" >&2
    exit 1
}
if DOCKER_HOST="unix://$SOCKET" docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1; then
    echo "Journal recorded the volume left unreachable during daemon loss; removing only this test resource after inspection"
    DOCKER_HOST="unix://$SOCKET" docker volume rm -f "${PROJECT}_appdata" "${PROJECT}_cachedata" >/dev/null
fi
if DOCKER_HOST="unix://$SOCKET" docker volume inspect "${PROJECT}_appdata" >/dev/null 2>&1; then
    echo "ERROR: isolated daemon-loss test cleanup left a volume" >&2
    exit 1
fi

echo "ISOLATED DAEMON SMOKE OK: daemon loss, restart and journal recovery boundary passed"
