package qqbot

// alias_qqtypes.go 是 平台公共枚举与 DTO 的便捷重导出，便于业务只 import qqbot；完整文档以源包为准。

import "github.com/kissqianfu/QQ-SDK/core/qqtypes"

// 平台公共枚举与 DTO 类型别名。
type (
	BotPermissionChange = qqtypes.BotPermissionChange
	BotPermissionItem   = qqtypes.BotPermissionItem
	User                = qqtypes.User
)

// 平台公共枚举与 DTO 常量。
const (
	AuthPrefix                   = qqtypes.AuthPrefix
	BotPermissionAtAllMembers    = qqtypes.BotPermissionAtAllMembers
	BotPermissionRecallOthersMsg = qqtypes.BotPermissionRecallOthersMsg
	BotPermissionRemoveMember    = qqtypes.BotPermissionRemoveMember
	DefaultIntents               = qqtypes.DefaultIntents
	IntentGroupAndC2CEvent       = qqtypes.IntentGroupAndC2CEvent
	IntentGroupMemberEvent       = qqtypes.IntentGroupMemberEvent
	IntentInteraction            = qqtypes.IntentInteraction
)
