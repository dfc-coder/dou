package runtime

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Grants lists what a program may do. The zero value grants nothing.
type Grants struct {
	// All grants every capability with no restriction (--allow-all).
	All bool

	Read, Write       []string // existing directories
	ReadAny, WriteAny bool     // bare --allow-read / --allow-write: any path

	Net    []string // host[:port]
	NetAny bool     // bare --allow-net: any host, reserved addresses still refused

	Bind         []string // host[:port]
	BindLoopback bool     // bare --allow-bind: loopback addresses only

	Env    []string
	EnvAny bool
}

// Permissions is the single, immutable host-authority policy of a run. Every
// host operation asks it before reaching its adapter; nothing in the program
// can change it. A nil *Permissions denies everything. It holds open
// directory handles, so call Close when the run is over.
type Permissions struct {
	all               bool
	cwd               string
	read, write       []permissionRoot
	readAny, writeAny bool
	net, bind         []hostGrant
	netAny            bool
	bindLoopback      bool
	env               map[string]struct{}
	envAny            bool
}

type permissionRoot struct {
	path string
	root *os.Root
}

type hostGrant struct {
	host string // lower-case host name or normalized IP literal
	port string // "" matches any port
}

// AllowAll grants every capability without restriction.
func AllowAll() *Permissions { return &Permissions{all: true, cwd: mustGetwd()} }

// NewPermissions compiles grants into a policy. Directory grants must exist.
func NewPermissions(g Grants) (*Permissions, error) {
	if g.All {
		return AllowAll(), nil
	}
	p := &Permissions{
		cwd: mustGetwd(), readAny: g.ReadAny, writeAny: g.WriteAny,
		netAny: g.NetAny, bindLoopback: g.BindLoopback, envAny: g.EnvAny,
	}
	var err error
	if p.read, err = openPermissionRoots(g.Read); err != nil {
		return nil, err
	}
	if p.write, err = openPermissionRoots(g.Write); err != nil {
		p.Close()
		return nil, err
	}
	if p.net, err = parseHostGrants(g.Net); err != nil {
		p.Close()
		return nil, err
	}
	if p.bind, err = parseHostGrants(g.Bind); err != nil {
		p.Close()
		return nil, err
	}
	if len(g.Env) > 0 {
		p.env = make(map[string]struct{}, len(g.Env))
		for _, name := range g.Env {
			if name == "" {
				p.Close()
				return nil, errors.New("empty environment variable name in grant")
			}
			p.env[name] = struct{}{}
		}
	}
	return p, nil
}

func openPermissionRoots(paths []string) ([]permissionRoot, error) {
	roots := make([]permissionRoot, 0, len(paths))
	closeAll := func() {
		for _, r := range roots {
			_ = r.root.Close()
		}
	}
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			closeAll()
			return nil, err
		}
		root, err := os.OpenRoot(abs)
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("grant %q must be an existing directory: %w", path, err)
		}
		roots = append(roots, permissionRoot{path: abs, root: root})
	}
	// Longest path first so the most specific grant wins.
	sort.Slice(roots, func(i, j int) bool { return len(roots[i].path) > len(roots[j].path) })
	return roots, nil
}

// Close releases the directory handles held by the policy.
func (p *Permissions) Close() {
	if p == nil {
		return
	}
	for _, r := range p.read {
		_ = r.root.Close()
	}
	for _, r := range p.write {
		_ = r.root.Close()
	}
}

func permissionDenied(op, flag, detail string) error {
	message := op + " requires " + flag
	if detail != "" {
		message += " (" + detail + ")"
	}
	return nativeException{value: nativeErrorValue("PermissionDenied", message)}
}

// CheckEnv authorizes reading one environment variable.
func (p *Permissions) CheckEnv(op, name string) error {
	if p != nil && (p.all || p.envAny) {
		return nil
	}
	if p != nil {
		if _, ok := p.env[name]; ok {
			return nil
		}
	}
	return permissionDenied(op, "--allow-env="+name, "")
}

// CheckNet authorizes an outgoing connection target (before name resolution).
func (p *Permissions) CheckNet(op, host, port string) error {
	if p != nil && (p.all || p.netAny || matchHostGrant(p.net, host, port)) {
		return nil
	}
	return permissionDenied(op, "--allow-net="+net.JoinHostPort(host, port), "")
}

// CheckBind authorizes listening on host:port.
func (p *Permissions) CheckBind(op, host, port string) error {
	if p != nil && (p.all || matchHostGrant(p.bind, host, port) || p.bindLoopback && isLoopbackHost(host)) {
		return nil
	}
	return permissionDenied(op, "--allow-bind="+net.JoinHostPort(host, port), "")
}

// fsTarget is a path authorized for access. With a root, every operation must
// go through it so symlinks and ".." cannot leave the grant; with a nil root
// the grant is unrestricted and path is a plain absolute path.
type fsTarget struct {
	root *os.Root
	path string
}

func (t fsTarget) open() (*os.File, error) {
	if t.root == nil {
		return os.Open(t.path)
	}
	return t.root.Open(t.path)
}

func (t fsTarget) create() (*os.File, error) {
	const flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if t.root == nil {
		return os.OpenFile(t.path, flags, 0o666)
	}
	return t.root.OpenFile(t.path, flags, 0o666)
}

// CheckRead authorizes reading path and returns how to open it.
func (p *Permissions) CheckRead(op, path string) (fsTarget, error) {
	if p == nil {
		return fsTarget{}, permissionDenied(op, "--allow-read", path)
	}
	return p.checkPath(op, path, "--allow-read", p.all || p.readAny, p.read)
}

// CheckWrite authorizes writing path and returns how to open it.
func (p *Permissions) CheckWrite(op, path string) (fsTarget, error) {
	if p == nil {
		return fsTarget{}, permissionDenied(op, "--allow-write", path)
	}
	return p.checkPath(op, path, "--allow-write", p.all || p.writeAny, p.write)
}

func (p *Permissions) checkPath(op, path, flag string, any bool, roots []permissionRoot) (fsTarget, error) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(p.cwd, abs)
	}
	abs = filepath.Clean(abs)
	if any {
		return fsTarget{path: abs}, nil
	}
	for _, g := range roots {
		rel, err := filepath.Rel(g.path, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fsTarget{root: g.root, path: rel}, nil
		}
	}
	return fsTarget{}, permissionDenied(op, flag, path)
}

func parseHostGrants(items []string) ([]hostGrant, error) {
	grants := make([]hostGrant, 0, len(items))
	for _, item := range items {
		host, port := item, ""
		if h, p, err := net.SplitHostPort(item); err == nil {
			if p == "" {
				return nil, fmt.Errorf("invalid host grant %q: empty port", item)
			}
			host, port = h, p
		} else if strings.Contains(item, ":") && !strings.HasPrefix(item, "[") && strings.Count(item, ":") == 1 {
			return nil, fmt.Errorf("invalid host grant %q", item)
		}
		host = normalizeHost(host)
		if host == "" && port == "" {
			return nil, fmt.Errorf("invalid host grant %q", item)
		}
		grants = append(grants, hostGrant{host: host, port: port})
	}
	return grants, nil
}

// normalizeHost lower-cases names and canonicalizes IP literals (including
// IPv4-mapped IPv6) so grants and targets compare equal.
func normalizeHost(host string) string {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String()
	}
	return host
}

func matchHostGrant(grants []hostGrant, host, port string) bool {
	host = normalizeHost(host)
	for _, g := range grants {
		if g.port != "" && g.port != port {
			continue
		}
		// An empty target host is a wildcard bind and needs a wildcard grant.
		if g.host == host || host == "" && (g.host == "0.0.0.0" || g.host == "::") {
			return true
		}
	}
	return false
}

func isLoopbackHost(host string) bool {
	host = normalizeHost(host)
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

var reservedPrefixes = func() []netip.Prefix {
	var prefixes []netip.Prefix
	for _, raw := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"192.31.196.0/24", "192.52.193.0/24", "192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "fec0::/10", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16",
	} {
		prefixes = append(prefixes, netip.MustParsePrefix(raw))
	}
	return prefixes
}()

// reservedAddress reports addresses a public service should never resolve to:
// loopback, private, link-local (including cloud metadata), CGNAT, multicast,
// unspecified and other IANA special-purpose ranges. IPv4-mapped IPv6 is
// judged by its embedded IPv4 address.
func reservedAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return true
	}
	for _, prefix := range reservedPrefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// CheckDial decides whether a connection made on behalf of requestHost may go
// to the resolved address. Reserved addresses need a grant for that same host
// that names the IP itself (or "localhost" for loopback); --allow-all lifts the
// check. Tying the exemption to the requested host keeps an unrelated loopback
// or private grant from covering a different name that resolves there.
func (p *Permissions) CheckDial(requestHost string, ip netip.Addr, port string) error {
	if p != nil && p.all {
		return nil
	}
	ip = ip.Unmap()
	if !reservedAddress(ip) {
		return nil
	}
	requestHost = normalizeHost(requestHost)
	if p != nil {
		for _, g := range p.net {
			if g.host != requestHost || g.port != "" && g.port != port {
				continue
			}
			if g.host == ip.String() || g.host == "localhost" && ip.IsLoopback() {
				return nil
			}
		}
	}
	return fmt.Errorf("dou.http.request: connection to reserved address %s refused (grant that IP explicitly with --allow-net)", ip)
}

// CheckBound re-checks the address a listener actually bound to. A bare
// --allow-bind authorizes names such as "localhost" by promise of loopback;
// the real address must keep that promise whatever the resolver answered.
func (p *Permissions) CheckBound(op, host, port string, addr net.Addr) error {
	if p != nil && (p.all || matchHostGrant(p.bind, host, port)) {
		return nil
	}
	if tcp, ok := addr.(*net.TCPAddr); ok && tcp.IP.IsLoopback() {
		return nil
	}
	return permissionDenied(op, "--allow-bind="+net.JoinHostPort(host, port), "resolved to a non-loopback address")
}
