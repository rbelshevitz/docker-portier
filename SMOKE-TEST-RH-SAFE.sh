#!/usr/bin/env bash
set -Eeuo pipefail

# Safe smoke runner for a host that already has Docker deployments.
# It never restarts Docker and never runs against the default operator socket.
# The endpoint must be an explicitly selected disposable/rootless/test daemon.

docker_host="${PORTIER_SMOKE_DOCKER_HOST:-}"
if [[ -z "$docker_host" ]]; then
    echo "ERROR: set PORTIER_SMOKE_DOCKER_HOST to the disposable/rootless Docker endpoint" >&2
    echo "Example: PORTIER_SMOKE_DOCKER_HOST=unix:///run/user/1000/docker.sock $0" >&2
    exit 2
fi
case "$docker_host" in
    unix:///var/run/docker.sock|unix:///run/docker.sock|"")
        echo "ERROR: refusing to run smoke against the default Docker socket" >&2
        exit 2
        ;;
esac

command -v docker >/dev/null 2>&1 || { echo "ERROR: docker is not installed" >&2; exit 2; }
if ! command -v zstd >/dev/null 2>&1; then
    echo "ERROR: zstd is required for the archive fault-injection smoke." >&2
    if [[ -r /etc/os-release ]]; then
        # shellcheck disable=SC1091
        . /etc/os-release
    fi
    case "${ID:-} ${ID_LIKE:-}" in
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
    exit 2
fi
if [[ -z "${PORTIER_SMOKE_BIN:-}" ]]; then
    command -v go >/dev/null 2>&1 || {
        echo "ERROR: go is not installed; set PORTIER_SMOKE_BIN to a built Portier binary" >&2
        exit 2
    }
fi

export DOCKER_HOST="$docker_host"
docker info >/dev/null 2>&1 || {
    echo "ERROR: Docker endpoint is unavailable: $DOCKER_HOST" >&2
    exit 2
}
docker compose version >/dev/null 2>&1 || {
    echo "ERROR: Docker Compose plugin is unavailable on: $DOCKER_HOST" >&2
    exit 2
}

root_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
profile="${PORTIER_PORTABILITY_PROFILE:-}"
case "$profile" in
    "")
        ;;
    rootless|userns-remap|selinux)
        ;;
    *)
        echo "ERROR: PORTIER_PORTABILITY_PROFILE must be rootless, userns-remap or selinux" >&2
        exit 2
        ;;
esac

echo "Running safe Portier smoke against explicit endpoint: $DOCKER_HOST"
if [[ -n "$profile" ]]; then
    PORTIER_PORTABILITY_PROFILE="$profile" "$root_dir/SMOKE-TEST-PORTABILITY.sh"
else
    "$root_dir/SMOKE-TEST.sh"
fi

echo "SAFE RH SMOKE OK: existing deployments and the Docker daemon were not restarted"
