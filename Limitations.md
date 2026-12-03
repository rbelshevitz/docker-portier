# Limitations

This document describes cases where a Docker Compose archive is not fully
portable or where an operator must make an explicit decision.

## File metadata

The portable baseline preserves regular file contents, mode bits, numeric
UID/GID, timestamps, directories and symlinks.

The default helper does not promise complete preservation of:

- POSIX ACLs;
- extended attributes and file capabilities;
- SELinux contexts;
- device nodes and other special files;
- every hard-link relationship.

Restoring under rootless Docker or `userns-remap` can map container UIDs/GIDs to
different host IDs. A successful restore does not imply identical host-side
ownership.

## SELinux and bind mounts

On Rocky Linux and other SELinux-enabled systems, bind-mount labels are part of
the destination host policy. Portier does not silently apply `:z`, `:Z`,
`chcon`, or `restorecon`.

Absolute bind-mount paths are host-specific. The destination administrator must
review them before starting the restored Compose project.

## Permissions and root

Portier does not need to run as root, but it needs access to the Docker daemon.
In Docker's standard rootful configuration, access to the Docker socket or the
`docker` group grants full daemon access and should be treated as
host-root-equivalent. This is not universal: rootless mode and authorization
plugins can change the access model. The `docker` group must not be treated as
a restricted operator role unless the host has an explicit authorization layer.

Export requires read access to the Compose project and bind-mount sources.
Import requires write access to the target project directory. Rootless Docker
and `userns-remap` may change the resulting host ownership through UID/GID
mapping; test the restored application with the destination account and
filesystem policy.

## Docker daemon locality

Export must run on the host that owns the Docker daemon and the Compose project
filesystem. Portier refuses to export through a remote Docker context because
bind-mount paths and the target filesystem would otherwise refer to different
machines. Run Portier on the Docker host, or move the project and archive
operation to that host first.

## Volumes and drivers

Named volumes can be archived through a temporary helper container. External
volumes, NFS/CIFS mounts and third-party volume drivers are not self-contained
in the archive. The destination must provide a compatible driver and resource.

Anonymous volumes and volumes that were never attached to a container may not
be discoverable from the running project in the same way as declared named
volumes.

## Mount points and image layers

Docker can mount a named volume, bind mount, tmpfs, or the container writable
layer at a path. A mount hides the image-layer contents at that path while the
mount is active. Portier treats persistent mounts as deployment data and does
not attempt to archive the hidden image-layer directory separately.

Data written only to the container writable layer is not a portable persistent
dataset. It must be moved to a named volume or bind mount if it is expected to
survive migration.

Bind-mount paths are resolved by the Docker daemon host, not necessarily by the
machine running the Docker CLI. Nested mounts and mount propagation are host
kernel concerns; Portier does not reproduce the host mount namespace. Docker's
default bind/volume propagation is `rprivate` unless the Compose definition
requests otherwise.

Bind mounts outside the Compose project directory are recorded in the manifest
but are not written to arbitrary host paths during import. The administrator
must recreate or review those paths manually before starting the restored
project. This avoids treating an archive as authorization to overwrite an
unrelated host directory.

Never copy or edit `/var/lib/docker`, `overlay2`, `aufs`, `merged`, `diff`,
`upperdir` or `lowerdir` directories as an archive source. These are internal
storage-driver implementation details. Images must move through Docker image
save/load, and data through volume or bind-mount capture.

AUFS is not a portability target: Docker deprecated it and removed the AUFS
storage driver in Engine v24.0. A deployment created on an old AUFS host must
be exported through Docker before migrating to a current Engine.

## Networks

Container IP addresses, bridge state and network namespace state are not
portable archive data. Compose recreates managed networks and service DNS
names on startup.

External networks are not bundled or created automatically. They must exist on
the destination with compatible settings before restore/start.

## Consistency

Stopping a Compose project improves filesystem consistency but does not replace
database-aware backup procedures. For databases, use application-native dumps
or a database-consistent snapshot when required.

`--no-stop` is suitable only when the application provides its own consistency
guarantees. A live copy may contain an incomplete database or concurrently
changed files.

## Images and platforms

Images are exported from the local Docker image store. An image tag is not a
guarantee that the same platform or digest exists on every host.

Multi-platform deployments should select and test the target platform. Images
built only for another architecture cannot be started after import.

The Portier binary itself supports Linux `amd64` and `arm64`. This is separate
from image compatibility: an ARM64 Portier can archive an `amd64` image, but
that image still needs emulation or an ARM64 variant to run on an ARM64 host.
Cross-compilation verifies the binary only; restore tests must run against the
target Docker Engine and image platform.

## Restart and startup

Portier preserves the Compose files and asks Compose to start the restored
deployment. Restart policies, `depends_on` conditions and health checks remain
Compose concerns.

Container running state is not a portable snapshot. Use an explicit start
option after verification and review external dependencies first.

## Security

Archives are not encrypted by default. Use `--encrypt` for optional passphrase
protection. An archive made with `--include-secrets` may include `.env` files
and must be treated as a credential backup, whether or not it is encrypted.

Access to a rootful Docker socket is effectively root-level access to the host.
CI runners that execute Portier must be trusted and isolated appropriately.

## Storage and interruption

Export requires temporary space for the unpacked project, image tar and volume
archives. A failed or interrupted export must be discarded and repeated; a
partial archive is never considered valid.

Free bytes are not the only filesystem limit: a restore can fail because the
destination has exhausted inodes, xattr space, quotas or project quotas. Docker
storage-driver requirements also apply. For example, `overlay2` on XFS requires
`ftype=1`; changing the Docker storage driver can make existing images and
containers inaccessible until they are restored from another copy.

Portier does not manipulate Docker's internal `/var/lib/docker` layout. Volume
data must be accessed through Docker volume mounts.

