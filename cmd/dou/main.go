package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

const usage = `usage: dou run [flags] <file.ts> [args...]
       dou --version

limits:      --max-time=<duration> --max-heap=<size> --max-stack=<frames> --max-output=<size>
permissions: --allow-read[=dir,...] --allow-write[=dir,...] --allow-net[=host[:port],...]
             --allow-bind[=host[:port],...] --allow-env[=NAME,...] --allow-all
modules:     --module-root=<dir>   (default: the entry file's directory)
Without --allow-* flags a program can compute but cannot touch files, network or environment.`

var version = "devel"

func main() {
	debug.SetMaxStack(512 << 20)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintf(stdout, "dou version %s\n", currentVersion())
		return 0
	}

	cfg, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	limits := cfg.limits

	permissions, err := runtime.NewPermissions(cfg.grants)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer permissions.Close()

	program, err := module.BuildWithRoot(cfg.filename, cfg.moduleRoot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if limits.MaxHeap > 0 {
		// Soft backstop: makes the collector work harder near the limit; the
		// runtime's own heap poll is what terminates the program.
		debug.SetMemoryLimit(int64(min(limits.MaxHeap, math.MaxInt64)))
	}
	if err := runtime.RunWithPermissions(program, stdout, stderr, limits, permissions, cfg.programArgs...); err != nil {
		fmt.Fprintln(stderr, err)
		if runtime.IsLimitExceeded(err) {
			return 2
		}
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
