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

const usage = "usage: dou run <file.ts> [args...]"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	filename, programArgs, err := parseArgs(args)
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
	if err := rt.Run(program, programArgs...); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func parseArgs(args []string) (filename string, programArgs []string, err error) {
	if len(args) < 2 {
		return "", nil, errors.New(usage)
	}
	if args[0] != "run" {
		return "", nil, fmt.Errorf("unknown command %q; %s", args[0], usage)
	}
	if filepath.Ext(args[1]) != ".ts" {
		return "", nil, fmt.Errorf("Dou expects a .ts source file; %s", usage)
	}
	return args[1], args[2:], nil
}
