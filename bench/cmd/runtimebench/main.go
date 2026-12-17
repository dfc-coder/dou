package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	runtimes    []string
	workloads   []string
	concurrency []int
	duration    time.Duration
	warmup      time.Duration
	startupWait time.Duration
	out         string
}

type report struct {
	GeneratedAt string            `json:"generated_at"`
	Commit      string            `json:"commit"`
	Host        hostInfo          `json:"host"`
	Versions    map[string]string `json:"versions"`
	Config      reportConfig      `json:"config"`
	Results     []result          `json:"results"`
}

type reportConfig struct {
	Runtimes    []string `json:"runtimes"`
	Workloads   []string `json:"workloads"`
	Concurrency []int    `json:"concurrency"`
	DurationMS  int64    `json:"duration_ms"`
	WarmupMS    int64    `json:"warmup_ms"`
}

type hostInfo struct {
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	CPUs     int    `json:"cpus"`
	CPUModel string `json:"cpu_model,omitempty"`
	MemoryKB int64  `json:"memory_kb,omitempty"`
	Go       string `json:"go"`
}

type result struct {
	Runtime          string  `json:"runtime"`
	Workload         string  `json:"workload"`
	Concurrency      int     `json:"concurrency"`
	StartupMS        float64 `json:"startup_ms"`
	Requests         int64   `json:"requests"`
	Successes        int64   `json:"successes"`
	Errors           int64   `json:"errors"`
	RPS              float64 `json:"rps"`
	P50MS            float64 `json:"p50_ms"`
	P95MS            float64 `json:"p95_ms"`
	P99MS            float64 `json:"p99_ms"`
	P999MS           float64 `json:"p999_ms"`
	MaxMS            float64 `json:"max_ms"`
	RSSIdleKB        int64   `json:"rss_idle_kb,omitempty"`
	RSSAfterKB       int64   `json:"rss_after_kb,omitempty"`
	PeakRSSKB        int64   `json:"peak_rss_kb,omitempty"`
	ServerCPUTotalMS float64 `json:"server_cpu_total_ms,omitempty"`
}

type workload struct {
	name        string
	method      string
	path        string
	body        []byte
	headers     map[string]string
	validate    func(int, []byte) error
	upstreamURL string
}

type loadResult struct {
	requests  int64
	successes int64
	errors    int64
	elapsed   time.Duration
	latencies []time.Duration
}

type serverProcess struct {
	cmd      *exec.Cmd
	done     chan error
	logs     *bytes.Buffer
	pid      int
	startup  time.Duration
	idleRSS  int64
	peakRSS  int64
	cpuTotal time.Duration
}

func main() {
	cfg, err := parseConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "runtimebench:", err)
		os.Exit(2)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "runtimebench:", err)
		os.Exit(1)
	}
}

func parseConfig() (config, error) {
	runtimesFlag := flag.String("runtimes", "dou,node,deno,bun", "comma-separated runtimes: dou,node,deno,bun")
	workloadsFlag := flag.String("workloads", "hello,json,async", "comma-separated workloads: hello,json,async")
	concurrencyFlag := flag.String("concurrency", "1,16,64", "comma-separated concurrency levels")
	duration := flag.Duration("duration", 3*time.Second, "measurement duration per concurrency level")
	warmup := flag.Duration("warmup", time.Second, "warmup duration per concurrency level")
	startupWait := flag.Duration("startup-timeout", 8*time.Second, "maximum server startup wait")
	out := flag.String("out", "", "optional JSON output path")
	flag.Parse()

	runtimes := parseCSV(*runtimesFlag)
	workloads := parseCSV(*workloadsFlag)
	concurrency, err := parsePositiveInts(*concurrencyFlag)
	if err != nil {
		return config{}, err
	}
	if *duration <= 0 || *warmup < 0 || *startupWait <= 0 {
		return config{}, fmt.Errorf("durations must be positive and warmup must not be negative")
	}
	if err := validateNames(runtimes, map[string]bool{"dou": true, "node": true, "deno": true, "bun": true}, "runtime"); err != nil {
		return config{}, err
	}
	if err := validateNames(workloads, map[string]bool{"hello": true, "json": true, "async": true}, "workload"); err != nil {
		return config{}, err
	}
	return config{
		runtimes: runtimes, workloads: workloads, concurrency: concurrency,
		duration: *duration, warmup: *warmup, startupWait: *startupWait, out: *out,
	}, nil
}

func run(cfg config) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("run from repository root: %w", err)
	}

	tempDir, err := os.MkdirTemp("", "dou-b0-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	douBin := filepath.Join(tempDir, "dou")
	if contains(cfg.runtimes, "dou") {
		fmt.Println("building Dou benchmark binary...")
		cmd := exec.Command("go", "build", "-o", douBin, "./cmd/dou")
		cmd.Dir = root
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build Dou: %w", err)
		}
	}

	upstream, upstreamURL, err := startUpstream()
	if err != nil {
		return err
	}
	defer upstream.Shutdown(context.Background())

	available, versions := availableRuntimes(cfg.runtimes, douBin)
	if len(available) == 0 {
		return errors.New("none of the requested runtimes are available")
	}

	rep := report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Commit:      gitCommit(root),
		Host:        readHostInfo(),
		Versions:    versions,
		Config: reportConfig{
			Runtimes: available, Workloads: cfg.workloads, Concurrency: cfg.concurrency,
			DurationMS: cfg.duration.Milliseconds(), WarmupMS: cfg.warmup.Milliseconds(),
		},
	}

	for _, runtimeName := range available {
		for _, workloadName := range cfg.workloads {
			wl := workloadFor(workloadName, upstreamURL)
			port, err := freePort()
			if err != nil {
				return err
			}
			server, err := startServer(root, runtimeName, workloadName, douBin, port, upstreamURL, cfg.startupWait, wl)
			if err != nil {
				return err
			}

			startIndex := len(rep.Results)
			fmt.Printf("\n%s / %s  startup=%.2fms rss=%dKB\n", runtimeName, workloadName, ms(server.startup), server.idleRSS)
			for _, concurrency := range cfg.concurrency {
				url := fmt.Sprintf("http://127.0.0.1:%d%s", port, wl.path)
				if cfg.warmup > 0 {
					_ = runLoad(url, wl, cfg.warmup, concurrency)
				}
				measured := runLoad(url, wl, cfg.duration, concurrency)
				rss, peak := readProcessMemory(server.pid)
				if peak > server.peakRSS {
					server.peakRSS = peak
				}
				row := summarize(runtimeName, workloadName, concurrency, server.startup, server.idleRSS, rss, server.peakRSS, measured)
				rep.Results = append(rep.Results, row)
				printResult(row)
			}

			if err := stopServer(server); err != nil {
				return err
			}
			for i := startIndex; i < len(rep.Results); i++ {
				rep.Results[i].ServerCPUTotalMS = ms(server.cpuTotal)
			}
		}
	}

	printSummary(rep.Results)
	if cfg.out != "" {
		if err := writeReport(cfg.out, rep); err != nil {
			return err
		}
		fmt.Println("\nJSON:", cfg.out)
	}
	return nil
}

func startUpstream() (*http.Server, string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", fmt.Errorf("start benchmark upstream: %w", err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1,"name":"Ada","active":true}`)
	})}
	go func() { _ = server.Serve(listener) }()
	return server, "http://" + listener.Addr().String() + "/user", nil
}

func availableRuntimes(requested []string, douBin string) ([]string, map[string]string) {
	versions := map[string]string{"go": runtime.Version()}
	available := make([]string, 0, len(requested))
	for _, name := range requested {
		switch name {
		case "dou":
			if douBin != "" {
				available = append(available, name)
				versions[name] = "current branch"
			}
		default:
			path, err := exec.LookPath(name)
			if err != nil {
				fmt.Printf("skip %-5s: executable not found\n", name)
				continue
			}
			available = append(available, name)
			versions[name] = commandVersion(path, name)
		}
	}
	return available, versions
}

func commandVersion(path, name string) string {
	cmd := exec.Command(path, "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "unknown"
	}
	line := strings.TrimSpace(string(output))
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	if name == "deno" && strings.HasPrefix(line, "deno ") {
		return line
	}
	return line
}

func startServer(root, runtimeName, workloadName, douBin string, port int, upstreamURL string, timeout time.Duration, wl workload) (*serverProcess, error) {
	cmd, err := serverCommand(root, runtimeName, workloadName, douBin)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(os.Environ(), fmt.Sprintf("PORT=%d", port), "UPSTREAM_URL="+upstreamURL)
	logs := &bytes.Buffer{}
	cmd.Stdout = logs
	cmd.Stderr = logs
	started := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s/%s: %w", runtimeName, workloadName, err)
	}
	server := &serverProcess{cmd: cmd, done: make(chan error, 1), logs: logs, pid: cmd.Process.Pid}
	go func() { server.done <- cmd.Wait() }()

	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, wl.path)
	deadline := time.Now().Add(timeout)
	for {
		select {
		case err := <-server.done:
			return nil, fmt.Errorf("%s/%s exited during startup: %v\n%s", runtimeName, workloadName, err, logs.String())
		default:
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			<-server.done
			return nil, fmt.Errorf("%s/%s startup timeout\n%s", runtimeName, workloadName, logs.String())
		}
		if err := probe(url, wl); err == nil {
			server.startup = time.Since(started)
			server.idleRSS, server.peakRSS = readProcessMemory(server.pid)
			return server, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func serverCommand(root, runtimeName, workloadName, douBin string) (*exec.Cmd, error) {
	switch runtimeName {
	case "dou":
		return exec.Command(douBin, "run",
			"--allow-env=PORT,UPSTREAM_URL", "--allow-bind=127.0.0.1", "--allow-net=127.0.0.1",
			filepath.Join(root, "bench", "servers", "dou", workloadName+".ts")), nil
	case "node":
		return exec.Command("node", filepath.Join(root, "bench", "servers", "node", workloadName+".mjs")), nil
	case "deno":
		return exec.Command("deno", "run", "--allow-net", "--allow-env", filepath.Join(root, "bench", "servers", "deno", workloadName+".ts")), nil
	case "bun":
		return exec.Command("bun", "run", filepath.Join(root, "bench", "servers", "bun", workloadName+".ts")), nil
	default:
		return nil, fmt.Errorf("unknown runtime %q", runtimeName)
	}
}

func stopServer(server *serverProcess) error {
	if server == nil || server.cmd == nil || server.cmd.Process == nil {
		return nil
	}
	_ = server.cmd.Process.Signal(os.Interrupt)
	select {
	case <-server.done:
	case <-time.After(2 * time.Second):
		_ = server.cmd.Process.Kill()
		<-server.done
	}
	if state := server.cmd.ProcessState; state != nil {
		server.cpuTotal = state.UserTime() + state.SystemTime()
	}
	if _, peak := readProcessMemory(server.pid); peak > server.peakRSS {
		server.peakRSS = peak
	}
	return nil
}

func workloadFor(name, upstreamURL string) workload {
	switch name {
	case "hello":
		return workload{
			name: name, method: http.MethodGet, path: "/",
			validate: func(status int, body []byte) error {
				if status != http.StatusOK || string(body) != "hello" {
					return fmt.Errorf("want 200/hello, got %d/%q", status, body)
				}
				return nil
			},
		}
	case "json":
		return workload{
			name: name, method: http.MethodPost, path: "/echo",
			body:    []byte(`{"name":"Ada","count":41,"active":true,"tags":["runtime","http"]}`),
			headers: map[string]string{"Content-Type": "application/json"},
			validate: func(status int, body []byte) error {
				if status != http.StatusOK {
					return fmt.Errorf("want 200, got %d", status)
				}
				var value struct {
					Name  string `json:"name"`
					Count int    `json:"count"`
				}
				if err := json.Unmarshal(body, &value); err != nil {
					return err
				}
				if value.Name != "Ada" || value.Count != 42 {
					return fmt.Errorf("unexpected response: %s", body)
				}
				return nil
			},
		}
	case "async":
		return workload{
			name: name, method: http.MethodGet, path: "/user", upstreamURL: upstreamURL,
			validate: func(status int, body []byte) error {
				if status != http.StatusOK {
					return fmt.Errorf("want 200, got %d", status)
				}
				var value struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
				}
				if err := json.Unmarshal(body, &value); err != nil {
					return err
				}
				if value.ID != 1 || value.Name != "Ada" {
					return fmt.Errorf("unexpected response: %s", body)
				}
				return nil
			},
		}
	default:
		panic("validated workload missing implementation: " + name)
	}
}

func probe(url string, wl workload) error {
	client := &http.Client{Timeout: time.Second}
	req, err := newRequest(url, wl)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return wl.validate(resp.StatusCode, body)
}

func runLoad(url string, wl workload, duration time.Duration, concurrency int) loadResult {
	transport := &http.Transport{
		Proxy:                 nil,
		DisableCompression:    true,
		MaxIdleConns:          concurrency * 2,
		MaxIdleConnsPerHost:   concurrency,
		MaxConnsPerHost:       concurrency,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	deadline := time.Now().Add(duration)

	type workerResult struct {
		requests, successes, errors int64
		latencies                   []time.Duration
	}
	workers := make([]workerResult, concurrency)
	var wg sync.WaitGroup
	wg.Add(concurrency)
	started := time.Now()
	for i := range workers {
		i := i
		go func() {
			defer wg.Done()
			local := &workers[i]
			local.latencies = make([]time.Duration, 0, 4096)
			for time.Now().Before(deadline) {
				req, err := newRequest(url, wl)
				if err != nil {
					local.requests++
					local.errors++
					continue
				}
				requestStart := time.Now()
				resp, err := client.Do(req)
				latency := time.Since(requestStart)
				local.requests++
				local.latencies = append(local.latencies, latency)
				if err != nil {
					local.errors++
					continue
				}
				_, readErr := io.Copy(io.Discard, resp.Body)
				closeErr := resp.Body.Close()
				if readErr != nil || closeErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
					local.errors++
					continue
				}
				local.successes++
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(started)

	result := loadResult{elapsed: elapsed}
	for _, worker := range workers {
		result.requests += worker.requests
		result.successes += worker.successes
		result.errors += worker.errors
		result.latencies = append(result.latencies, worker.latencies...)
	}
	return result
}

func newRequest(url string, wl workload) (*http.Request, error) {
	var body io.Reader
	if len(wl.body) > 0 {
		body = bytes.NewReader(wl.body)
	}
	req, err := http.NewRequest(wl.method, url, body)
	if err != nil {
		return nil, err
	}
	for name, value := range wl.headers {
		req.Header.Set(name, value)
	}
	return req, nil
}

func summarize(runtimeName, workloadName string, concurrency int, startup time.Duration, idleRSS, rssAfter, peakRSS int64, measured loadResult) result {
	sort.Slice(measured.latencies, func(i, j int) bool { return measured.latencies[i] < measured.latencies[j] })
	return result{
		Runtime: runtimeName, Workload: workloadName, Concurrency: concurrency,
		StartupMS: ms(startup), Requests: measured.requests, Successes: measured.successes, Errors: measured.errors,
		RPS:   float64(measured.successes) / measured.elapsed.Seconds(),
		P50MS: percentileMS(measured.latencies, 0.50), P95MS: percentileMS(measured.latencies, 0.95),
		P99MS: percentileMS(measured.latencies, 0.99), P999MS: percentileMS(measured.latencies, 0.999),
		MaxMS: percentileMS(measured.latencies, 1), RSSIdleKB: idleRSS, RSSAfterKB: rssAfter, PeakRSSKB: peakRSS,
	}
}

func percentileMS(values []time.Duration, percentile float64) float64 {
	if len(values) == 0 {
		return 0
	}
	if percentile <= 0 {
		return ms(values[0])
	}
	index := int(float64(len(values)-1) * percentile)
	if index >= len(values) {
		index = len(values) - 1
	}
	return ms(values[index])
}

func printResult(row result) {
	fmt.Printf("  c=%-4d %10.0f req/s  p50=%7.3fms p95=%7.3fms p99=%7.3fms p99.9=%7.3fms errors=%d rss=%dKB\n",
		row.Concurrency, row.RPS, row.P50MS, row.P95MS, row.P99MS, row.P999MS, row.Errors, row.RSSAfterKB)
}

func printSummary(results []result) {
	fmt.Println("\nSUMMARY")
	fmt.Println("runtime workload concurrency req/s p50_ms p95_ms p99_ms p99.9_ms errors rss_kb")
	for _, row := range results {
		fmt.Printf("%-7s %-8s %11d %9.0f %7.3f %7.3f %7.3f %9.3f %6d %d\n",
			row.Runtime, row.Workload, row.Concurrency, row.RPS, row.P50MS, row.P95MS, row.P99MS, row.P999MS, row.Errors, row.RSSAfterKB)
	}
}

func writeReport(path string, rep report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return err
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func readProcessMemory(pid int) (rssKB, peakKB int64) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "VmRSS:":
			rssKB, _ = strconv.ParseInt(fields[1], 10, 64)
		case "VmHWM:":
			peakKB, _ = strconv.ParseInt(fields[1], 10, 64)
		}
	}
	return rssKB, peakKB
}

func readHostInfo() hostInfo {
	info := hostInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Go: runtime.Version()}
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "model name") {
				if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
					info.CPUModel = strings.TrimSpace(parts[1])
				}
				break
			}
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "MemTotal:" {
				info.MemoryKB, _ = strconv.ParseInt(fields[1], 10, 64)
				break
			}
		}
	}
	return info
}

func gitCommit(root string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(output))
}

func parseCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" && !contains(result, part) {
			result = append(result, part)
		}
	}
	return result
}

func parsePositiveInts(value string) ([]int, error) {
	parts := parseCSV(value)
	result := make([]int, 0, len(parts))
	for _, part := range parts {
		parsed, err := strconv.Atoi(part)
		if err != nil || parsed <= 0 {
			return nil, fmt.Errorf("invalid concurrency %q", part)
		}
		result = append(result, parsed)
	}
	if len(result) == 0 {
		return nil, errors.New("at least one concurrency level is required")
	}
	return result, nil
}

func validateNames(values []string, allowed map[string]bool, subject string) error {
	if len(values) == 0 {
		return fmt.Errorf("at least one %s is required", subject)
	}
	for _, value := range values {
		if !allowed[value] {
			return fmt.Errorf("unknown %s %q", subject, value)
		}
	}
	return nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func ms(value time.Duration) float64 {
	return float64(value) / float64(time.Millisecond)
}
