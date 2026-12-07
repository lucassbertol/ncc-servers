package main

import (
	"os"

	"ncc/internal/secret"
)

// loadSecrets reads the key kept apart from the database. Without it the panel
// still runs; only the Telegram settings are unavailable.
func loadSecrets(path string, logf func(string, ...any)) *secret.Box {
	box, err := secret.Load(path)
	switch {
	case os.IsNotExist(err):
		logf("sem o arquivo de chave %s: a configuração do Telegram fica indisponível; rode o instalador do painel", path)
	case err != nil:
		logf("arquivo de chave inválido (%v): a configuração do Telegram fica indisponível", err)
	}
	return box
}
