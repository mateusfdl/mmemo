package main

import (
	"fmt"
	"os"

	"github.com/mateusfdl/mmemo/internal/cli"
	"github.com/mateusfdl/mmemo/internal/clock"
)

func main() {
	dir, err := cli.MemoryDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mmemo: %v\n", err)
		os.Exit(1)
	}

	os.Exit(cli.New(dir, clock.System{}, os.Stdout, os.Stderr).Run(os.Args[1:]))
}
