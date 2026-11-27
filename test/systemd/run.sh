#!/bin/sh
# Installs the panel and the agent in a Debian container with systemd.
# Needs "make build" first and Docker with privileged containers.
# The single quotes are meant: the commands expand inside the container.
# shellcheck disable=SC2016
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
IMAGE=ncc-systemd-test
CONTAINER=ncc-systemd-test-$$
PANEL=http://127.0.0.1:8080
PASSWORD=senha-de-teste

step() { printf '== %s\n' "$*"; }
inside() { docker exec "$CONTAINER" sh -ec "$1"; }
cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		docker exec "$CONTAINER" journalctl --no-pager -n 40 -u ncc-panel -u ncc-agent || true
	fi
	docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
	exit "$status"
}

# wait_until COMMAND: retries for up to 60 seconds.
wait_until() {
	tries=0
	until inside "$1" >/dev/null 2>&1; do
		tries=$((tries + 1))
		[ "$tries" -lt 60 ] || { echo "timed out: $1" >&2; return 1; }
		sleep 1
	done
}

api() { echo "curl -fsS -b /tmp/cookies -c /tmp/cookies -H 'Content-Type: application/json' $*"; }
online() { wait_until "$(api $PANEL/api/servers) | grep -q '\"status\":\"online\"'"; }
login() { inside "$(api -d "'{\"password\":\"$PASSWORD\"}'" $PANEL/api/login)"; }

docker build -q -t "$IMAGE" "$ROOT/test/systemd" >/dev/null
trap cleanup EXIT
trap 'exit 1' INT TERM
docker run -d --name "$CONTAINER" --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock \
	-v "$ROOT/bin:/src/bin:ro" -v "$ROOT/deploy:/src/deploy:ro" "$IMAGE" >/dev/null
wait_until 'systemctl is-system-running | grep -Eq "running|degraded"'

step "panel install"
inside '/src/deploy/install-panel.sh'
inside 'systemctl is-active ncc-panel'
inside '[ "$(ps -o user= -C ncc-panel)" = ncc-panel ]'
inside '[ "$(stat -c %a:%U /var/lib/ncc-panel)" = 700:ncc-panel ]'

step "password"
inside "! echo $PASSWORD | ncc-panel set-password"
inside "echo $PASSWORD | runuser -u ncc-panel -- ncc-panel set-password"
login

step "agent install with the command shown by the panel"
command=$(inside "$(api -d "'{\"name\":\"debian\"}'" $PANEL/api/servers)" | sed -n 's/.*"command":"\([^"]*\)".*/\1/p')
[ -n "$command" ]
inside "$command"
inside 'systemctl is-active ncc-agent'
inside '[ "$(ps -o user:32= -C ncc-agent | tr -d " ")" = ncc-agent ]'
inside '[ "$(stat -c %a:%U:%G /etc/ncc-agent/config)" = 640:root:ncc-agent ]'
inside '! ss -lntup | grep -q ncc-agent'
online

step "failed services reach the panel"
inside 'systemd-run --unit=quebrado /bin/false'
wait_until "$(api $PANEL/api/servers/1) | grep -q quebrado.service"

step "warning when the services cannot be listed"
inside 'mv /run/dbus/system_bus_socket /run/dbus/off'
inside "$command 2>&1 | grep -q 'aviso:.*dbus'"
inside 'mv /run/dbus/off /run/dbus/system_bus_socket'
inside "! $command 2>&1 | grep -q aviso:"

step "services return after a restart"
docker restart "$CONTAINER" >/dev/null
wait_until 'systemctl is-active ncc-panel ncc-agent'
sleep 5
login # /tmp, with the session cookie, does not survive a restart
online

step "running the installers again"
inside "$command"
inside "curl -fsSL $PANEL/install.sh | sh"
inside '/src/deploy/install-panel.sh --port 9090'
inside '/src/deploy/install-panel.sh'
inside 'grep -q -- "--listen :9090" /etc/systemd/system/ncc-panel.service'
inside '/src/deploy/install-panel.sh --port 8080'
inside "! /src/deploy/install-panel.sh --port 80"
online

step "running the installer again updates the panel address and keeps the code"
inside 'grep NCC_TOKEN= /etc/ncc-agent/config > /tmp/token'
inside "sed -i 's#^NCC_PANEL_URL=.*#NCC_PANEL_URL=http://127.0.0.1:1#' /etc/ncc-agent/config"
inside "curl -fsSL $PANEL/install.sh | sh"
inside "grep -qx NCC_PANEL_URL=$PANEL /etc/ncc-agent/config"
inside 'grep NCC_TOKEN= /etc/ncc-agent/config | cmp - /tmp/token'
inside '[ "$(stat -c %a:%U:%G /etc/ncc-agent/config)" = 640:root:ncc-agent ]'
sleep 35 # long enough to be offline had the agent stopped sending
online

step "uninstall"
inside "curl -fsSL $PANEL/install.sh > /tmp/install.sh"
inside 'sh /tmp/install.sh --uninstall && sh /tmp/install.sh --uninstall'
inside '! id ncc-agent && ! getent group ncc-agent && [ ! -e /etc/ncc-agent ] && [ ! -e /usr/local/bin/ncc-agent ] && [ ! -e /etc/systemd/system/ncc-agent.service ]'
inside "! curl -fsSL $PANEL/install.sh | grep -q __"
inside "sh /tmp/install.sh 2>&1 | grep -q -- --token"
inside '/src/deploy/install-panel.sh --uninstall'
inside '[ ! -e /usr/local/bin/ncc-panel ] && [ -f /var/lib/ncc-panel/panel.db ]'
inside '! systemctl is-active ncc-panel'

echo OK
