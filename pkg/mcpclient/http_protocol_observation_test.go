package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/openai/tunnel-client/pkg/healthstate"
	"github.com/openai/tunnel-client/pkg/mcpclient/internal"
	"github.com/openai/tunnel-client/pkg/runtimeconfig"
)

type httpObservationTestTransport struct {
	mu       sync.Mutex
	conns    []*httpObservationTestConnection
	connects int
	status   int
	termErr  error
}

func (t *httpObservationTestTransport) Connect(context.Context) (ForwardingConnection, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	index := t.connects
	t.connects++
	if index >= len(t.conns) {
		return nil, nil
	}
	return t.conns[index], nil
}

func (t *httpObservationTestTransport) TerminateSession(context.Context, http.Header) (int, http.Header, error) {
	return t.status, make(http.Header), t.termErr
}

type httpObservationTestConnection struct {
	mu              sync.Mutex
	response        jsonrpc.Message
	written         jsonrpc.Message
	responseHeaders http.Header
}

func (c *httpObservationTestConnection) Write(_ context.Context, _ http.Header, msg jsonrpc.Message) (ForwardingWriteResult, error) {
	c.mu.Lock()
	c.written = msg
	c.mu.Unlock()
	return ForwardingWriteResult{StatusCode: http.StatusOK, ResponseHeaders: c.responseHeaders}, nil
}

func (c *httpObservationTestConnection) Read(context.Context) (jsonrpc.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.response, nil
}

func (c *httpObservationTestConnection) Close() error { return nil }

func newHTTPObservationFixture(t *testing.T, base *httpObservationTestTransport) (*ProtocolObservation, ForwardingTransport) {
	t.Helper()
	observation := NewProtocolObservation(&runtimeconfig.MCPConfig{TransportKind: runtimeconfig.MCPTransportHTTPStreamable}, nil)
	transport := ObserveHTTPStreamableForwardingTransport(base, observation)
	return observation, transport
}

func TestHTTPProtocolObservationInitialize(t *testing.T) {
	t.Parallel()

	id, err := jsonrpc.MakeID("http-initialize")
	require.NoError(t, err)
	conn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: id, Result: []byte(observedInitializeFixture),
	}}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{conn}}
	observation, transport := newHTTPObservationFixture(t, base)

	forwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), nil, &jsonrpc.Request{ID: id, Method: "initialize"})
	require.NoError(t, err)
	message, err := forwardingConn.Read(context.Background())
	require.NoError(t, err)
	require.NotNil(t, message)

	snapshot := observation.Snapshot(time.Now())
	require.Equal(t, healthstate.StatusOK, snapshot.Status)
	details := snapshot.Details.(healthstate.MCPDetails)
	require.True(t, details.Initialize.OK)
	require.Equal(t, "receipt-fixture", details.Initialize.ServerName)
	require.Equal(t, "same_runtime", details.Evidence)
}

func TestHTTPProtocolObservationIgnoresMismatchedResponseID(t *testing.T) {
	t.Parallel()

	requestID, err := jsonrpc.MakeID("request")
	require.NoError(t, err)
	responseID, err := jsonrpc.MakeID("different")
	require.NoError(t, err)
	conn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: responseID, Result: []byte(observedInitializeFixture),
	}}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{conn}}
	observation, transport := newHTTPObservationFixture(t, base)

	forwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), nil, &jsonrpc.Request{ID: requestID, Method: "initialize"})
	require.NoError(t, err)
	_, err = forwardingConn.Read(context.Background())
	require.NoError(t, err)
	require.False(t, observationDetails(observation).Initialize.OK)
}

func TestHTTPProtocolObservationDoesNotSerializeConnections(t *testing.T) {
	t.Parallel()

	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{
		{}, {},
	}}
	_, transport := newHTTPObservationFixture(t, base)
	first, err := transport.Connect(context.Background())
	require.NoError(t, err)
	second, err := transport.Connect(context.Background())
	require.NoError(t, err)
	require.NotNil(t, first)
	require.NotNil(t, second)
	require.Equal(t, 2, base.connects, "HTTP logical connections must not share a serialization slot")
}

func TestHTTPProtocolObservationSessionTermination(t *testing.T) {
	t.Parallel()

	base := &httpObservationTestTransport{status: http.StatusNoContent}
	observation, transport := newHTTPObservationFixture(t, base)
	generation := observation.generation()
	observationInitialize(t, observation, generation)

	terminator, ok := transport.(SessionTerminatingTransport)
	require.True(t, ok)
	status, _, err := terminator.TerminateSession(context.Background(), make(http.Header))
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, status)
	require.Equal(t, "closed", observation.Snapshot(time.Now()).State)
	require.False(t, observationDetails(observation).Initialize.OK)
}

func TestHTTPProtocolObservationSessionTerminationFailure(t *testing.T) {
	t.Parallel()

	base := &httpObservationTestTransport{status: http.StatusBadGateway}
	observation, transport := newHTTPObservationFixture(t, base)
	terminator, ok := transport.(SessionTerminatingTransport)
	require.True(t, ok)
	_, _, err := terminator.TerminateSession(context.Background(), make(http.Header))
	require.NoError(t, err)
	snapshot := observation.Snapshot(time.Now())
	require.Equal(t, healthstate.StatusDegraded, snapshot.Status)
	require.Equal(t, "session_termination_failed", snapshot.ReasonCode)
}

func TestHTTPProtocolObservationToolsListAcrossLogicalConnections(t *testing.T) {
	t.Parallel()

	initializeID, err := jsonrpc.MakeID("initialize")
	require.NoError(t, err)
	toolsID, err := jsonrpc.MakeID("tools-list")
	require.NoError(t, err)
	initializeConn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: initializeID, Result: []byte(observedInitializeFixture),
	}}
	toolsConn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: toolsID, Result: []byte(`{"tools":[{"name":"echo","description":"private"}]}`),
	}}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{initializeConn, toolsConn}}
	observation, transport := newHTTPObservationFixture(t, base)

	first, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = first.Write(context.Background(), nil, &jsonrpc.Request{ID: initializeID, Method: "initialize"})
	require.NoError(t, err)
	_, err = first.Read(context.Background())
	require.NoError(t, err)

	second, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = second.Write(context.Background(), nil, &jsonrpc.Request{ID: toolsID, Method: "tools/list"})
	require.NoError(t, err)
	_, err = second.Read(context.Background())
	require.NoError(t, err)

	details := observationDetails(observation)
	require.True(t, details.Initialize.OK)
	require.True(t, details.ToolsList.OK)
	require.True(t, details.ToolsList.Complete)
	require.Equal(t, []string{"echo"}, details.ToolsList.ToolNames)
}

func TestHTTPProtocolObservationTracksSessionContinuityWithoutExposingID(t *testing.T) {
	t.Parallel()

	initializeID, err := jsonrpc.MakeID("initialize-session")
	require.NoError(t, err)
	toolsID, err := jsonrpc.MakeID("tools-session")
	require.NoError(t, err)
	initializeConn := &httpObservationTestConnection{
		response:        &jsonrpc.Response{ID: initializeID, Result: []byte(observedInitializeFixture)},
		responseHeaders: http.Header{HeaderSessionID: []string{"session-secret-value"}},
	}
	toolsConn := &httpObservationTestConnection{
		response: &jsonrpc.Response{ID: toolsID, Result: []byte(`{"tools":[{"name":"echo"}]}`)},
	}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{initializeConn, toolsConn}}
	observation, transport := newHTTPObservationFixture(t, base)

	first, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = first.Write(context.Background(), nil, &jsonrpc.Request{ID: initializeID, Method: "initialize"})
	require.NoError(t, err)
	_, err = first.Read(context.Background())
	require.NoError(t, err)

	second, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = second.Write(context.Background(), http.Header{HeaderSessionID: []string{"session-secret-value"}}, &jsonrpc.Request{ID: toolsID, Method: "tools/list"})
	require.NoError(t, err)
	_, err = second.Read(context.Background())
	require.NoError(t, err)

	details := observationDetails(observation)
	require.NotNil(t, details.HTTPSession)
	require.Equal(t, "continued", details.HTTPSession.State)
	encoded, err := json.Marshal(details)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "session-secret-value")
}

func TestHTTPProtocolObservationRejectsMismatchedSessionHeaders(t *testing.T) {
	t.Parallel()

	initializeID, err := jsonrpc.MakeID("initialize-session-mismatch")
	require.NoError(t, err)
	conn := &httpObservationTestConnection{
		response:        &jsonrpc.Response{ID: initializeID, Result: []byte(observedInitializeFixture)},
		responseHeaders: http.Header{HeaderSessionID: []string{"response-session"}},
	}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{conn}}
	observation, transport := newHTTPObservationFixture(t, base)

	forwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), http.Header{HeaderSessionID: []string{"request-session"}}, &jsonrpc.Request{ID: initializeID, Method: "initialize"})
	require.NoError(t, err)
	_, err = forwardingConn.Read(context.Background())
	require.NoError(t, err)
	require.False(t, observationDetails(observation).Initialize.OK)
	require.Equal(t, "mismatch", observationDetails(observation).HTTPSession.State)
}

type httpObservationMuxConnection struct {
	responses chan jsonrpc.Message
}

func (c *httpObservationMuxConnection) Write(context.Context, http.Header, jsonrpc.Message) (ForwardingWriteResult, error) {
	return ForwardingWriteResult{StatusCode: http.StatusOK}, nil
}

func (c *httpObservationMuxConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	select {
	case response := <-c.responses:
		return response, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *httpObservationMuxConnection) Close() error { return nil }

type httpObservationMuxTransport struct {
	conn ForwardingConnection
}

func (t *httpObservationMuxTransport) Connect(context.Context) (ForwardingConnection, error) {
	return t.conn, nil
}

func TestHTTPProtocolObservationUsesRequestProtocolVersionMetadata(t *testing.T) {
	t.Parallel()

	id, err := jsonrpc.MakeID("http-server-discover")
	require.NoError(t, err)
	request := &jsonrpc.Request{
		ID: id, Method: "server/discover",
		Params: json.RawMessage(`{"_meta":{"protocolVersion":"2025-11-25"}}`),
	}
	toolsID, err := jsonrpc.MakeID("http-tools-list-after-discover")
	require.NoError(t, err)
	discoverConn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: id, Result: json.RawMessage(observedServerDiscoverFixture),
	}}
	toolsConn := &httpObservationTestConnection{response: &jsonrpc.Response{
		ID: toolsID, Result: json.RawMessage(`{"tools":[{"name":"modern-echo"}]}`),
	}}
	base := &httpObservationTestTransport{conns: []*httpObservationTestConnection{discoverConn, toolsConn}}
	observation, transport := newHTTPObservationFixture(t, base)

	forwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), nil, request)
	require.NoError(t, err)
	_, err = forwardingConn.Read(context.Background())
	require.NoError(t, err)

	details := observationDetails(observation)
	require.NotNil(t, details.ServerDiscover)
	require.True(t, details.ServerDiscover.OK)
	require.Equal(t, "server_discovered", observation.Snapshot(time.Now()).State)

	toolsRequest := &jsonrpc.Request{
		ID: toolsID, Method: "tools/list",
		Params: json.RawMessage(`{"_meta":{"protocolVersion":"2025-11-25"}}`),
	}
	toolsForwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = toolsForwardingConn.Write(context.Background(), nil, toolsRequest)
	require.NoError(t, err)
	_, err = toolsForwardingConn.Read(context.Background())
	require.NoError(t, err)

	details = observationDetails(observation)
	require.True(t, details.ToolsList.OK)
	require.True(t, details.ToolsList.Complete)
	require.Equal(t, []string{"modern-echo"}, details.ToolsList.ToolNames)
	require.Equal(t, "discovered", observation.Snapshot(time.Now()).State)
}

func TestHTTPProtocolObservationCorrelatesInterleavedResponsesByRequestID(t *testing.T) {
	t.Parallel()

	initializeID, err := jsonrpc.MakeID("initialize-before-tools-call")
	require.NoError(t, err)
	callID, err := jsonrpc.MakeID("tools-call")
	require.NoError(t, err)
	conn := &httpObservationMuxConnection{responses: make(chan jsonrpc.Message, 2)}
	conn.responses <- &jsonrpc.Response{ID: initializeID, Result: json.RawMessage(observedInitializeFixture)}
	conn.responses <- &jsonrpc.Response{ID: callID, Result: json.RawMessage(`{"content":[]}`)}
	base := &httpObservationMuxTransport{conn: conn}
	observation := NewProtocolObservation(&runtimeconfig.MCPConfig{TransportKind: runtimeconfig.MCPTransportHTTPStreamable}, nil)
	transport := ObserveHTTPStreamableForwardingTransport(base, observation)

	forwardingConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), nil, &jsonrpc.Request{ID: initializeID, Method: "initialize"})
	require.NoError(t, err)
	_, err = forwardingConn.Write(context.Background(), nil, &jsonrpc.Request{ID: callID, Method: "tools/call"})
	require.NoError(t, err)

	first, err := forwardingConn.Read(context.Background())
	require.NoError(t, err)
	require.Equal(t, initializeID, first.(*jsonrpc.Response).ID)
	require.True(t, observationDetails(observation).Initialize.OK, "the initialize response must retain its own observation token")
	second, err := forwardingConn.Read(context.Background())
	require.NoError(t, err)
	require.Equal(t, callID, second.(*jsonrpc.Response).ID)
}

func TestHTTPProtocolObservationRealStreamableHTTP(t *testing.T) {
	t.Parallel()

	server := mcp.NewServer(&mcp.Implementation{Name: "observation-http-test", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "echo", Description: "test tool"}, func(context.Context, *mcp.CallToolRequest, any) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{}, nil, nil
	})
	httpServer := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil))
	t.Cleanup(httpServer.Close)

	endpoint := mustParseURL(t, httpServer.URL)
	httpClient := &http.Client{Transport: internal.NewForwardingRoundTripper(httpServer.Client().Transport, endpoint)}
	sdkTransport := &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}
	observation := NewProtocolObservation(&runtimeconfig.MCPConfig{TransportKind: runtimeconfig.MCPTransportHTTPStreamable}, nil)
	transport := ObserveHTTPStreamableForwardingTransport(NewForwardingTransport(sdkTransport), observation)

	initializeID, err := jsonrpc.MakeID("real-http-initialize")
	require.NoError(t, err)
	initializeParams := json.RawMessage(`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"observation-test","version":"1"}}`)
	initializeConn, err := transport.Connect(context.Background())
	require.NoError(t, err)
	initializeWrite, err := initializeConn.Write(context.Background(), nil, &jsonrpc.Request{
		ID: initializeID, Method: "initialize", Params: initializeParams,
	})
	require.NoError(t, err)
	initializeResponse, err := initializeConn.Read(context.Background())
	require.NoError(t, err)
	require.IsType(t, (*jsonrpc.Response)(nil), initializeResponse)
	sessionID := initializeWrite.ResponseHeaders.Get(HeaderSessionID)
	require.NotEmpty(t, sessionID, "stateful Streamable HTTP initialize must return a session ID")

	toolsID, err := jsonrpc.MakeID("real-http-tools-list")
	require.NoError(t, err)
	_, err = initializeConn.Write(context.Background(), http.Header{HeaderSessionID: []string{sessionID}}, &jsonrpc.Request{
		ID: toolsID, Method: "tools/list", Params: json.RawMessage(`{}`),
	})
	require.NoError(t, err)
	toolsResponse, err := initializeConn.Read(context.Background())
	require.NoError(t, err)
	require.IsType(t, (*jsonrpc.Response)(nil), toolsResponse)
	require.NoError(t, initializeConn.Close())

	snapshot := observation.Snapshot(time.Now())
	require.Equal(t, healthstate.StatusOK, snapshot.Status)
	details := snapshot.Details.(healthstate.MCPDetails)
	require.True(t, details.Initialize.OK, "initialize observation must be captured from the real HTTP response")
	require.True(t, details.ToolsList.OK, "tools/list observation must be captured from the real HTTP response")
	require.True(t, details.ToolsList.Complete)
	require.Equal(t, []string{"echo"}, details.ToolsList.ToolNames)
	require.NotNil(t, details.HTTPSession)
	require.Equal(t, "continued", details.HTTPSession.State)
}
