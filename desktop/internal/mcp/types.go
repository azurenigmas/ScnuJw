package mcp

import (
	"context"
	"encoding/json"
)

const (
	// JSONRPCVersion is the required JSON-RPC protocol version.
	JSONRPCVersion = "2.0"

	// DefaultProtocolVersion is the primary MCP protocol version advertised by this server.
	DefaultProtocolVersion = "2024-11-05"
)

// SupportedProtocolVersions lists MCP protocol revisions accepted during negotiation.
var SupportedProtocolVersions = []string{
	"2024-11-05",
	"2025-03-26",
	"2025-06-18",
}

// Standard JSON-RPC 2.0 error codes.
const (
	ErrParse          = -32700
	ErrInvalidRequest = -32600
	ErrMethodNotFound = -32601
	ErrInvalidParams  = -32602
	ErrInternal       = -32603
)

// Request represents a JSON-RPC 2.0 request or notification.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response represents a JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError represents a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return e.Message
}

// ServerInfo describes the MCP server during initialize handshake.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ToolsCapability describes the tools capability.
type ToolsCapability struct {
	ListChanged bool `json:"listChanged"`
}

// PromptsCapability describes the prompts capability.
type PromptsCapability struct {
	ListChanged bool `json:"listChanged"`
}

// Capabilities describes MCP server capabilities.
type Capabilities struct {
	Tools   *ToolsCapability   `json:"tools,omitempty"`
	Prompts *PromptsCapability `json:"prompts,omitempty"`
}

// ClientInfo describes the connecting MCP client.
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InitializeParams holds parameters for MCP initialize.
type InitializeParams struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities,omitempty"`
	ClientInfo      ClientInfo     `json:"clientInfo,omitempty"`
}

// InitializeResult is returned by MCP initialize.
type InitializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    Capabilities `json:"capabilities"`
	ServerInfo      ServerInfo   `json:"serverInfo"`
	Instructions    string       `json:"instructions,omitempty"`
}

// ToolDef describes a single MCP tool exposed via tools/list.
type ToolDef struct {
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema"`
}

// ListToolsResult is returned by tools/list.
type ListToolsResult struct {
	Tools []ToolDef `json:"tools"`
}

// CallToolParams holds parameters for tools/call.
type CallToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// ContentItem is one content block returned by tools/call.
type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// CallToolResult is returned by tools/call.
type CallToolResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// PromptArg describes an argument accepted by an MCP prompt.
type PromptArg struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// PromptDef describes a single MCP prompt exposed via prompts/list.
type PromptDef struct {
	Name        string      `json:"name"`
	Title       string      `json:"title,omitempty"`
	Description string      `json:"description,omitempty"`
	Arguments   []PromptArg `json:"arguments,omitempty"`
}

// ListPromptsResult is returned by prompts/list.
type ListPromptsResult struct {
	Prompts []PromptDef `json:"prompts"`
}

// GetPromptParams holds parameters for prompts/get.
type GetPromptParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// PromptMessage represents one role-tagged message returned by prompts/get.
type PromptMessage struct {
	Role    string      `json:"role"` // "user" | "assistant"
	Content ContentItem `json:"content"`
}

// GetPromptResult is returned by prompts/get.
type GetPromptResult struct {
	Description string          `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}

// ToolHandler executes a registered MCP tool.
type ToolHandler func(ctx context.Context, args json.RawMessage) (CallToolResult, error)

// TextResult creates a successful text CallToolResult.
func TextResult(text string) CallToolResult {
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: text}},
	}
}

// JSONResult serializes v as indented JSON text inside a successful CallToolResult.
func JSONResult(v any) CallToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return ErrorResult("failed to marshal tool result: " + err.Error())
	}
	return TextResult(string(b))
}

// ErrorResult creates an error CallToolResult with a plain text message.
func ErrorResult(text string) CallToolResult {
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: text}},
		IsError: true,
	}
}

// JSONErrorResult serializes v as JSON inside an error CallToolResult.
func JSONErrorResult(v any) CallToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return ErrorResult("failed to marshal error result: " + err.Error())
	}
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(b)}},
		IsError: true,
	}
}
