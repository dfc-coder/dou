package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type report struct {
	Commit  string   `json:"commit"`
	Results []result `json:"results"`
}

type result struct {
	Runtime          string  `json:"runtime"`
	Workload         string  `json:"workload"`
	Concurrency      int     `json:"concurrency"`
	RPS              float64 `json:"rps"`
	P99MS            float64 `json:"p99_ms"`
	RSSAfterKB       int64   `json:"rss_after_kb"`
	ServerCPUTotalMS float64 `json:"server_cpu_total_ms"`
}

type key struct {
	runtime     string
	workload    string
	concurrency int
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: benchdiff <baseline.json> <candidate.json>")
		os.Exit(2)
	}
	baseline, err := readReport(os.Args[1])
	if err != nil {
		fatal(err)
	}
	candidate, err := readReport(os.Args[2])
	if err != nil {
		fatal(err)
	}

	base := make(map[key]result, len(baseline.Results))
	for _, row := range baseline.Results {
		base[key{row.Runtime, row.Workload, row.Concurrency}] = row
	}
	rows := append([]result(nil), candidate.Results...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Runtime != rows[j].Runtime {
			return rows[i].Runtime < rows[j].Runtime
		}
		if rows[i].Workload != rows[j].Workload {
			return rows[i].Workload < rows[j].Workload
		}
		return rows[i].Concurrency < rows[j].Concurrency
	})

	fmt.Printf("baseline=%s\ncandidate=%s\n\n", short(baseline.Commit), short(candidate.Commit))
	fmt.Println("runtime workload c   rps_base   rps_new   rps_delta   p99_base  p99_new  rss_base  rss_new")
	for _, current := range rows {
		previous, ok := base[key{current.Runtime, current.Workload, current.Concurrency}]
		if !ok {
			continue
		}
		fmt.Printf("%-7s %-8s %3d %10.0f %9.0f %9.1f%% %10.3f %8.3f %9d %8d\n",
			current.Runtime,
			current.Workload,
			current.Concurrency,
			previous.RPS,
			current.RPS,
			percentDelta(previous.RPS, current.RPS),
			previous.P99MS,
			current.P99MS,
			previous.RSSAfterKB,
			current.RSSAfterKB,
		)
	}
	fmt.Println("\nCPU note: runtimebench stores total server CPU for the whole server run. For CPU comparisons, run one workload and one concurrency per JSON file.")
}

func readReport(path string) (report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return report{}, err
	}
	var parsed report
	if err := json.Unmarshal(data, &parsed); err != nil {
		return report{}, err
	}
	return parsed, nil
}

func percentDelta(old, current float64) float64 {
	if old == 0 {
		return 0
	}
	return (current - old) * 100 / old
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "benchdiff:", err)
	os.Exit(1)
}
