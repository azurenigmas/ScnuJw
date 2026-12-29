package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestServer() *Server {
	s := NewServer(ServerInfo{Name: "test-mcp", Version: "1.0.0"}, nil)
	s.RegisterTool(ToolDef{
		Name:        "echo",
		Title:       "Echo",
		Description: "Echo input text",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
	}, func(_ context.Context, args json.RawMessage) (CallToolResult, error) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return CallToolResult{}, err
		}
		return TextResult("echo:" + in.Text), nil
	})
	s.RegisterTool(ToolDef{
		Name: "fail",
	}, func(_ context.Context, _ json.RawMessage) (CallToolResult, error) {
		return CallToolResult{}, errors.New("boom")
	})
	return s
}

func TestHandleMessageProtocol(t *testing.T) {
	ctx := context.Background()
	s := newTestServer()

	// 1. Initialize handshake & version negotiation.
	resp, isNotif := s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"cli","version":"0.1"}}}`))
	if isNotif {
		t.Fatal("initialize should not be a notification")
	}
	var initResp struct {
		Result InitializeResult `json:"result"`
		Error  *RPCError        `json:"error"`
	}
	if err := json.Unmarshal(resp, &initResp); err != nil {
		t.Fatalf("decode init: %v", err)
	}
	if initResp.Error != nil || initResp.Result.ProtocolVersion != "2024-11-05" || initResp.Result.ServerInfo.Name != "test-mcp" {
		t.Fatalf("unexpected init response: %s", string(resp))
	}
	if initResp.Result.Capabilities.Tools == nil || initResp.Result.Capabilities.Tools.ListChanged {
		t.Fatalf("unexpected capabilities: %+v", initResp.Result.Capabilities)
	}
	if initResp.Result.Capabilities.Prompts != nil {
		t.Fatalf("expected prompts capability nil when no provider is set, got %+v", initResp.Result.Capabilities.Prompts)
	}

	// Unknown version falls back to default.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`))
	_ = json.Unmarshal(resp, &initResp)
	if initResp.Result.ProtocolVersion != DefaultProtocolVersion {
		t.Fatalf("expected fallback %s, got %s", DefaultProtocolVersion, initResp.Result.ProtocolVersion)
	}

	// 2. Notification returns no frame.
	if resp, isNotif := s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); !isNotif || resp != nil {
		t.Fatalf("expected notification ignored, got notif=%v resp=%s", isNotif, resp)
	}

	// 3. Ping.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"ping"}`))
	if !strings.Contains(string(resp), `"result":{}`) {
		t.Fatalf("unexpected ping response: %s", resp)
	}

	// 4. tools/list.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`))
	var listResp struct {
		Result ListToolsResult `json:"result"`
	}
	if err := json.Unmarshal(resp, &listResp); err != nil || len(listResp.Result.Tools) != 2 {
		t.Fatalf("unexpected tools/list: %s", resp)
	}

	// 5. tools/call success.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hello"}}}`))
	var callResp struct {
		Result CallToolResult `json:"result"`
	}
	if err := json.Unmarshal(resp, &callResp); err != nil || callResp.Result.IsError || callResp.Result.Content[0].Text != "echo:hello" {
		t.Fatalf("unexpected echo call: %s", resp)
	}

	// 6. tools/call returning Go error -> MCP isError=true result.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"fail"}}`))
	if err := json.Unmarshal(resp, &callResp); err != nil || !callResp.Result.IsError || callResp.Result.Content[0].Text != "boom" {
		t.Fatalf("unexpected fail call: %s", resp)
	}

	// 7. Unknown tool -> -32602.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"nope"}}`))
	var errResp Response
	_ = json.Unmarshal(resp, &errResp)
	if errResp.Error == nil || errResp.Error.Code != ErrInvalidParams {
		t.Fatalf("expected ErrInvalidParams, got %s", resp)
	}

	// 8. Parse error & unknown method.
	resp, _ = s.HandleMessage(ctx, []byte(`{not json`))
	_ = json.Unmarshal(resp, &errResp)
	if errResp.Error == nil || errResp.Error.Code != ErrParse {
		t.Fatalf("expected ErrParse, got %s", resp)
	}
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":8,"method":"unknown/op"}`))
	_ = json.Unmarshal(resp, &errResp)
	if errResp.Error == nil || errResp.Error.Code != ErrMethodNotFound {
		t.Fatalf("expected ErrMethodNotFound, got %s", resp)
	}
}

func TestServeStdio(t *testing.T) {
	s := newTestServer()
	largeText := strings.Repeat("a", 80*1024) // > 64KB bufio.Scanner limit
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		``,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"` + largeText + `"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	}, "\n") + "\n"

	var stdout bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.ServeStdio(ctx, strings.NewReader(input), &stdout); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 response frames (notification silent), got %d", len(lines))
	}
	for i, line := range lines {
		var r Response
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("line %d is not valid JSON-RPC: %v", i, err)
		}
		if r.JSONRPC != "2.0" {
			t.Fatalf("line %d wrong jsonrpc version: %s", i, r.JSONRPC)
		}
	}
	if !strings.Contains(lines[1], "echo:"+largeText[:100]) {
		t.Fatalf("large payload echo missing")
	}
}

func TestHTTPTransportSecurityAndAuth(t *testing.T) {
	s := newTestServer()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Reject non-loopback bind address.
	if _, err := s.StartHTTPServer(ctx, "0.0.0.0:0", "secret-token"); err == nil {
		t.Fatal("expected error for non-loopback address 0.0.0.0:0")
	}
	// Reject empty bearer token.
	if _, err := s.StartHTTPServer(ctx, "127.0.0.1:0", ""); err == nil {
		t.Fatal("expected error for empty bearer token")
	}

	srv := httptest.NewServer(s.NewHTTPHandler("secret-token"))
	defer srv.Close()

	// Missing auth -> 401.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// Cross-origin -> 403.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Header.Set("Origin", "https://evil.example.com")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}

	// Valid loopback Origin + Bearer token -> 200.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"ok"}}}`))
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "echo:ok") {
		t.Fatalf("expected 200 echo:ok, got %d: %s", resp.StatusCode, body)
	}

	// Notification -> 202 Accepted.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}

	// Wrong path -> 404.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/other", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestPromptsProtocol(t *testing.T) {
	ctx := context.Background()
	s := newTestServer()

	s.SetPromptProvider(func(_ context.Context) ([]PromptDef, error) {
		return []PromptDef{
			{
				Name:        "greet",
				Title:       "Greet",
				Description: "Generate a greeting",
				Arguments: []PromptArg{
					{Name: "target", Description: "Target name", Required: false},
				},
			},
		}, nil
	})
	s.SetPromptHandler(func(_ context.Context, name string, args map[string]string) (GetPromptResult, error) {
		if name != "greet" {
			return GetPromptResult{}, &RPCError{Code: ErrInvalidParams, Message: "unknown prompt: " + name}
		}
		target := args["target"]
		if target == "" {
			target = "world"
		}
		return GetPromptResult{
			Description: "Greeting prompt",
			Messages: []PromptMessage{
				{Role: "user", Content: ContentItem{Type: "text", Text: "hello " + target}},
			},
		}, nil
	})

	// 1. initialize advertises Capabilities.Prompts when provider is set.
	resp, isNotif := s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`))
	if isNotif {
		t.Fatal("initialize should not be a notification")
	}
	var initResp struct {
		Result InitializeResult `json:"result"`
		Error  *RPCError        `json:"error"`
	}
	if err := json.Unmarshal(resp, &initResp); err != nil || initResp.Error != nil {
		t.Fatalf("decode init: %v (%s)", err, resp)
	}
	if initResp.Result.Capabilities.Prompts == nil || initResp.Result.Capabilities.Prompts.ListChanged {
		t.Fatalf("expected prompts capability with listChanged=false, got %+v", initResp.Result.Capabilities.Prompts)
	}

	// 2. prompts/list returns registered prompts.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`))
	var listResp struct {
		Result ListPromptsResult `json:"result"`
		Error  *RPCError         `json:"error"`
	}
	if err := json.Unmarshal(resp, &listResp); err != nil || listResp.Error != nil {
		t.Fatalf("prompts/list failed: %v (%s)", err, resp)
	}
	if len(listResp.Result.Prompts) != 1 || listResp.Result.Prompts[0].Name != "greet" || len(listResp.Result.Prompts[0].Arguments) != 1 {
		t.Fatalf("unexpected prompts/list result: %+v", listResp.Result.Prompts)
	}

	// 3. prompts/get succeeds with arguments.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"greet","arguments":{"target":"scnu"}}}`))
	var getResp struct {
		Result GetPromptResult `json:"result"`
		Error  *RPCError       `json:"error"`
	}
	if err := json.Unmarshal(resp, &getResp); err != nil || getResp.Error != nil {
		t.Fatalf("prompts/get failed: %v (%s)", err, resp)
	}
	if len(getResp.Result.Messages) != 1 || getResp.Result.Messages[0].Role != "user" || getResp.Result.Messages[0].Content.Text != "hello scnu" {
		t.Fatalf("unexpected prompts/get result: %+v", getResp.Result)
	}

	// 4. prompts/get with unknown prompt returns ErrInvalidParams.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"does_not_exist"}}`))
	var errResp Response
	if err := json.Unmarshal(resp, &errResp); err != nil || errResp.Error == nil || errResp.Error.Code != ErrInvalidParams {
		t.Fatalf("expected ErrInvalidParams for unknown prompt, got %s", resp)
	}

	// 5. prompts/get with empty name returns ErrInvalidParams.
	resp, _ = s.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{}}`))
	errResp = Response{}
	if err := json.Unmarshal(resp, &errResp); err != nil || errResp.Error == nil || errResp.Error.Code != ErrInvalidParams {
		t.Fatalf("expected ErrInvalidParams for empty prompt name, got %s", resp)
	}
}
