package moodlemcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/mcp"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

type toolSpec struct {
	name        string
	title       string
	description string
	tier        int // 0=read, 1=low-risk write, 2=confirm-gated write
	schema      map[string]any
	handler     func(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error)
}

type toolCallError struct {
	code       string
	message    string
	hint       string
	capability string
	extra      map[string]any
}

func (e *toolCallError) Error() string { return e.message }

func objSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func buildToolSpecs() []toolSpec {
	return []toolSpec{
		// 14 Read tools (Tier 0)
		{
			name:        "moodle_site_info",
			title:       "站点信息与能力",
			description: "获取砺儒云站点版本、当前用户、上传配额以及 22 项工具的能力探测结果。",
			tier:        0,
			schema: objSchema(map[string]any{
				"refresh": map[string]any{"type": "boolean", "description": "是否跳过缓存强制重新探测"},
			}),
			handler: handleSiteInfo,
		},
		{
			name:        "moodle_list_courses",
			title:       "课程列表",
			description: "列出已选砺儒云课程（默认当前进行中课程）。",
			tier:        0,
			schema: objSchema(map[string]any{
				"scope": map[string]any{"type": "string", "enum": []string{"inprogress", "all", "recent"}},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
			}),
			handler: handleListCourses,
		},
		{
			name:        "moodle_course_contents",
			title:       "课程内容与课件",
			description: "获取指定课程的章节、活动与课件文件列表（返回链接已剥离 token）。",
			tier:        0,
			schema: objSchema(map[string]any{
				"courseid":     map[string]any{"type": "integer"},
				"includeFiles": map[string]any{"type": "boolean"},
				"modules":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			}, "courseid"),
			handler: handleCourseContents,
		},
		{
			name:        "moodle_assignments",
			title:       "作业列表",
			description: "获取课程作业及其提交与批改状态。",
			tier:        0,
			schema: objSchema(map[string]any{
				"courseids":         map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"includeSubmission": map[string]any{"type": "boolean"},
				"status":            map[string]any{"type": "string", "enum": []string{"all", "unsubmitted", "submitted", "graded"}},
			}),
			handler: handleAssignments,
		},
		{
			name:        "moodle_assignment_detail",
			title:       "作业详情",
			description: "获取单个作业的说明、提交草稿、附件及批改反馈。",
			tier:        0,
			schema: objSchema(map[string]any{
				"assignid": map[string]any{"type": "integer"},
				"userid":   map[string]any{"type": "integer"},
			}, "assignid"),
			handler: handleAssignmentDetail,
		},
		{
			name:        "moodle_quizzes",
			title:       "测验列表",
			description: "获取课程测验列表与开放/截止时间（仅只读，不作答）。",
			tier:        0,
			schema: objSchema(map[string]any{
				"courseids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			}),
			handler: handleQuizzes,
		},
		{
			name:        "moodle_quiz_attempts",
			title:       "测验作答记录",
			description: "查询测验的历史尝试状态与成绩（仅只读，不自动作答）。",
			tier:        0,
			schema: objSchema(map[string]any{
				"quizid": map[string]any{"type": "integer"},
				"userid": map[string]any{"type": "integer"},
				"status": map[string]any{"type": "string", "enum": []string{"all", "finished", "inprogress", "abandoned"}},
			}, "quizid"),
			handler: handleQuizAttempts,
		},
		{
			name:        "moodle_announcements",
			title:       "课程公告",
			description: "获取课程公告论坛最新主题（优先 type=news）。",
			tier:        0,
			schema: objSchema(map[string]any{
				"courseids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"limit":     map[string]any{"type": "integer", "minimum": 1, "maximum": 40},
			}),
			handler: handleAnnouncements,
		},
		{
			name:        "moodle_forum_discussions",
			title:       "论坛主题",
			description: "分页列出指定论坛下的讨论主题。",
			tier:        0,
			schema: objSchema(map[string]any{
				"forumid": map[string]any{"type": "integer"},
				"page":    map[string]any{"type": "integer", "minimum": 0},
				"perpage": map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
			}, "forumid"),
			handler: handleForumDiscussions,
		},
		{
			name:        "moodle_forum_posts",
			title:       "讨论帖详情",
			description: "读取指定讨论主题下的所有回复帖子。",
			tier:        0,
			schema: objSchema(map[string]any{
				"discussionid":  map[string]any{"type": "integer"},
				"sortby":        map[string]any{"type": "string", "enum": []string{"created", "parent"}},
				"sortdirection": map[string]any{"type": "string", "enum": []string{"ASC", "DESC"}},
			}, "discussionid"),
			handler: handleForumPosts,
		},
		{
			name:        "moodle_messages",
			title:       "站内消息",
			description: "查询会话列表或指定会话/联系人的消息记录。",
			tier:        0,
			schema: objSchema(map[string]any{
				"conversationid": map[string]any{"type": "integer"},
				"userid":         map[string]any{"type": "integer"},
				"limit":          map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
				"unreadOnly":     map[string]any{"type": "boolean"},
			}),
			handler: handleMessages,
		},
		{
			name:        "moodle_upcoming",
			title:       "即将截止汇总",
			description: "聚合未来若干天内即将截止的作业、测验与日历事件。",
			tier:        0,
			schema: objSchema(map[string]any{
				"days": map[string]any{"type": "integer", "minimum": 1, "maximum": 60},
			}),
			handler: handleUpcoming,
		},
		{
			name:        "moodle_calendar_events",
			title:       "日历事件",
			description: "按时间范围查询砺儒云日历事件。",
			tier:        0,
			schema: objSchema(map[string]any{
				"timesortfrom": map[string]any{"type": "integer"},
				"timesortto":   map[string]any{"type": "integer"},
				"limit":        map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
			}),
			handler: handleCalendarEvents,
		},
		{
			name:        "moodle_grades",
			title:       "课程成绩",
			description: "查询课程成绩项或退回各作业批改分数。",
			tier:        0,
			schema: objSchema(map[string]any{
				"courseid": map[string]any{"type": "integer"},
			}),
			handler: handleGrades,
		},

		// 6 Write tools (Tier 1 / Tier 2)
		{
			name:        "moodle_draft_upload",
			title:       "上传草稿文件",
			description: "上传文件到砺儒云草稿区（校验大小、危险扩展名黑名单与沙箱路径）。",
			tier:        1,
			schema: objSchema(map[string]any{
				"filename":       map[string]any{"type": "string"},
				"content_base64": map[string]any{"type": "string"},
				"local_path":     map[string]any{"type": "string"},
				"mimetype":       map[string]any{"type": "string"},
				"filearea":       map[string]any{"type": "string"},
				"itemid":         map[string]any{"type": "integer"},
			}, "filename"),
			handler: handleDraftUpload,
		},
		{
			name:        "moodle_assignment_save_submission",
			title:       "保存作业草稿",
			description: "保存作业在线文本或草稿附件（仅保存草稿，不正式提交）。",
			tier:        1,
			schema: objSchema(map[string]any{
				"assignid":      map[string]any{"type": "integer"},
				"online_text":   map[string]any{"type": "string"},
				"draft_itemids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"files": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"itemid":   map[string]any{"type": "integer"},
							"filename": map[string]any{"type": "string"},
						},
					},
				},
			}, "assignid"),
			handler: handleSaveSubmission,
		},
		{
			name:        "moodle_assignment_submit",
			title:       "正式提交作业",
			description: "正式提交作业以供评分。默认 dry_run 返回计划与一次性 confirm_token。",
			tier:        2,
			schema: objSchema(map[string]any{
				"assignid":                   map[string]any{"type": "integer"},
				"dry_run":                    map[string]any{"type": "boolean"},
				"confirm_token":              map[string]any{"type": "string"},
				"acceptsubmissionstatement":  map[string]any{"type": "boolean"},
			}, "assignid"),
			handler: handleSubmitAssignment,
		},
		{
			name:        "moodle_assignment_remove_submission",
			title:       "撤回作业草稿",
			description: "撤回或删除本人作业提交草稿。默认 dry_run 返回计划与一次性 confirm_token。",
			tier:        2,
			schema: objSchema(map[string]any{
				"assignid":                   map[string]any{"type": "integer"},
				"dry_run":                    map[string]any{"type": "boolean"},
				"confirm_token":              map[string]any{"type": "string"},
				"acceptsubmissionstatement":  map[string]any{"type": "boolean"},
			}, "assignid"),
			handler: handleRemoveSubmission,
		},
		{
			name:        "moodle_message_send",
			title:       "发送站内消息",
			description: "向单个用户发送站内消息（限速 5/min）。默认 dry_run 返回确认令牌。",
			tier:        2,
			schema: objSchema(map[string]any{
				"to_userid":     map[string]any{"type": "integer"},
				"text":          map[string]any{"type": "string"},
				"dry_run":       map[string]any{"type": "boolean"},
				"confirm_token": map[string]any{"type": "string"},
			}, "to_userid", "text"),
			handler: handleMessageSend,
		},
		{
			name:        "moodle_forum_reply",
			title:       "论坛发帖或回复",
			description: "回复帖子/主题或在论坛发布新主题（限速 10/10min）。默认 dry_run 返回确认令牌。",
			tier:        2,
			schema: objSchema(map[string]any{
				"postid":        map[string]any{"type": "integer"},
				"discussionid":  map[string]any{"type": "integer"},
				"forumid":       map[string]any{"type": "integer"},
				"subject":       map[string]any{"type": "string"},
				"message":       map[string]any{"type": "string"},
				"dry_run":       map[string]any{"type": "boolean"},
				"confirm_token": map[string]any{"type": "string"},
			}, "message"),
			handler: handleForumReply,
		},

		// 2 Auxiliary tools
		{
			name:        "moodle_mark_read",
			title:       "标记消息已读",
			description: "将指定站内消息 ID 标记为已读。",
			tier:        1,
			schema: objSchema(map[string]any{
				"messageids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			}, "messageids"),
			handler: handleMarkRead,
		},
		{
			name:        "moodle_download_file",
			title:       "下载附件到沙箱",
			description: "校验白名单后下载砺儒云文件到本地沙箱目录并返回路径、大小与 SHA-256。",
			tier:        0,
			schema: objSchema(map[string]any{
				"fileurl": map[string]any{"type": "string"},
				"course":  map[string]any{"type": "string"},
				"save_as": map[string]any{"type": "string"},
			}, "fileurl"),
			handler: handleDownloadFile,
		},
	}
}

func (p *MoodleMCPPlugin) dispatchTool(ctx context.Context, name string, args json.RawMessage) (mcp.CallToolResult, error) {
	p.ensureSpecs()
	start := time.Now()
	spec, ok := p.specMap[name]
	if !ok {
		return mcp.CallToolResult{}, &mcp.RPCError{Code: mcp.ErrInvalidParams, Message: "unknown tool: " + name}
	}

	argsDigest := ArgsDigest(args)
	var nonce string
	source := "unknown"
	resultCode := "ok"

	defer func() {
		elapsed := time.Since(start).Milliseconds()
		p.recordAudit(ctx, plugin.AuditEntry{
			PluginID:   PluginID,
			Tool:       name,
			ArgsDigest: argsDigest,
			ResultCode: resultCode,
			Source:     source,
			DurationMS: elapsed,
			Nonce:      nonce,
			CreatedAt:  time.Now(),
		})
	}()

	// Enforce read-only mode & allowed_write_tools whitelist.
	if spec.tier >= 1 {
		mode := p.writeMode()
		if mode == WriteModeReadOnly {
			resultCode = ErrCodeReadOnlyMode
			return mcp.JSONErrorResult(errEnvelope(ErrCodeReadOnlyMode, "当前处于只读模式，禁止执行写入操作", "可在插件设置中切换为可写模式", "", nil)), nil
		}
		if !p.isWriteToolAllowed(name) {
			resultCode = ErrCodeForbidden
			return mcp.JSONErrorResult(errEnvelope(ErrCodeForbidden, "该写入工具未在允许白名单内", "请检查 allowed_write_tools 配置", "", nil)), nil
		}
	}

	// Rate limit check (global 30/min on all calls; tool-specific buckets enforced on real executions).
	if allowed, retryMS := p.limiter.AllowGlobal(); !allowed {
		resultCode = ErrCodeRateLimited
		return mcp.JSONErrorResult(errEnvelope(ErrCodeRateLimited, "请求过于频繁，请稍后重试", "", "", map[string]any{
			"retry_after_ms": retryMS,
		})), nil
	}

	// Check cached capability matrix (skip for moodle_site_info which probes itself).
	if name != "moodle_site_info" {
		if caps := p.client.CachedCapabilities(); caps != nil {
			if src, exists := caps.Tools[name]; exists && src == "unavailable" {
				resultCode = ErrCodeUnavailable
				return mcp.JSONErrorResult(errEnvelope(ErrCodeUnavailable, "当前账号或站点不支持该工具能力", "可调用 moodle_site_info 查看能力矩阵", "unavailable", nil)), nil
			}
		}
	}

	// Capture nonce from confirm token if supplied (for audit).
	var tmp map[string]any
	if json.Unmarshal(args, &tmp) == nil {
		if ct, ok := tmp["confirm_token"].(string); ok && ct != "" {
			if parts := strings.Split(ct, "."); len(parts) == 2 {
				if raw, err := base64.RawURLEncoding.DecodeString(parts[0]); err == nil {
					var cp confirmPayload
					if json.Unmarshal(raw, &cp) == nil {
						nonce = cp.Nonce
					}
				}
			}
		}
	}

	data, src, cached, err := spec.handler(ctx, p, args)
	if src != "" {
		source = src
	}
	elapsed := time.Since(start).Milliseconds()

	if err != nil {
		var tErr *toolCallError
		if errors.As(err, &tErr) {
			resultCode = tErr.code
			return mcp.JSONErrorResult(errEnvelope(tErr.code, tErr.message, tErr.hint, tErr.capability, tErr.extra)), nil
		}
		var authErr *AuthRequiredError
		if errors.As(err, &authErr) {
			resultCode = ErrCodeAuthRequired
			return mcp.JSONErrorResult(errEnvelope(ErrCodeAuthRequired, authErr.Message, "请在桌面端重新登录", "", nil)), nil
		}
		resultCode = ErrCodeUpstreamError
		return mcp.JSONErrorResult(errEnvelope(ErrCodeUpstreamError, err.Error(), "", "", nil)), nil
	}

	// If handler returned a dry-run confirmation plan, note nonce in audit.
	if m, ok := data.(map[string]any); ok {
		if n, ok := m["_audit_nonce"].(string); ok && n != "" {
			nonce = n
			delete(m, "_audit_nonce")
		}
	}

	p.incStat(spec.tier)
	return mcp.JSONResult(okEnvelope(data, elapsed, cached, source)), nil
}

// --- Helper: call WS with optional SSO AJAX fallback ---

func (p *MoodleMCPPlugin) callWithFallback(ctx context.Context, fn string, wsParams url.Values, ajaxArgs map[string]any) (json.RawMessage, string, error) {
	caps := p.client.CachedCapabilities()
	preferSSO := caps != nil && !caps.Functions[fn] && p.client.hasSSOCapability()

	if !preferSSO && p.client.hasWSToken() {
		raw, err := p.client.CallWS(ctx, fn, wsParams)
		if err == nil {
			return raw, "wstoken", nil
		}
		var mErr *MoodleError
		if errors.As(err, &mErr) && p.client.hasSSOCapability() {
			// Fall back to SSO AJAX if WS lacks access/function.
			lc := strings.ToLower(mErr.ErrorCode)
			if lc == "accessexception" || lc == "invalidfunction" || lc == "dmlmissingrecordexception" || strings.Contains(lc, "nopermission") || strings.Contains(lc, "notavailable") {
				raw2, err2 := p.client.CallAJAX(ctx, fn, ajaxArgs)
				if err2 == nil {
					return raw2, "sso", nil
				}
				return nil, "sso", err2
			}
		}
		return nil, "wstoken", err
	}

	if p.client.hasSSOCapability() {
		raw, err := p.client.CallAJAX(ctx, fn, ajaxArgs)
		return raw, "sso", err
	}
	return nil, "unavailable", &toolCallError{
		code:    ErrCodeUnavailable,
		message: fmt.Sprintf("未绑定可用凭证或缺失函数 %s", fn),
		hint:    "请绑定 wstoken 或在桌面端登录统一身份认证",
	}
}

func (p *MoodleMCPPlugin) resolveCourseIDs(ctx context.Context, supplied []int64) ([]int64, map[int64]string, string, error) {
	names := make(map[int64]string)
	if len(supplied) > 0 {
		return supplied, names, "wstoken", nil
	}
	data, src, _, err := handleListCourses(ctx, p, json.RawMessage(`{"scope":"inprogress","limit":24}`))
	if err != nil {
		return nil, nil, src, err
	}
	m, _ := data.(map[string]any)
	list, _ := m["courses"].([]map[string]any)
	ids := make([]int64, 0, len(list))
	for _, c := range list {
		id := asInt64(c["id"])
		if id > 0 {
			ids = append(ids, id)
			names[id] = asString(c["fullName"])
		}
	}
	return ids, names, src, nil
}

// --- Read Tool Handlers (R1 - R14) ---

func handleSiteInfo(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		Refresh bool `json:"refresh"`
	}
	_ = json.Unmarshal(args, &in)

	cached := !in.Refresh && p.client.getValidCachedCaps(ctx) != nil
	caps, err := p.client.ProbeCapabilities(ctx, in.Refresh)
	if err != nil {
		return nil, "wstoken", false, err
	}
	return map[string]any{
		"siteName": caps.SiteName,
		"release":  caps.Release,
		"user": map[string]any{
			"id":       caps.UserID,
			"fullname": caps.FullName,
		},
		"upload": map[string]any{
			"maxBytes": caps.UserMaxUploadFileSize,
			"quota":    caps.UserQuota,
		},
		"capabilities":   caps.Tools,
		"functionsCount": caps.FunctionsCount,
		"siteHash":       caps.SiteHash,
		"fetchedAt":      caps.FetchedAt.Format(time.RFC3339),
	}, "wstoken", cached, nil
}

func handleListCourses(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		Scope string `json:"scope"`
		Limit int    `json:"limit"`
	}
	_ = json.Unmarshal(args, &in)
	if in.Scope == "" {
		in.Scope = "inprogress"
	}
	if in.Limit <= 0 {
		in.Limit = 24
	}
	if in.Limit > 50 {
		in.Limit = 50
	}

	var rawCourses []map[string]any
	if in.Scope == "inprogress" || in.Scope == "recent" {
		params := url.Values{
			"classification": {in.Scope},
			"limit":          {"0"},
			"offset":         {"0"},
		}
		if raw, err := p.client.CallWS(ctx, "core_course_get_enrolled_courses_by_timeline_classification", params); err == nil {
			var obj struct {
				Courses []map[string]any `json:"courses"`
			}
			if json.Unmarshal(raw, &obj) == nil && len(obj.Courses) > 0 {
				rawCourses = obj.Courses
			}
		}
	}

	if len(rawCourses) == 0 {
		caps, err := p.client.ProbeCapabilities(ctx, false)
		if err != nil {
			return nil, "wstoken", false, err
		}
		raw, err := p.client.CallWS(ctx, "core_enrol_get_users_courses", url.Values{
			"userid":          {strconv.FormatInt(caps.UserID, 10)},
			"returnusercount": {"0"},
		})
		if err != nil {
			return nil, "wstoken", false, err
		}
		if err := json.Unmarshal(raw, &rawCourses); err != nil {
			return nil, "wstoken", false, fmt.Errorf("parse courses: %w", err)
		}
	}

	out := make([]map[string]any, 0, len(rawCourses))
	seen := make(map[int64]bool)
	for _, c := range rawCourses {
		id := asInt64(c["id"])
		if id <= 1 || seen[id] {
			continue
		}
		if asBool(c["hidden"]) {
			continue
		}
		seen[id] = true
		item := map[string]any{
			"id":        id,
			"fullName":  firstNonEmpty(asString(c["fullname"]), asString(c["displayname"])),
			"shortName": asString(c["shortname"]),
			"startdate": TimeInfo(asInt64(c["startdate"])),
			"enddate":   TimeInfo(asInt64(c["enddate"])),
			"hidden":    false,
		}
		if cat, ok := c["coursecategory"]; ok {
			item["category"] = cat
		} else if cat, ok := c["category"]; ok {
			item["category"] = cat
		}
		if prog, ok := c["progress"]; ok {
			item["progress"] = prog
		}
		out = append(out, item)
		if len(out) >= in.Limit {
			break
		}
	}
	return map[string]any{"courses": out, "count": len(out)}, "wstoken", false, nil
}

func handleCourseContents(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		CourseID     int64    `json:"courseid"`
		IncludeFiles *bool    `json:"includeFiles"`
		Modules      []string `json:"modules"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.CourseID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "courseid 必须为正整数"}
	}
	includeFiles := true
	if in.IncludeFiles != nil {
		includeFiles = *in.IncludeFiles
	}
	modFilter := make(map[string]bool)
	for _, m := range in.Modules {
		modFilter[strings.ToLower(m)] = true
	}

	raw, err := p.client.CallWS(ctx, "core_course_get_contents", url.Values{
		"courseid": {strconv.FormatInt(in.CourseID, 10)},
	})
	if err != nil {
		return nil, "wstoken", false, err
	}

	var sections []map[string]any
	if err := json.Unmarshal(raw, &sections); err != nil {
		return nil, "wstoken", false, fmt.Errorf("parse course contents: %w", err)
	}

	outSections := make([]map[string]any, 0, len(sections))
	for _, sec := range sections {
		mods, _ := sec["modules"].([]any)
		outMods := make([]map[string]any, 0, len(mods))
		for _, mRaw := range mods {
			m, _ := mRaw.(map[string]any)
			if m == nil {
				continue
			}
			modName := strings.ToLower(asString(m["modname"]))
			if len(modFilter) > 0 && !modFilter[modName] {
				continue
			}
			entry := map[string]any{
				"id":       asInt64(m["id"]),
				"cmid":     asInt64(m["id"]),
				"modname":  modName,
				"instance": asInt64(m["instance"]),
				"name":     asString(m["name"]),
				"url":      StripTokenFromURL(asString(m["url"])),
				"visible":  asInt64(m["visible"]) != 0,
			}
			if includeFiles {
				contents, _ := m["contents"].([]any)
				files := make([]map[string]any, 0, len(contents))
				for _, fRaw := range contents {
					f, _ := fRaw.(map[string]any)
					if f == nil {
						continue
					}
					ft := asString(f["type"])
					if ft != "" && ft != "file" {
						continue
					}
					files = append(files, map[string]any{
						"filename":     asString(f["filename"]),
						"filepath":     asString(f["filepath"]),
						"filesize":     asInt64(f["filesize"]),
						"mimetype":     asString(f["mimetype"]),
						"timemodified": TimeInfo(asInt64(f["timemodified"])),
						"fileurl":      StripTokenFromURL(asString(f["fileurl"])),
					})
				}
				entry["files"] = files
			}
			outMods = append(outMods, entry)
		}
		outSections = append(outSections, map[string]any{
			"id":      asInt64(sec["id"]),
			"name":    asString(sec["name"]),
			"summary": PlainText(asString(sec["summary"])),
			"modules": outMods,
		})
	}
	return map[string]any{"courseid": in.CourseID, "sections": outSections}, "wstoken", false, nil
}

func handleAssignments(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		CourseIDs         []int64 `json:"courseids"`
		IncludeSubmission *bool   `json:"includeSubmission"`
		Status            string  `json:"status"`
	}
	_ = json.Unmarshal(args, &in)
	includeSub := true
	if in.IncludeSubmission != nil {
		includeSub = *in.IncludeSubmission
	}
	if in.Status == "" {
		in.Status = "all"
	}

	courseIDs, names, _, err := p.resolveCourseIDs(ctx, in.CourseIDs)
	if err != nil {
		return nil, "wstoken", false, err
	}
	if len(courseIDs) == 0 {
		return map[string]any{"assignments": []map[string]any{}, "count": 0}, "wstoken", false, nil
	}

	params := url.Values{}
	for i, id := range courseIDs {
		params.Set(fmt.Sprintf("courseids[%d]", i), strconv.FormatInt(id, 10))
	}
	raw, err := p.client.CallWS(ctx, "mod_assign_get_assignments", params)
	if err != nil {
		return nil, "wstoken", false, err
	}

	var root struct {
		Courses []map[string]any `json:"courses"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "wstoken", false, fmt.Errorf("parse assignments: %w", err)
	}

	items := make([]map[string]any, 0)
	for _, c := range root.Courses {
		cid := asInt64(c["id"])
		cname := firstNonEmpty(names[cid], asString(c["fullname"]))
		assigns, _ := c["assignments"].([]any)
		for _, aRaw := range assigns {
			a, _ := aRaw.(map[string]any)
			if a == nil {
				continue
			}
			aid := asInt64(a["id"])
			if aid <= 0 {
				continue
			}
			atts := extractAttachments(a)
			entry := map[string]any{
				"id":                      aid,
				"cmid":                    asInt64(a["cmid"]),
				"courseId":                cid,
				"courseName":              cname,
				"name":                    asString(a["name"]),
				"intro":                   PlainText(asString(a["intro"])),
				"duedate":                 TimeInfo(asInt64(a["duedate"])),
				"allowsubmissionsfromdate": TimeInfo(asInt64(a["allowsubmissionsfromdate"])),
				"cutoffdate":              TimeInfo(asInt64(a["cutoffdate"])),
				"timelimit":               asInt64(a["timelimit"]),
				"attachments":             atts,
			}
			items = append(items, entry)
		}
	}

	if includeSub && len(items) > 0 {
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for i := range items {
			i := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				aid := asInt64(items[i]["id"])
				subRaw, err := p.client.CallWS(ctx, "mod_assign_get_submission_status", url.Values{
					"assignid": {strconv.FormatInt(aid, 10)},
				})
				if err != nil {
					return
				}
				items[i]["submission"] = parseSubmissionSummary(subRaw)
			}()
		}
		wg.Wait()
	}

	filtered := make([]map[string]any, 0, len(items))
	for _, it := range items {
		sub, _ := it["submission"].(map[string]any)
		submitted := sub != nil && asBool(sub["submitted"])
		graded := sub != nil && asBool(sub["graded"])
		switch in.Status {
		case "unsubmitted":
			if submitted {
				continue
			}
		case "submitted":
			if !submitted {
				continue
			}
		case "graded":
			if !graded {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	sort.Slice(filtered, func(i, j int) bool {
		di := asInt64(filtered[i]["duedate"].(map[string]any)["epoch"])
		dj := asInt64(filtered[j]["duedate"].(map[string]any)["epoch"])
		if di == 0 {
			di = 1<<62 - 1
		}
		if dj == 0 {
			dj = 1<<62 - 1
		}
		return di < dj
	})

	return map[string]any{"assignments": filtered, "count": len(filtered)}, "wstoken", false, nil
}

func handleAssignmentDetail(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		AssignID int64 `json:"assignid"`
		UserID   int64 `json:"userid"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.AssignID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "assignid 必须为正整数"}
	}

	params := url.Values{"assignid": {strconv.FormatInt(in.AssignID, 10)}}
	if in.UserID > 0 {
		params.Set("userid", strconv.FormatInt(in.UserID, 10))
	}
	raw, err := p.client.CallWS(ctx, "mod_assign_get_submission_status", params)
	if err != nil {
		return nil, "wstoken", false, err
	}

	var statusObj map[string]any
	if err := json.Unmarshal(raw, &statusObj); err != nil {
		return nil, "wstoken", false, fmt.Errorf("parse submission status: %w", err)
	}

	meta := p.findAssignmentMeta(ctx, in.AssignID)
	lastAttempt, _ := statusObj["lastattempt"].(map[string]any)
	feedback, _ := statusObj["feedback"].(map[string]any)

	var fbOut map[string]any
	if feedback != nil {
		fbOut = map[string]any{
			"grade":           feedback["grade"],
			"gradefordisplay": PlainText(asString(feedback["gradefordisplay"])),
			"feedbacktext":    PlainText(asString(feedback["feedbacktext"])),
		}
	}

	return map[string]any{
		"assignment":  meta,
		"lastattempt": lastAttempt,
		"feedback":    fbOut,
		"config": map[string]any{
			"requiresubmissionstatement":  asBool(meta["requiresubmissionstatement"]),
			"preventsubmissionnotingroup": asBool(meta["preventsubmissionnotingroup"]),
		},
		"submissionSummary": parseSubmissionSummary(raw),
	}, "wstoken", false, nil
}

func (p *MoodleMCPPlugin) findAssignmentMeta(ctx context.Context, assignID int64) map[string]any {
	raw, err := p.client.CallWS(ctx, "mod_assign_get_assignments", nil)
	if err != nil {
		return map[string]any{"id": assignID}
	}
	var root struct {
		Courses []map[string]any `json:"courses"`
	}
	if json.Unmarshal(raw, &root) != nil {
		return map[string]any{"id": assignID}
	}
	for _, c := range root.Courses {
		cname := asString(c["fullname"])
		cid := asInt64(c["id"])
		assigns, _ := c["assignments"].([]any)
		for _, aRaw := range assigns {
			a, _ := aRaw.(map[string]any)
			if asInt64(a["id"]) == assignID {
				return map[string]any{
					"id":                          assignID,
					"cmid":                        asInt64(a["cmid"]),
					"courseId":                    cid,
					"courseName":                  cname,
					"name":                        asString(a["name"]),
					"intro":                       PlainText(asString(a["intro"])),
					"duedate":                     TimeInfo(asInt64(a["duedate"])),
					"cutoffdate":                  TimeInfo(asInt64(a["cutoffdate"])),
					"requiresubmissionstatement":  asBool(a["requiresubmissionstatement"]),
					"preventsubmissionnotingroup": asBool(a["preventsubmissionnotingroup"]),
					"attachments":                 extractAttachments(a),
				}
			}
		}
	}
	return map[string]any{"id": assignID}
}

func handleQuizzes(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		CourseIDs []int64 `json:"courseids"`
	}
	_ = json.Unmarshal(args, &in)
	courseIDs, names, _, err := p.resolveCourseIDs(ctx, in.CourseIDs)
	if err != nil {
		return nil, "wstoken", false, err
	}
	params := url.Values{}
	for i, id := range courseIDs {
		params.Set(fmt.Sprintf("courseids[%d]", i), strconv.FormatInt(id, 10))
	}
	raw, err := p.client.CallWS(ctx, "mod_quiz_get_quizzes_by_courses", params)
	if err != nil {
		return nil, "wstoken", false, err
	}
	var root struct {
		Quizzes []map[string]any `json:"quizzes"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "wstoken", false, err
	}
	out := make([]map[string]any, 0, len(root.Quizzes))
	for _, q := range root.Quizzes {
		cid := asInt64(q["course"])
		out = append(out, map[string]any{
			"id":                 asInt64(q["id"]),
			"cmid":               asInt64(q["coursemodule"]),
			"courseId":           cid,
			"courseName":         firstNonEmpty(names[cid], asString(q["coursename"])),
			"name":               asString(q["name"]),
			"intro":              PlainText(asString(q["intro"])),
			"timeopen":           TimeInfo(asInt64(q["timeopen"])),
			"timeclose":          TimeInfo(asInt64(q["timeclose"])),
			"timelimit":          asInt64(q["timelimit"]),
			"attempts":           asInt64(q["attempts"]),
			"grademethod":        q["grademethod"],
			"preferredbehaviour": asString(q["preferredbehaviour"]),
		})
	}
	return map[string]any{"quizzes": out, "count": len(out)}, "wstoken", false, nil
}

func handleQuizAttempts(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		QuizID int64  `json:"quizid"`
		UserID int64  `json:"userid"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.QuizID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "quizid 必须为正整数"}
	}
	params := url.Values{"quizid": {strconv.FormatInt(in.QuizID, 10)}}
	if in.UserID > 0 {
		params.Set("userid", strconv.FormatInt(in.UserID, 10))
	}
	if in.Status != "" {
		params.Set("status", in.Status)
	}
	raw, err := p.client.CallWS(ctx, "mod_quiz_get_user_attempts", params)
	if err != nil {
		return nil, "wstoken", false, err
	}
	var root struct {
		Attempts []map[string]any `json:"attempts"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "wstoken", false, err
	}
	out := make([]map[string]any, 0, len(root.Attempts))
	for _, a := range root.Attempts {
		out = append(out, map[string]any{
			"id":            asInt64(a["id"]),
			"attempt":       asInt64(a["attempt"]),
			"state":         asString(a["state"]),
			"timestart":     TimeInfo(asInt64(a["timestart"])),
			"timefinish":    TimeInfo(asInt64(a["timefinish"])),
			"timemodified":  TimeInfo(asInt64(a["timemodified"])),
			"sumgrades":     a["sumgrades"],
			"grade":         a["grade"],
			"gradedattempt": a["gradedattempt"],
		})
	}
	return map[string]any{"quizid": in.QuizID, "attempts": out, "count": len(out)}, "wstoken", false, nil
}

func handleAnnouncements(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		CourseIDs []int64 `json:"courseids"`
		Limit     int     `json:"limit"`
	}
	_ = json.Unmarshal(args, &in)
	if in.Limit <= 0 {
		in.Limit = 20
	}
	if in.Limit > 40 {
		in.Limit = 40
	}

	courseIDs, names, _, err := p.resolveCourseIDs(ctx, in.CourseIDs)
	if err != nil {
		return nil, "wstoken", false, err
	}
	params := url.Values{}
	for i, id := range courseIDs {
		params.Set(fmt.Sprintf("courseids[%d]", i), strconv.FormatInt(id, 10))
	}
	forumsRaw, err := p.client.CallWS(ctx, "mod_forum_get_forums_by_courses", params)
	if err != nil {
		return nil, "wstoken", false, err
	}
	var forums []map[string]any
	if err := json.Unmarshal(forumsRaw, &forums); err != nil {
		return nil, "wstoken", false, err
	}

	var news, others []map[string]any
	for _, f := range forums {
		if strings.EqualFold(asString(f["type"]), "news") {
			news = append(news, f)
		} else {
			others = append(others, f)
		}
	}
	targets := news
	if len(targets) == 0 {
		targets = others
	}
	if len(targets) > 12 {
		targets = targets[:12]
	}

	out := make([]map[string]any, 0)
	for _, f := range targets {
		fid := asInt64(f["id"])
		cid := asInt64(f["course"])
		if fid <= 0 {
			continue
		}
		dRaw, err := p.client.CallWS(ctx, "mod_forum_get_forum_discussions", url.Values{
			"forumid": {strconv.FormatInt(fid, 10)},
			"page":    {"0"},
			"perpage": {"10"},
		})
		if err != nil {
			continue
		}
		var dRoot struct {
			Discussions []map[string]any `json:"discussions"`
		}
		if json.Unmarshal(dRaw, &dRoot) != nil {
			continue
		}
		for _, d := range dRoot.Discussions {
			id := asInt64(d["discussion"])
			if id == 0 {
				id = asInt64(d["id"])
			}
			out = append(out, map[string]any{
				"id":           id,
				"courseId":     cid,
				"courseName":   names[cid],
				"forumId":      fid,
				"name":         firstNonEmpty(asString(d["name"]), asString(d["subject"])),
				"userfullname": asString(d["userfullname"]),
				"created":      TimeInfo(asInt64(d["created"])),
				"modified":     TimeInfo(asInt64(d["timemodified"])),
				"message":      TruncateRunes(PlainText(asString(d["message"])), 600),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ci := asInt64(out[i]["created"].(map[string]any)["epoch"])
		cj := asInt64(out[j]["created"].(map[string]any)["epoch"])
		return ci > cj
	})
	if len(out) > in.Limit {
		out = out[:in.Limit]
	}
	return map[string]any{"announcements": out, "count": len(out)}, "wstoken", false, nil
}

func handleForumDiscussions(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		ForumID int64 `json:"forumid"`
		Page    int   `json:"page"`
		PerPage int   `json:"perpage"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.ForumID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "forumid 必须为正整数"}
	}
	if in.PerPage <= 0 {
		in.PerPage = 10
	}
	if in.PerPage > 50 {
		in.PerPage = 50
	}
	raw, err := p.client.CallWS(ctx, "mod_forum_get_forum_discussions", url.Values{
		"forumid": {strconv.FormatInt(in.ForumID, 10)},
		"page":    {strconv.Itoa(in.Page)},
		"perpage": {strconv.Itoa(in.PerPage)},
	})
	if err != nil {
		return nil, "wstoken", false, err
	}
	var root struct {
		Discussions []map[string]any `json:"discussions"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "wstoken", false, err
	}
	out := make([]map[string]any, 0, len(root.Discussions))
	for _, d := range root.Discussions {
		id := asInt64(d["discussion"])
		if id == 0 {
			id = asInt64(d["id"])
		}
		out = append(out, map[string]any{
			"id":           id,
			"name":         firstNonEmpty(asString(d["name"]), asString(d["subject"])),
			"userfullname": asString(d["userfullname"]),
			"created":      TimeInfo(asInt64(d["created"])),
			"modified":     TimeInfo(asInt64(d["timemodified"])),
			"numreplies":   asInt64(d["numreplies"]),
			"unread":       d["numunread"],
			"message":      PlainText(asString(d["message"])),
		})
	}
	return map[string]any{
		"forum":       map[string]any{"id": in.ForumID},
		"discussions": out,
		"count":       len(out),
	}, "wstoken", false, nil
}

func handleForumPosts(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		DiscussionID  int64  `json:"discussionid"`
		SortBy        string `json:"sortby"`
		SortDirection string `json:"sortdirection"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.DiscussionID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "discussionid 必须为正整数"}
	}
	params := url.Values{"discussionid": {strconv.FormatInt(in.DiscussionID, 10)}}
	if in.SortBy != "" {
		params.Set("sortby", in.SortBy)
	}
	if in.SortDirection != "" {
		params.Set("sortdirection", in.SortDirection)
	}
	raw, err := p.client.CallWS(ctx, "mod_forum_get_discussion_posts", params)
	if err != nil {
		return nil, "wstoken", false, err
	}
	var root struct {
		Posts []map[string]any `json:"posts"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, "wstoken", false, err
	}
	out := make([]map[string]any, 0, len(root.Posts))
	for _, post := range root.Posts {
		authorName := ""
		authorID := asInt64(post["userid"])
		if a, ok := post["author"].(map[string]any); ok {
			authorName = asString(a["fullname"])
			if authorID == 0 {
				authorID = asInt64(a["id"])
			}
		}
		out = append(out, map[string]any{
			"id":        asInt64(post["id"]),
			"parent":    asInt64(post["parentid"]),
			"userid":    authorID,
			"fullname":  firstNonEmpty(authorName, asString(post["userfullname"])),
			"created":   TimeInfo(asInt64(post["timecreated"])),
			"modified":  TimeInfo(asInt64(post["timemodified"])),
			"subject":   asString(post["subject"]),
			"message":   PlainText(asString(post["message"])),
			"isdeleted": asBool(post["isdeleted"]),
			"hasparent": asBool(post["hasparent"]),
		})
	}
	return map[string]any{"discussionid": in.DiscussionID, "posts": out, "count": len(out)}, "wstoken", false, nil
}

func handleMessages(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		ConversationID int64 `json:"conversationid"`
		UserID         int64 `json:"userid"`
		Limit          int   `json:"limit"`
		UnreadOnly     bool  `json:"unreadOnly"`
	}
	_ = json.Unmarshal(args, &in)
	if in.Limit <= 0 {
		in.Limit = 20
	}
	if in.Limit > 50 {
		in.Limit = 50
	}

	userID := in.UserID
	if userID == 0 {
		if caps, err := p.client.ProbeCapabilities(ctx, false); err == nil {
			userID = caps.UserID
		}
	}

	if in.ConversationID > 0 {
		wsParams := url.Values{
			"currentuserid": {strconv.FormatInt(userID, 10)},
			"convid":        {strconv.FormatInt(in.ConversationID, 10)},
			"limitnum":      {strconv.Itoa(in.Limit)},
		}
		ajaxArgs := map[string]any{
			"currentuserid": userID,
			"convid":        in.ConversationID,
			"limitnum":      in.Limit,
		}
		raw, src, err := p.callWithFallback(ctx, "core_message_get_conversation_messages", wsParams, ajaxArgs)
		if err != nil {
			return nil, src, false, err
		}
		var root struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.Unmarshal(raw, &root); err != nil {
			return nil, src, false, err
		}
		msgs := make([]map[string]any, 0, len(root.Messages))
		for _, m := range root.Messages {
			msgs = append(msgs, map[string]any{
				"id":          asInt64(m["id"]),
				"useridfrom":  asInt64(m["useridfrom"]),
				"fullname":    asString(m["userfromfullname"]),
				"text":        PlainText(asString(m["text"])),
				"timecreated": TimeInfo(asInt64(m["timecreated"])),
				"timeread":    TimeInfo(asInt64(m["timeread"])),
			})
		}
		return map[string]any{"conversationid": in.ConversationID, "messages": msgs, "count": len(msgs)}, src, false, nil
	}

	wsParams := url.Values{
		"userid":   {strconv.FormatInt(userID, 10)},
		"limitnum": {strconv.Itoa(in.Limit)},
	}
	ajaxArgs := map[string]any{
		"userid":   userID,
		"limitnum": in.Limit,
	}
	raw, src, err := p.callWithFallback(ctx, "core_message_get_conversations", wsParams, ajaxArgs)
	if err == nil {
		var root struct {
			Conversations []map[string]any `json:"conversations"`
		}
		if json.Unmarshal(raw, &root) == nil {
			convs := make([]map[string]any, 0, len(root.Conversations))
			for _, cv := range root.Conversations {
				unread := asInt64(cv["unreadcount"])
				if in.UnreadOnly && unread == 0 {
					continue
				}
				lastMsg := ""
				if msgs, ok := cv["messages"].([]any); ok && len(msgs) > 0 {
					if m0, ok := msgs[0].(map[string]any); ok {
						lastMsg = PlainText(asString(m0["text"]))
					}
				}
				convs = append(convs, map[string]any{
					"id":          asInt64(cv["id"]),
					"name":        asString(cv["name"]),
					"isgroup":     asInt64(cv["type"]) == 2,
					"unreadcount": unread,
					"lastmessage": lastMsg,
				})
			}
			return map[string]any{"conversations": convs, "count": len(convs)}, src, false, nil
		}
	}

	// Fallback to core_message_get_messages.
	readFlag := "0"
	if in.UnreadOnly {
		readFlag = "0"
	} else {
		readFlag = "1"
	}
	raw2, src2, err2 := p.callWithFallback(ctx, "core_message_get_messages", url.Values{
		"useridto": {strconv.FormatInt(userID, 10)},
		"type":     {"conversations"},
		"read":     {readFlag},
		"limitnum": {strconv.Itoa(in.Limit)},
	}, map[string]any{
		"useridto": userID,
		"type":     "conversations",
		"read":     0,
		"limitnum": in.Limit,
	})
	if err2 != nil {
		return nil, src2, false, err2
	}
	var root2 struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(raw2, &root2); err != nil {
		return nil, src2, false, err
	}
	return map[string]any{"messages": root2.Messages, "count": len(root2.Messages)}, src2, false, nil
}

func handleUpcoming(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		Days int `json:"days"`
	}
	_ = json.Unmarshal(args, &in)
	if in.Days <= 0 {
		in.Days = 14
	}
	if in.Days > 60 {
		in.Days = 60
	}
	now := p.client.now().Unix()
	end := now + int64(in.Days)*86400

	items := make([]map[string]any, 0)

	if res, _, _, err := handleAssignments(ctx, p, json.RawMessage(`{"includeSubmission":true}`)); err == nil {
		if m, ok := res.(map[string]any); ok {
			if list, ok := m["assignments"].([]map[string]any); ok {
				for _, a := range list {
					due := asInt64(a["duedate"].(map[string]any)["epoch"])
					if due < now || due > end {
						continue
					}
					sub, _ := a["submission"].(map[string]any)
					items = append(items, map[string]any{
						"kind":         "assignment",
						"id":           a["id"],
						"title":        a["name"],
						"courseId":     a["courseId"],
						"courseName":   a["courseName"],
						"due":          TimeInfo(due),
						"remainingSec": due - now,
						"submitted":    sub != nil && asBool(sub["submitted"]),
					})
				}
			}
		}
	}

	if res, _, _, err := handleQuizzes(ctx, p, json.RawMessage(`{}`)); err == nil {
		if m, ok := res.(map[string]any); ok {
			if list, ok := m["quizzes"].([]map[string]any); ok {
				for _, q := range list {
					due := asInt64(q["timeclose"].(map[string]any)["epoch"])
					if due < now || due > end {
						continue
					}
					items = append(items, map[string]any{
						"kind":         "quiz",
						"id":           q["id"],
						"title":        q["name"],
						"courseId":     q["courseId"],
						"courseName":   q["courseName"],
						"due":          TimeInfo(due),
						"remainingSec": due - now,
					})
				}
			}
		}
	}

	evArgs, _ := json.Marshal(map[string]any{
		"timesortfrom": now,
		"timesortto":   end,
		"limit":        30,
	})
	if res, _, _, err := handleCalendarEvents(ctx, p, evArgs); err == nil {
		if m, ok := res.(map[string]any); ok {
			if list, ok := m["events"].([]map[string]any); ok {
				for _, e := range list {
					due := asInt64(e["timestart"].(map[string]any)["epoch"])
					if due < now || due > end {
						continue
					}
					items = append(items, map[string]any{
						"kind":         "event",
						"id":           e["id"],
						"title":        e["name"],
						"courseId":     e["courseid"],
						"due":          TimeInfo(due),
						"remainingSec": due - now,
					})
				}
			}
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return asInt64(items[i]["remainingSec"]) < asInt64(items[j]["remainingSec"])
	})
	return map[string]any{"items": items, "days": in.Days, "count": len(items)}, "wstoken", false, nil
}

func handleCalendarEvents(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		TimeSortFrom int64 `json:"timesortfrom"`
		TimeSortTo   int64 `json:"timesortto"`
		Limit        int   `json:"limit"`
	}
	_ = json.Unmarshal(args, &in)
	if in.Limit <= 0 {
		in.Limit = 20
	}
	if in.Limit > 50 {
		in.Limit = 50
	}
	if in.TimeSortFrom == 0 {
		in.TimeSortFrom = p.client.now().Unix()
	}

	params := url.Values{
		"timesortfrom": {strconv.FormatInt(in.TimeSortFrom, 10)},
		"limitnum":     {strconv.Itoa(in.Limit)},
	}
	if in.TimeSortTo > 0 {
		params.Set("timesortto", strconv.FormatInt(in.TimeSortTo, 10))
	}

	var events []map[string]any
	raw, err := p.client.CallWS(ctx, "core_calendar_get_action_events_by_timesort", params)
	if err == nil {
		var root struct {
			Events []map[string]any `json:"events"`
		}
		if json.Unmarshal(raw, &root) == nil {
			events = root.Events
		}
	} else {
		// Fallback to core_calendar_get_calendar_events.
		fb := url.Values{"events[timestart]": {strconv.FormatInt(in.TimeSortFrom, 10)}}
		if in.TimeSortTo > 0 {
			fb.Set("events[timeend]", strconv.FormatInt(in.TimeSortTo, 10))
		}
		raw2, err2 := p.client.CallWS(ctx, "core_calendar_get_calendar_events", fb)
		if err2 != nil {
			return nil, "wstoken", false, err2
		}
		var root2 struct {
			Events []map[string]any `json:"events"`
		}
		if json.Unmarshal(raw2, &root2) == nil {
			events = root2.Events
		}
	}

	out := make([]map[string]any, 0, len(events))
	for _, ev := range events {
		cid := asInt64(ev["courseid"])
		if cid == 0 {
			if cObj, ok := ev["course"].(map[string]any); ok {
				cid = asInt64(cObj["id"])
			}
		}
		out = append(out, map[string]any{
			"id":           asInt64(ev["id"]),
			"name":         asString(ev["name"]),
			"description":  PlainText(asString(ev["description"])),
			"eventtype":    asString(ev["eventtype"]),
			"timestart":    TimeInfo(asInt64(ev["timestart"])),
			"timeduration": asInt64(ev["timeduration"]),
			"courseid":     cid,
			"location":     asString(ev["location"]),
			"url":          StripTokenFromURL(asString(ev["url"])),
		})
	}
	return map[string]any{"events": out, "count": len(out)}, "wstoken", false, nil
}

func handleGrades(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		CourseID int64 `json:"courseid"`
	}
	_ = json.Unmarshal(args, &in)

	var courseIDs []int64
	names := make(map[int64]string)
	if in.CourseID > 0 {
		courseIDs = []int64{in.CourseID}
	} else {
		var err error
		courseIDs, names, _, err = p.resolveCourseIDs(ctx, nil)
		if err != nil {
			return nil, "wstoken", false, err
		}
	}

	caps, _ := p.client.ProbeCapabilities(ctx, false)
	userID := int64(0)
	if caps != nil {
		userID = caps.UserID
	}

	coursesOut := make([]map[string]any, 0, len(courseIDs))
	for _, cid := range courseIDs {
		params := url.Values{
			"courseid": {strconv.FormatInt(cid, 10)},
		}
		if userID > 0 {
			params.Set("userids[0]", strconv.FormatInt(userID, 10))
		}
		raw, err := p.client.CallWS(ctx, "core_grades_get_grades", params)
		if err == nil {
			var root struct {
				Items []map[string]any `json:"items"`
			}
			if json.Unmarshal(raw, &root) == nil {
				coursesOut = append(coursesOut, map[string]any{
					"courseid":   cid,
					"courseName": names[cid],
					"gradeitems": root.Items,
				})
				continue
			}
		}
		// Fallback to assignment submission feedbacks for this course.
		aArgs, _ := json.Marshal(map[string]any{"courseids": []int64{cid}, "includeSubmission": true})
		assignRes, _, _, err2 := handleAssignments(ctx, p, aArgs)
		if err2 != nil {
			continue
		}
		var ag []map[string]any
		if m, ok := assignRes.(map[string]any); ok {
			if list, ok := m["assignments"].([]map[string]any); ok {
				for _, a := range list {
					sub, _ := a["submission"].(map[string]any)
					if sub == nil {
						continue
					}
					ag = append(ag, map[string]any{
						"assignid": a["id"],
						"name":     a["name"],
						"grade":    sub["grade"],
					})
				}
			}
		}
		coursesOut = append(coursesOut, map[string]any{
			"courseid":    cid,
			"courseName":  names[cid],
			"assignments": ag,
		})
	}
	return map[string]any{"courses": coursesOut, "count": len(coursesOut)}, "wstoken", false, nil
}

// --- Write Tool Handlers (W1 - W6) ---

func handleDraftUpload(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		FileName      string `json:"filename"`
		ContentBase64 string `json:"content_base64"`
		LocalPath     string `json:"local_path"`
		MimeType      string `json:"mimetype"`
		FileArea      string `json:"filearea"`
		ItemID        int64  `json:"itemid"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "参数解析失败"}
	}
	if (in.ContentBase64 == "") == (in.LocalPath == "") {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "content_base64 与 local_path 必须且只能提供一个"}
	}

	var data []byte
	if in.ContentBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(in.ContentBase64)
		if err != nil {
			return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "content_base64 不是有效的 Base64 编码"}
		}
		data = decoded
	} else {
		rootDir := p.downloadDir()
		safePath, err := SafeLocalPath(rootDir, in.LocalPath)
		if err != nil {
			return nil, "wstoken", false, &toolCallError{code: ErrCodeUploadRejected, message: err.Error(), hint: "local_path 必须位于已授权目录内"}
		}
		b, err := os.ReadFile(safePath)
		if err != nil {
			return nil, "wstoken", false, &toolCallError{code: ErrCodeUploadRejected, message: "无法读取本地文件"}
		}
		data = b
	}

	maxBytes := p.effectiveMaxUploadBytes()
	if err := ValidateUploadFile(in.FileName, int64(len(data)), maxBytes); err != nil {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeUploadRejected, message: err.Error()}
	}
	if in.FileArea == "" {
		in.FileArea = "draft"
	}
	if in.MimeType == "" {
		in.MimeType = "application/octet-stream"
	}

	var res *UploadResult
	var err error
	if p.client.hasWSToken() {
		caps := p.client.CachedCapabilities()
		canWSUpload := caps == nil || caps.UserCanManageOwnFiles
		if canWSUpload {
			res, err = p.client.UploadDraftWS(ctx, in.FileName, in.MimeType, data, in.FileArea, in.ItemID)
		}
		if (err != nil || !canWSUpload) && p.client.hasSSOCapability() {
			res, err = p.client.UploadDraftSSO(ctx, in.FileName, in.MimeType, data, in.FileArea, in.ItemID, 0)
		}
	} else if p.client.hasSSOCapability() {
		res, err = p.client.UploadDraftSSO(ctx, in.FileName, in.MimeType, data, in.FileArea, in.ItemID, 0)
	} else {
		return nil, "unavailable", false, &toolCallError{code: ErrCodeUnavailable, message: "无可用上传通道"}
	}
	if err != nil {
		return nil, "wstoken", false, err
	}

	p.recordDraftFile(res.ItemID, res.FileName)
	return map[string]any{
		"itemid":   res.ItemID,
		"filename": res.FileName,
		"filesize": res.FileSize,
		"sha256":   res.SHA256,
		"mimetype": res.MimeType,
	}, res.Source, false, nil
}

func handleSaveSubmission(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		AssignID     int64   `json:"assignid"`
		OnlineText   string  `json:"online_text"`
		DraftItemIDs []int64 `json:"draft_itemids"`
		Files        []struct {
			ItemID   int64  `json:"itemid"`
			FileName string `json:"filename"`
		} `json:"files"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.AssignID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "assignid 必须为正整数"}
	}

	params := url.Values{
		"assignid": {strconv.FormatInt(in.AssignID, 10)},
	}
	plugindata := map[string]any{}

	if in.OnlineText != "" {
		params.Set("plugindata[onlinetext_editor][text]", in.OnlineText)
		params.Set("plugindata[onlinetext_editor][format]", "1")
		params.Set("plugindata[onlinetext_editor][itemid]", "0")
		plugindata["onlinetext_editor"] = map[string]any{
			"text":   in.OnlineText,
			"format": 1,
			"itemid": 0,
		}
	}

	savedFiles := make([]map[string]any, 0)
	var fileManagerItemID int64
	for _, f := range in.Files {
		if f.ItemID > 0 {
			fileManagerItemID = f.ItemID
			name := f.FileName
			if name == "" {
				name = p.lookupDraftFile(f.ItemID)
			}
			savedFiles = append(savedFiles, map[string]any{"itemid": f.ItemID, "filename": name})
		}
	}
	for _, id := range in.DraftItemIDs {
		if id > 0 {
			if fileManagerItemID == 0 {
				fileManagerItemID = id
			}
			savedFiles = append(savedFiles, map[string]any{"itemid": id, "filename": p.lookupDraftFile(id)})
		}
	}
	if fileManagerItemID > 0 {
		params.Set("plugindata[files_filemanager]", strconv.FormatInt(fileManagerItemID, 10))
		plugindata["files_filemanager"] = fileManagerItemID
	}

	ajaxArgs := map[string]any{
		"assignmentid": in.AssignID,
		"plugindata":   plugindata,
	}

	_, src, err := p.callWithFallback(ctx, "mod_assign_save_submission", params, ajaxArgs)
	if err != nil {
		return nil, src, false, err
	}

	return map[string]any{
		"submitted":        false,
		"submissionStatus": "draft",
		"timemodified":     TimeInfo(p.client.now().Unix()),
		"saved": map[string]any{
			"onlineTextLen": len([]rune(in.OnlineText)),
			"files":         savedFiles,
		},
	}, src, false, nil
}

func handleSubmitAssignment(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		AssignID                  int64  `json:"assignid"`
		DryRun                    *bool  `json:"dry_run"`
		ConfirmToken              string `json:"confirm_token"`
		AcceptSubmissionStatement bool   `json:"acceptsubmissionstatement"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.AssignID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "assignid 必须为正整数"}
	}

	// Fetch current assignment metadata & saved draft digest.
	meta := p.findAssignmentMeta(ctx, in.AssignID)
	draftDigest, draftFiles, draftTextLen, err := p.computeAssignmentDraftDigest(ctx, in.AssignID)
	if err != nil {
		return nil, "wstoken", false, err
	}

	cutoff := int64(0)
	if cm, ok := meta["cutoffdate"].(map[string]any); ok {
		cutoff = asInt64(cm["epoch"])
	}
	due := int64(0)
	if dm, ok := meta["duedate"].(map[string]any); ok {
		due = asInt64(dm["epoch"])
	}
	now := p.client.now().Unix()
	overdue := (cutoff > 0 && now > cutoff) || (due > 0 && now > due)

	target := strconv.FormatInt(in.AssignID, 10)
	needDryRun := p.shouldDryRun(in.DryRun, in.ConfirmToken)

	if needDryRun {
		if p.writeMode() == WriteModeAllow && in.DryRun != nil && !*in.DryRun {
			if !in.AcceptSubmissionStatement {
				return nil, "wstoken", false, &toolCallError{
					code:    ErrCodeInvalidArgs,
					message: "免确认模式下正式提交仍需 acceptsubmissionstatement=true",
				}
			}
		} else {
			plan := map[string]any{
				"action":         "submit_for_grading",
				"assignid":       in.AssignID,
				"assignmentName": meta["name"],
				"courseName":     meta["courseName"],
				"duedate":        meta["duedate"],
				"overdue":        overdue,
				"draftDigest":    draftDigest,
				"draftTextLen":   draftTextLen,
				"draftFiles":     draftFiles,
				"targetFunction": "mod_assign_submit_for_grading",
			}
			return p.issueConfirmPlan("moodle_assignment_submit", target, draftDigest, plan, "确认提交作业")
		}
	}

	if in.ConfirmToken != "" {
		if _, errCode, vErr := p.confirms.VerifyAndConsume(in.ConfirmToken, "moodle_assignment_submit", target, draftDigest); vErr != nil {
			if errCode == ErrCodeConfirmInvalid && strings.Contains(vErr.Error(), "digest") {
				return nil, "wstoken", false, &toolCallError{
					code:    ErrCodeDraftChanged,
					message: "草稿内容已变化，请重新执行 dry_run 获取新的确认令牌",
				}
			}
			return nil, "wstoken", false, &toolCallError{code: errCode, message: vErr.Error()}
		}
	}

	if cutoff > 0 && now > cutoff {
		return nil, "wstoken", false, &toolCallError{
			code:    ErrCodeOverdue,
			message: "作业已过最终截止时间，已拒绝提交",
		}
	}

	if allowed, retryMS := p.limiter.AllowWrite("moodle_assignment_submit", target); !allowed {
		return nil, "wstoken", false, &toolCallError{
			code:    ErrCodeRateLimited,
			message: "同一作业提交过于频繁，请 60 秒后重试",
			extra:   map[string]any{"retry_after_ms": retryMS},
		}
	}

	params := url.Values{
		"assignmentid":              {target},
		"acceptsubmissionstatement": {"1"},
	}
	ajaxArgs := map[string]any{
		"assignmentid":              in.AssignID,
		"acceptsubmissionstatement": true,
	}
	_, src, err := p.callWithFallback(ctx, "mod_assign_submit_for_grading", params, ajaxArgs)
	if err != nil {
		return nil, src, false, err
	}

	return map[string]any{
		"submitted":     true,
		"assignid":      in.AssignID,
		"status":        "submitted",
		"gradingstatus": "notgraded",
		"draftDigest":   draftDigest,
	}, src, false, nil
}

func handleRemoveSubmission(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		AssignID                  int64  `json:"assignid"`
		DryRun                    *bool  `json:"dry_run"`
		ConfirmToken              string `json:"confirm_token"`
		AcceptSubmissionStatement bool   `json:"acceptsubmissionstatement"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.AssignID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "assignid 必须为正整数"}
	}

	draftDigest, draftFiles, draftTextLen, err := p.computeAssignmentDraftDigest(ctx, in.AssignID)
	if err != nil {
		return nil, "wstoken", false, err
	}
	target := strconv.FormatInt(in.AssignID, 10)

	if p.shouldDryRun(in.DryRun, in.ConfirmToken) {
		if p.writeMode() == WriteModeAllow && in.DryRun != nil && !*in.DryRun {
			if !in.AcceptSubmissionStatement {
				return nil, "wstoken", false, &toolCallError{
					code:    ErrCodeInvalidArgs,
					message: "免确认模式下撤回提交仍需 acceptsubmissionstatement=true",
				}
			}
		} else {
			plan := map[string]any{
				"action":         "remove_submission",
				"assignid":       in.AssignID,
				"draftDigest":    draftDigest,
				"draftTextLen":   draftTextLen,
				"draftFiles":     draftFiles,
				"targetFunction": "mod_assign_remove_submission",
			}
			return p.issueConfirmPlan("moodle_assignment_remove_submission", target, draftDigest, plan, "确认撤回作业草稿")
		}
	}

	if in.ConfirmToken != "" {
		if _, errCode, vErr := p.confirms.VerifyAndConsume(in.ConfirmToken, "moodle_assignment_remove_submission", target, draftDigest); vErr != nil {
			if errCode == ErrCodeConfirmInvalid && strings.Contains(vErr.Error(), "digest") {
				return nil, "wstoken", false, &toolCallError{
					code:    ErrCodeDraftChanged,
					message: "草稿内容已变化，请重新执行 dry_run",
				}
			}
			return nil, "wstoken", false, &toolCallError{code: errCode, message: vErr.Error()}
		}
	}

	params := url.Values{"userid": {"0"}, "assignid": {target}}
	ajaxArgs := map[string]any{"userid": 0, "assignid": in.AssignID}
	_, src, err := p.callWithFallback(ctx, "mod_assign_remove_submission", params, ajaxArgs)
	if err != nil {
		return nil, src, false, err
	}
	return map[string]any{"removed": true, "assignid": in.AssignID}, src, false, nil
}

func handleMessageSend(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		ToUserID     int64  `json:"to_userid"`
		Text         string `json:"text"`
		DryRun       *bool  `json:"dry_run"`
		ConfirmToken string `json:"confirm_token"`
	}
	if err := json.Unmarshal(args, &in); err != nil || in.ToUserID <= 0 || strings.TrimSpace(in.Text) == "" {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "to_userid 与非空 text 为必填项"}
	}
	if len([]rune(in.Text)) > 2000 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "消息长度不能超过 2000 字"}
	}

	target := strconv.FormatInt(in.ToUserID, 10)
	digest := SHA256Hex([]byte(in.Text))[:16]

	if p.shouldDryRun(in.DryRun, in.ConfirmToken) {
		if !(p.writeMode() == WriteModeAllow && in.DryRun != nil && !*in.DryRun) {
			plan := map[string]any{
				"action":         "send_instant_message",
				"to_userid":      in.ToUserID,
				"textLen":        len([]rune(in.Text)),
				"payloadDigest":  digest,
				"targetFunction": "core_message_send_instant_messages",
			}
			return p.issueConfirmPlan("moodle_message_send", target, digest, plan, "确认发送站内消息")
		}
	}

	if in.ConfirmToken != "" {
		if _, errCode, vErr := p.confirms.VerifyAndConsume(in.ConfirmToken, "moodle_message_send", target, digest); vErr != nil {
			return nil, "wstoken", false, &toolCallError{code: errCode, message: vErr.Error()}
		}
	}

	if allowed, retryMS := p.limiter.AllowWrite("moodle_message_send", target); !allowed {
		return nil, "wstoken", false, &toolCallError{
			code:    ErrCodeRateLimited,
			message: "发送消息过于频繁，请稍后重试",
			extra:   map[string]any{"retry_after_ms": retryMS},
		}
	}

	params := url.Values{
		"messages[0][touserid]":   {target},
		"messages[0][text]":       {in.Text},
		"messages[0][textformat]": {"1"},
	}
	ajaxArgs := map[string]any{
		"messages": []map[string]any{{
			"touserid":   in.ToUserID,
			"text":       in.Text,
			"textformat": 1,
		}},
	}
	raw, src, err := p.callWithFallback(ctx, "core_message_send_instant_messages", params, ajaxArgs)
	if err != nil {
		return nil, src, false, err
	}
	var msgID int64
	var list []map[string]any
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		msgID = asInt64(list[0]["msgid"])
	}
	return map[string]any{"sent": true, "to_userid": in.ToUserID, "messageid": msgID}, src, false, nil
}

func handleForumReply(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		PostID       int64  `json:"postid"`
		DiscussionID int64  `json:"discussionid"`
		ForumID      int64  `json:"forumid"`
		Subject      string `json:"subject"`
		Message      string `json:"message"`
		DryRun       *bool  `json:"dry_run"`
		ConfirmToken string `json:"confirm_token"`
	}
	if err := json.Unmarshal(args, &in); err != nil || strings.TrimSpace(in.Message) == "" {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "message 不能为空"}
	}
	if in.PostID <= 0 && in.DiscussionID <= 0 && in.ForumID <= 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "postid、discussionid 或 forumid 至少提供一个"}
	}
	if in.ForumID > 0 && in.PostID == 0 && in.DiscussionID == 0 && strings.TrimSpace(in.Subject) == "" {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "新主题需要提供 subject"}
	}

	target := fmt.Sprintf("p%d:d%d:f%d", in.PostID, in.DiscussionID, in.ForumID)
	digest := SHA256Hex([]byte(in.Subject + "\n" + in.Message))[:16]
	fn := "mod_forum_add_discussion_post"
	if in.PostID == 0 && in.DiscussionID == 0 {
		fn = "mod_forum_add_discussion"
	}

	if p.shouldDryRun(in.DryRun, in.ConfirmToken) {
		if !(p.writeMode() == WriteModeAllow && in.DryRun != nil && !*in.DryRun) {
			plan := map[string]any{
				"action":         fn,
				"postid":         in.PostID,
				"discussionid":   in.DiscussionID,
				"forumid":        in.ForumID,
				"subject":        in.Subject,
				"messageLen":     len([]rune(in.Message)),
				"payloadDigest":  digest,
				"targetFunction": fn,
			}
			return p.issueConfirmPlan("moodle_forum_reply", target, digest, plan, "确认论坛发帖")
		}
	}

	if in.ConfirmToken != "" {
		if _, errCode, vErr := p.confirms.VerifyAndConsume(in.ConfirmToken, "moodle_forum_reply", target, digest); vErr != nil {
			return nil, "wstoken", false, &toolCallError{code: errCode, message: vErr.Error()}
		}
	}

	if allowed, retryMS := p.limiter.AllowWrite("moodle_forum_reply", target); !allowed {
		return nil, "wstoken", false, &toolCallError{
			code:    ErrCodeRateLimited,
			message: "论坛发帖过于频繁，请稍后重试",
			extra:   map[string]any{"retry_after_ms": retryMS},
		}
	}

	var params url.Values
	var ajaxArgs map[string]any
	if fn == "mod_forum_add_discussion" {
		params = url.Values{
			"forumid": {strconv.FormatInt(in.ForumID, 10)},
			"subject": {in.Subject},
			"message": {in.Message},
		}
		ajaxArgs = map[string]any{
			"forumid": in.ForumID,
			"subject": in.Subject,
			"message": in.Message,
		}
	} else {
		pid := in.PostID
		if pid == 0 {
			pid = in.DiscussionID
		}
		params = url.Values{
			"postid":  {strconv.FormatInt(pid, 10)},
			"subject": {in.Subject},
			"message": {in.Message},
		}
		ajaxArgs = map[string]any{
			"postid":  pid,
			"subject": in.Subject,
			"message": in.Message,
		}
	}
	raw, src, err := p.callWithFallback(ctx, fn, params, ajaxArgs)
	if err != nil {
		return nil, src, false, err
	}
	var resp struct {
		PostID       int64 `json:"postid"`
		DiscussionID int64 `json:"discussionid"`
	}
	_ = json.Unmarshal(raw, &resp)
	return map[string]any{
		"posted":       true,
		"postid":       resp.PostID,
		"discussionid": resp.DiscussionID,
	}, src, false, nil
}

// --- 2 Auxiliary Tools ---

func handleMarkRead(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		MessageIDs []int64 `json:"messageids"`
	}
	if err := json.Unmarshal(args, &in); err != nil || len(in.MessageIDs) == 0 {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "messageids 不能为空"}
	}
	updated := 0
	lastSrc := "wstoken"
	for _, mid := range in.MessageIDs {
		params := url.Values{
			"messageid": {strconv.FormatInt(mid, 10)},
			"timeread":  {strconv.FormatInt(p.client.now().Unix(), 10)},
		}
		ajaxArgs := map[string]any{
			"messageid": mid,
			"timeread":  p.client.now().Unix(),
		}
		_, src, err := p.callWithFallback(ctx, "core_message_mark_message_read", params, ajaxArgs)
		lastSrc = src
		if err == nil {
			updated++
		}
	}
	return map[string]any{"updated": updated, "requested": len(in.MessageIDs)}, lastSrc, false, nil
}

func handleDownloadFile(ctx context.Context, p *MoodleMCPPlugin, args json.RawMessage) (any, string, bool, error) {
	var in struct {
		FileURL string `json:"fileurl"`
		Course  string `json:"course"`
		SaveAs  string `json:"save_as"`
	}
	if err := json.Unmarshal(args, &in); err != nil || strings.TrimSpace(in.FileURL) == "" {
		return nil, "wstoken", false, &toolCallError{code: ErrCodeInvalidArgs, message: "fileurl 不能为空"}
	}
	res, err := p.client.DownloadFile(ctx, in.FileURL, in.Course, in.SaveAs, p.downloadDir())
	if err != nil {
		code := ErrCodeUpstreamError
		if strings.Contains(err.Error(), "allowlist") || strings.Contains(err.Error(), "HTTPS") || strings.Contains(err.Error(), "userinfo") || strings.Contains(err.Error(), "traversal") || strings.Contains(err.Error(), "escapes") || strings.Contains(err.Error(), "absolute") {
			code = ErrCodeURLRejected
		}
		return nil, "wstoken", false, &toolCallError{code: code, message: err.Error()}
	}
	return map[string]any{
		"path":   res.Path,
		"size":   res.Size,
		"sha256": res.SHA256,
	}, res.Source, false, nil
}

// --- Confirm Plan & Draft Digest Helpers ---

func (p *MoodleMCPPlugin) shouldDryRun(explicitDryRun *bool, confirmToken string) bool {
	if confirmToken != "" {
		return false
	}
	if explicitDryRun != nil {
		return *explicitDryRun
	}
	if p.dryRunDefault() {
		return true
	}
	return p.writeMode() != WriteModeAllow
}

func (p *MoodleMCPPlugin) issueConfirmPlan(tool, target, digest string, plan map[string]any, title string) (any, string, bool, error) {
	token, nonce, exp, err := p.confirms.Issue(tool, target, digest)
	if err != nil {
		return nil, "local", false, err
	}
	if p.host != nil {
		p.host.Emit(plugin.Event{
			PluginID: PluginID,
			Kind:     "confirm",
			Payload: plugin.ConfirmRequest{
				ID:        nonce,
				PluginID:  PluginID,
				Tool:      tool,
				Title:     title,
				Summary:   fmt.Sprintf("目标 %s，摘要 %s", target, digest),
				Token:     token,
				ExpiresAt: exp,
			},
		})
	}
	return map[string]any{
		"dry_run":       true,
		"confirm_token": token,
		"expires_at":    exp.Format(time.RFC3339),
		"plan":          plan,
		"_audit_nonce":  nonce,
	}, "local", false, nil
}

func (p *MoodleMCPPlugin) computeAssignmentDraftDigest(ctx context.Context, assignID int64) (string, []string, int, error) {
	raw, err := p.client.CallWS(ctx, "mod_assign_get_submission_status", url.Values{
		"assignid": {strconv.FormatInt(assignID, 10)},
	})
	if err != nil {
		return "", nil, 0, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return "", nil, 0, err
	}
	lastAttempt, _ := root["lastattempt"].(map[string]any)
	sub, _ := lastAttempt["submission"].(map[string]any)
	if sub == nil || asString(sub["status"]) == "" {
		sub, _ = lastAttempt["teamsubmission"].(map[string]any)
	}
	var onlineText string
	var fileNames []string
	if sub != nil {
		plugins, _ := sub["plugins"].([]any)
		for _, plRaw := range plugins {
			pl, _ := plRaw.(map[string]any)
			if pl == nil {
				continue
			}
			switch asString(pl["type"]) {
			case "onlinetext":
				if eds, ok := pl["editorfields"].([]any); ok {
					for _, eRaw := range eds {
						if e, ok := eRaw.(map[string]any); ok {
							onlineText += asString(e["text"])
						}
					}
				}
			case "file":
				if areas, ok := pl["fileareas"].([]any); ok {
					for _, aRaw := range areas {
						a, _ := aRaw.(map[string]any)
						if files, ok := a["files"].([]any); ok {
							for _, fRaw := range files {
								if f, ok := fRaw.(map[string]any); ok {
									if fn := asString(f["filename"]); fn != "" {
										fileNames = append(fileNames, fn)
									}
								}
							}
						}
					}
				}
			}
		}
	}
	sort.Strings(fileNames)
	payload := onlineText + "\n" + strings.Join(fileNames, "\n")
	return SHA256Hex([]byte(payload))[:16], fileNames, len([]rune(onlineText)), nil
}

func extractAttachments(a map[string]any) []map[string]any {
	var out []map[string]any
	seen := make(map[string]bool)
	for _, key := range []string{"introattachments", "introfiles"} {
		list, _ := a[key].([]any)
		for _, item := range list {
			f, _ := item.(map[string]any)
			if f == nil {
				continue
			}
			fu := StripTokenFromURL(asString(f["fileurl"]))
			if fu == "" || seen[fu] {
				continue
			}
			seen[fu] = true
			out = append(out, map[string]any{
				"filename": asString(f["filename"]),
				"filesize": asInt64(f["filesize"]),
				"mimetype": asString(f["mimetype"]),
				"fileurl":  fu,
			})
		}
	}
	return out
}

func parseSubmissionSummary(raw json.RawMessage) map[string]any {
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return map[string]any{}
	}
	lastAttempt, _ := root["lastattempt"].(map[string]any)
	sub, _ := lastAttempt["submission"].(map[string]any)
	if sub == nil || asString(sub["status"]) == "" {
		sub, _ = lastAttempt["teamsubmission"].(map[string]any)
	}
	status := ""
	if sub != nil {
		status = asString(sub["status"])
	}
	gradingStatus := asString(lastAttempt["gradingstatus"])
	feedback, _ := root["feedback"].(map[string]any)
	gradeText := PlainText(asString(feedback["gradefordisplay"]))
	fbText := PlainText(asString(feedback["feedbacktext"]))
	return map[string]any{
		"status":        status,
		"submitted":     strings.EqualFold(status, "submitted"),
		"graded":        strings.EqualFold(gradingStatus, "graded") || gradeText != "",
		"gradingstatus": gradingStatus,
		"grade":         gradeText,
		"feedback":      fbText,
	}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func asInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x == "1" || strings.EqualFold(x, "true")
	default:
		return false
	}
}
