package qqbot

// alias_api.go 是 REST 请求/响应 DTO 与枚举的便捷重导出，便于业务只 import qqbot；完整文档以源包为准。

import "github.com/kissqianfu/QQ-SDK/core/api"

// REST 请求/响应 DTO 与枚举 类型别名。
type (
	BatchRemoveMembersRequest         = api.BatchRemoveMembersRequest
	BatchRemoveMembersResult          = api.BatchRemoveMembersResult
	BlacklistUser                     = api.BlacklistUser
	APIClient                         = api.Client
	APIConfig                         = api.Config
	CreateJoinApprovalStrategyRequest = api.CreateJoinApprovalStrategyRequest
	GlobalMuteRule                    = api.GlobalMuteRule
	GroupAnnounceList                 = api.GroupAnnounceList
	GroupAnnouncement                 = api.GroupAnnouncement
	GroupBotState                     = api.GroupBotState
	GroupIDs                          = api.GroupIDs
	GroupInfo                         = api.GroupInfo
	GroupMember                       = api.GroupMember
	GroupMemberList                   = api.GroupMemberList
	GroupRestrictSetting              = api.GroupRestrictSetting
	JoinApprovalRequest               = api.JoinApprovalRequest
	JoinApprovalStrategy              = api.JoinApprovalStrategy
	JoinApprovalStrategyList          = api.JoinApprovalStrategyList
	JoinApprovalWhitelistRequest      = api.JoinApprovalWhitelistRequest
	JoinApprovalWhitelistResult       = api.JoinApprovalWhitelistResult
	JoinRequestList                   = api.JoinRequestList
	JoinRequestRecord                 = api.JoinRequestRecord
	JoinVerifyInfo                    = api.JoinVerifyInfo
	JoinVerifyQA                      = api.JoinVerifyQA
	MaterialImage                     = api.MaterialImage
	MaterialList                      = api.MaterialList
	MaterialUploadTicket              = api.MaterialUploadTicket
	MemberBlacklist                   = api.MemberBlacklist
	MemberBlacklistRequest            = api.MemberBlacklistRequest
	MemberBlacklistResult             = api.MemberBlacklistResult
	MemberMuteOp                      = api.MemberMuteOp
	MemberMuteState                   = api.MemberMuteState
	Menu                              = api.Menu
	MenuItem                          = api.MenuItem
	MenuState                         = api.MenuState
	MenuSubItem                       = api.MenuSubItem
	MenuSwitch                        = api.MenuSwitch
	MuteRecurringRule                 = api.MuteRecurringRule
	MuteScheduleRule                  = api.MuteScheduleRule
	Panel                             = api.Panel
	PanelCreateRequest                = api.PanelCreateRequest
	PanelItem                         = api.PanelItem
	PanelList                         = api.PanelList
	PanelRecord                       = api.PanelRecord
	PanelTargetRequest                = api.PanelTargetRequest
	QuotaStats                        = api.QuotaStats
	ReplyOptions                      = api.ReplyOptions
	Result                            = api.Result
	StrategyGroupAction               = api.StrategyGroupAction
	StrategyState                     = api.StrategyState
	StreamConfig                      = api.StreamConfig
	StreamFrame                       = api.StreamFrame
	StreamReply                       = api.StreamReply
	Target                            = api.Target
	UpdateJoinApprovalStrategyRequest = api.UpdateJoinApprovalStrategyRequest
	UploadPart                        = api.UploadPart
	UploadPrepareRequest              = api.UploadPrepareRequest
	UploadPrepareResult               = api.UploadPrepareResult
	UploadResult                      = api.UploadResult
	UserInfo                          = api.UserInfo
)

// REST 请求/响应 DTO 与枚举 常量。
const (
	ApprovalOpAdd                 = api.ApprovalOpAdd
	ApprovalOpDel                 = api.ApprovalOpDel
	AuthURL                       = api.AuthURL
	BlacklistOpAdd                = api.BlacklistOpAdd
	BlacklistOpDel                = api.BlacklistOpDel
	FileTypeFile                  = api.FileTypeFile
	FileTypeImage                 = api.FileTypeImage
	FileTypeVideo                 = api.FileTypeVideo
	FileTypeVoice                 = api.FileTypeVoice
	GroupAnnounceTypeAnnouncement = api.GroupAnnounceTypeAnnouncement
	GroupAnnounceTypeInstruction  = api.GroupAnnounceTypeInstruction
	GroupRoleAdmin                = api.GroupRoleAdmin
	GroupRoleMember               = api.GroupRoleMember
	GroupRoleOwner                = api.GroupRoleOwner
	InteractAdminOnly             = api.InteractAdminOnly
	InteractDuplicate             = api.InteractDuplicate
	InteractFail                  = api.InteractFail
	InteractNoPermission          = api.InteractNoPermission
	InteractOK                    = api.InteractOK
	InteractTooFrequent           = api.InteractTooFrequent
	JoinOpApprove                 = api.JoinOpApprove
	JoinOpDecline                 = api.JoinOpDecline
	MenuItemLink                  = api.MenuItemLink
	MenuItemMenu                  = api.MenuItemMenu
	MenuItemSendMessage           = api.MenuItemSendMessage
	MenuItemSwitch                = api.MenuItemSwitch
	MuteOpAdd                     = api.MuteOpAdd
	MuteOpDel                     = api.MuteOpDel
	MuteOpUpdate                  = api.MuteOpUpdate
	PanelItemCommand              = api.PanelItemCommand
	PanelItemLink                 = api.PanelItemLink
	PanelScopeC2C                 = api.PanelScopeC2C
	PanelScopeChannel             = api.PanelScopeChannel
	PanelScopeDM                  = api.PanelScopeDM
	PanelScopeGroup               = api.PanelScopeGroup
	PanelTargetAll                = api.PanelTargetAll
	PanelTargetOpAdd              = api.PanelTargetOpAdd
	PanelTargetOpDel              = api.PanelTargetOpDel
	PanelTargetSpecific           = api.PanelTargetSpecific
	ProdBaseURL                   = api.ProdBaseURL
	StrategyEnableOff             = api.StrategyEnableOff
	StrategyEnableOn              = api.StrategyEnableOn
	StreamMarkdown                = api.StreamMarkdown
	StreamText                    = api.StreamText
)
