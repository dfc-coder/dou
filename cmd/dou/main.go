package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dfc-coder/dou/internal/frontend"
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

	source, err := os.ReadFile(filename)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	code, err := frontend.Transform(filename, source)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	rt, err := runtime.New(stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := rt.Run(filename, code); err != nil {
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
		return "", fmt.Errorf("M0 expects a .ts source file; %s", usage)
	}
	return args[1], nil
}
