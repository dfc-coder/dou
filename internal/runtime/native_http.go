package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	neturl "net/url"
	"syscall"
	"time"
)

const (
	nativeHTTPDefaultRequestTimeout        = 30 * time.Second
	nativeHTTPDefaultMaxResponseBodyBytes  = int64(4 << 20)
	nativeHTTPDefaultMaxRequestBodyBytes   = int64(1 << 20)
	nativeHTTPDefaultMaxHeaderBytes        = int64(16 << 10)
	nativeHTTPDefaultReadHeaderTimeout     = 5 * time.Second
	nativeHTTPDefaultReadTimeout           = 30 * time.Second
	nativeHTTPDefaultWriteTimeout          = 30 * time.Second
	nativeHTTPDefaultIdleTimeout           = 65 * time.Second
	nativeHTTPDefaultShutdownTimeout       = 10 * time.Second
	nativeHTTPDefaultMaxConcurrentRequests = int64(1024)
)

type nativeHTTPServer struct {
	id              int
	server          *http.Server
	listener        net.Listener
	done            chan struct{}
	admit           chan struct{}
	maxBodyBytes    int64
	requestTimeout  time.Duration
	shutdownTimeout time.Duration
}

type nativeHTTPIncomingRequest struct {
	method  string
	url     string
	host    string
	headers http.Header
	body    []byte
}

type nativeHTTPOutgoingResponse struct {
	status   int
	headers  http.Header
	body     []byte
	text     string
	textBody bool
}

type nativeHTTPRequestConfig struct {
	method               string
	headers              http.Header
	body                 []byte
	timeout              time.Duration
	maxResponseBodyBytes int64
}

type nativeHTTPServerConfig struct {
	maxBodyBytes          int64
	maxHeaderBytes        int
	readHeaderTimeout     time.Duration
	readTimeout           time.Duration
	writeTimeout          time.Duration
	idleTimeout           time.Duration
	requestTimeout        time.Duration
	shutdownTimeout       time.Duration
	maxConcurrentRequests int
}

// newPolicyHTTPClient builds the outgoing HTTP client of a run. It ignores
// proxy settings from the environment, validates the real address of every
// connection (so DNS answers pointing at internal hosts are refused) and
// re-checks the grant on every redirect hop.
func newPolicyHTTPClient(policy *Permissions) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxIdleConns = 256
	transport.MaxIdleConnsPerHost = 64
	transport.IdleConnTimeout = 90 * time.Second
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	dialer.ControlContext = func(ctx context.Context, _, address string, _ syscall.RawConn) error {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("dou.http.request: unresolved address %q", host)
		}
		requestHost, _ := ctx.Value(dialTargetKey{}).(string)
		return policy.CheckDial(requestHost, ip, port)
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		// Remember which host name the caller asked for: Control only sees the
		// resolved IP, and the reserved-address exemption is per requested host.
		host, _, _ := net.SplitHostPort(addr)
		return dialer.DialContext(context.WithValue(ctx, dialTargetKey{}, host), network, addr)
	}
	return &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return policy.CheckNet("dou.http.request", req.URL.Hostname(), nativeURLPort(req.URL))
	}}
}

type dialTargetKey struct{}

func nativeURLPort(u *neturl.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

func nativeHTTPHostValue() NativeValue {
	return nativeObjectValue(map[string]NativeValue{
		"request": nativeBuiltinValue("dou.http.request", NativeValue{}),
		"serve":   nativeBuiltinValue("dou.http.serve", NativeValue{}),
	})
}

func (f *nativeFrame) callHTTPHostBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if builtin == nil {
		return NativeValue{}, false, nil
	}

	switch builtin.name {
	case "dou.http.request":
		value, err := f.nativeHTTPRequest(args)
		return value, true, err
	case "dou.http.serve":
		value, err := f.nativeHTTPServe(args)
		return value, true, err
	case "dou.http.server.close":
		value, err := f.nativeHTTPServerClose(builtin)
		return value, true, err
	default:
		return NativeValue{}, false, nil
	}
}

const (
	nativeMaxPendingHostOps   = 1 << 16
	nativeMaxHTTPServers      = 64
	nativeMaxOutgoingRequests = 1024
)

func (f *nativeFrame) nativeHTTPRequest(args []NativeValue) (NativeValue, error) {
	url, err := nativeHostStringArg(args, 0, "dou.http.request", "url")
	if err != nil {
		return NativeValue{}, err
	}
	config, err := nativeHTTPRequestOptions(args)
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.http.request without host runtime", f.path)
	}
	u, parseErr := neturl.Parse(url)
	if parseErr != nil || u.Hostname() == "" {
		return NativeValue{}, nativeHostError("dou.http.request: invalid URL")
	}
	if err := f.runtime.host.permissions.CheckNet("dou.http.request", u.Hostname(), nativeURLPort(u)); err != nil {
		return NativeValue{}, err
	}

	host := f.runtime.host
	client := host.policyHTTPClient()
	if host.pendingOps >= nativeMaxPendingHostOps || host.outgoingRequests >= nativeMaxOutgoingRequests {
		return NativeValue{}, nativeRangeError("Too many pending host operations")
	}
	host.pendingOps++
	host.outgoingRequests++
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		ctx := state.ctx
		var cancel context.CancelFunc
		if config.timeout > 0 {
			ctx, cancel = context.WithTimeout(state.ctx, config.timeout)
			defer cancel()
		}

		var bodyReader io.Reader
		if config.body != nil {
			bodyReader = bytes.NewReader(config.body)
		}
		req, requestErr := http.NewRequestWithContext(ctx, config.method, url, bodyReader)
		if requestErr == nil && config.headers != nil {
			req.Header = config.headers
		}

		var response *http.Response
		if requestErr == nil {
			response, requestErr = client.Do(req)
		}

		var responseBody []byte
		var responseHeaders http.Header
		status := 0
		if requestErr == nil {
			defer response.Body.Close()
			var exceeded bool
			responseBody, exceeded, requestErr = nativeHTTPReadBounded(response.Body, config.maxResponseBodyBytes)
			if requestErr == nil && exceeded {
				requestErr = fmt.Errorf("response body exceeds maxResponseBodyBytes (%d)", config.maxResponseBodyBytes)
			}
			if requestErr == nil {
				status = response.StatusCode
				responseHeaders = response.Header.Clone()
			}
		}

		state.post(host, func() error {
			defer host.unref()
			host.pendingOps--
			host.outgoingRequests--
			if requestErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.http.request %q: %v", url, requestErr)))
				return nil
			}
			f.runtime.resolvePromise(promise, nativeHTTPResponseValue(status, responseHeaders, responseBody))
			return nil
		})
	}()
	return nativePromiseValue(promise), nil
}

func nativeHTTPRequestOptions(args []NativeValue) (nativeHTTPRequestConfig, error) {
	config := nativeHTTPRequestConfig{
		method:               http.MethodGet,
		timeout:              nativeHTTPDefaultRequestTimeout,
		maxResponseBodyBytes: nativeHTTPDefaultMaxResponseBodyBytes,
	}
	if len(args) < 2 || args[1].Kind == NativeUndefined {
		return config, nil
	}
	options := args[1]
	if options.Kind != NativeObjectValue || options.Object == nil {
		return nativeHTTPRequestConfig{}, nativeTypeError("dou.http.request: options must be an object")
	}

	if value, ok := options.Object.get("method"); ok && value.Kind != NativeUndefined {
		if value.Kind != NativeString {
			return nativeHTTPRequestConfig{}, nativeTypeError("dou.http.request: method must be a string")
		}
		config.method = value.String
	}
	if value, ok := options.Object.get("headers"); ok && value.Kind != NativeUndefined {
		parsed, err := nativeHTTPHeadersSnapshot(value, "dou.http.request")
		if err != nil {
			return nativeHTTPRequestConfig{}, err
		}
		config.headers = parsed
	}
	if value, ok := options.Object.get("body"); ok && value.Kind != NativeUndefined {
		switch value.Kind {
		case NativeString:
			config.body = []byte(value.String)
		case NativeUint8ArrayValue:
			var err error
			config.body, err = nativeBytesSnapshot(value, "dou.http.request")
			if err != nil {
				return nativeHTTPRequestConfig{}, err
			}
		default:
			return nativeHTTPRequestConfig{}, nativeTypeError("dou.http.request: body must be a string or Uint8Array")
		}
	}

	timeoutMS, err := nativeHTTPIntegerOption(options.Object, "timeoutMs", "dou.http.request", int64(nativeHTTPDefaultRequestTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPRequestConfig{}, err
	}
	config.timeout = time.Duration(timeoutMS) * time.Millisecond
	config.maxResponseBodyBytes, err = nativeHTTPIntegerOption(options.Object, "maxResponseBodyBytes", "dou.http.request", nativeHTTPDefaultMaxResponseBodyBytes, 1)
	if err != nil {
		return nativeHTTPRequestConfig{}, err
	}
	return config, nil
}

func nativeHTTPServerOptions(args []NativeValue) (nativeHTTPServerConfig, error) {
	config := nativeHTTPServerConfig{
		maxBodyBytes:          nativeHTTPDefaultMaxRequestBodyBytes,
		maxHeaderBytes:        int(nativeHTTPDefaultMaxHeaderBytes),
		readHeaderTimeout:     nativeHTTPDefaultReadHeaderTimeout,
		readTimeout:           nativeHTTPDefaultReadTimeout,
		writeTimeout:          nativeHTTPDefaultWriteTimeout,
		idleTimeout:           nativeHTTPDefaultIdleTimeout,
		requestTimeout:        nativeHTTPDefaultRequestTimeout,
		shutdownTimeout:       nativeHTTPDefaultShutdownTimeout,
		maxConcurrentRequests: int(nativeHTTPDefaultMaxConcurrentRequests),
	}
	if len(args) < 3 || args[2].Kind == NativeUndefined {
		return config, nil
	}
	options := args[2]
	if options.Kind != NativeObjectValue || options.Object == nil {
		return nativeHTTPServerConfig{}, nativeTypeError("dou.http.serve: options must be an object")
	}

	var err error
	config.maxBodyBytes, err = nativeHTTPIntegerOption(options.Object, "maxBodyBytes", "dou.http.serve", config.maxBodyBytes, 1)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	maxHeaderBytes, err := nativeHTTPIntegerOption(options.Object, "maxHeaderBytes", "dou.http.serve", int64(config.maxHeaderBytes), 1)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	config.maxHeaderBytes = int(maxHeaderBytes)
	maxConcurrent, err := nativeHTTPIntegerOption(options.Object, "maxConcurrentRequests", "dou.http.serve", int64(config.maxConcurrentRequests), 1)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	config.maxConcurrentRequests = int(maxConcurrent)

	readHeaderMS, err := nativeHTTPIntegerOption(options.Object, "readHeaderTimeoutMs", "dou.http.serve", int64(config.readHeaderTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	readMS, err := nativeHTTPIntegerOption(options.Object, "readTimeoutMs", "dou.http.serve", int64(config.readTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	writeMS, err := nativeHTTPIntegerOption(options.Object, "writeTimeoutMs", "dou.http.serve", int64(config.writeTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	idleMS, err := nativeHTTPIntegerOption(options.Object, "idleTimeoutMs", "dou.http.serve", int64(config.idleTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	requestMS, err := nativeHTTPIntegerOption(options.Object, "requestTimeoutMs", "dou.http.serve", int64(config.requestTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	shutdownMS, err := nativeHTTPIntegerOption(options.Object, "shutdownTimeoutMs", "dou.http.serve", int64(config.shutdownTimeout/time.Millisecond), 0)
	if err != nil {
		return nativeHTTPServerConfig{}, err
	}
	config.readHeaderTimeout = time.Duration(readHeaderMS) * time.Millisecond
	config.readTimeout = time.Duration(readMS) * time.Millisecond
	config.writeTimeout = time.Duration(writeMS) * time.Millisecond
	config.idleTimeout = time.Duration(idleMS) * time.Millisecond
	config.requestTimeout = time.Duration(requestMS) * time.Millisecond
	config.shutdownTimeout = time.Duration(shutdownMS) * time.Millisecond
	return config, nil
}

func nativeHTTPIntegerOption(object *nativeObject, name, api string, fallback, minimum int64) (int64, error) {
	value, ok := object.get(name)
	if !ok || value.Kind == NativeUndefined {
		return fallback, nil
	}
	if value.Kind != NativeNumber || math.IsNaN(value.Number) || math.IsInf(value.Number, 0) || math.Trunc(value.Number) != value.Number {
		return 0, nativeTypeError("%s: %s must be an integer", api, name)
	}
	if value.Number < float64(minimum) || value.Number > float64(nativeMaxSleepMilliseconds) {
		return 0, nativeRangeError(fmt.Sprintf("%s: %s is out of range", api, name))
	}
	return int64(value.Number), nil
}

func (f *nativeFrame) nativeHTTPServe(args []NativeValue) (NativeValue, error) {
	address, err := nativeHostStringArg(args, 0, "dou.http.serve", "address")
	if err != nil {
		return NativeValue{}, err
	}
	if len(args) < 2 || !nativeCallable(args[1]) {
		return NativeValue{}, nativeTypeError("dou.http.serve: handler must be callable")
	}
	config, err := nativeHTTPServerOptions(args)
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.http.serve without host runtime", f.path)
	}

	host := f.runtime.host
	if len(host.httpServers) >= nativeMaxHTTPServers || host.pendingOps >= nativeMaxPendingHostOps {
		return NativeValue{}, nativeRangeError("Too many host operations")
	}
	bindHost, bindPort, splitErr := net.SplitHostPort(address)
	if splitErr != nil {
		return NativeValue{}, nativeTypeError("dou.http.serve: address must be host:port")
	}
	if err := f.runtime.host.permissions.CheckBind("dou.http.serve", bindHost, bindPort); err != nil {
		return NativeValue{}, err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return NativeValue{}, nativeHostError(fmt.Sprintf("dou.http.serve %q: %v", address, err))
	}
	if err := f.runtime.host.permissions.CheckBound("dou.http.serve", bindHost, bindPort, listener.Addr()); err != nil {
		_ = listener.Close()
		return NativeValue{}, err
	}

	state := host.state
	host.pendingOps++
	host.nextHTTPServerID++
	id := host.nextHTTPServerID
	serverState := &nativeHTTPServer{
		id:              id,
		listener:        listener,
		done:            make(chan struct{}),
		admit:           make(chan struct{}, config.maxConcurrentRequests),
		maxBodyBytes:    config.maxBodyBytes,
		requestTimeout:  config.requestTimeout,
		shutdownTimeout: config.shutdownTimeout,
	}
	handler := args[1]
	serverState.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			f.handleNativeHTTPRequest(serverState, handler, w, request)
		}),
		ReadHeaderTimeout: config.readHeaderTimeout,
		ReadTimeout:       config.readTimeout,
		WriteTimeout:      config.writeTimeout,
		IdleTimeout:       config.idleTimeout,
		MaxHeaderBytes:    config.maxHeaderBytes,
	}
	host.httpServers[id] = serverState
	host.ref()

	state.workers.Add(2)
	go func() {
		defer state.workers.Done()
		serveErr := serverState.server.Serve(listener)
		close(serverState.done)
		state.post(host, func() error {
			delete(host.httpServers, id)
			host.pendingOps--
			host.unref()
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				return fmt.Errorf("dou.http.serve %q: %w", listener.Addr().String(), serveErr)
			}
			return nil
		})
	}()
	go func() {
		defer state.workers.Done()
		select {
		case <-state.done:
			_ = serverState.server.Close()
		case <-serverState.done:
		}
	}()

	return NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(
		[]string{"address", "close"},
		[]NativeValue{
			{Kind: NativeString, String: listener.Addr().String()},
			nativeBuiltinValue("dou.http.server.close", NativeValue{Kind: NativeNumber, Number: float64(id)}),
		},
	)}, nil
}

func (f *nativeFrame) handleNativeHTTPRequest(
	server *nativeHTTPServer,
	handler NativeValue,
	writer http.ResponseWriter,
	request *http.Request,
) {
	select {
	case server.admit <- struct{}{}:
		defer func() { <-server.admit }()
	default:
		writer.Header().Set("Retry-After", "1")
		http.Error(writer, "server overloaded", http.StatusServiceUnavailable)
		return
	}

	var body []byte
	if request.Body != nil && request.Body != http.NoBody {
		limited := http.MaxBytesReader(writer, request.Body, server.maxBodyBytes)
		defer limited.Close()
		var err error
		body, err = io.ReadAll(limited)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(writer, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(writer, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	incoming := nativeHTTPIncomingRequest{
		method:  request.Method,
		url:     request.URL.String(),
		host:    request.Host,
		headers: request.Header.Clone(),
		body:    body,
	}
	result := make(chan nativeHTTPOutgoingResponse, 1)

	requestContext := request.Context()
	var cancel context.CancelFunc
	if server.requestTimeout > 0 {
		requestContext, cancel = context.WithTimeout(requestContext, server.requestTimeout)
		defer cancel()
	}

	host := f.runtime.host
	state := host.state
	if !state.post(host, func() (taskErr error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				nativeHTTPDeliver(result, nativeHTTPInternalServerError())
				taskErr = nil
			}
		}()
		select {
		case <-requestContext.Done():
			return nil
		default:
		}

		requestValue := nativeHTTPServerRequestValue(incoming)
		value, callErr := f.call(handler, []NativeValue{requestValue})
		if callErr != nil {
			nativeHTTPDeliver(result, nativeHTTPInternalServerError())
			return nil
		}

		if value.Kind != NativePromiseValue || value.Promise == nil {
			nativeHTTPDeliver(result, nativeHTTPResponseFromHandlerValue(value))
			return nil
		}

		promise := value.Promise
		if promise.state == nativePromiseFulfilled {
			promise.handled = true
			nativeHTTPDeliver(result, nativeHTTPResponseFromHandlerValue(promise.result))
			return nil
		}
		if promise.state == nativePromiseRejected {
			promise.handled = true
			nativeHTTPDeliver(result, nativeHTTPInternalServerError())
			return nil
		}

		f.runtime.observePromise(
			promise,
			func(responseValue NativeValue) error {
				nativeHTTPDeliver(result, nativeHTTPResponseFromHandlerValue(responseValue))
				return nil
			},
			func(reason NativeValue) error {
				nativeHTTPDeliver(result, nativeHTTPInternalServerError())
				return nil
			},
		)
		return nil
	}) {
		http.Error(writer, "runtime unavailable", http.StatusServiceUnavailable)
		return
	}

	select {
	case response := <-result:
		writeNativeHTTPResponse(writer, response)
	case <-requestContext.Done():
		if errors.Is(requestContext.Err(), context.DeadlineExceeded) {
			http.Error(writer, "request timeout", http.StatusGatewayTimeout)
		}
	case <-state.done:
		http.Error(writer, "runtime unavailable", http.StatusServiceUnavailable)
	case <-server.done:
		http.Error(writer, "server closed", http.StatusServiceUnavailable)
	}
}

func nativeHTTPDeliver(result chan nativeHTTPOutgoingResponse, response nativeHTTPOutgoingResponse) {
	select {
	case result <- response:
	default:
	}
}

func nativeHTTPResponseFromHandlerValue(value NativeValue) nativeHTTPOutgoingResponse {
	response, err := nativeHTTPServerResponseSnapshot(value)
	if err != nil {
		return nativeHTTPInternalServerError()
	}
	return response
}

func (f *nativeFrame) nativeHTTPServerClose(builtin *nativeBuiltin) (NativeValue, error) {
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: server close without host runtime", f.path)
	}
	if builtin.receiver.Kind != NativeNumber {
		return NativeValue{}, nativeTypeError("dou.http server handle is invalid")
	}
	id := int(builtin.receiver.Number)
	server := f.runtime.host.httpServers[id]
	promise := f.runtime.newPromise()
	if server == nil {
		f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
		return nativePromiseValue(promise), nil
	}

	host := f.runtime.host
	state := host.state
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()
		ctx := context.Background()
		var cancel context.CancelFunc
		if server.shutdownTimeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, server.shutdownTimeout)
			defer cancel()
		}
		closeErr := server.server.Shutdown(ctx)
		if errors.Is(closeErr, context.DeadlineExceeded) {
			_ = server.server.Close()
			closeErr = nil
		}
		state.post(host, func() error {
			defer host.unref()
			if closeErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.http server close: %v", closeErr)))
				return nil
			}
			f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
			return nil
		})
	}()
	return nativePromiseValue(promise), nil
}

func nativeHTTPReadBounded(reader io.Reader, limit int64) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return data[:limit], true, nil
	}
	return data, false, nil
}

func nativeHTTPHeadersSnapshot(value NativeValue, api string) (http.Header, error) {
	if value.Kind != NativeObjectValue || value.Object == nil {
		return nil, nativeTypeError("%s: headers must be an object", api)
	}
	headers := make(http.Header, value.Object.len())
	var snapshotErr error
	value.Object.rangeValues(func(name string, headerValue NativeValue) bool {
		switch headerValue.Kind {
		case NativeString:
			headers.Add(name, headerValue.String)
		case NativeArrayValue:
			if headerValue.Array == nil {
				snapshotErr = nativeTypeError("%s: header %q must contain strings", api, name)
				return false
			}
			for _, item := range headerValue.Array.elements {
				if item.Kind != NativeString {
					snapshotErr = nativeTypeError("%s: header %q must contain strings", api, name)
					return false
				}
				headers.Add(name, item.String)
			}
		default:
			snapshotErr = nativeTypeError("%s: header %q must be a string or string[]", api, name)
			return false
		}
		return true
	})
	if snapshotErr != nil {
		return nil, snapshotErr
	}
	return headers, nil
}

func nativeHTTPHeadersValue(headers http.Header) NativeValue {
	object := make(map[string]NativeValue, len(headers))
	for name, values := range headers {
		elements := make([]NativeValue, len(values))
		for i, value := range values {
			elements[i] = NativeValue{Kind: NativeString, String: value}
		}
		object[name] = NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: elements}}
	}
	return nativeObjectValue(object)
}

func nativeHTTPResponseValue(status int, headers http.Header, body []byte) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(
		[]string{"status", "headers", "body"},
		[]NativeValue{
			{Kind: NativeNumber, Number: float64(status)},
			nativeHTTPHeadersValue(headers),
			nativeBytesValue(body),
		},
	)}
}

func nativeHTTPServerRequestValue(request nativeHTTPIncomingRequest) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(
		[]string{"method", "url", "host", "headers", "body"},
		[]NativeValue{
			{Kind: NativeString, String: request.method},
			{Kind: NativeString, String: request.url},
			{Kind: NativeString, String: request.host},
			nativeHTTPHeadersValue(request.headers),
			nativeBytesValue(request.body),
		},
	)}
}

func nativeHTTPServerResponseSnapshot(value NativeValue) (nativeHTTPOutgoingResponse, error) {
	if value.Kind != NativeObjectValue || value.Object == nil {
		return nativeHTTPOutgoingResponse{}, nativeTypeError("dou.http.serve: handler must return a response object")
	}
	response := nativeHTTPOutgoingResponse{status: http.StatusOK}
	if status, ok := value.Object.get("status"); ok && status.Kind != NativeUndefined {
		if status.Kind != NativeNumber || status.Number != float64(int(status.Number)) || status.Number < 100 || status.Number > 999 {
			return nativeHTTPOutgoingResponse{}, nativeTypeError("dou.http.serve: response status must be an integer from 100 to 999")
		}
		response.status = int(status.Number)
	}
	if headers, ok := value.Object.get("headers"); ok && headers.Kind != NativeUndefined {
		parsed, err := nativeHTTPHeadersSnapshot(headers, "dou.http.serve")
		if err != nil {
			return nativeHTTPOutgoingResponse{}, err
		}
		response.headers = parsed
	}
	if body, ok := value.Object.get("body"); ok && body.Kind != NativeUndefined {
		switch body.Kind {
		case NativeString:
			response.text = body.String
			response.textBody = true
		case NativeUint8ArrayValue:
			data, err := nativeBytesSnapshot(body, "dou.http.serve")
			if err != nil {
				return nativeHTTPOutgoingResponse{}, err
			}
			response.body = data
		default:
			return nativeHTTPOutgoingResponse{}, nativeTypeError("dou.http.serve: response body must be a string or Uint8Array")
		}
	}
	return response, nil
}

func nativeHTTPInternalServerError() nativeHTTPOutgoingResponse {
	return nativeHTTPOutgoingResponse{
		status:   http.StatusInternalServerError,
		text:     "internal server error",
		textBody: true,
	}
}

func writeNativeHTTPResponse(writer http.ResponseWriter, response nativeHTTPOutgoingResponse) {
	for name, values := range response.headers {
		for _, value := range values {
			writer.Header().Add(name, value)
		}
	}
	writer.WriteHeader(response.status)
	if response.textBody {
		_, _ = io.WriteString(writer, response.text)
		return
	}
	_, _ = writer.Write(response.body)
}

// policyHTTPClient returns the run's outgoing client, built on first use.
// Only the VM goroutine calls it; the client itself is safe for concurrent use.
func (h *nativeHostRuntime) policyHTTPClient() *http.Client {
	if h.httpClient == nil {
		h.httpClient = newPolicyHTTPClient(h.permissions)
	}
	return h.httpClient
}
