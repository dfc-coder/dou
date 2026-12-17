package runtime

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

// The policy is pure data and needs no network: one table covers the decisions
// every host adapter relies on.
func TestPermissionsPolicy(t *testing.T) {
	dir := t.TempDir()
	granted := filepath.Join(dir, "granted")
	if err := os.MkdirAll(granted, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "secret"), filepath.Join(granted, "link")); err != nil {
		t.Fatal(err)
	}
	p, err := NewPermissions(Grants{
		Read: []string{granted}, Net: []string{"api.example.com:443", "localhost:8080", "10.0.0.5:9000"},
		Bind: []string{"127.0.0.1:9000"}, BindLoopback: true, Env: []string{"HOME"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	if _, err := p.CheckRead("t", filepath.Join(granted, "a")); err != nil {
		t.Errorf("read inside grant: %v", err)
	}
	for _, path := range []string{filepath.Join(dir, "secret"), granted + "-evil/a", filepath.Join(granted, "..", "secret")} {
		if _, err := p.CheckRead("t", path); err == nil {
			t.Errorf("read %s must be denied", path)
		}
	}
	if _, err := p.CheckWrite("t", filepath.Join(granted, "a")); err == nil {
		t.Error("read grant must not allow write")
	}
	target, _ := p.CheckRead("t", filepath.Join(granted, "link"))
	if f, err := target.open(); err == nil {
		f.Close()
		t.Error("symlink leaving the grant must not open")
	}

	if p.CheckNet("t", "api.example.com", "443") != nil || p.CheckNet("t", "API.example.com", "443") != nil {
		t.Error("granted host:port must pass")
	}
	if p.CheckNet("t", "api.example.com", "80") == nil || p.CheckNet("t", "evil.com", "443") == nil {
		t.Error("other port or host must be denied")
	}
	if p.CheckBind("t", "127.0.0.1", "9000") != nil || p.CheckBind("t", "localhost", "1") != nil {
		t.Error("loopback bind must pass")
	}
	if p.CheckBind("t", "0.0.0.0", "9000") == nil || p.CheckBind("t", "", "9000") == nil {
		t.Error("wildcard bind needs an explicit grant")
	}
	if p.CheckEnv("t", "HOME") != nil || p.CheckEnv("t", "PATH") == nil {
		t.Error("env is an exact allow-list")
	}
	if (*Permissions)(nil).CheckEnv("t", "HOME") == nil {
		t.Error("nil policy denies")
	}

	reserved := []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fe80::1", "fd00:ec2::254", "::ffff:127.0.0.1", "::7f00:1", "fec0::1", "64:ff9b::7f00:1"}
	for _, s := range reserved {
		if !reservedAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s must be reserved", s)
		}
	}
	if reservedAddress(netip.MustParseAddr("8.8.8.8")) || reservedAddress(netip.MustParseAddr("2606:4700:4700::1111")) {
		t.Error("public addresses must not be reserved")
	}
	ip := netip.MustParseAddr
	if p.CheckDial("localhost", ip("127.0.0.1"), "8080") != nil {
		t.Error("localhost grant covers loopback for localhost")
	}
	if p.CheckDial("api.example.com", ip("127.0.0.1"), "8080") == nil {
		t.Error("another granted host must not borrow the localhost grant")
	}
	if p.CheckDial("10.0.0.5", ip("10.0.0.5"), "9000") != nil || p.CheckDial("10.0.0.5", ip("10.0.0.5"), "1") == nil {
		t.Error("explicit IP grant is per IP and port")
	}
	if p.CheckDial("api.example.com", ip("10.0.0.5"), "443") == nil {
		t.Error("a name rebinding to a granted private IP must be refused")
	}
}
