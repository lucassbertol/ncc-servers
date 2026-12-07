#!/bin/sh
# Instala o painel do monitor de servidores. Execute depois de "make build".
set -eu

NAME=ncc-panel
BIN=/usr/local/bin/ncc-panel
UNIT=/etc/systemd/system/ncc-panel.service
DATA=/var/lib/ncc-panel
ENV_FILE=/etc/ncc-panel/env
# Protects the Telegram settings. Kept apart from the database and never replaced.
SECRET_KEY=/etc/ncc-panel/secret.key
SOURCE=$(dirname "$0")/../bin/ncc-panel

say() { printf '%s\n' "$*"; }
fail() { printf 'erro: %s\n' "$*" >&2; exit 1; }

uninstall() {
	systemctl disable --now "$NAME" >/dev/null 2>&1 || true
	rm -f "$UNIT" "$BIN"
	systemctl daemon-reload
	systemctl reset-failed "$NAME" >/dev/null 2>&1 || true
	say "Painel removido. Os dados continuam em $DATA, a chave em $SECRET_KEY, e o usuário $NAME foi mantido."
}

# choose_ports keeps the ports of an installed panel. A panel installed when it
# spoke plain HTTP moves to HTTPS and leaves its old port redirecting.
choose_ports() {
	old_listen=
	old_redirect=
	if [ -f "$UNIT" ]; then
		old_listen=$(sed -n 's/^ExecStart=.* --listen :\([0-9]*\).*/\1/p' "$UNIT")
		old_redirect=$(sed -n 's/^ExecStart=.* --redirect :\{0,1\}\([0-9a-z]*\).*/\1/p' "$UNIT")
		[ -n "$old_redirect" ] || migrating=1
	fi
	if [ -n "$migrating" ]; then
		port=${port:-8443}
		implicit=${old_listen:-8080}
	else
		port=${port:-${old_listen:-8443}}
		implicit=${old_redirect:-8080}
	fi
	if [ -z "$redirect" ]; then
		redirect=$implicit
		[ "$redirect" != "$port" ] || redirect=off
	fi
	[ "$redirect" != "$port" ] || fail "as duas portas precisam ser diferentes"
}

# The configured public address must follow the panel to HTTPS.
migrate_address() {
	[ -f "$ENV_FILE" ] || return 0
	host=$(sed -n 's#^NCC_PUBLIC_URL=http://##p' "$ENV_FILE" | sed 's#/*$##; s#:[0-9]*$##')
	[ -n "$host" ] || return 0
	sed -i "s#^NCC_PUBLIC_URL=http://.*#NCC_PUBLIC_URL=https://$host:$port#" "$ENV_FILE"
}

ensure_secret_key() {
	mkdir -p "$(dirname "$SECRET_KEY")"
	chmod 0755 "$(dirname "$SECRET_KEY")"
	if [ ! -f "$SECRET_KEY" ]; then
		tmp=$(mktemp "$SECRET_KEY.XXXXXX")
		head -c 32 /dev/urandom > "$tmp"
		chown "root:$NAME" "$tmp"
		chmod 0640 "$tmp"
		mv -f "$tmp" "$SECRET_KEY"
	fi
	chown "root:$NAME" "$SECRET_KEY"
	chmod 0640 "$SECRET_KEY"
}

install_panel() {
	[ -f "$SOURCE" ] || fail "binário não encontrado; execute antes: make build"
	migrating=
	choose_ports
	case $redirect in
		off) redirect_flag=off ;;
		*) redirect_flag=:$redirect ;;
	esac
	migrate_address

	if ! id -u "$NAME" >/dev/null 2>&1; then
		shell=$(command -v nologin || echo /bin/false)
		useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$shell" "$NAME"
	fi

	ensure_secret_key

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
ExecStart=$BIN serve --listen :$port --redirect $redirect_flag --data $DATA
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
	say "Painel em execução: https://${address:-IP-DESTA-MAQUINA}:$port"
	say "Se houver firewall, libere a porta $port."
	say "Para definir a senha do administrador:"
	say "  sudo -u $NAME $BIN set-password"
	say "Para conferir o certificado no primeiro acesso:"
	say "  sudo -u $NAME $BIN certificate"
	if [ -n "$migrating" ]; then
		say ""
		say "O painel agora usa HTTPS. Falta:"
		say "  1. entrar e trocar a senha (a antiga trafegou sem criptografia);"
		say "  2. em cada servidor, usar \"Gerar novo código\" no painel e rodar o comando."
	fi
}

# valid_port NUMBER fails unless the unprivileged service can listen on it.
valid_port() {
	case $1 in
		'' | *[!0-9]*) fail "porta inválida" ;;
	esac
	if [ "${#1}" -gt 5 ] || [ "$1" -lt 1024 ] || [ "$1" -gt 65535 ]; then
		fail "use uma porta de 1024 a 65535"
	fi
}

main() {
	port=
	redirect=
	remove=
	while [ $# -gt 0 ]; do
		case $1 in
			--port)
				[ $# -ge 2 ] || fail "falta o número depois de --port"
				port=$2
				valid_port "$port"
				shift 2
				;;
			--redirect-port)
				[ $# -ge 2 ] || fail "falta o número (ou off) depois de --redirect-port"
				redirect=$2
				[ "$redirect" = off ] || valid_port "$redirect"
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
