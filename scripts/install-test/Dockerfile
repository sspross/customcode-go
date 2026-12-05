# A throwaway host for scripts/test-install.sh: systemd as PID 1, a user with sudo, and
# nothing of customcode. The release files, the release stub and the install script are
# copied in per run, so the image is the same for every scenario. systemd needs a
# privileged container; the units that would reach for the kernel of the Docker host
# (modules, sysctl, debug mounts) are masked.

FROM debian:trixie-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      systemd systemd-sysv dbus dbus-user-session libpam-systemd \
      sudo curl ca-certificates util-linux procps iproute2 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --shell /bin/bash tester \
 && echo 'tester ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/tester \
 && systemctl mask getty.target console-getty.service \
      systemd-modules-load.service systemd-sysctl.service \
      sys-kernel-debug.mount sys-kernel-tracing.mount sys-fs-fuse-connections.mount

STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
