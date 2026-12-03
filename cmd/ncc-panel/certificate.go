package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"ncc/internal/certs"
)

// certificate shows what is needed to check that a browser or a server reached
// this panel.
func certificate(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("certificate", flag.ContinueOnError)
	data := flags.String("data", defaultData, "pasta de dados")
	if err := flags.Parse(args); err != nil {
		return err
	}
	m, err := certs.Load(*data)
	if err != nil {
		return fmt.Errorf("%w\nuse: sudo -u ncc-panel /usr/local/bin/ncc-panel certificate", err)
	}
	fmt.Fprintf(out, "Impressão digital (SHA-256) do certificado a importar:\n  %s\n\n", m.Fingerprint())
	fmt.Fprintf(out, "Trava usada pelos agentes:\n  %s\n\n", m.Pin())
	fmt.Fprintf(out, "Arquivo do certificado: %s\n", filepath.Join(*data, certs.CAFile))
	return nil
}
