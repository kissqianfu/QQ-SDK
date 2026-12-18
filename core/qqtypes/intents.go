package qqtypes

// WebSocket 订阅 intents 位（官方值；本 SDK 只涉及群聊/单聊相关位）。
const (
	// IntentGroupMemberEvent 订阅 GROUP_MEMBER_ADD / GROUP_MEMBER_REMOVE / GROUP_JOIN_REQUEST。
	IntentGroupMemberEvent uint32 = 1 << 24
	// IntentGroupAndC2CEvent 订阅 C2C_MESSAGE_CREATE / GROUP_AT_MESSAGE_CREATE / GROUP_MESSAGE_CREATE 等。
	IntentGroupAndC2CEvent uint32 = 1 << 25
	// IntentInteraction 订阅 INTERACTION_CREATE。
	IntentInteraction uint32 = 1 << 26
)

// DefaultIntents 是默认订阅：群成员事件 + 群/单聊消息 + 互动。
// 若未授予群成员事件能力，订阅会被 4014 断开（Run 返回 transport.ErrTerminalClose），此时宿主应显式调小 Intents。
const DefaultIntents = IntentGroupMemberEvent | IntentGroupAndC2CEvent | IntentInteraction
