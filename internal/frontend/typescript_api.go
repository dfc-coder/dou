package frontend

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// TypeScriptCompilerCommit pins the native Microsoft TypeScript frontend used
	// by Dou while the upstream Go API remains unstable.
	TypeScriptCompilerCommit = "cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0"
	TypeScriptCompilerEnv    = "DOU_TYPESCRIPT_COMPILER"
	typeScriptAPITimeout     = 30 * time.Second
)

// ValidateTypeScriptProgram asks Microsoft's native TypeScript compiler to parse
// the complete program and returns its syntactic diagnostics. Dou never requests
// JavaScript emit from this API.
func ValidateTypeScriptProgram(entry string) error {
	return ValidateTypeScriptProgramWithRoot(entry, filepath.Dir(entry))
}
func validateTypeScriptProgramSubprocess(entry, root string) error {
	rootPath, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("typescript frontend: resolve module root %q: %w", root, err)
	}
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return fmt.Errorf("typescript frontend: resolve entry %q: %w", entry, err)
	}

	compiler, err := typeScriptCompilerPath()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), typeScriptAPITimeout)
	defer cancel()

	client, err := startTypeScriptAPI(ctx, compiler, rootPath)
	if err != nil {
		return err
	}
	defer client.close()

	if err := client.call("initialize", nil, nil); err != nil {
		return fmt.Errorf("typescript frontend: initialize: %w", err)
	}

	var created createProgramResponse
	if err := client.call("createProgram", createProgramParams{
		RootFiles: []string{entryPath},
		CreateProgramOptions: createProgramOptions{
			CompilerOptions: map[string]any{
				"noLib":           true,
				"allowJs":         true,
				"moduleDetection": 3, // Force: every Dou entry is evaluated as an ES module.
			},
		},
	}, &created); err != nil {
		return fmt.Errorf("typescript frontend: create program: %w", err)
	}
	if created.Project == nil || created.Project.ID == "" || created.Snapshot == 0 {
		return errors.New("typescript frontend: Microsoft TypeScript returned an incomplete program handle")
	}
	defer func() {
		_ = client.call("release", map[string]any{"snapshot": created.Snapshot}, nil)
	}()

	var files []string
	if err := client.call("getSourceFileNames", map[string]any{
		"snapshot": created.Snapshot,
		"project":  created.Project.ID,
	}, &files); err != nil {
		return fmt.Errorf("typescript frontend: list source files: %w", err)
	}
	if len(files) == 0 {
		files = []string{entryPath}
	}

	var diagnostics []typeScriptDiagnostic
	if err := client.call("getSyntacticDiagnostics", map[string]any{
		"snapshot": created.Snapshot,
		"project":  created.Project.ID,
		"files":    files,
	}, &diagnostics); err != nil {
		return fmt.Errorf("typescript frontend: syntactic diagnostics: %w", err)
	}
	if len(diagnostics) != 0 {
		return formatTypeScriptDiagnostics(diagnostics)
	}
	return nil
}

type createProgramParams struct {
	RootFiles            []string             `json:"rootFiles"`
	CreateProgramOptions createProgramOptions `json:"createProgramOptions"`
}

type createProgramOptions struct {
	CompilerOptions map[string]any `json:"compilerOptions"`
}

type createProgramResponse struct {
	Snapshot uint64 `json:"snapshot"`
	Project  *struct {
		ID string `json:"id"`
	} `json:"project"`
}

type typeScriptDiagnostic struct {
	FileName    string `json:"fileName"`
	Pos         *int   `json:"pos"`
	End         *int   `json:"end"`
	Code        int    `json:"code"`
	Category    int    `json:"category"`
	MessageText any    `json:"messageText"`
}

func formatTypeScriptDiagnostics(diagnostics []typeScriptDiagnostic) error {
	parts := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		message := flattenDiagnosticMessage(diagnostic.MessageText)
		if message == "" {
			message = "TypeScript syntax error"
		}
		location := diagnostic.FileName
		if diagnostic.Pos != nil && diagnostic.FileName != "" {
			if line, col, ok := sourceLineAndColumn(diagnostic.FileName, *diagnostic.Pos); ok {
				location = fmt.Sprintf("%s:%d:%d", diagnostic.FileName, line, col)
			}
		}
		if location == "" {
			location = "TypeScript"
		}
		if diagnostic.Code != 0 {
			parts = append(parts, fmt.Sprintf("%s: TS%d: %s", location, diagnostic.Code, message))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %s", location, message))
		}
	}
	return errors.New(strings.Join(parts, "\n"))
}

func flattenDiagnosticMessage(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case map[string]any:
		message, _ := v["messageText"].(string)
		if child, ok := v["next"].([]any); ok {
			children := make([]string, 0, len(child))
			for _, item := range child {
				if text := flattenDiagnosticMessage(item); text != "" {
					children = append(children, text)
				}
			}
			if len(children) != 0 {
				if message != "" {
					return message + ": " + strings.Join(children, "; ")
				}
				return strings.Join(children, "; ")
			}
		}
		return message
	default:
		return ""
	}
}

func sourceLineAndColumn(filename string, position int) (line, column int, ok bool) {
	data, err := os.ReadFile(filename)
	if err != nil || position < 0 || position > len(data) {
		return 0, 0, false
	}
	line, column = 1, 1
	for i := 0; i < position; i++ {
		if data[i] == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return line, column, true
}

func typeScriptCompilerPath() (string, error) {
	configured := strings.TrimSpace(os.Getenv(TypeScriptCompilerEnv))
	if configured == "" {
		// A release may colocate the pinned frontend with the Dou executable.
		// Never search PATH when the caller has not configured a compiler.
		if executable, err := os.Executable(); err == nil {
			name := "dou-tsc"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			candidate := filepath.Join(filepath.Dir(executable), name)
			if path, err := exec.LookPath(candidate); err == nil {
				return path, nil
			}
		}
		return "", fmt.Errorf(
			"typescript frontend: %s is not set; install Microsoft's native TypeScript compiler pinned at %s and point %s to the native tsc binary",
			TypeScriptCompilerEnv,
			TypeScriptCompilerCommit,
			TypeScriptCompilerEnv,
		)
	}
	path, err := exec.LookPath(configured)
	if err != nil {
		return "", fmt.Errorf("typescript frontend: compiler %q configured by %s was not found: %w", configured, TypeScriptCompilerEnv, err)
	}
	return path, nil
}

type typeScriptAPIClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr bytes.Buffer
	nextID int64
	closed bool
}

func startTypeScriptAPI(ctx context.Context, compiler, cwd string) (*typeScriptAPIClient, error) {
	cmd := exec.CommandContext(ctx, compiler, "--api", "--async", "--cwd", cwd)
	// TypeScript's internal filesystem reads are not confined by Dou; OS-level isolation is out of scope.
	cmd.Env = []string{}
	cmd.Dir = cwd
	client := &typeScriptAPIClient{cmd: cmd, nextID: 1}
	cmd.Stderr = &client.stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: open compiler stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("typescript frontend: open compiler stdout: %w", err)
	}
	client.stdin = stdin
	client.stdout = bufio.NewReader(stdout)

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("typescript frontend: start native compiler %q: %w", compiler, err)
	}
	return client, nil
}

type jsonRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"error"`
}

func (c *typeScriptAPIClient) call(method string, params, result any) error {
	id := c.nextID
	c.nextID++

	payload, err := json.Marshal(jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return fmt.Errorf("encode %s request: %w", method, err)
	}
	if _, err := fmt.Fprintf(c.stdin, "Content-Length: %d\r\n\r\n", len(payload)); err != nil {
		return c.transportError(fmt.Errorf("write %s header: %w", method, err))
	}
	if _, err := c.stdin.Write(payload); err != nil {
		return c.transportError(fmt.Errorf("write %s request: %w", method, err))
	}

	for {
		response, err := c.readResponse()
		if err != nil {
			return c.transportError(fmt.Errorf("read %s response: %w", method, err))
		}
		responseID, err := parseResponseID(response.ID)
		if err != nil {
			return fmt.Errorf("typescript frontend: invalid JSON-RPC response id: %w", err)
		}
		if responseID != id {
			continue
		}
		if response.Error != nil {
			return fmt.Errorf("Microsoft TypeScript API error %d: %s", response.Error.Code, response.Error.Message)
		}
		if result == nil || len(response.Result) == 0 || string(response.Result) == "null" {
			return nil
		}
		if err := json.Unmarshal(response.Result, result); err != nil {
			return fmt.Errorf("decode %s result: %w", method, err)
		}
		return nil
	}
}

func parseResponseID(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("missing response id")
	}
	var numeric int64
	if err := json.Unmarshal(raw, &numeric); err == nil {
		return numeric, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, err
	}
	return strconv.ParseInt(text, 10, 64)
}

func (c *typeScriptAPIClient) readResponse() (*jsonRPCResponse, error) {
	contentLength := -1
	for {
		line, err := c.stdout.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("malformed JSON-RPC header %q", line)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			length, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || length < 0 {
				return nil, fmt.Errorf("invalid Content-Length %q", value)
			}
			contentLength = length
		}
	}
	if contentLength < 0 {
		return nil, errors.New("missing Content-Length header")
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(c.stdout, body); err != nil {
		return nil, err
	}
	var response jsonRPCResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode JSON-RPC response: %w", err)
	}
	return &response, nil
}

func (c *typeScriptAPIClient) transportError(err error) error {
	stderr := strings.TrimSpace(c.stderr.String())
	if stderr == "" {
		return err
	}
	return fmt.Errorf("%w; compiler stderr: %s", err, stderr)
}

func (c *typeScriptAPIClient) close() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil {
		_ = c.cmd.Wait()
	}
}
