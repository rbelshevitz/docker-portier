#!/usr/bin/env bash
set -Eeuo pipefail

# Run on the separately prepared target host. The selected profile is an
# assertion, not a label: the script refuses to run if Docker does not report
# the requested security mode.
profile="${PORTIER_PORTABILITY_PROFILE:-}"
case "$profile" in
    rootless|userns-remap|selinux) ;;
    *)
        echo "SKIP: set PORTIER_PORTABILITY_PROFILE to rootless, userns-remap or selinux" >&2
        exit 0
        ;;
esac

command -v docker >/dev/null 2>&1 || { echo "SKIP: docker is not installed" >&2; exit 0; }
docker info >/dev/null 2>&1 || { echo "SKIP: Docker daemon is not available" >&2; exit 0; }
docker compose version >/dev/null 2>&1 || { echo "SKIP: Docker Compose plugin is not available" >&2; exit 0; }

info=$(docker info --format '{{json .}}')
case "$profile" in
    rootless)
        grep -Eiq '"Rootless"[[:space:]]*:[[:space:]]*true|rootless' <<<"$info" || {
            echo "ERROR: requested rootless profile, but Docker did not report rootless mode" >&2
            exit 1
        }
        ;;
    userns-remap)
        grep -Eiq 'userns|userns-remap' <<<"$info" || {
            echo "ERROR: requested userns-remap profile, but Docker did not report it" >&2
            exit 1
        }
        ;;
    selinux)
        grep -Eiq 'selinux' <<<"$info" || {
            echo "ERROR: requested SELinux profile, but Docker did not report SELinux" >&2
            exit 1
        }
        ;;
esac

echo "Running Portier smoke under Docker profile: $profile"
"$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)/SMOKE-TEST.sh"
echo "PORTABILITY SMOKE OK: $profile"
