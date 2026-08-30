package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

const usage = "usage: dou run <file.ts>"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	filename, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	program, err := module.Build(filename)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	rt, err := runtime.New(stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := rt.Run(program); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func parseArgs(args []string) (string, error) {
	if len(args) != 2 {
		return "", errors.New(usage)
	}
	if args[0] != "run" {
		return "", fmt.Errorf("unknown command %q; %s", args[0], usage)
	}
	if filepath.Ext(args[1]) != ".ts" {
		return "", fmt.Errorf("Dou expects a .ts source file; %s", usage)
	}
	return args[1], nil
}
