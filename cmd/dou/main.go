package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

const usage = "usage: dou run [--max-time=<duration>] [--max-heap=<size>] [--max-stack=<frames>] [--max-output=<size>] <file.ts> [args...]\n       dou --version"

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

	filename, programArgs, limits, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	program, err := module.Build(filename)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if limits.MaxHeap > 0 {
		// Soft backstop: makes the collector work harder near the limit; the
		// runtime's own heap poll is what terminates the program.
		debug.SetMemoryLimit(int64(min(limits.MaxHeap, math.MaxInt64)))
	}
	if err := runtime.RunWithLimits(program, stdout, stderr, limits, programArgs...); err != nil {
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

func parseArgs(args []string) (filename string, programArgs []string, limits runtime.Limits, err error) {
	if len(args) < 2 {
		return "", nil, limits, errors.New(usage)
	}
	if args[0] != "run" {
		return "", nil, limits, fmt.Errorf("unknown command %q; %s", args[0], usage)
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			filename = arg
			programArgs = args[i+1:]
			break
		}
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			return "", nil, limits, fmt.Errorf("invalid flag %q; %s", arg, usage)
		}
		value := parts[1]
		switch parts[0] {
		case "--max-time":
			limits.MaxTime, err = time.ParseDuration(value)
			if err == nil && limits.MaxTime <= 0 {
				err = fmt.Errorf("max-time must be positive")
			}
		case "--max-heap":
			var size uint64
			size, err = runtime.ParseLimitSize(value)
			limits.MaxHeap = size
		case "--max-output":
			var size uint64
			size, err = runtime.ParseLimitSize(value)
			if size > uint64(^uint64(0)>>1) {
				err = fmt.Errorf("max-output too large")
			}
			limits.MaxOutput = int64(size)
		case "--max-stack":
			limits.MaxStack, err = strconv.Atoi(value)
			if err == nil && limits.MaxStack <= 0 {
				err = fmt.Errorf("max-stack must be positive")
			}
		default:
			return "", nil, limits, fmt.Errorf("unknown flag %q; %s", parts[0], usage)
		}
		if err != nil {
			return "", nil, limits, fmt.Errorf("invalid value for %s: %w", parts[0], err)
		}
	}
	if filename == "" {
		return "", nil, limits, errors.New(usage)
	}
	if filepath.Ext(filename) != ".ts" {
		return "", nil, limits, fmt.Errorf("Dou expects a .ts source file; %s", usage)
	}
	return filename, programArgs, limits, nil
}
