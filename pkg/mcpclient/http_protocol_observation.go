package mcpclient

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/openai/tunnel-client/pkg/healthstate"
	"github.com/openai/tunnel-client/pkg/runtimeconfig"
)

// ObserveHTTPStreamableForwardingTransport adds passive protocol observation to
// the main Streamable HTTP forwarding path. It deliberately does not serialize
// Connect, Write, or Read: each logical HTTP command keeps its own connection.
func ObserveHTTPStreamableForwardingTransport(
	transport ForwardingTransport,
	observation *ProtocolObservation,
) ForwardingTransport {
	if transport == nil || observation == nil {
		return transport
	}
	generation := observation.beginHTTPStream()
	return &observedHTTPForwardingTransport{
		base: transport, observation: observation, generation: generation,
	}
}

type observedHTTPForwardingTransport struct {
	base        ForwardingTransport
	observation *ProtocolObservation
	generation  string
}

func (t *observedHTTPForwardingTransport) Connect(ctx context.Context) (ForwardingConnection, error) {
	conn, err := t.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, errors.New("mcpclient: HTTP forwarding transport returned a nil connection")
	}
	return &observedHTTPForwardingConnection{
		base: conn, observation: t.observation, generation: t.generation,
		writeDone: make(chan struct{}),
	}, nil
}

func (t *observedHTTPForwardingTransport) TerminateSession(
	ctx context.Context,
	headers http.Header,
) (int, http.Header, error) {
	terminator, ok := t.base.(SessionTerminatingTransport)
	if !ok {
		return 0, nil, errors.New("mcpclient: HTTP transport does not support session termination")
	}
	status, responseHeaders, err := terminator.TerminateSession(ctx, headers)
	t.observation.observeHTTPSessionTermination(t.generation, status, err)
	return status, responseHeaders, err
}

type observedHTTPForwardingConnection struct {
	base        ForwardingConnection
	observation *ProtocolObservation
	generation  string

	mu        sync.Mutex
	writeDone chan struct{}
	token     protocolObservationToken
	requestID jsonrpc.ID
	writeOK   bool
	writeOnce sync.Once
}

func (c *observedHTTPForwardingConnection) Write(
	ctx context.Context,
	headers http.Header,
	message jsonrpc.Message,
) (ForwardingWriteResult, error) {
	result, err := c.base.Write(ctx, headers, message)
	request, ok := message.(*jsonrpc.Request)
	accepted := err == nil && result.PreservedError == nil &&
		(result.StatusCode == 0 || result.StatusCode >= http.StatusOK && result.StatusCode < http.StatusMultipleChoices)
	c.mu.Lock()
	if ok && request != nil && request.ID.IsValid() && accepted {
		c.requestID = request.ID
		c.token = c.observation.requestWritten(c.generation, request, "")
		c.writeOK = true
	}
	c.mu.Unlock()
	c.writeOnce.Do(func() {
		if c.writeDone != nil {
			close(c.writeDone)
		}
	})
	return result, err
}

func (c *observedHTTPForwardingConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.base.Read(ctx)
	if err != nil || msg == nil {
		return msg, err
	}
	if c.writeDone != nil {
		select {
		case <-c.writeDone:
		case <-ctx.Done():
			return msg, nil
		}
	}
	response, ok := msg.(*jsonrpc.Response)
	if !ok || response == nil {
		return msg, nil
	}
	c.mu.Lock()
	token, requestID, writeOK := c.token, c.requestID, c.writeOK
	c.mu.Unlock()
	if writeOK && response.ID.IsValid() && response.ID == requestID {
		c.observation.response(token, response)
	}
	return msg, nil
}

func (c *observedHTTPForwardingConnection) Close() error {
	return c.base.Close()
}

var _ ForwardingTransport = (*observedHTTPForwardingTransport)(nil)
var _ ForwardingConnection = (*observedHTTPForwardingConnection)(nil)
var _ SessionTerminatingTransport = (*observedHTTPForwardingTransport)(nil)

// beginHTTPStream creates one runtime-scoped observation generation. Unlike
// stdio, HTTP Connect calls are independent and concurrent, so they must never
// replace the generation or close one another's observation state.
func (o *ProtocolObservation) beginHTTPStream() string {
	if o == nil {
		return ""
	}
	generation := o.beginChild()
	o.mu.Lock()
	o.details.Transport = string(runtimeconfig.MCPTransportHTTPStreamable)
	o.details.Evidence = "same_runtime"
	o.mu.Unlock()
	o.childStarted(generation)
	return generation
}

func (o *ProtocolObservation) observeHTTPSessionTermination(generation string, status int, err error) {
	if o == nil || generation == "" {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if generation != o.details.ChildGeneration || o.details.Transport != string(runtimeconfig.MCPTransportHTTPStreamable) {
		return
	}
	if err != nil || (status != 0 && (status < http.StatusOK || status >= http.StatusMultipleChoices)) {
		o.state = "failed"
		o.reason = "session_termination_failed"
		o.observedAt = o.timestampLocked()
		return
	}
	o.details.Initialize = healthstate.MCPInitialize{}
	o.details.ServerDiscover = nil
	o.resetCatalogLocked()
	o.state = "closed"
	o.reason = "session_terminated"
	o.observedAt = o.timestampLocked()
}
