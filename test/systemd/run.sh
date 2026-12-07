#!/bin/sh
# Installs the panel and the agent in a Debian container with systemd.
# Needs "make build" first and Docker with privileged containers.
# The single quotes are meant: the commands expand inside the container.
# shellcheck disable=SC2016
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
IMAGE=ncc-systemd-test
CONTAINER=ncc-systemd-test-$$
PANEL=https://127.0.0.1:8443
CA=/var/lib/ncc-panel/ca.crt
WRONG_PIN=sha256//AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=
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

# Without -k: the panel is verified against its own authority, as in a browser.
api() { echo "curl -fsS --cacert $CA -b /tmp/cookies -c /tmp/cookies -H 'Content-Type: application/json' $*"; }
# agent_command FIELD: the update or uninstall command the panel shows.
agent_command() { inside "$(api $PANEL/api/agent-commands)" | sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"; }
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
inside '[ "$(stat -c %a:%U /var/lib/ncc-panel/ca.key /var/lib/ncc-panel/server.key | sort -u)" = 600:ncc-panel ]'
inside "runuser -u ncc-panel -- ncc-panel certificate | grep -q sha256//"

step "plain HTTP only redirects"
inside "[ \"\$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' http://127.0.0.1:8080/)\" = '302 $PANEL/' ]"
inside '! curl -fsS http://127.0.0.1:8080/install.sh'
inside "! curl -fsSk --pinnedpubkey $WRONG_PIN $PANEL/install.sh"

step "password"
inside "! echo $PASSWORD | ncc-panel set-password"
inside "echo $PASSWORD | runuser -u ncc-panel -- ncc-panel set-password"
login

step "secret key for the Telegram settings"
inside '[ "$(stat -c %a:%U:%G:%s /etc/ncc-panel/secret.key)" = 640:root:ncc-panel:32 ]'
inside 'sha256sum /etc/ncc-panel/secret.key > /root/key.sum'
inside "$(api $PANEL/api/telegram) | grep -q '\"available\":true'"

step "agent install with the command shown by the panel"
command=$(inside "$(api -d "'{\"name\":\"debian\"}'" $PANEL/api/servers)" | sed -n 's/.*"command":"\([^"]*\)".*/\1/p')
[ -n "$command" ]
inside "$command"
inside 'systemctl is-active ncc-agent'
inside '[ "$(ps -o user:32= -C ncc-agent | tr -d " ")" = ncc-agent ]'
inside '[ "$(stat -c %a:%U:%G /etc/ncc-agent/config)" = 640:root:ncc-agent ]'
inside 'grep -q ^NCC_PANEL_PIN=sha256// /etc/ncc-agent/config'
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
update=$(agent_command update)
inside "$update"
inside '/src/deploy/install-panel.sh --port 9443'
inside '/src/deploy/install-panel.sh'
inside 'grep -q -- "--listen :9443 --redirect :8080" /etc/systemd/system/ncc-panel.service'
inside '/src/deploy/install-panel.sh --port 8443 --redirect-port off'
inside '/src/deploy/install-panel.sh'
inside 'grep -q -- "--listen :8443 --redirect off" /etc/systemd/system/ncc-panel.service'
inside '! curl -s http://127.0.0.1:8080/'
inside '/src/deploy/install-panel.sh --redirect-port 8080'
inside "! /src/deploy/install-panel.sh --port 80"
inside 'sha256sum -c /root/key.sum' # reinstalling keeps the key
inside "! /src/deploy/install-panel.sh --port 8080 --redirect-port 8080"
# Taking the redirect port for HTTPS turns the redirect off.
inside '/src/deploy/install-panel.sh --port 8080'
inside 'grep -q -- "--listen :8080 --redirect off" /etc/systemd/system/ncc-panel.service'
inside '/src/deploy/install-panel.sh --port 8443 --redirect-port 8080'
online

step "the update command restores address and key, and keeps the code"
inside 'grep NCC_TOKEN= /etc/ncc-agent/config > /tmp/token'
inside "sed -i 's#^NCC_PANEL_URL=.*#NCC_PANEL_URL=http://127.0.0.1:1#; s#^NCC_PANEL_PIN=.*#NCC_PANEL_PIN=$WRONG_PIN#' /etc/ncc-agent/config"
inside "$update"
inside "grep -qx NCC_PANEL_URL=$PANEL /etc/ncc-agent/config"
inside "! grep -q $WRONG_PIN /etc/ncc-agent/config"
inside 'grep NCC_TOKEN= /etc/ncc-agent/config | cmp - /tmp/token'
inside '[ "$(stat -c %a:%U:%G /etc/ncc-agent/config)" = 640:root:ncc-agent ]'
sleep 35 # long enough to be offline had the agent stopped sending
online

step "uninstall"
uninstall=$(agent_command uninstall)
inside "curl -fsS --cacert $CA $PANEL/install.sh > /tmp/install.sh"
inside "$uninstall && $uninstall"
inside '! id ncc-agent && ! getent group ncc-agent && [ ! -e /etc/ncc-agent ] && [ ! -e /usr/local/bin/ncc-agent ] && [ ! -e /etc/systemd/system/ncc-agent.service ]'
inside "! curl -fsS --cacert $CA $PANEL/install.sh | grep -q __"
inside "sh /tmp/install.sh 2>&1 | grep -q -- --token"
step "a panel installed in plain HTTP moves to HTTPS"
inside 'systemctl stop ncc-panel && rm /var/lib/ncc-panel/ca.* /var/lib/ncc-panel/server.*'
inside "sed -i 's#^ExecStart=.*#ExecStart=/usr/local/bin/ncc-panel serve --listen :8080 --data /var/lib/ncc-panel#' /etc/systemd/system/ncc-panel.service"
inside 'mkdir -p /etc/ncc-panel && echo NCC_PUBLIC_URL=http://127.0.0.1:8080 > /etc/ncc-panel/env'
inside '/src/deploy/install-panel.sh | grep -q "Gerar novo código"'
inside 'grep -q -- "--listen :8443 --redirect :8080" /etc/systemd/system/ncc-panel.service'
inside "grep -qx NCC_PUBLIC_URL=$PANEL /etc/ncc-panel/env"
wait_until "$(api -d "'{\"password\":\"$PASSWORD\"}'" $PANEL/api/login)"
inside "$(api $PANEL/api/servers) | grep -q debian"
inside '/src/deploy/install-panel.sh --uninstall'
inside '[ ! -e /usr/local/bin/ncc-panel ] && [ -f /var/lib/ncc-panel/panel.db ]'
inside '! systemctl is-active ncc-panel'

echo OK
