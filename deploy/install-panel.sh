#!/bin/sh
# Instala o painel do monitor de servidores. Execute depois de "make build".
set -eu

NAME=ncc-panel
BIN=/usr/local/bin/ncc-panel
UNIT=/etc/systemd/system/ncc-panel.service
DATA=/var/lib/ncc-panel
ENV_FILE=/etc/ncc-panel/env
SOURCE=$(dirname "$0")/../bin/ncc-panel

say() { printf '%s\n' "$*"; }
fail() { printf 'erro: %s\n' "$*" >&2; exit 1; }

uninstall() {
	systemctl disable --now "$NAME" >/dev/null 2>&1 || true
	rm -f "$UNIT" "$BIN"
	systemctl daemon-reload
	systemctl reset-failed "$NAME" >/dev/null 2>&1 || true
	say "Painel removido. Os dados continuam em $DATA e o usuário $NAME foi mantido."
}

install_panel() {
	[ -f "$SOURCE" ] || fail "binário não encontrado; execute antes: make build"
	if [ -z "$port" ] && [ -f "$UNIT" ]; then
		port=$(sed -n 's/^ExecStart=.* --listen :\([0-9]*\).*/\1/p' "$UNIT")
	fi
	port=${port:-8080}

	if ! id -u "$NAME" >/dev/null 2>&1; then
		shell=$(command -v nologin || echo /bin/false)
		useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$shell" "$NAME"
	fi

	# Copy and rename, so a running panel can be upgraded.
	mkdir -p "$(dirname "$BIN")"
	cp "$SOURCE" "$BIN.new"
	chmod 0755 "$BIN.new"
	mv -f "$BIN.new" "$BIN"

	cat > "$UNIT" <<UNIT_FILE
[Unit]
Description=Painel do monitor de servidores
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=$NAME
EnvironmentFile=-$ENV_FILE
ExecStart=$BIN serve --listen :$port --data $DATA
StateDirectory=ncc-panel
StateDirectoryMode=0700
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict

[Install]
WantedBy=multi-user.target
UNIT_FILE
	chmod 0644 "$UNIT"
	systemctl daemon-reload
	systemctl enable "$NAME" >/dev/null 2>&1 || fail "não foi possível habilitar o serviço"
	systemctl restart "$NAME"
	sleep 2
	systemctl is-active --quiet "$NAME" || fail "o painel não iniciou; veja: journalctl -u $NAME"

	address=$(hostname -I 2>/dev/null | awk '{print $1}')
	say "Painel em execução: http://${address:-IP-DESTA-MAQUINA}:$port"
	say "Para definir a senha do administrador:"
	say "  sudo -u $NAME $NAME set-password"
}

main() {
	port=
	remove=
	while [ $# -gt 0 ]; do
		case $1 in
			--port)
				[ $# -ge 2 ] || fail "falta o número depois de --port"
				port=$2
				case $port in
					'' | *[!0-9]*) fail "porta inválida" ;;
				esac
				if [ "${#port}" -gt 5 ] || [ "$port" -lt 1024 ] || [ "$port" -gt 65535 ]; then
					fail "use uma porta de 1024 a 65535"
				fi
				shift 2
				;;
			--uninstall)
				remove=1
				shift
				;;
			*) fail "opção desconhecida: $1" ;;
		esac
	done
	[ "$(id -u)" -eq 0 ] || fail "execute como root (com sudo)"
	[ -d /run/systemd/system ] || fail "este sistema não usa systemd"
	if [ -n "$remove" ]; then
		uninstall
	else
		install_panel
	fi
}

main "$@"
