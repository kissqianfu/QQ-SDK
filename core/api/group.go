package api

import (
	"context"
	"fmt"

	"github.com/kissqianfu/QQ-SDK/core/qqtypes"
)

// GroupInfo 是群基本信息（GET /v2/groups/{group_openid}/info，30 QPS，白名单机器人可用）。
type GroupInfo struct {
	GroupOpenID    string   `json:"group_openid"`
	GroupName      string   `json:"group_name"`
	GroupFingerMem string   `json:"group_finger_memo"` // 群简介
	GroupClassText string   `json:"group_class_text"`  // 群分类
	GroupTags      []string `json:"group_tags"`        // 群标签列表
	GroupMemberNum int      `json:"group_member_num"`  // 群成员人数
	// UnionGroupOpenID 跨应用关联群 openid，当绑定了三方应用时有效（否则为空）。
	UnionGroupOpenID string `json:"union_group_openid,omitempty"`
	// OwnerOpenID 是群主 openid；OwnerUnionOpenID 是群主在应用/开放平台下的统一标识（如有）。
	OwnerOpenID      string `json:"owner_openid,omitempty"`
	OwnerUnionOpenID string `json:"owner_union_openid,omitempty"`
}

// GroupBotState 是机器人在指定群内的状态（GET /v2/groups/{group_openid}/bot_state，30 QPM）。
type GroupBotState struct {
	MemberOpenID      string `json:"member_openid"`
	JoinedAt          string `json:"joined_at"` // 入群时间，RFC3339
	AllowProactiveMsg bool   `json:"allow_proactive_msg"`
	// RecvMsgSetting 接收消息类型：all / only_mention / mention_and_context。
	RecvMsgSetting string `json:"recv_msg_setting"`
	// MemberRole 机器人群成员角色：member 普通成员 / owner 群主 / admin 管理员。
	MemberRole string `json:"member_role"`
	// AdminPermissions 是机器人管理员权限项及群主授权状态（固定 3 项）。
	AdminPermissions []qqtypes.BotPermissionItem `json:"admin_permissions,omitempty"`
}

// 群公告类型（官方 type 字段）。
const (
	GroupAnnounceTypeAnnouncement = "announcement" // 公告
	GroupAnnounceTypeInstruction  = "instruction"  // 入群须知
)

// maxAnnounceLimit 是群公告列表单页上限（官方最大 50）。
const maxAnnounceLimit = 50

// GroupAnnouncement 是公告或入群须知（GET /v2/groups/{group_openid}/announces）。
type GroupAnnouncement struct {
	Content         string   `json:"content"`
	PublishTime     string   `json:"publish_time"` // RFC3339
	Pinned          bool     `json:"pinned"`       // 入群须知恒为 false
	PublisherOpenID string   `json:"publisher_openid"`
	PublisherName   string   `json:"publisher_name"`
	ReadCount       int      `json:"read_count"` // 入群须知恒为 0
	Images          []string `json:"images"`
	// Type 取值见 GroupAnnounceType*。
	Type string `json:"type"`
}

// GroupAnnounceList 是分页的群公告列表（公告与入群须知合并，按时间倒序）。
type GroupAnnounceList struct {
	Announces  []GroupAnnouncement `json:"announces"`
	NextCursor string              `json:"next_cursor"` // 空串表示末页
}

// GroupRestrictSetting 是群禁言状态（GET /v2/groups/{group_openid}/restrict_chat_setting，
// 30 QPM，机器人需群管理员身份）。
type GroupRestrictSetting struct {
	GlobalRule *GlobalMuteRule   `json:"global_rule"` // 群级禁言规则（全员禁言配置）
	Members    []MemberMuteState `json:"members"`     // 当前禁言中的成员列表（不含已过期）
}

// GlobalMuteRule 是全员禁言规则。
type GlobalMuteRule struct {
	// Mode 全员禁言模式：none 未开启 / always 始终禁言 / schedule 定时禁言。
	Mode           string              `json:"mode"`
	ScheduleRules  []MuteScheduleRule  `json:"schedule_rules"`  // 定时禁言规则
	RecurringRules []MuteRecurringRule `json:"recurring_rules"` // 周期禁言规则
}

// MuteScheduleRule 是一次性的定时禁言规则。
type MuteScheduleRule struct {
	TaskID  string `json:"task_id"` // 任务 ID
	StartAt string `json:"start_at"`
	EndAt   string `json:"end_at"`
	Enabled bool   `json:"enabled"`
}

// MuteRecurringRule 是周期性禁言规则。
type MuteRecurringRule struct {
	TaskID    string `json:"task_id"`
	Weekdays  []int  `json:"weekdays"` // 1~7（1=周一，7=周日），可多选
	StartTime string `json:"start_time"`
	// EndTime 为 HH:mm（北京时间）；小于 StartTime 表示跨天到次日。
	EndTime string `json:"end_time"`
	Enabled bool   `json:"enabled"`
}

// MemberMuteState 是单个成员的禁言状态。
type MemberMuteState struct {
	MemberOpenID string `json:"member_openid"`
	MuteExpireAt string `json:"mute_expire_at"` // 禁言到期时间，RFC3339
	Username     string `json:"username"`
	UnionOpenID  string `json:"union_openid"`
}

// GetGroupInfo 获取指定群的基本信息（仅白名单机器人可用，未开通返回 11253）。
func (c *Client) GetGroupInfo(ctx context.Context, groupOpenID string) (*GroupInfo, error) {
	if groupOpenID == "" {
		return nil, fmt.Errorf("api: group_openid 不能为空")
	}
	var out GroupInfo
	if err := c.getJSON(ctx, groupPath(groupOpenID, "/info"), nil, &out); err != nil {
		return nil, fmt.Errorf("api: group info %s: %w", groupOpenID, err)
	}
	return &out, nil
}

// GetGroupBotState 获取机器人在指定群内的状态。
func (c *Client) GetGroupBotState(ctx context.Context, groupOpenID string) (*GroupBotState, error) {
	if groupOpenID == "" {
		return nil, fmt.Errorf("api: group_openid 不能为空")
	}
	var out GroupBotState
	if err := c.getJSON(ctx, groupPath(groupOpenID, "/bot_state"), nil, &out); err != nil {
		return nil, fmt.Errorf("api: group bot state %s: %w", groupOpenID, err)
	}
	return &out, nil
}

// ListGroupAnnounces 分页查询群公告列表（GET /v2/groups/{group_openid}/announces，30 QPS，白名单机器人可用）。
// cursor 首次传空，后续传上次响应的 NextCursor；limit 默认 10，最大 50。
func (c *Client) ListGroupAnnounces(ctx context.Context, groupOpenID, cursor string, limit int) (*GroupAnnounceList, error) {
	if groupOpenID == "" {
		return nil, fmt.Errorf("api: group_openid 不能为空")
	}
	q := pageQuery(cursor, limit, maxAnnounceLimit)
	var out GroupAnnounceList
	if err := c.getJSON(ctx, groupPath(groupOpenID, "/announces"), q, &out); err != nil {
		return nil, fmt.Errorf("api: group announces %s: %w", groupOpenID, err)
	}
	return &out, nil
}

// ListGroupAnnouncesAll 自动翻页拉取全部公告与入群须知（护栏见 paging.go）。
func (c *Client) ListGroupAnnouncesAll(ctx context.Context, groupOpenID string) ([]GroupAnnouncement, error) {
	return paginate(func(cursor string) ([]GroupAnnouncement, string, error) {
		res, err := c.ListGroupAnnounces(ctx, groupOpenID, cursor, 0)
		if err != nil {
			return nil, "", err
		}
		return res.Announces, res.NextCursor, nil
	})
}

// GetGroupRestrictSetting 查询群禁言状态（机器人需拥有群管理员身份）。
func (c *Client) GetGroupRestrictSetting(ctx context.Context, groupOpenID string) (*GroupRestrictSetting, error) {
	if groupOpenID == "" {
		return nil, fmt.Errorf("api: group_openid 不能为空")
	}
	var out GroupRestrictSetting
	if err := c.getJSON(ctx, groupPath(groupOpenID, "/restrict_chat_setting"), nil, &out); err != nil {
		return nil, fmt.Errorf("api: group restrict setting %s: %w", groupOpenID, err)
	}
	return &out, nil
}
