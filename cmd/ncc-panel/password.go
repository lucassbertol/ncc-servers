package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/term"

	"ncc/internal/store"
)

const (
	defaultData  = "/var/lib/ncc-panel"
	databaseName = "panel.db"
)

// checkDataOwner stops another user, root included, from creating database
// files that the service could not open afterwards.
func checkDataOwner(dir string, uid int) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("pasta de dados: %w", err)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
		suffix := ""
		if dir != defaultData {
			suffix = " --data " + dir
		}
		return fmt.Errorf("execute como o dono de %s:\n  sudo -u ncc-panel /usr/local/bin/ncc-panel set-password%s", dir, suffix)
	}
	return nil
}

func setPassword(args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("set-password", flag.ContinueOnError)
	data := flags.String("data", defaultData, "pasta de dados")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := checkDataOwner(*data, os.Getuid()); err != nil {
		return err
	}
	password, err := readPassword(in, out)
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(*data, databaseName))
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.SetPassword(password); err != nil {
		return err
	}
	fmt.Fprintln(out, "Senha definida.")
	return nil
}

// readPassword asks twice without echo on a terminal; otherwise it reads a line.
func readPassword(in io.Reader, out io.Writer) (string, error) {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && (err != io.EOF || line == "") {
			return "", errors.New("nenhuma senha recebida")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	ask := func(prompt string) (string, error) {
		fmt.Fprint(out, prompt)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		return string(b), err
	}
	first, err := ask("Nova senha (mínimo de 8 caracteres): ")
	if err != nil {
		return "", err
	}
	second, err := ask("Repita a senha: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("as senhas não são iguais")
	}
	return first, nil
}
