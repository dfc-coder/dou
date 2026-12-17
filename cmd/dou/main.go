package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

const usage = "usage: dou run <file.ts> [args...]\n       dou --version"

var version = "devel"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintf(stdout, "dou version %s\n", currentVersion())
		return 0
	}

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
	if err := runtime.RunWithOutput(program, stdout, stderr, programArgs...); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func currentVersion() string {
	if version != "devel" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && len(setting.Value) >= 7 {
			revision := setting.Value[:7]
			for _, vcsSetting := range info.Settings {
				if vcsSetting.Key == "vcs.modified" && vcsSetting.Value == "true" {
					revision += "-dirty"
					break
				}
			}
			return "devel+" + revision
		}
	}
	return version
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
