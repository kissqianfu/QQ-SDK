package qqbot

// alias_event.go 是事件模型的便捷重导出，便于业务只 import qqbot；完整文档以源包为准。

import "github.com/kissqianfu/QQ-SDK/core/event"

// 事件模型类型别名。
type (
	Anchor          = event.Anchor
	AnchorKind      = event.AnchorKind
	ArkData         = event.ArkData
	AuthorizeData   = event.AuthorizeData
	Envelope        = event.Envelope
	Event           = event.Event
	GroupBotChange  = event.GroupBotChange
	InteractionData = event.InteractionData
	JoinRequest     = event.JoinRequest
	MessageElement  = event.MessageElement
	Part            = event.Part
	PartKind        = event.PartKind
	Scene           = event.Scene
	Sender          = event.Sender
	SubscribeResult = event.SubscribeResult
	Type            = event.Type
	VerifyInfo      = event.VerifyInfo
	VerifyQA        = event.VerifyQA
)

// 事件模型常量。
const (
	AnchorEventID              = event.AnchorEventID
	AnchorMsgID                = event.AnchorMsgID
	C2CMessageCreate           = event.C2CMessageCreate
	C2CMsgReceive              = event.C2CMsgReceive
	C2CMsgReject               = event.C2CMsgReject
	FriendAdd                  = event.FriendAdd
	FriendDel                  = event.FriendDel
	GroupAddRobot              = event.GroupAddRobot
	GroupAtMessageCreate       = event.GroupAtMessageCreate
	GroupBotPermissionChange   = event.GroupBotPermissionChange
	GroupBotProactiveMsgChange = event.GroupBotProactiveMsgChange
	GroupBotRecvScopeChange    = event.GroupBotRecvScopeChange
	GroupDelRobot              = event.GroupDelRobot
	GroupJoinRequest           = event.GroupJoinRequest
	GroupMemberAdd             = event.GroupMemberAdd
	GroupMemberRemove          = event.GroupMemberRemove
	GroupMemberRoleChange      = event.GroupMemberRoleChange
	GroupMessageCreate         = event.GroupMessageCreate
	GroupMsgReceive            = event.GroupMsgReceive
	GroupMsgReject             = event.GroupMsgReject
	InteractionCreate          = event.InteractionCreate
	JoinApplyInvited           = event.JoinApplyInvited
	JoinApplySelf              = event.JoinApplySelf
	PartFile                   = event.PartFile
	PartImage                  = event.PartImage
	PartText                   = event.PartText
	PartVideo                  = event.PartVideo
	PartVoice                  = event.PartVoice
	SceneC2C                   = event.SceneC2C
	SceneGroup                 = event.SceneGroup
	SubscribeMessageStatus     = event.SubscribeMessageStatus
)

// Parse 解析原始事件载荷（自定义 Transport 解析回调体时使用）。
func Parse(raw []byte) (*Event, error) { return event.Parse(raw) }

// ParseEnvelope 解析已解包的信封。
func ParseEnvelope(env *Envelope) (*Event, error) { return event.ParseEnvelope(env) }

// IsMessageType 判断事件类型是否带可回复的消息锚点。
func IsMessageType(t Type) bool { return event.IsMessageType(t) }

// SupportsEventIDReply 判断事件类型是否支持用 event_id 被动回复。
func SupportsEventIDReply(t Type) bool { return event.SupportsEventIDReply(t) }
