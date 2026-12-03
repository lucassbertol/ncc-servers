// Command ncc-panel receives the metrics of the servers and shows them.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return serve(ctx, args[1:])
		case "set-password":
			return setPassword(args[1:], os.Stdin, os.Stdout)
		case "certificate":
			return certificate(args[1:], os.Stdout)
		}
	}
	return errors.New("uso: ncc-panel serve [--listen :8443] [--redirect :8080|off] [--data PASTA] [--public-url URL]\n     ncc-panel set-password [--data PASTA]\n     ncc-panel certificate [--data PASTA]")
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
