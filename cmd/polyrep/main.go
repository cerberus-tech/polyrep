package main

import (
	"os"

	"github.com/cerberus-tech/polyrep/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
