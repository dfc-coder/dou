package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
)

type nativeHTTPServer struct {
	id       int
	server   *http.Server
	listener net.Listener
	done     chan struct{}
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

func nativeHTTPHostValue() NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"request": nativeBuiltinValue("dou.http.request", NativeValue{}),
		"serve":   nativeBuiltinValue("dou.http.serve", NativeValue{}),
	}}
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

func (f *nativeFrame) nativeHTTPRequest(args []NativeValue) (NativeValue, error) {
	url, err := nativeHostStringArg(args, 0, "dou.http.request", "url")
	if err != nil {
		return NativeValue{}, err
	}
	method, headers, body, err := nativeHTTPRequestOptions(args)
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.http.request without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		var bodyReader io.Reader
		if body != nil {
			bodyReader = bytes.NewReader(body)
		}
		req, requestErr := http.NewRequestWithContext(state.ctx, method, url, bodyReader)
		if requestErr == nil && headers != nil {
			// headers is already an invocation-time snapshot owned by this worker.
			req.Header = headers
		}

		var response *http.Response
		if requestErr == nil {
			response, requestErr = http.DefaultClient.Do(req)
		}

		var responseBody []byte
		var responseHeaders http.Header
		status := 0
		if requestErr == nil {
			defer response.Body.Close()
			responseBody, requestErr = io.ReadAll(response.Body)
			if requestErr == nil {
				status = response.StatusCode
				// The worker transfers ownership of this immutable header map to
				// the runtime task after the response has finished reading.
				responseHeaders = response.Header
			}
		}

		state.post(host, func() error {
			defer host.unref()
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

func nativeHTTPRequestOptions(args []NativeValue) (string, http.Header, []byte, error) {
	method := http.MethodGet
	var headers http.Header
	var body []byte

	if len(args) < 2 || args[1].Kind == NativeUndefined {
		return method, nil, nil, nil
	}
	options := args[1]
	if options.Kind != NativeObjectValue || options.Object == nil {
		return "", nil, nil, nativeTypeError("dou.http.request: options must be an object")
	}

	if value, ok := options.Object["method"]; ok && value.Kind != NativeUndefined {
		if value.Kind != NativeString {
			return "", nil, nil, nativeTypeError("dou.http.request: method must be a string")
		}
		method = value.String
	}
	if value, ok := options.Object["headers"]; ok && value.Kind != NativeUndefined {
		parsed, err := nativeHTTPHeadersSnapshot(value, "dou.http.request")
		if err != nil {
			return "", nil, nil, err
		}
		headers = parsed
	}
	if value, ok := options.Object["body"]; ok && value.Kind != NativeUndefined {
		switch value.Kind {
		case NativeString:
			body = []byte(value.String)
		case NativeUint8ArrayValue:
			var err error
			body, err = nativeBytesSnapshot(value, "dou.http.request")
			if err != nil {
				return "", nil, nil, err
			}
		default:
			return "", nil, nil, nativeTypeError("dou.http.request: body must be a string or Uint8Array")
		}
	}
	return method, headers, body, nil
}

func (f *nativeFrame) nativeHTTPServe(args []NativeValue) (NativeValue, error) {
	address, err := nativeHostStringArg(args, 0, "dou.http.serve", "address")
	if err != nil {
		return NativeValue{}, err
	}
	if len(args) < 2 || !nativeCallable(args[1]) {
		return NativeValue{}, nativeTypeError("dou.http.serve: handler must be callable")
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.http.serve without host runtime", f.path)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return NativeValue{}, nativeHostError(fmt.Sprintf("dou.http.serve %q: %v", address, err))
	}

	host := f.runtime.host
	state := host.state
	host.nextHTTPServerID++
	id := host.nextHTTPServerID
	serverState := &nativeHTTPServer{id: id, listener: listener, done: make(chan struct{})}
	handler := args[1]
	serverState.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		f.handleNativeHTTPRequest(serverState, handler, w, request)
	})}
	host.httpServers[id] = serverState
	host.ref()

	state.workers.Add(2)
	go func() {
		defer state.workers.Done()
		serveErr := serverState.server.Serve(listener)
		close(serverState.done)
		state.post(host, func() error {
			delete(host.httpServers, id)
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

	return NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"address": {Kind: NativeString, String: listener.Addr().String()},
		"close":   nativeBuiltinValue("dou.http.server.close", NativeValue{Kind: NativeNumber, Number: float64(id)}),
	}}, nil
}

func (f *nativeFrame) handleNativeHTTPRequest(
	server *nativeHTTPServer,
	handler NativeValue,
	writer http.ResponseWriter,
	request *http.Request,
) {
	var body []byte
	var err error
	if request.Body != nil && request.Body != http.NoBody {
		body, err = io.ReadAll(request.Body)
		if err != nil {
			http.Error(writer, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	incoming := nativeHTTPIncomingRequest{
		method: request.Method,
		url:    request.URL.String(),
		host:   request.Host,
		// ServeHTTP does not touch the request again until this handler
		// returns, so the runtime owner can borrow the immutable header map
		// while the HTTP goroutine waits for the response.
		headers: request.Header,
		body:    body,
	}
	result := make(chan nativeHTTPOutgoingResponse, 1)

	host := f.runtime.host
	state := host.state
	if !state.post(host, func() error {
		requestValue := nativeHTTPServerRequestValue(incoming)
		value, callErr := f.call(handler, []NativeValue{requestValue})
		if callErr != nil {
			result <- nativeHTTPInternalServerError()
			return nil
		}

		// Fast path: synchronous handlers do not need an artificial Promise,
		// Promise reaction, or microtask just to hand a response back to Go.
		if value.Kind != NativePromiseValue || value.Promise == nil {
			result <- nativeHTTPResponseFromHandlerValue(value)
			return nil
		}

		promise := value.Promise
		// An async function that completed without suspension already has a
		// settled Promise. Treat the HTTP host as an internal observer and avoid
		// scheduling an otherwise redundant reaction microtask.
		if promise.state == nativePromiseFulfilled {
			promise.handled = true
			result <- nativeHTTPResponseFromHandlerValue(promise.result)
			return nil
		}
		if promise.state == nativePromiseRejected {
			promise.handled = true
			result <- nativeHTTPInternalServerError()
			return nil
		}

		f.runtime.observePromise(
			promise,
			func(responseValue NativeValue) error {
				result <- nativeHTTPResponseFromHandlerValue(responseValue)
				return nil
			},
			func(reason NativeValue) error {
				result <- nativeHTTPInternalServerError()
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
	case <-state.done:
		http.Error(writer, "runtime unavailable", http.StatusServiceUnavailable)
	case <-server.done:
		http.Error(writer, "server closed", http.StatusServiceUnavailable)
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
		closeErr := server.server.Shutdown(context.Background())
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

func nativeHTTPHeadersSnapshot(value NativeValue, api string) (http.Header, error) {
	if value.Kind != NativeObjectValue || value.Object == nil {
		return nil, nativeTypeError("%s: headers must be an object", api)
	}
	headers := make(http.Header, len(value.Object))
	for name, headerValue := range value.Object {
		switch headerValue.Kind {
		case NativeString:
			headers.Add(name, headerValue.String)
		case NativeArrayValue:
			if headerValue.Array == nil {
				return nil, nativeTypeError("%s: header %q must contain strings", api, name)
			}
			for _, item := range headerValue.Array.elements {
				if item.Kind != NativeString {
					return nil, nativeTypeError("%s: header %q must contain strings", api, name)
				}
				headers.Add(name, item.String)
			}
		default:
			return nil, nativeTypeError("%s: header %q must be a string or string[]", api, name)
		}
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
	return NativeValue{Kind: NativeObjectValue, Object: object}
}

func nativeHTTPResponseValue(status int, headers http.Header, body []byte) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"status":  {Kind: NativeNumber, Number: float64(status)},
		"headers": nativeHTTPHeadersValue(headers),
		"body":    nativeBytesValue(body),
	}}
}

func nativeHTTPServerRequestValue(request nativeHTTPIncomingRequest) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"method":  {Kind: NativeString, String: request.method},
		"url":     {Kind: NativeString, String: request.url},
		"host":    {Kind: NativeString, String: request.host},
		"headers": nativeHTTPHeadersValue(request.headers),
		"body":    nativeBytesValue(request.body),
	}}
}

func nativeHTTPServerResponseSnapshot(value NativeValue) (nativeHTTPOutgoingResponse, error) {
	if value.Kind != NativeObjectValue || value.Object == nil {
		return nativeHTTPOutgoingResponse{}, nativeTypeError("dou.http.serve: handler must return a response object")
	}
	response := nativeHTTPOutgoingResponse{status: http.StatusOK}
	if status, ok := value.Object["status"]; ok && status.Kind != NativeUndefined {
		if status.Kind != NativeNumber || status.Number != float64(int(status.Number)) || status.Number < 100 || status.Number > 999 {
			return nativeHTTPOutgoingResponse{}, nativeTypeError("dou.http.serve: response status must be an integer from 100 to 999")
		}
		response.status = int(status.Number)
	}
	if headers, ok := value.Object["headers"]; ok && headers.Kind != NativeUndefined {
		parsed, err := nativeHTTPHeadersSnapshot(headers, "dou.http.serve")
		if err != nil {
			return nativeHTTPOutgoingResponse{}, err
		}
		response.headers = parsed
	}
	if body, ok := value.Object["body"]; ok && body.Kind != NativeUndefined {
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
