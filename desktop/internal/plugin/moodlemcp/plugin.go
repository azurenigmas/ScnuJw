package moodlemcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/mcp"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

const (
	// PluginID is the stable identifier for the builtin Moodle MCP plugin.
	PluginID = "moodle-mcp"
	// PluginVersion is the current semantic version of moodle-mcp.
	PluginVersion = "1.0.0"

	kvConfigKey = "config"
)

// MoodleMCPPlugin implements plugin.Plugin for ScnuJw's builtin Moodle MCP server.
type MoodleMCPPlugin struct {
	mu       sync.RWMutex
	host     plugin.Host
	opts     ClientOptions
	client   *Client
	confirms *ConfirmManager
	limiter  *RateLimiter

	config map[string]any
	status plugin.Status
	subSeq int
	subs   map[int]func(plugin.Status)
	stats  map[string]int

	specsOnce sync.Once
	specs     []toolSpec
	specMap   map[string]toolSpec

	draftMu    sync.Mutex
	draftFiles map[int64]string

	httpSrv *mcp.HTTPServer
}

// New creates a new MoodleMCPPlugin with default production endpoints.
func New() *MoodleMCPPlugin {
	return NewWithOptions(ClientOptions{})
}

// NewWithOptions creates a MoodleMCPPlugin with custom client options (e.g., for testing).
func NewWithOptions(opts ClientOptions) *MoodleMCPPlugin {
	cm := NewConfirmManager(nil)
	p := &MoodleMCPPlugin{
		opts:       opts,
		client:     NewClient(nil, opts),
		confirms:   cm,
		limiter:    NewRateLimiter(),
		config:     defaultConfig(),
		status:     plugin.Status{State: plugin.Stopped, Detail: "已停用", Since: time.Now()},
		subs:       make(map[int]func(plugin.Status)),
		stats:      map[string]int{"reads": 0, "writes": 0},
		draftFiles: make(map[int64]string),
	}
	return p
}

func (p *MoodleMCPPlugin) ensureSpecs() {
	p.specsOnce.Do(func() {
		specs := buildToolSpecs()
		specMap := make(map[string]toolSpec, len(specs))
		for _, sp := range specs {
			specMap[sp.name] = sp
		}
		p.specs = specs
		p.specMap = specMap
	})
}

func defaultConfig() map[string]any {
	return map[string]any{
		"transport":           "stdio",
		"http_port":           0,
		"write_mode":          WriteModeReadOnly,
		"max_upload_mb":       20,
		"download_dir":        "",
		"dry_run_default":     true,
		"allowed_write_tools": []string{},
	}
}

// Meta returns static metadata for the plugin.
func (p *MoodleMCPPlugin) Meta() plugin.Meta {
	return plugin.Meta{
		ID:      PluginID,
		Name:    "砺儒云 MCP",
		Version: PluginVersion,
		Icon:    "plug",
		Summary: "将砺儒云课程、作业、测验、公告与受控写入能力暴露为本地 MCP 工具。",
		Builtin: true,
		Capabilities: []plugin.Capability{
			plugin.CapMCP,
			plugin.CapTools,
			plugin.CapVault,
			plugin.CapNotify,
			plugin.CapBackground,
		},
	}
}

// Schema returns the 7 UI-renderable configuration fields for moodle-mcp.
func (p *MoodleMCPPlugin) Schema() []plugin.Field {
	return []plugin.Field{
		{
			Key:            "transport",
			Kind:           "segmented",
			Label:          "传输方式",
			Help:           "默认通过 stdio 零端口接入本地 Agent；可选回环 HTTP。",
			Options:        []string{"stdio", "http"},
			Default:        "stdio",
			RequireRestart: true,
		},
		{
			Key:            "http_port",
			Kind:           "number",
			Label:          "HTTP 端口",
			Help:           "0 表示随机分配本机回环端口。",
			Default:        0,
			RequireRestart: true,
		},
		{
			Key:     "write_mode",
			Kind:    "segmented",
			Label:   "写入模式",
			Help:    "只读模式不暴露写工具；confirm 为 T2 写入要求确认令牌。",
			Options: []string{WriteModeReadOnly, WriteModeConfirm, WriteModeAllow},
			Default: WriteModeReadOnly,
		},
		{
			Key:     "max_upload_mb",
			Kind:    "number",
			Label:   "上传大小上限 (MB)",
			Help:    "取该值与站点 usermaxuploadfilesize 的较小值。",
			Default: 20,
		},
		{
			Key:     "download_dir",
			Kind:    "path",
			Label:   "下载沙箱目录",
			Help:    "留空则使用默认 LocalAppData 沙箱目录。",
			Default: "",
		},
		{
			Key:     "dry_run_default",
			Kind:    "switch",
			Label:   "默认 Dry-Run",
			Help:    "W2 写操作缺省仅返回计划与一次性确认令牌。",
			Default: true,
		},
		{
			Key:     "allowed_write_tools",
			Kind:    "checkbox-list",
			Label:   "允许的写入工具",
			Help:    "留空表示允许当前写入模式下的全部写工具。",
			Options: []string{
				"moodle_draft_upload",
				"moodle_assignment_save_submission",
				"moodle_assignment_submit",
				"moodle_assignment_remove_submission",
				"moodle_message_send",
				"moodle_forum_reply",
				"moodle_mark_read",
			},
			Default: []string{},
		},
	}
}

// Config returns a shallow copy of the current plugin configuration.
func (p *MoodleMCPPlugin) Config() map[string]any {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]any, len(p.config))
	maps.Copy(out, p.config)
	if list, ok := p.config["allowed_write_tools"].([]string); ok {
		out["allowed_write_tools"] = slices.Clone(list)
	}
	return out
}

// Configure merges patch into the plugin configuration and persists it to Host.KV().
func (p *MoodleMCPPlugin) Configure(patch map[string]any) error {
	p.mu.Lock()
	for k, v := range patch {
		switch k {
		case "transport":
			s := asString(v)
			if s != "stdio" && s != "http" {
				p.mu.Unlock()
				return fmt.Errorf("invalid transport %q", s)
			}
			p.config[k] = s
		case "http_port":
			port := int(asInt64(v))
			if port < 0 || port > 65535 {
				p.mu.Unlock()
				return fmt.Errorf("invalid http_port %d", port)
			}
			p.config[k] = port
		case "write_mode":
			s := asString(v)
			if s != WriteModeReadOnly && s != WriteModeConfirm && s != WriteModeAllow {
				p.mu.Unlock()
				return fmt.Errorf("invalid write_mode %q", s)
			}
			p.config[k] = s
		case "max_upload_mb":
			mb := int(asInt64(v))
			if mb < 0 || mb > 1024 {
				p.mu.Unlock()
				return fmt.Errorf("invalid max_upload_mb %d", mb)
			}
			p.config[k] = mb
		case "download_dir":
			p.config[k] = asString(v)
		case "dry_run_default":
			p.config[k] = asBool(v)
		case "dnd":
			// Deprecated field; silently ignored for backward compatibility with existing configs.
		case "allowed_write_tools":
			p.config[k] = toStringSlice(v)
		}
	}
	host := p.host
	cfgSnapshot := maps.Clone(p.config)
	p.mu.Unlock()

	if host != nil && host.KV() != nil {
		if data, err := json.Marshal(cfgSnapshot); err == nil {
			_ = host.KV().SetPluginKV(context.Background(), PluginID, kvConfigKey, string(data))
		}
	}
	return nil
}

// Start binds host resources, loads persisted config, probes capabilities, and starts optional HTTP transport.
func (p *MoodleMCPPlugin) Start(ctx context.Context, host plugin.Host) error {
	p.mu.Lock()
	p.host = host
	p.client = NewClient(host, p.opts)
	var v plugin.Vault
	if host != nil {
		v = host.Vault()
	}
	cm := NewConfirmManager(v)
	p.confirms = cm
	p.mu.Unlock()

	p.setStatus(plugin.Starting, "探测能力中", "")

	// Load persisted config if present.
	if host != nil && host.KV() != nil {
		if raw, found, err := host.KV().GetPluginKV(ctx, PluginID, kvConfigKey); err == nil && found && raw != "" {
			var persisted map[string]any
			if json.Unmarshal([]byte(raw), &persisted) == nil {
				_ = p.Configure(persisted)
			}
		}
	}

	if !p.client.hasWSToken() && !p.client.hasSSOCapability() {
		p.setStatus(plugin.NeedsAuth, "需绑定凭证", "未绑定 wstoken 或统一认证账号")
		return nil
	}

	if p.client.hasWSToken() {
		if _, err := p.client.ProbeCapabilities(ctx, false); err != nil {
			p.setStatus(plugin.Error, "探测失败", RedactString(err.Error()))
		} else {
			p.setStatus(plugin.Ready, "已就绪", "")
		}
	} else {
		p.setStatus(plugin.Ready, "SSO 回退就绪", "")
	}

	// Start loopback HTTP server if configured.
	if p.Config()["transport"] == "http" {
		port := int(asInt64(p.Config()["http_port"]))
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		tok, err := randomHexToken(32)
		if err != nil {
			p.setStatus(plugin.Error, "启动失败", err.Error())
			return err
		}
		srv := p.NewMCPServer()
		hs, err := srv.StartHTTPServer(ctx, addr, tok)
		if err != nil {
			p.setStatus(plugin.Error, "HTTP 启动失败", err.Error())
			return err
		}
		p.mu.Lock()
		p.httpSrv = hs
		p.mu.Unlock()
		_ = writeHTTPMetadata(host, hs.Addr, tok)
	}
	return nil
}

// Stop shuts down any active HTTP server and marks the plugin stopped.
func (p *MoodleMCPPlugin) Stop(ctx context.Context) error {
	p.mu.Lock()
	hs := p.httpSrv
	p.httpSrv = nil
	p.mu.Unlock()

	var err error
	if hs != nil {
		err = hs.Close(ctx)
	}
	p.setStatus(plugin.Stopped, "已停用", "")
	return err
}

// Status returns the current plugin status snapshot.
func (p *MoodleMCPPlugin) Status() plugin.Status {
	p.mu.RLock()
	defer p.mu.RUnlock()
	st := p.status
	if len(p.stats) > 0 {
		st.Stats = maps.Clone(p.stats)
	}
	return st
}

// Subscribe listens for status transitions until the returned cancel func is called.
func (p *MoodleMCPPlugin) Subscribe(fn func(plugin.Status)) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	p.mu.Lock()
	p.subSeq++
	id := p.subSeq
	p.subs[id] = fn
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		delete(p.subs, id)
		p.mu.Unlock()
	}
}

// Tools returns all 22 tools with live availability and source information.
func (p *MoodleMCPPlugin) Tools() []plugin.Tool {
	p.ensureSpecs()
	caps := p.client.CachedCapabilities()
	mode := p.writeMode()
	out := make([]plugin.Tool, 0, len(p.specs))
	for _, sp := range p.specs {
		source := "unavailable"
		avail := false
		if caps != nil {
			if s, ok := caps.Tools[sp.name]; ok {
				source = s
				avail = s != "unavailable"
			}
		} else {
			if sp.tier == 0 && p.client.hasWSToken() {
				source = "wstoken"
				avail = true
			} else if p.client.hasSSOCapability() {
				source = "sso"
				avail = true
			}
		}
		if sp.tier >= 1 && (mode == WriteModeReadOnly || !p.isWriteToolAllowed(sp.name)) {
			avail = false
		}
		out = append(out, plugin.Tool{
			Name:        sp.name,
			Title:       sp.title,
			Description: sp.description,
			Tier:        sp.tier,
			Available:   avail,
			Source:      source,
			InputSchema: sp.schema,
		})
	}
	return out
}

// NewMCPServer constructs an *mcp.Server wired to this plugin's filtered tools and dispatcher.
func (p *MoodleMCPPlugin) NewMCPServer() *mcp.Server {
	var logger *slog.Logger
	p.mu.RLock()
	host := p.host
	p.mu.RUnlock()
	if host != nil && host.Log() != nil {
		logger = slog.New(WrapRedactedHandler(host.Log().Handler()))
	} else {
		logger = slog.New(WrapRedactedHandler(slog.NewTextHandler(io.Discard, nil)))
	}

	srv := mcp.NewServer(mcp.ServerInfo{
		Name:    "scnujw-moodle",
		Version: PluginVersion,
	}, logger)
	srv.SetInstructions("ScnuJw 砺儒云本地 MCP 服务。W2 写操作默认 dry_run=true，需携带一次性 confirm_token 才真正执行。")
	srv.SetToolProvider(p.visibleMCPTools)
	srv.SetCallHandler(p.dispatchTool)
	srv.SetPromptProvider(p.listMCPPrompts)
	srv.SetPromptHandler(p.getMCPPrompt)
	return srv
}

// ScenarioPrompt describes a copy-ready Chinese prompt card backed by real moodle_* tools.
type ScenarioPrompt struct {
	ID          string
	Title       string
	Description string
	Icon        string // Kubai line icon name
	Prompt      string
}

type curatedPromptSpec struct {
	card ScenarioPrompt
	args []mcp.PromptArg
	render func(args map[string]string) string
}

var curatedPrompts = []curatedPromptSpec{
	{
		card: ScenarioPrompt{
			ID:          "weekly_ddl_digest",
			Title:       "本周 DDL 总览",
			Description: "汇总未来 7 天待交作业、测验截止时间与课程日程。",
			Icon:        "clock",
			Prompt:      "帮我查一下砺儒云里未来 7 天还没交的作业、测验和课程日程，按截止时间从近到远排好，标出剩余时间，并按紧迫度给个处理顺序。",
		},
		args: []mcp.PromptArg{
			{Name: "days", Description: "向后查看的天数，默认 7 天", Required: false},
		},
		render: func(args map[string]string) string {
			days := strings.TrimSpace(args["days"])
			if days == "" {
				days = "7"
			}
			return fmt.Sprintf("帮我查一下砺儒云里未来 %s 天还没交的作业、测验和课程日程，按截止时间从近到远排好，标出剩余时间，并按紧迫度给个处理顺序。", days)
		},
	},
	{
		card: ScenarioPrompt{
			ID:          "course_review_notes",
			Title:       "整理课程课件",
			Description: "按章节梳理课程课件清单与核心主题，按需下载到本地。",
			Icon:        "book-open",
			Prompt:      "先列出我本学期在修的砺儒云课程；等我选定课程后，按章节帮我整理课件清单和核心主题，需要的话再按我的指示把指定课件下载到本地。",
		},
		args: []mcp.PromptArg{
			{Name: "course", Description: "课程名称关键词，留空则先列出在修课程", Required: false},
		},
		render: func(args map[string]string) string {
			course := strings.TrimSpace(args["course"])
			if course == "" {
				return "先列出我本学期在修的砺儒云课程，问我要整理哪一门；选定后按章节帮我整理课件清单和核心主题，需要的话再按我的指示把指定课件下载到本地。"
			}
			return fmt.Sprintf("帮我找到砺儒云里「%s」这门课的全部章节和课件，整理成清晰的复习目录和重点提示；如果有需要下载的课件，先列出文件名等我确认后再下载。", course)
		},
	},
	{
		card: ScenarioPrompt{
			ID:          "assignment_prep_plan",
			Title:       "作业提纲与检查",
			Description: "读取作业说明、附件与草稿状态，输出完成清单与提交自查。",
			Icon:        "clipboard-check",
			Prompt:      "帮我找出砺儒云里最近一项还没交的作业，看一下作业要求、附件和当前草稿情况，拆解完成步骤并列出提交前自查清单；没经过我明确同意前不要正式提交。",
		},
		args: []mcp.PromptArg{
			{Name: "course", Description: "课程或作业名称关键词，留空则查看最近未交作业", Required: false},
		},
		render: func(args map[string]string) string {
			course := strings.TrimSpace(args["course"])
			if course == "" {
				return "帮我找出砺儒云里最近一项还没交的作业，看一下作业要求、附件和当前草稿情况，拆解完成步骤并列出提交前自查清单；没经过我明确同意前不要正式提交。"
			}
			return fmt.Sprintf("帮我查一下砺儒云里和「%s」相关的作业，读取要求、截止时间、附件和当前草稿情况，梳理完成提纲与提交前检查项；没经过我明确同意前不要正式提交。", course)
		},
	},
	{
		card: ScenarioPrompt{
			ID:          "unread_announcements_summary",
			Title:       "未读公告汇总",
			Description: "汇总各科最新公告与未读消息，提炼调课、实验与截止变更。",
			Icon:        "bell",
			Prompt:      "帮我汇总砺儒云各门课最新的公告和未读消息，重点标出涉及时间变更、实验要求或作业说明的内容，按课程分组列出来。",
		},
		args: []mcp.PromptArg{
			{Name: "limit", Description: "最多查看的公告条数，默认 10", Required: false},
		},
		render: func(args map[string]string) string {
			limit := strings.TrimSpace(args["limit"])
			if limit == "" {
				limit = "10"
			}
			return fmt.Sprintf("帮我查看砺儒云最近 %s 条课程公告和全部未读消息，重点标出涉及时间变更、实验要求或作业说明的内容，按课程分组列出来。", limit)
		},
	},
	{
		card: ScenarioPrompt{
			ID:          "quiz_study_checklist",
			Title:       "测验复习清单",
			Description: "查看测验时间、历史作答与对应章节课件，生成复习计划。",
			Icon:        "file-text",
			Prompt:      "帮我查一下砺儒云各科测验的开放和截止时间，对照之前的作答记录和对应章节课件，整理一份复习重点清单（只查看，不代答）。",
		},
		args: []mcp.PromptArg{
			{Name: "course", Description: "课程名称关键词，留空则查看全部在修课程测验", Required: false},
		},
		render: func(args map[string]string) string {
			course := strings.TrimSpace(args["course"])
			if course == "" {
				return "帮我查一下砺儒云各科测验的开放和截止时间，对照之前的作答记录和对应章节课件，整理一份复习重点清单（只查看，不代答）。"
			}
			return fmt.Sprintf("帮我查看砺儒云「%s」的测验时间、已有作答记录和对应章节课件，整理一份复习重点清单（只查看，不代答）。", course)
		},
	},
	{
		card: ScenarioPrompt{
			ID:          "assistant_guide",
			Title:       "本学期概览",
			Description: "一次性盘点在修课程、临期任务、最新公告与已有作业评分。",
			Icon:        "sparkle",
			Prompt:      "帮我盘点一下本学期砺儒云的在修课程、未来两周临期任务、最新公告和已出的作业评分，做一份简明的学习现状看板。",
		},
		render: func(_ map[string]string) string {
			return AssistantGuidePrompt()
		},
	},
}

// ScenarioPrompts returns the 6 curated Chinese scenario prompts for both MCP and UI cards.
func ScenarioPrompts() []ScenarioPrompt {
	out := make([]ScenarioPrompt, len(curatedPrompts))
	for i, sp := range curatedPrompts {
		out[i] = sp.card
	}
	return out
}

// AssistantGuidePrompt returns a concise Chinese guide teaching an AI assistant how to use scnujw-moodle safely.
func AssistantGuidePrompt() string {
	return strings.Join([]string{
		"你现在已经接入我的华南师范大学「砺儒云」本地学习助手，可以帮我处理砺儒云上的课程与学习事务。",
		"你可以帮我做的事：",
		"1. 查询在修课程、章节目录、课件清单，以及把指定课件下载到本地。",
		"2. 查询待交作业、作业要求与附件、测验安排与作答记录（测验只做查询与复习整理，不代答）。",
		"3. 汇总课程公告、讨论帖、未读消息、临期日程和已发布的作业评分。",
		"4. 如果我开启了写入权限，还可以帮我上传草稿、保存提交或回复消息。",
		"请遵守以下约定：",
		"- 先查真实数据再回答，不臆测未查到的课程或截止时间；这里仅涵盖砺儒云内容，不包含教务系统课表与期末考场。",
		"- 任何涉及正式提交、撤回作业、发消息或发帖的操作，都先向我列出操作计划，等我明确确认后再执行。",
		"现在先帮我确认一下砺儒云是否连通，并告诉我未来 7 天最需要关注的待办事项。",
	}, "\n")
}

func (p *MoodleMCPPlugin) listMCPPrompts(_ context.Context) ([]mcp.PromptDef, error) {
	out := make([]mcp.PromptDef, 0, len(curatedPrompts))
	for _, sp := range curatedPrompts {
		out = append(out, mcp.PromptDef{
			Name:        sp.card.ID,
			Title:       sp.card.Title,
			Description: sp.card.Description,
			Arguments:   slices.Clone(sp.args),
		})
	}
	return out, nil
}

func (p *MoodleMCPPlugin) getMCPPrompt(_ context.Context, name string, args map[string]string) (mcp.GetPromptResult, error) {
	for _, sp := range curatedPrompts {
		if sp.card.ID == name {
			text := sp.card.Prompt
			if sp.render != nil {
				text = sp.render(args)
			}
			return mcp.GetPromptResult{
				Description: sp.card.Description,
				Messages: []mcp.PromptMessage{
					{
						Role:    "user",
						Content: mcp.ContentItem{Type: "text", Text: text},
					},
				},
			}, nil
		}
	}
	return mcp.GetPromptResult{}, &mcp.RPCError{
		Code:    mcp.ErrInvalidParams,
		Message: "unknown prompt: " + name,
	}
}

func (p *MoodleMCPPlugin) visibleMCPTools(ctx context.Context) ([]mcp.ToolDef, error) {
	if p.client.CachedCapabilities() == nil && p.client.hasWSToken() {
		_, _ = p.client.ProbeCapabilities(ctx, false)
	}
	tools := p.Tools()
	out := make([]mcp.ToolDef, 0, len(tools))
	for _, t := range tools {
		if !t.Available && t.Name != "moodle_site_info" {
			continue
		}
		out = append(out, mcp.ToolDef{
			Name:        t.Name,
			Title:       t.Title,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return out, nil
}

// RunCLI runs the headless moodle MCP server for `scnujw.exe mcp moodle [--http addr] [--read-only] [--dry-run]`.
func RunCLI(ctx context.Context, host plugin.Host, args []string) error {
	fs := flag.NewFlagSet("mcp moodle", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	httpAddr := fs.String("http", "", "optional loopback HTTP listen address (e.g. 127.0.0.1:0)")
	readOnly := fs.Bool("read-only", false, "force read-only mode (overrides config)")
	dryRun := fs.Bool("dry-run", false, "force dry-run mode for W2 writes")
	if err := fs.Parse(args); err != nil {
		return err
	}

	p := New()
	if err := p.Start(ctx, host); err != nil {
		return err
	}
	defer func() {
		_ = p.Stop(context.Background())
	}()

	// Apply runtime CLI overrides in memory without overwriting saved user preferences.
	p.mu.Lock()
	if *readOnly {
		p.config["write_mode"] = WriteModeReadOnly
	}
	if *dryRun {
		p.config["dry_run_default"] = true
	}
	p.mu.Unlock()

	stderrLogger := slog.New(WrapRedactedHandler(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	srv := p.NewMCPServer()
	srv.SetLogger(stderrLogger)

	if *httpAddr != "" {
		tok, err := randomHexToken(32)
		if err != nil {
			return err
		}
		hs, err := srv.StartHTTPServer(ctx, *httpAddr, tok)
		if err != nil {
			return err
		}
		if err := writeHTTPMetadata(host, hs.Addr, tok); err != nil {
			stderrLogger.Warn("failed to write mcp-http.json", "err", err)
		}
		stderrLogger.Info("moodle mcp http server listening", "addr", hs.Addr)
		return hs.Wait()
	}

	return srv.ServeStdio(ctx, os.Stdin, os.Stdout)
}

func (p *MoodleMCPPlugin) setStatus(state plugin.State, detail, lastErr string) {
	p.mu.Lock()
	st := plugin.Status{
		State:   state,
		Detail:  detail,
		Since:   time.Now(),
		LastErr: RedactString(lastErr),
		Stats:   maps.Clone(p.stats),
	}
	p.status = st
	subs := make([]func(plugin.Status), 0, len(p.subs))
	for _, fn := range p.subs {
		subs = append(subs, fn)
	}
	p.mu.Unlock()
	for _, fn := range subs {
		fn(st)
	}
}

func (p *MoodleMCPPlugin) incStat(tier int) {
	p.mu.Lock()
	if tier == 0 {
		p.stats["reads"]++
	} else {
		p.stats["writes"]++
	}
	p.mu.Unlock()
}

func (p *MoodleMCPPlugin) recordAudit(ctx context.Context, entry plugin.AuditEntry) {
	p.mu.RLock()
	host := p.host
	p.mu.RUnlock()
	if host == nil {
		return
	}
	if host.KV() != nil {
		_ = host.KV().AppendAudit(ctx, entry)
	}
	host.Emit(plugin.Event{
		PluginID: PluginID,
		Kind:     "audit",
		Payload:  entry,
	})
}

func (p *MoodleMCPPlugin) writeMode() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if s, ok := p.config["write_mode"].(string); ok && s != "" {
		return s
	}
	return WriteModeReadOnly
}

func (p *MoodleMCPPlugin) dryRunDefault() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if b, ok := p.config["dry_run_default"].(bool); ok {
		return b
	}
	return true
}

func (p *MoodleMCPPlugin) isWriteToolAllowed(name string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	list := toStringSlice(p.config["allowed_write_tools"])
	if len(list) == 0 {
		return true
	}
	return slices.Contains(list, name)
}

func (p *MoodleMCPPlugin) downloadDir() string {
	p.mu.RLock()
	configured := asString(p.config["download_dir"])
	host := p.host
	p.mu.RUnlock()
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	if host != nil && host.Paths().Downloads != "" {
		return filepath.Join(host.Paths().Downloads, "mcp")
	}
	return filepath.Join(os.TempDir(), "scnujw-mcp-downloads")
}

func (p *MoodleMCPPlugin) effectiveMaxUploadBytes() int64 {
	p.mu.RLock()
	mb := asInt64(p.config["max_upload_mb"])
	p.mu.RUnlock()
	cfgBytes := mb * 1024 * 1024
	if caps := p.client.CachedCapabilities(); caps != nil && caps.UserMaxUploadFileSize > 0 {
		if cfgBytes <= 0 || caps.UserMaxUploadFileSize < cfgBytes {
			return caps.UserMaxUploadFileSize
		}
	}
	if cfgBytes <= 0 {
		return 20 * 1024 * 1024
	}
	return cfgBytes
}

func (p *MoodleMCPPlugin) recordDraftFile(itemID int64, filename string) {
	if itemID <= 0 || filename == "" {
		return
	}
	p.draftMu.Lock()
	p.draftFiles[itemID] = filename
	p.draftMu.Unlock()
}

func (p *MoodleMCPPlugin) lookupDraftFile(itemID int64) string {
	p.draftMu.Lock()
	defer p.draftMu.Unlock()
	return p.draftFiles[itemID]
}

func toStringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return slices.Clone(x)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func randomHexToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeHTTPMetadata(host plugin.Host, addr, token string) error {
	if host == nil || host.Paths().UserData == "" {
		return nil
	}
	if err := os.MkdirAll(host.Paths().UserData, 0o700); err != nil {
		return err
	}
	path := filepath.Join(host.Paths().UserData, "mcp-http.json")
	data, err := json.MarshalIndent(map[string]any{
		"addr":  addr,
		"url":   "http://" + addr + "/mcp",
		"token": token,
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
