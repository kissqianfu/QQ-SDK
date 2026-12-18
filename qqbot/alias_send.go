package qqbot

// alias_send.go 是出站消息构造的便捷重导出，便于业务只 import qqbot；完整文档以源包为准。

import "github.com/kissqianfu/QQ-SDK/core/send"

// 出站消息构造类型别名。
type (
	Button           = send.Button
	Card             = send.Card
	Keyboard         = send.Keyboard
	Kind             = send.Kind
	MarkdownParam    = send.MarkdownParam
	MarkdownTemplate = send.MarkdownTemplate
	Message          = send.Message
	Modal            = send.Modal
	SeqAllocator     = send.SeqAllocator
)

// 出站消息构造常量。
const (
	ActionTypeCallback        = send.ActionTypeCallback
	ActionTypeCommand         = send.ActionTypeCommand
	ActionTypeJump            = send.ActionTypeJump
	AtEveryone                = send.AtEveryone
	KindCard                  = send.KindCard
	KindMarkdown              = send.KindMarkdown
	KindMedia                 = send.KindMedia
	KindText                  = send.KindText
	PermissionTypeAdmin       = send.PermissionTypeAdmin
	PermissionTypeEveryone    = send.PermissionTypeEveryone
	PermissionTypeRole        = send.PermissionTypeRole
	PermissionTypeSpecifyUser = send.PermissionTypeSpecifyUser
	StyleBlue                 = send.StyleBlue
	StyleBlueWhite            = send.StyleBlueWhite
	StyleGray                 = send.StyleGray
	StyleWhiteRed             = send.StyleWhiteRed
)

// 出站消息构造入口（与 send 包的 New* 一一对应）。
func NewText(s string) *Message { return send.NewText(s) }

func NewMarkdown(content string) *Message { return send.NewMarkdown(content) }

func NewCard(c Card) *Message { return send.NewCard(c) }

func NewMarkdownTemplate(templateID string, params ...MarkdownParam) *Message {
	return send.NewMarkdownTemplate(templateID, params...)
}

func NewMedia(fileInfo string) *Message { return send.NewMedia(fileInfo) }

// NewMemorySeq 创建内存序号分配器（按锚点自增、LRU 淘汰）。
func NewMemorySeq() SeqAllocator { return send.NewMemorySeq() }
