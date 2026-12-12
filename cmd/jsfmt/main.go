// Command jsfmt formats JavaScript and JSON files. Run "jsfmt -h" for usage.
//
// To use it as a tool in a Go module:
//
//	go get -tool pkg.termer.net/jsfmt/cmd/jsfmt
//	go tool jsfmt -w .
package main

import (
	"context"
	"os"
	"os/signal"

	"pkg.termer.net/jsfmt/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Main(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
