package runtime

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/dfc-coder/dou/internal/module"
)

func TestNativeHTTPRequestRoundTripAndSnapshotsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if got := r.Header.Get("XDou"); got != "m7" {
			t.Errorf("XDou = %q, want m7", got)
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll() error = %v", err)
		}
		if !bytes.Equal(data, []byte{1, 2, 255}) {
			t.Errorf("body = %v, want [1 2 255]", data)
		}
		w.Header().Set("X-Reply", "ok")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(data)
	}))
	defer server.Close()

	program := compileNativeHTTPTest(t, `
async function main() {
  const bytes = new Uint8Array([1, 2, 255])
  const pending = dou.http.request(`+strconv.Quote(server.URL)+`, {
    method: "POST",
    headers: { XDou: "m7" },
    body: bytes,
  })
  bytes[0] = 9
  const response = await pending
  console.log(response.status)
  console.log(response.headers["X-Reply"][0])
  console.log(response.body[0], response.body[1], response.body[2])
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "201\nok\n1 2 255\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeHTTPRequestIsCancelledByFatalRuntimeFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	program := compileNativeHTTPTest(t, `
dou.http.request(`+strconv.Quote(server.URL)+`)
throw new Error("boom")
`)

	started := time.Now()
	err := runAllowAll(program, io.Discard)
	if err == nil || err.Error() != "main.ts: Error: boom" {
		t.Fatalf("RunNative() error = %v, want boom", err)
	}
	if elapsed := time.Since(started); elapsed >= time.Second {
		t.Fatalf("fatal native run took %v, want network cancellation", elapsed)
	}
}

func TestNativeHTTPServeHandlesAsyncBinaryRequestAndCloses(t *testing.T) {
	program := compileNativeHTTPTest(t, `
async function handle(request) {
  await dou.sleep(1)
  return {
    status: 201,
    body: request.body,
  }
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle)
  const response = await dou.http.request("http://" + server.address + "/echo", {
    method: "POST",
    body: new Uint8Array([7, 0, 255]),
  })
  console.log(response.status)
  console.log(response.body[0], response.body[1], response.body[2])
  await server.close()
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "201\n7 0 255\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeHTTPServeTurnsHandlerFailureInto500(t *testing.T) {
	program := compileNativeHTTPTest(t, `
function handle(request) {
  throw new Error("boom")
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle)
  const response = await dou.http.request("http://" + server.address + "/failure")
  console.log(response.status)
  await server.close()
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "500\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeHTTPValidatesRequestOptions(t *testing.T) {
	program := compileNativeHTTPTest(t, `
try {
  dou.http.request("http://example.invalid", { body: 42 })
} catch (err) {
  console.log(err.name)
}
try {
  dou.http.serve("127.0.0.1:0", 42)
} catch (err) {
  console.log(err.name)
}
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\nTypeError\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func compileNativeHTTPTest(t *testing.T, source string) module.NativeProgram {
	t.Helper()
	program, err := module.CompileNative("main.ts", []byte(source))
	if err != nil {
		t.Fatalf("CompileNative() error = %v\nsource:\n%s", err, source)
	}
	if len(program.Modules) == 0 {
		t.Fatal("CompileNative() returned no modules")
	}
	return program
}
