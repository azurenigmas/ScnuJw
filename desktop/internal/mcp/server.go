package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

type registeredTool struct {
	def     ToolDef
	handler ToolHandler
}

// Server implements the core MCP JSON-RPC 2.0 protocol engine.
type Server struct {
	info         ServerInfo
	instructions string
	logger       *slog.Logger

	mu             sync.RWMutex
	order          []string
	tools          map[string]registeredTool
	toolProvider   func(ctx context.Context) ([]ToolDef, error)
	callHandler    func(ctx context.Context, name string, args json.RawMessage) (CallToolResult, error)
	promptProvider func(ctx context.Context) ([]PromptDef, error)
	promptHandler  func(ctx context.Context, name string, args map[string]string) (GetPromptResult, error)

	inflightMu sync.Mutex
	inflight   map[string]context.CancelFunc
}

// NewServer creates a new MCP Server with the given ServerInfo and optional logger.
// If logger is nil, logs are discarded (never written to stdout).
func NewServer(info ServerInfo, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Server{
		info:     info,
		logger:   logger,
		tools:    make(map[string]registeredTool),
		inflight: make(map[string]context.CancelFunc),
	}
}

// SetInstructions sets optional server instructions returned during initialize.
func (s *Server) SetInstructions(instructions string) {
	s.mu.Lock()
	s.instructions = instructions
	s.mu.Unlock()
}

// SetLogger updates the logger used by the server. Never pass os.Stdout here for stdio transport.
func (s *Server) SetLogger(logger *slog.Logger) {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	s.mu.Lock()
	s.logger = logger
	s.mu.Unlock()
}

// RegisterTool adds or replaces a tool definition and its handler.
func (s *Server) RegisterTool(def ToolDef, handler ToolHandler) {
	if def.Name == "" || handler == nil {
		return
	}
	if def.InputSchema == nil {
		def.InputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	s.mu.Lock()
	if _, exists := s.tools[def.Name]; !exists {
		s.order = append(s.order, def.Name)
	}
	s.tools[def.Name] = registeredTool{def: def, handler: handler}
	s.mu.Unlock()
}

// SetToolProvider installs a dynamic provider used by tools/list.
// When set, it overrides the static registered tool list for discovery.
func (s *Server) SetToolProvider(fn func(ctx context.Context) ([]ToolDef, error)) {
	s.mu.Lock()
	s.toolProvider = fn
	s.mu.Unlock()
}

// SetCallHandler installs a dynamic dispatcher used by tools/call.
// When set, it is called before looking up static registered tools.
func (s *Server) SetCallHandler(fn func(ctx context.Context, name string, args json.RawMessage) (CallToolResult, error)) {
	s.mu.Lock()
	s.callHandler = fn
	s.mu.Unlock()
}

// SetPromptProvider installs a dynamic provider used by prompts/list.
// When set, Capabilities.Prompts is advertised during initialize.
func (s *Server) SetPromptProvider(fn func(ctx context.Context) ([]PromptDef, error)) {
	s.mu.Lock()
	s.promptProvider = fn
	s.mu.Unlock()
}

// SetPromptHandler installs a dynamic handler used by prompts/get.
func (s *Server) SetPromptHandler(fn func(ctx context.Context, name string, args map[string]string) (GetPromptResult, error)) {
	s.mu.Lock()
	s.promptHandler = fn
	s.mu.Unlock()
}

// HandleMessage processes a single raw JSON-RPC 2.0 frame.
// Returns (responseBytes, false) for requests, or (nil, true) for valid notifications.
func (s *Server) HandleMessage(ctx context.Context, raw []byte) ([]byte, bool) {
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return marshalResponse(Response{
			JSONRPC: JSONRPCVersion,
			ID:      json.RawMessage("null"),
			Error:   &RPCError{Code: ErrParse, Message: "invalid JSON"},
		}), false
	}

	if req.JSONRPC != JSONRPCVersion || req.Method == "" {
		id := normalizeID(req.ID)
		return marshalResponse(Response{
			JSONRPC: JSONRPCVersion,
			ID:      id,
			Error:   &RPCError{Code: ErrInvalidRequest, Message: "invalid JSON-RPC 2.0 request"},
		}), false
	}

	isNotification := len(req.ID) == 0 || string(req.ID) == "null"
	if isNotification {
		s.handleNotification(req)
		return nil, true
	}

	idKey := string(req.ID)
	reqCtx, cancel := context.WithCancel(ctx)
	s.trackInflight(idKey, cancel)
	defer func() {
		s.untrackInflight(idKey)
		cancel()
	}()

	result, rpcErr := s.dispatch(reqCtx, req)
	resp := Response{
		JSONRPC: JSONRPCVersion,
		ID:      req.ID,
	}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return marshalResponse(resp), false
}

func (s *Server) handleNotification(req Request) {
	switch req.Method {
	case "notifications/initialized":
		s.getLogger().Debug("mcp client initialized")
	case "notifications/cancelled":
		var params struct {
			RequestID json.RawMessage `json:"requestId"`
			Reason    string          `json:"reason"`
		}
		if err := json.Unmarshal(req.Params, &params); err == nil && len(params.RequestID) > 0 {
			s.cancelInflight(string(params.RequestID))
		}
	default:
		s.getLogger().Debug("ignored mcp notification", "method", req.Method)
	}
}

func (s *Server) dispatch(ctx context.Context, req Request) (any, *RPCError) {
	switch req.Method {
	case "initialize":
		var params InitializeParams
		if len(req.Params) > 0 && string(req.Params) != "null" {
			if err := json.Unmarshal(req.Params, &params); err != nil {
				return nil, &RPCError{Code: ErrInvalidParams, Message: "invalid initialize params"}
			}
		}
		version := negotiateProtocolVersion(params.ProtocolVersion)
		s.mu.RLock()
		instructions := s.instructions
		hasPrompts := s.promptProvider != nil
		s.mu.RUnlock()
		caps := Capabilities{
			Tools: &ToolsCapability{ListChanged: false},
		}
		if hasPrompts {
			caps.Prompts = &PromptsCapability{ListChanged: false}
		}
		return InitializeResult{
			ProtocolVersion: version,
			Capabilities:    caps,
			ServerInfo:      s.info,
			Instructions:    instructions,
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "tools/list":
		tools, err := s.listTools(ctx)
		if err != nil {
			s.getLogger().Error("tools/list failed", "err", err)
			return nil, &RPCError{Code: ErrInternal, Message: err.Error()}
		}
		if tools == nil {
			tools = []ToolDef{}
		}
		return ListToolsResult{Tools: tools}, nil

	case "tools/call":
		var params CallToolParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return nil, &RPCError{Code: ErrInvalidParams, Message: "tools/call requires non-empty tool name"}
		}
		args := params.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		res, err := s.callTool(ctx, params.Name, args)
		if err != nil {
			var rpcErr *RPCError
			if errors.As(err, &rpcErr) {
				return nil, rpcErr
			}
			return ErrorResult(err.Error()), nil
		}
		return res, nil

	case "prompts/list":
		prompts, err := s.listPrompts(ctx)
		if err != nil {
			var rpcErr *RPCError
			if errors.As(err, &rpcErr) {
				return nil, rpcErr
			}
			s.getLogger().Error("prompts/list failed", "err", err)
			return nil, &RPCError{Code: ErrInternal, Message: err.Error()}
		}
		if prompts == nil {
			prompts = []PromptDef{}
		}
		return ListPromptsResult{Prompts: prompts}, nil

	case "prompts/get":
		var params GetPromptParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return nil, &RPCError{Code: ErrInvalidParams, Message: "prompts/get requires non-empty prompt name"}
		}
		args := params.Arguments
		if args == nil {
			args = map[string]string{}
		}
		res, err := s.getPrompt(ctx, params.Name, args)
		if err != nil {
			var rpcErr *RPCError
			if errors.As(err, &rpcErr) {
				return nil, rpcErr
			}
			return nil, &RPCError{Code: ErrInternal, Message: err.Error()}
		}
		return res, nil

	default:
		return nil, &RPCError{Code: ErrMethodNotFound, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
}

func (s *Server) listTools(ctx context.Context) ([]ToolDef, error) {
	s.mu.RLock()
	provider := s.toolProvider
	order := append([]string(nil), s.order...)
	tools := make([]ToolDef, 0, len(order))
	for _, name := range order {
		if rt, ok := s.tools[name]; ok {
			tools = append(tools, rt.def)
		}
	}
	s.mu.RUnlock()

	if provider != nil {
		return provider(ctx)
	}
	return tools, nil
}

func (s *Server) callTool(ctx context.Context, name string, args json.RawMessage) (CallToolResult, error) {
	s.mu.RLock()
	dyn := s.callHandler
	rt, ok := s.tools[name]
	s.mu.RUnlock()

	if dyn != nil {
		return dyn(ctx, name, args)
	}
	if !ok {
		return CallToolResult{}, &RPCError{Code: ErrInvalidParams, Message: fmt.Sprintf("unknown tool: %s", name)}
	}
	return rt.handler(ctx, args)
}

func (s *Server) listPrompts(ctx context.Context) ([]PromptDef, error) {
	s.mu.RLock()
	provider := s.promptProvider
	s.mu.RUnlock()
	if provider == nil {
		return []PromptDef{}, nil
	}
	return provider(ctx)
}

func (s *Server) getPrompt(ctx context.Context, name string, args map[string]string) (GetPromptResult, error) {
	s.mu.RLock()
	handler := s.promptHandler
	s.mu.RUnlock()
	if handler == nil {
		return GetPromptResult{}, &RPCError{Code: ErrInvalidParams, Message: fmt.Sprintf("unknown prompt: %s", name)}
	}
	return handler(ctx, name, args)
}

func negotiateProtocolVersion(requested string) string {
	for _, v := range SupportedProtocolVersions {
		if requested == v {
			return v
		}
	}
	return DefaultProtocolVersion
}

func normalizeID(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

func marshalResponse(resp Response) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		fallback := `{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"failed to encode response"}}`
		return []byte(fallback)
	}
	return b
}

func (s *Server) getLogger() *slog.Logger {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.logger
}

func (s *Server) trackInflight(id string, cancel context.CancelFunc) {
	s.inflightMu.Lock()
	s.inflight[id] = cancel
	s.inflightMu.Unlock()
}

func (s *Server) untrackInflight(id string) {
	s.inflightMu.Lock()
	delete(s.inflight, id)
	s.inflightMu.Unlock()
}

func (s *Server) cancelInflight(id string) {
	s.inflightMu.Lock()
	cancel, ok := s.inflight[id]
	s.inflightMu.Unlock()
	if ok {
		cancel()
	}
}
