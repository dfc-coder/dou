package module

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dfc-coder/dou/internal/frontend"
)

type visitState uint8

const (
	unseen visitState = iota
	visiting
	complete
)

// Build reads, validates, resolves, and compiles the complete TypeScript program.
// Microsoft's native TypeScript compiler is the syntax authority and supplies
// the AST consumed by Dou lowering. No JavaScript emit or JavaScript parser
// participates in the production build path.
func Build(entry string) (NativeProgram, error) {
	if err := frontend.ValidateTypeScriptProgram(entry); err != nil {
		return NativeProgram{}, err
	}
	program, err := BuildCompleteTypeScript(entry)
	if err != nil {
		return NativeProgram{}, fmt.Errorf("dou TypeScript lowering: %w", err)
	}
	return program, nil
}

func resolve(importer, specifier string) (string, error) {
	if filepath.IsAbs(filepath.FromSlash(specifier)) || strings.Contains(specifier, "\\") || strings.Contains(specifier, ":") {
		return "", fmt.Errorf("module: %s: unsupported module specifier %q; use relative paths or installed ESM packages", importer, specifier)
	}
	if strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
		candidate := filepath.Join(filepath.Dir(importer), filepath.FromSlash(specifier))
		if path, ok := resolveSource(candidate); ok {
			return path, nil
		}
		return "", fmt.Errorf("module: %s: cannot resolve %q (no executable TypeScript or ES module source)", importer, specifier)
	}
	return resolvePackage(importer, specifier)
}
func sourceFile(path string) bool {
	switch filepath.Ext(path) {
	case ".ts", ".tsx", ".js", ".mjs":
	default:
		return false
	}
	if strings.HasSuffix(path, ".d.ts") {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
func resolveSource(candidate string) (string, bool) {
	if sourceFile(candidate) {
		p, err := filepath.Abs(candidate)
		return p, err == nil
	}
	ext := filepath.Ext(candidate)
	if ext == ".js" || ext == ".mjs" {
		candidate = strings.TrimSuffix(candidate, ext)
		for _, suffix := range []string{".ts", ".tsx"} {
			if sourceFile(candidate + suffix) {
				p, err := filepath.Abs(candidate + suffix)
				return p, err == nil
			}
		}
		return "", false
	}
	if ext != "" {
		return "", false
	}
	for _, suffix := range []string{".ts", ".tsx", ".mjs", ".js", "/index.ts", "/index.mjs", "/index.js"} {
		if sourceFile(candidate + suffix) {
			p, err := filepath.Abs(candidate + suffix)
			return p, err == nil
		}
	}
	return "", false
}

type esmPackage struct {
	Type    string          `json:"type"`
	Module  string          `json:"module"`
	Main    string          `json:"main"`
	Exports json.RawMessage `json:"exports"`
}

func packageExportTarget(raw json.RawMessage, key string) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var target string
	if json.Unmarshal(raw, &target) == nil {
		return target, key == "."
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return "", false
	}
	if selected, ok := fields[key]; ok {
		return packageExportTarget(selected, ".")
	}
	if key != "." {
		return "", false
	}
	for _, condition := range []string{"import", "default"} {
		if selected, ok := fields[condition]; ok {
			if value, ok := packageExportTarget(selected, "."); ok {
				return value, true
			}
		}
	}
	return "", false
}

// Resolve only already-installed, static ESM source. Never run npm install,
// package scripts, native addons or CommonJS code as a side effect of linking.
func resolvePackage(importer, specifier string) (string, error) {
	parts := strings.Split(specifier, "/")
	count := 1
	if strings.HasPrefix(specifier, "@") {
		count = 2
	}
	invalid := len(parts) < count
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "?#") {
			invalid = true
		}
	}
	if invalid {
		return "", fmt.Errorf("module: invalid ESM package specifier %q", specifier)
	}
	name := strings.Join(parts[:count], "/")
	subpath := strings.Join(parts[count:], "/")
	for dir := filepath.Dir(importer); ; dir = filepath.Dir(dir) {
		root := filepath.Join(dir, "node_modules", filepath.FromSlash(name))
		data, err := os.ReadFile(filepath.Join(root, "package.json"))
		if err == nil {
			var pkg esmPackage
			if err := json.Unmarshal(data, &pkg); err != nil {
				return "", fmt.Errorf("module: invalid package metadata for %s: %w", name, err)
			}
			target := ""
			if len(pkg.Exports) > 0 && string(pkg.Exports) != "null" {
				key := "."
				if subpath != "" {
					key = "./" + subpath
				}
				var ok bool
				target, ok = packageExportTarget(pkg.Exports, key)
				if !ok || !strings.HasPrefix(target, "./") {
					return "", fmt.Errorf("module: no supported ESM export %q in %s", key, name)
				}
			} else if subpath != "" {
				target = subpath
			} else if pkg.Module != "" {
				target = pkg.Module
			} else if pkg.Main != "" {
				target = pkg.Main
			} else {
				target = "index"
			}
			candidate := filepath.Join(root, filepath.FromSlash(target))
			rel, err := filepath.Rel(root, candidate)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(target) {
				return "", fmt.Errorf("module: package target escapes %s", name)
			}
			path, ok := resolveSource(candidate)
			if !ok {
				return "", fmt.Errorf("module: cannot resolve ESM package %q target %q", specifier, target)
			}
			realRoot, e1 := filepath.EvalSymlinks(root)
			realPath, e2 := filepath.EvalSymlinks(path)
			actual, e3 := filepath.Rel(realRoot, realPath)
			if e1 != nil || e2 != nil || e3 != nil || actual == ".." || strings.HasPrefix(actual, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("module: package target escapes %s", name)
			}
			if filepath.Ext(path) == ".js" && pkg.Type != "module" && pkg.Module == "" {
				return "", fmt.Errorf("module: CommonJS packages are not supported: %s", name)
			}
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("module: read metadata for %s: %w", name, err)
		}
		if parent := filepath.Dir(dir); parent == dir {
			break
		}
	}
	return "", fmt.Errorf("module: package %q is not installed; only locally installed ESM packages are supported", specifier)
}
