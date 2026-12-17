package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dfc-coder/dou/internal/runtime"
)

// runConfig is everything `dou run` takes from its command line.
type runConfig struct {
	filename    string
	programArgs []string
	moduleRoot  string // empty means the entry file's directory
	limits      runtime.Limits
	grants      runtime.Grants
}

// parseArgs reads flags up to the first non-flag argument, which is the entry
// file; everything after it belongs to the program.
func parseArgs(args []string) (runConfig, error) {
	var cfg runConfig
	if len(args) < 2 {
		return cfg, errors.New(usage)
	}
	if args[0] != "run" {
		return cfg, fmt.Errorf("unknown command %q; %s", args[0], usage)
	}
	seen := make(map[string]bool)
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			cfg.filename = arg
			cfg.programArgs = args[i+1:]
			break
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if seen[name] {
			return cfg, fmt.Errorf("flag %s given more than once; %s", name, usage)
		}
		seen[name] = true
		if err := cfg.applyFlag(name, value, hasValue); err != nil {
			return cfg, fmt.Errorf("%w; %s", err, usage)
		}
	}
	if cfg.filename == "" {
		return cfg, errors.New(usage)
	}
	if filepath.Ext(cfg.filename) != ".ts" {
		return cfg, fmt.Errorf("Dou expects a .ts source file; %s", usage)
	}
	if cfg.moduleRoot == "" {
		cfg.moduleRoot = filepath.Dir(cfg.filename)
	}
	return cfg, nil
}

func (c *runConfig) applyFlag(name, value string, hasValue bool) error {
	if grant, ok := permissionFlags[name]; ok {
		return grant(&c.grants, value, hasValue)
	}
	if !hasValue {
		return fmt.Errorf("invalid flag %q", name)
	}
	var err error
	switch name {
	case "--max-time":
		c.limits.MaxTime, err = time.ParseDuration(value)
		if err == nil && c.limits.MaxTime <= 0 {
			err = errors.New("must be positive")
		}
	case "--max-heap":
		c.limits.MaxHeap, err = runtime.ParseLimitSize(value)
	case "--max-output":
		var size uint64
		size, err = runtime.ParseLimitSize(value)
		if err == nil && size > uint64(^uint64(0)>>1) {
			err = errors.New("too large")
		}
		c.limits.MaxOutput = int64(size)
	case "--max-stack":
		c.limits.MaxStack, err = strconv.Atoi(value)
		if err == nil && c.limits.MaxStack <= 0 {
			err = errors.New("must be positive")
		}
	case "--module-root":
		if value == "" {
			err = errors.New("must not be empty")
		}
		c.moduleRoot = value
	default:
		return fmt.Errorf("unknown flag %q", name)
	}
	if err != nil {
		return fmt.Errorf("invalid value for %s: %w", name, err)
	}
	return nil
}

// permissionFlags maps each --allow-* flag to how it fills the grants. The bare
// form grants the capability without a restriction list; an empty list after
// "=" is an error rather than a silent "grant nothing".
var permissionFlags = map[string]func(g *runtime.Grants, value string, hasValue bool) error{
	"--allow-all": func(g *runtime.Grants, value string, hasValue bool) error {
		if hasValue {
			return errors.New("--allow-all takes no value")
		}
		g.All = true
		return nil
	},
	"--allow-read":  listFlag("--allow-read", func(g *runtime.Grants) (*[]string, *bool) { return &g.Read, &g.ReadAny }),
	"--allow-write": listFlag("--allow-write", func(g *runtime.Grants) (*[]string, *bool) { return &g.Write, &g.WriteAny }),
	"--allow-net":   listFlag("--allow-net", func(g *runtime.Grants) (*[]string, *bool) { return &g.Net, &g.NetAny }),
	"--allow-bind":  listFlag("--allow-bind", func(g *runtime.Grants) (*[]string, *bool) { return &g.Bind, &g.BindLoopback }),
	"--allow-env":   listFlag("--allow-env", func(g *runtime.Grants) (*[]string, *bool) { return &g.Env, &g.EnvAny }),
}

// grantField selects the list and the "bare flag" switch a permission flag fills.
type grantField func(g *runtime.Grants) (list *[]string, bare *bool)

func listFlag(name string, field grantField) func(*runtime.Grants, string, bool) error {
	return func(g *runtime.Grants, value string, hasValue bool) error {
		list, bare := field(g)
		if !hasValue {
			*bare = true
			return nil
		}
		if value == "" {
			return fmt.Errorf("%s= needs at least one entry (use the bare flag for unrestricted)", name)
		}
		for _, item := range strings.Split(value, ",") {
			if item == "" {
				return fmt.Errorf("%s has an empty entry", name)
			}
			*list = append(*list, item)
		}
		return nil
	}
}
