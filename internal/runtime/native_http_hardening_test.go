package runtime

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestNativeHTTPServeRejectsOversizedBody(t *testing.T) {
	program := compileNativeHTTPTest(t, `
function handle(request) {
  return { status: 200, body: "ok" }
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle, {
    maxBodyBytes: 4,
  })
  const response = await dou.http.request("http://" + server.address + "/upload", {
    method: "POST",
    body: "12345",
  })
  console.log(response.status)
  await server.close()
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "413\n" {
		t.Fatalf("stdout = %q, want 413", got)
	}
}

func TestNativeHTTPRequestRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer server.Close()

	program := compileNativeHTTPTest(t, `
async function main() {
  try {
    await dou.http.request(`+strconv.Quote(server.URL)+`, {
      maxResponseBodyBytes: 4,
    })
  } catch (err) {
    console.log(err.name)
  }
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "Error\n" {
		t.Fatalf("stdout = %q, want Error", got)
	}
}

func TestNativeHTTPRequestHonorsTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer server.Close()

	program := compileNativeHTTPTest(t, `
async function main() {
  try {
    await dou.http.request(`+strconv.Quote(server.URL)+`, {
      timeoutMs: 5,
    })
  } catch (err) {
    console.log(err.name)
  }
}
main()
`)

	started := time.Now()
	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "Error\n" {
		t.Fatalf("stdout = %q, want Error", got)
	}
	if elapsed := time.Since(started); elapsed >= 80*time.Millisecond {
		t.Fatalf("request timeout took %v, want early cancellation", elapsed)
	}
}

func TestNativeHTTPServeTimesOutSlowHandler(t *testing.T) {
	program := compileNativeHTTPTest(t, `
async function handle(request) {
  await dou.sleep(30)
  return { status: 200, body: "late" }
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle, {
    requestTimeoutMs: 5,
  })
  const response = await dou.http.request("http://" + server.address + "/slow")
  console.log(response.status)
  await server.close()
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "504\n" {
		t.Fatalf("stdout = %q, want 504", got)
	}
}

func TestNativeHTTPServeShedsOverload(t *testing.T) {
	program := compileNativeHTTPTest(t, `
async function handle(request) {
  await dou.sleep(50)
  return { status: 200, body: "ok" }
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle, {
    maxConcurrentRequests: 1,
  })
  const first = dou.http.request("http://" + server.address + "/a")
  const second = dou.http.request("http://" + server.address + "/b")
  const responses = await Promise.all([first, second])
  console.log(responses[0].status + responses[1].status)
  await server.close()
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "703\n" {
		t.Fatalf("stdout = %q, want one 200 and one 503", got)
	}
}

func TestNativeHTTPHardeningOptionsValidateRanges(t *testing.T) {
	program := compileNativeHTTPTest(t, `
function handle(request) {
  return { status: 200 }
}

try {
  dou.http.serve("127.0.0.1:0", handle, {
    maxBodyBytes: 0,
  })
} catch (err) {
  console.log(err.name)
}

try {
  dou.http.request("http://example.invalid", {
    maxResponseBodyBytes: 0,
  })
} catch (err) {
  console.log(err.name)
}
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "RangeError\nRangeError\n" {
		t.Fatalf("stdout = %q", got)
	}
}
