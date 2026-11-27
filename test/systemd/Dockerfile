FROM debian:13
RUN apt-get update && apt-get install -y --no-install-recommends systemd systemd-sysv dbus curl ca-certificates sudo procps iproute2 hostname
# The container runs privileged: mask everything that would touch the devices,
# consoles or kernel settings of the host.
RUN systemctl mask systemd-udevd.service systemd-udevd-kernel.socket systemd-udevd-control.socket \
	systemd-udev-trigger.service systemd-udev-settle.service systemd-modules-load.service \
	systemd-sysctl.service systemd-binfmt.service proc-sys-fs-binfmt_misc.automount \
	systemd-tmpfiles-setup-dev.service systemd-tmpfiles-setup-dev-early.service \
	getty.target getty@tty1.service console-getty.service serial-getty@.service \
	systemd-logind.service systemd-remount-fs.service systemd-timesyncd.service \
	sys-kernel-config.mount sys-kernel-debug.mount sys-kernel-tracing.mount \
	dev-hugepages.mount dev-mqueue.mount systemd-pstore.service fstrim.timer
STOPSIGNAL SIGRTMIN+3
CMD ["/lib/systemd/systemd"]
