#!/bin/sh
# Instalador do agente do monitor de servidores.
set -eu

PANEL_URL='__PANEL_URL__'
# Only the panel holding this key is accepted.
PANEL_PIN='__PANEL_PIN__'
NAME=ncc-agent
BIN=/usr/local/bin/ncc-agent
CONFIG_DIR=/etc/ncc-agent
CONFIG=$CONFIG_DIR/config
UNIT=/etc/systemd/system/ncc-agent.service
TMP=

say() { printf '%s\n' "$*"; }
fail() { printf 'erro: %s\n' "$*" >&2; exit 1; }
cleanup() { if [ -n "$TMP" ]; then rm -f "$TMP"; fi; }

write_unit() {
	cat > "$UNIT" <<'UNIT_FILE'
__UNIT__
UNIT_FILE
	chmod 0644 "$UNIT"
}

uninstall() {
	systemctl disable --now "$NAME" >/dev/null 2>&1 || true
	rm -f "$UNIT" "$BIN"
	rm -rf "$CONFIG_DIR"
	systemctl daemon-reload
	systemctl reset-failed "$NAME" >/dev/null 2>&1 || true
	if id -u "$NAME" >/dev/null 2>&1; then userdel "$NAME"; fi
	if getent group "$NAME" >/dev/null 2>&1; then groupdel "$NAME"; fi
	say "Agente removido."
}

install_agent() {
	if [ -z "$token" ] && [ ! -f "$CONFIG" ]; then
		fail "informe o código do servidor com --token CODIGO"
	fi
	for tool in curl useradd getent; do
		command -v "$tool" >/dev/null 2>&1 || fail "o comando $tool é necessário"
	done
	case $(uname -m) in
		x86_64) arch=amd64 ;;
		aarch64 | arm64) arch=arm64 ;;
		*) fail "arquitetura não suportada: $(uname -m)" ;;
	esac

	say "Baixando o agente de $PANEL_URL ..."
	mkdir -p "$(dirname "$BIN")"
	TMP=$(mktemp "$BIN.XXXXXX")
	curl -fsSk --pinnedpubkey "$PANEL_PIN" --max-time 300 -o "$TMP" "$PANEL_URL/download/ncc-agent-linux-$arch" ||
		fail "não foi possível baixar o agente"
	chmod 0755 "$TMP"
	mv -f "$TMP" "$BIN"
	TMP=

	if ! id -u "$NAME" >/dev/null 2>&1; then
		shell=$(command -v nologin || echo /bin/false)
		useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$shell" "$NAME"
	fi

	mkdir -p "$CONFIG_DIR"
	chmod 0755 "$CONFIG_DIR"
	if [ -n "$token" ]; then
		TMP=$(mktemp "$CONFIG.XXXXXX")
		printf 'NCC_PANEL_URL=%s\nNCC_PANEL_PIN=%s\nNCC_TOKEN=%s\n' "$PANEL_URL" "$PANEL_PIN" "$token" > "$TMP"
		chown "root:$NAME" "$TMP"
		chmod 0640 "$TMP"
		mv -f "$TMP" "$CONFIG"
		TMP=
	else
		# Keep the code, but follow the panel to the address and key of now.
		TMP=$(mktemp "$CONFIG.XXXXXX")
		{
			printf 'NCC_PANEL_URL=%s\nNCC_PANEL_PIN=%s\n' "$PANEL_URL" "$PANEL_PIN"
			grep -v -e '^NCC_PANEL_URL=' -e '^NCC_PANEL_PIN=' "$CONFIG" || true
		} > "$TMP"
		chown "root:$NAME" "$TMP"
		chmod 0640 "$TMP"
		mv -f "$TMP" "$CONFIG"
		TMP=
	fi

	write_unit
	systemctl daemon-reload
	systemctl enable "$NAME" >/dev/null 2>&1 || fail "não foi possível habilitar o serviço"
	systemctl restart "$NAME"
	sleep 2
	systemctl is-active --quiet "$NAME" ||
		fail "o agente não iniciou; veja: journalctl -u $NAME"
	# Without root, systemctl needs D-Bus, which minimal systems may lack.
	if command -v runuser >/dev/null 2>&1 &&
		! runuser -u "$NAME" -- systemctl list-units --type=service --state=failed >/dev/null 2>&1; then
		say "aviso: o agente não consegue listar os serviços com falha; instale o pacote dbus."
	fi
	say "Agente instalado e em execução. O servidor deve aparecer no painel em instantes."
}

main() {
	token=
	remove=
	while [ $# -gt 0 ]; do
		case $1 in
			--token)
				[ $# -ge 2 ] || fail "falta o código depois de --token"
				token=$2
				case $token in
					*[!0-9a-f]*) fail "código inválido" ;;
				esac
				[ "${#token}" -eq 64 ] || fail "código inválido: confira se o comando foi copiado inteiro"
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
	trap cleanup EXIT
	if [ -n "$remove" ]; then
		uninstall
	else
		install_agent
	fi
}

main "$@"
