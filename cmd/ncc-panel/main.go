// Command ncc-panel receives the metrics of the servers and shows them.
package main

import (
	"errors"
	"fmt"
	"os"
)

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "set-password":
			return setPassword(args[1:], os.Stdin, os.Stdout)
		}
	}
	return errors.New("uso: ncc-panel set-password [--data PASTA]")
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
