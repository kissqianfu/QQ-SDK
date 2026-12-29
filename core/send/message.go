// Package send 构造协议正确的出站消息（Card/Keyboard 的协议约束校验也在本包）。
package send

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 平台协议上限（超过会被平台拒绝）。
const (
	maxTitleRunes = 50
	maxDescRunes  = 200
	maxURLLen     = 1024
	maxRows       = 5
	maxButtons    = 5
	maxLabelRunes = 10

	// AtEveryone 是群聊 @全体成员 的占位符；要求群管理员，每群每天限 1 次。
	AtEveryone = "<qqbot-at-everyone />"

	// maxSuggestPrompts / maxSuggestPromptRunes 是单聊自动建议的平台硬上限。
	maxSuggestPrompts     = 3
	maxSuggestPromptRunes = 20
)

// Kind 是消息内容类型（协议 msg_type 的语义化名字）。
type Kind uint8

const (
	// KindText 是纯文本。
	KindText Kind = iota + 1
	// KindMarkdown 是原生 Markdown。
	KindMarkdown
	// KindCard 是图文卡片（无图床时业务不应产出）。
	KindCard
	// KindMedia 是富媒体。
	KindMedia
)

// Card 是图文卡片内容（title/desc/url/pic_url 都是协议硬约束）。
type Card struct {
	Title       string
	Description string
	URL         string
	PicURL      string
}

// MarkdownParam 是 Markdown 模板参数（模板需在机器人后台审核通过）。
type MarkdownParam struct {
	Key    string
	Values []string
}

// Button 是内嵌键盘按钮。
type Button struct {
	ID             string
	Label          string   // 最多 10 字符（协议约束，Validate 校验）
	VisitedLabel   string   // 点击后文字，不传保持不变
	Style          int      // 0 灰色线框 | 1 蓝色线框 | 3 白底红字 | 4 蓝底白字
	ActionType     int      // 0 跳转链接 | 1 回调 | 2 指令
	ActionData     string   // 回调数据或指令内容
	Link           string   // ActionType=0 时必填
	SpecifyUserIDs []string // 可选：仅指定用户可点（permission type=0 + specify_user_ids）
	// GroupID 是分组 ID：同组内点了一个按钮其余变灰（仅回调按钮有效）。
	GroupID string
	// Enter 仅指令按钮有效：点击后自动发送 data（仅单聊）。
	Enter bool
	// Reply 仅指令按钮有效：指令是否带引用回复本消息。
	Reply bool
	// Modal 是点击按钮前的二次确认框。
	Modal *Modal
	// Anchor 仅指令按钮有效：置 1 点击后唤起手机 QQ 选图器（会忽略 Enter）。
	Anchor int
	// SpecifyRoleIDs 是权限身份组列表（仅频道可用，群聊用 SpecifyUserIDs）。
	SpecifyRoleIDs []string
	// PermissionType 覆盖按钮权限：1=管理员 2=所有人 3=指定身份组；0=自动推断。
	PermissionType int
}

// PermissionTypeFor 返回按钮实际下发的官方 permission.type（0~3）：
// 显式设置 1/2/3 优先；0 表示"自动推断"——有指定用户/身份组时用 0，否则用 2（所有人）。
// 这条规则只在这里定义，序列化侧直接调用，避免两处各写一遍而漂移。
func (b Button) PermissionTypeFor() int {
	switch b.PermissionType {
	case 1, 2, 3:
		return b.PermissionType
	}
	if len(b.SpecifyUserIDs) > 0 || len(b.SpecifyRoleIDs) > 0 {
		return 0
	}
	return 2
}

// Modal 是按钮点击的二次确认框（content ≤40 且无 URL；confirm/cancel ≤4 字符）。
type Modal struct {
	Content     string
	ConfirmText string
	CancelText  string
}

// 按钮渲染样式（协议取值）。
const (
	// StyleGray 是灰色线框（默认）。
	StyleGray = 0
	// StyleBlue 是蓝色线框。
	StyleBlue = 1
	// StyleWhiteRed 是白色背景红色字体。
	StyleWhiteRed = 3
	// StyleBlueWhite 是蓝色背景白色字体。
	StyleBlueWhite = 4
)

// 按钮点击行为 action.type（协议取值；语义对照官方文档「0 跳转/1 回调/2 指令」）。
const (
	// ActionTypeJump 是跳转按钮（link 必须为 https 外链）。
	ActionTypeJump = 0
	// ActionTypeCallback 是回调按钮（data 必填）。
	ActionTypeCallback = 1
	// ActionTypeCommand 是指令按钮（data 必填）。
	ActionTypeCommand = 2
)

// 按钮可点击范围 permission.type（官方协议取值，wire 值固定不可改）。
// 官方语义：0=指定用户、1=仅管理员、2=所有人、3=指定身份组；无"仅群主"取值。
const (
	// PermissionTypeSpecifyUser 是仅指定用户可点击（需配合 SpecifyUserIDs）。
	PermissionTypeSpecifyUser = 0
	// PermissionTypeAdmin 是仅管理员可点击。
	PermissionTypeAdmin = 1
	// PermissionTypeEveryone 是所有人可点击（默认）。
	PermissionTypeEveryone = 2
	// PermissionTypeRole 是仅指定身份组可点击（仅频道）。
	PermissionTypeRole = 3
)

// Keyboard 是内嵌键盘。
type Keyboard struct{ Rows [][]Button }

// Message 是构造好的消息；字段私有，业务不能拼错协议。
type Message struct {
	kind     Kind
	text     string
	card     Card
	media    string
	keyboard *Keyboard
	kbID     string // keyboard 模板 id（短形式，与 keyboard 互斥）
	mdTpl    *MarkdownTemplate
	refIdx   string
	replyID  string
	replyEv  string // event_id 锚点（与 replyID 互斥）
	// replySet/evSet 记录锚点方法是否被调用过（用于区分未设置与误传空值）。
	replySet bool
	evSet    bool
	seq      int
	// wakeup 是互动召回消息：不校验被动回复窗口，但与 msg_id/event_id 互斥。
	wakeup bool
	// forceVerifyImage 为 true 时图片转存失败即报错。
	forceVerifyImage bool
	// suggest 是单聊消息的自动建议（最多 3 条、每条最多 20 字）。
	suggest []string
}

// MarkdownTemplate 是 Markdown 模板（custom_template_id + params；官方 custom_template_id 为 string）。
type MarkdownTemplate struct {
	ID     string
	Params []MarkdownParam
}

// NewText 构造纯文本消息。
func NewText(s string) *Message { return &Message{kind: KindText, text: s} }

// NewMarkdown 构造原生 Markdown 消息。
func NewMarkdown(content string) *Message { return &Message{kind: KindMarkdown, text: content} }

// NewMarkdownTemplate 构造模板 Markdown 消息。
//
// Deprecated: 官方已废弃模板 Markdown，新代码请用 send.NewMarkdown(content)。
func NewMarkdownTemplate(templateID string, params ...MarkdownParam) *Message {
	return &Message{kind: KindMarkdown, mdTpl: &MarkdownTemplate{ID: templateID, Params: params}}
}

// NewCard 构造图文卡片消息。
func NewCard(c Card) *Message { return &Message{kind: KindCard, card: c} }

// NewMedia 构造富媒体消息（fileInfo 由上传接口返回）。
func NewMedia(fileInfo string) *Message { return &Message{kind: KindMedia, media: fileInfo} }

// Keyboard 挂自定义内嵌键盘（与 KeyboardTemplate 互斥），内部深拷贝。
func (m *Message) Keyboard(k Keyboard) *Message {
	m.keyboard = k.clone()
	return m
}

// clone 深拷贝键盘（Rows/按钮/切片/Modal 全部复制）。
func (k Keyboard) clone() *Keyboard {
	rows := make([][]Button, len(k.Rows))
	for i, row := range k.Rows {
		btns := make([]Button, len(row))
		for j, b := range row {
			b.SpecifyUserIDs = append([]string(nil), b.SpecifyUserIDs...)
			b.SpecifyRoleIDs = append([]string(nil), b.SpecifyRoleIDs...)
			if b.Modal != nil {
				modal := *b.Modal
				b.Modal = &modal
			}
			btns[j] = b
		}
		rows[i] = btns
	}
	return &Keyboard{Rows: rows}
}

// KeyboardTemplate 挂模板键盘（短形式只传模板 id；与 Keyboard 互斥）。
func (m *Message) KeyboardTemplate(id string) *Message {
	m.kbID = id
	return m
}

// Reference 引用回复（refIdx 来自入站消息）。
func (m *Message) Reference(refIdx string) *Message {
	m.refIdx = refIdx
	return m
}

// ReplyTo 设置被动回复锚点：msgID + 单调递增的 msg_seq（平台靠它去重）。
func (m *Message) ReplyTo(msgID string, seq int) *Message {
	m.replyID, m.seq, m.replySet = msgID, seq, true
	return m
}

// ReplyToEvent 设置事件锚点被动回复：eventID 取事件最外层 id（Event.ID）。
//
// 与 ReplyTo 二选一。
func (m *Message) ReplyToEvent(eventID string, seq int) *Message {
	m.replyEv, m.seq, m.evSet = eventID, seq, true
	return m
}

// Seq 设置主动消息的 msg_seq（平台按 msg_id + msg_seq 去重；被动回复请用 ReplyTo）。
func (m *Message) Seq(seq int) *Message {
	m.seq = seq
	return m
}

// SeqNo 返回当前 msg_seq（0 表示未设置）。
func (m *Message) SeqNo() int { return m.seq }

// IsWakeup 声明本条为互动召回消息（与 ReplyTo/ReplyToEvent 互斥）。
func (m *Message) IsWakeup(v bool) *Message {
	m.wakeup = v
	return m
}

// WakeupEnabled 返回是否声明为互动召回消息。
func (m *Message) WakeupEnabled() bool { return m.wakeup }

// ForceVerifyImageResource 打开 Markdown 图片转存强校验（转存失败即报错）。
func (m *Message) ForceVerifyImageResource(v bool) *Message {
	m.forceVerifyImage = v
	return m
}

// ImageVerifyEnabled 返回是否打开图片转存强校验。
func (m *Message) ImageVerifyEnabled() bool { return m.forceVerifyImage }

// Suggest 设置自动建议（仅单聊文本/Markdown 消息；最多 3 条、每条不超过 20 字）。
func (m *Message) Suggest(prompts ...string) *Message {
	m.suggest = append([]string(nil), prompts...)
	return m
}

// SuggestPrompts 返回自动建议（未设置时 nil；返回副本避免外部改动内部状态）。
func (m *Message) SuggestPrompts() []string {
	if len(m.suggest) == 0 {
		return nil
	}
	return append([]string(nil), m.suggest...)
}

// ValidateSuggestPrompts 校验自动建议：最多 3 条、每条非空且不超过 20 字。
// 供消息构造与流式消息共用；空切片表示未设置。
func ValidateSuggestPrompts(prompts []string) error {
	if len(prompts) > maxSuggestPrompts {
		return fmt.Errorf("send: 自动建议最多 %d 条（当前 %d 条）", maxSuggestPrompts, len(prompts))
	}
	for i, p := range prompts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return fmt.Errorf("send: 第 %d 条自动建议不能为空", i+1)
		}
		if n := utf8.RuneCountInString(trimmed); n > maxSuggestPromptRunes {
			return fmt.Errorf("send: 第 %d 条自动建议 %d 字，最多 %d 字", i+1, n, maxSuggestPromptRunes)
		}
	}
	return nil
}

// Kind 返回内容类型。
func (m *Message) Kind() Kind { return m.kind }

// Content 返回文本/Markdown 内容。
func (m *Message) Content() string { return m.text }

// CardData 返回卡片内容。
func (m *Message) CardData() Card { return m.card }

// MediaFileInfo 返回富媒体 file_info。
func (m *Message) MediaFileInfo() string { return m.media }

// KeyboardData 返回自定义键盘（未设置时 nil）。
func (m *Message) KeyboardData() *Keyboard { return m.keyboard }

// KeyboardTemplateID 返回模板键盘 id（未设置时空串）。
func (m *Message) KeyboardTemplateID() string { return m.kbID }

// MarkdownTemplateData 返回模板 Markdown（未设置时 nil；Content 与模板二选一）。
func (m *Message) MarkdownTemplateData() *MarkdownTemplate { return m.mdTpl }

// ReferenceIdx 返回引用索引。
func (m *Message) ReferenceIdx() string { return m.refIdx }

// Reply 返回 msg_id 被动回复锚点（msgID 与 seq）。
func (m *Message) Reply() (msgID string, seq int) { return m.replyID, m.seq }

// ReplyEvent 返回 event_id 被动回复锚点（eventID 与 seq）。
func (m *Message) ReplyEvent() (eventID string, seq int) { return m.replyEv, m.seq }

// Validate 做发送前的本地协议校验。
func (m *Message) Validate() error {
	if m == nil {
		return errors.New("send: nil message")
	}
	// 被动回复锚点：msg_id 与 event_id 二选一，seq 必须从 1 开始。
	if m.replySet && strings.TrimSpace(m.replyID) == "" {
		return errors.New("send: ReplyTo 的 msg_id 不能为空（空锚点会被当成主动消息并消耗配额）")
	}
	if m.evSet && strings.TrimSpace(m.replyEv) == "" {
		return errors.New("send: ReplyToEvent 的 event_id 不能为空（空锚点会被当成主动消息并消耗配额）")
	}
	if m.replyID != "" && m.replyEv != "" {
		return errors.New("send: msg_id 与 event_id 锚点只能二选一")
	}
	// 互动召回消息与被动回复锚点互斥（官方：is_wakeup 与 msg_id/event_id 互斥使用）。
	if m.wakeup && (m.replyID != "" || m.replyEv != "") {
		return errors.New("send: is_wakeup 与 msg_id/event_id 锚点互斥，不能同时设置")
	}
	if m.forceVerifyImage && m.kind != KindMarkdown {
		return errors.New("send: force_verify_image_resource 仅对 Markdown 消息有效")
	}
	if len(m.suggest) > 0 && m.kind != KindText && m.kind != KindMarkdown {
		return errors.New("send: suggest_prompt 仅支持文本与 Markdown 消息")
	}
	if err := ValidateSuggestPrompts(m.suggest); err != nil {
		return err
	}
	if m.seq < 0 {
		return fmt.Errorf("send: msg_seq 不能为负数（当前 %d）", m.seq)
	}
	if (m.replyID != "" || m.replyEv != "") && m.seq < 1 {
		return fmt.Errorf("send: msg_seq 必须从 1 开始单调递增（当前 %d）", m.seq)
	}
	// 键盘校验与消息类型无关，先于 kind 分支执行。
	if m.keyboard != nil && m.kbID != "" {
		return errors.New("send: 自定义 keyboard 与 keyboard 模板 id 只能二选一")
	}
	if m.keyboard != nil {
		if err := validateKeyboard(*m.keyboard); err != nil {
			return err
		}
	}
	switch m.kind {
	case KindText:
		if strings.TrimSpace(m.text) == "" {
			return errors.New("send: 文本内容不能为空")
		}
	case KindMarkdown:
		if m.mdTpl == nil {
			if strings.TrimSpace(m.text) == "" {
				return errors.New("send: 文本内容不能为空")
			}
		} else {
			// 模板与正文只能二选一。
			if strings.TrimSpace(m.text) != "" {
				return errors.New("send: markdown 模板与正文只能二选一")
			}
			if strings.TrimSpace(m.mdTpl.ID) == "" {
				return errors.New("send: markdown 模板 id 不能为空")
			}
			for i, p := range m.mdTpl.Params {
				if strings.TrimSpace(p.Key) == "" {
					return fmt.Errorf("send: markdown 模板第 %d 个参数 key 为空", i+1)
				}
			}
		}
	case KindMedia:
		if strings.TrimSpace(m.media) == "" {
			return errors.New("send: 富媒体 file_info 不能为空")
		}
	case KindCard:
		if err := validateCard(m.card); err != nil {
			return err
		}
	default:
		return fmt.Errorf("send: 未知消息类型 %d", m.kind)
	}
	return nil
}

// validateCard 校验卡片协议约束。
func validateCard(c Card) error {
	titleLen := utf8.RuneCountInString(c.Title)
	if titleLen < 1 || titleLen > maxTitleRunes {
		return fmt.Errorf("send: 卡片 title 长度必须在 1~%d（当前 %d）", maxTitleRunes, titleLen)
	}
	if descLen := utf8.RuneCountInString(c.Description); descLen < 1 || descLen > maxDescRunes {
		return fmt.Errorf("send: 卡片 desc 长度必须在 1~%d（当前 %d）", maxDescRunes, descLen)
	}
	if err := CheckHTTPS("url", c.URL); err != nil {
		return err
	}
	return CheckHTTPS("pic_url", c.PicURL)
}

// CheckHTTPS 校验公网 https 链接（卡片与菜单都要求官方可直连的 https 外链）；
// field 用于错误定位（如 "url" / "pic_url" / "items[0].link"）。导出供 api 包共用。
func CheckHTTPS(field, raw string) error {
	if raw == "" {
		return fmt.Errorf("send: %s 不能为空", field)
	}
	if len(raw) > maxURLLen {
		return fmt.Errorf("send: %s 长度不能超过 %d", field, maxURLLen)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		// raw 的 query 可能带 token，只回显脱敏后的 scheme://host/path。
		return fmt.Errorf("send: %s 必须是 https 链接（当前 %q）", field, safeURL(raw))
	}
	if strings.ContainsFunc(raw, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Errorf("send: %s 含控制字符", field)
	}
	return nil
}

// safeURL 只保留 scheme://host/path，剥掉 userinfo、query、fragment，用于错误文案脱敏。
// 解析失败时不回显原文（url.Parse 的报错会带上含 token 的原始输入）。
func safeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid-url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

// urlLike 匹配带 scheme 的 URL 与 javascript:/data:/vbscript: 形态（大小写不敏感）。
var urlLike = regexp.MustCompile(`(?i)([a-z][a-z0-9+.\-]*://)|(?:javascript|data|vbscript):`)

// validateKeyboard 校验内嵌键盘行数与按钮数。
func validateKeyboard(k Keyboard) error {
	if len(k.Rows) == 0 || len(k.Rows) > maxRows {
		return fmt.Errorf("send: 键盘行数必须在 1~%d（当前 %d）", maxRows, len(k.Rows))
	}
	seenIDs := make(map[string]struct{})
	for i, row := range k.Rows {
		if len(row) == 0 || len(row) > maxButtons {
			return fmt.Errorf("send: 键盘第 %d 行按钮数必须在 1~%d（当前 %d）", i+1, maxButtons, len(row))
		}
		for j, btn := range row {
			if strings.TrimSpace(btn.ID) == "" {
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮缺少 id（同一键盘内必须唯一）", i+1, j+1)
			}
			if _, dup := seenIDs[btn.ID]; dup {
				return fmt.Errorf("send: 键盘按钮 id %q 重复（同一键盘内必须唯一）", btn.ID)
			}
			seenIDs[btn.ID] = struct{}{}
			if utf8.RuneCountInString(btn.Label) < 1 || utf8.RuneCountInString(btn.Label) > maxLabelRunes {
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 label 长度必须在 1~%d（当前 %d）", i+1, j+1, maxLabelRunes, utf8.RuneCountInString(btn.Label))
			}
			switch btn.Style {
			case StyleGray, StyleBlue, StyleWhiteRed, StyleBlueWhite:
			default:
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 style 非法 %d（合法 0/1/3/4）", i+1, j+1, btn.Style)
			}
			switch btn.ActionType {
			case ActionTypeJump, ActionTypeCallback, ActionTypeCommand:
			default:
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 action.type 非法 %d（合法 0 跳转/1 回调/2 指令）", i+1, j+1, btn.ActionType)
			}
			if btn.ActionType == ActionTypeJump {
				// 跳转按钮的 link 必须是 https 外链。
				if err := CheckHTTPS(fmt.Sprintf("buttons[%d][%d].link", i+1, j+1), btn.Link); err != nil {
					return err
				}
			}
			// 官方：type=1/2 时 data 必填（回调数据 / 指令内容）。
			if btn.ActionType != ActionTypeJump && strings.TrimSpace(btn.ActionData) == "" {
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 action.type=%d 时 data 必填", i+1, j+1, btn.ActionType)
			}
			switch btn.PermissionType {
			case PermissionTypeSpecifyUser, PermissionTypeAdmin, PermissionTypeEveryone, PermissionTypeRole:
			default:
				return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 permission_type 非法 %d（合法 0/1/2/3）", i+1, j+1, btn.PermissionType)
			}
			if btn.Modal != nil {
				if n := utf8.RuneCountInString(btn.Modal.Content); n < 1 || n > 40 {
					return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 modal.content 长度必须在 1~40（当前 %d）", i+1, j+1, n)
				}
				if urlLike.MatchString(btn.Modal.Content) {
					return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 modal.content 不能包含 URL", i+1, j+1)
				}
				if n := utf8.RuneCountInString(btn.Modal.ConfirmText); n > 4 {
					return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 modal.confirm_text 最多 4 字符（当前 %d）", i+1, j+1, n)
				}
				if n := utf8.RuneCountInString(btn.Modal.CancelText); n > 4 {
					return fmt.Errorf("send: 键盘第 %d 行第 %d 个按钮 modal.cancel_text 最多 4 字符（当前 %d）", i+1, j+1, n)
				}
			}
		}
	}
	return nil
}
