package qqtypes

import "testing"

func TestDefaultIntentsIncludesGroupMember(t *testing.T) {
	// 2026-11-03 用户拍板：默认包含 1<<24（群成员/入群申请事件）。
	// 若机器人无该权限会被 4014 断开，此时应显式调小 Intents。
	if DefaultIntents&IntentGroupMemberEvent == 0 {
		t.Fatal("DefaultIntents 应包含 IntentGroupMemberEvent")
	}
	if DefaultIntents != IntentGroupMemberEvent|IntentGroupAndC2CEvent|IntentInteraction {
		t.Fatalf("DefaultIntents = %#x", DefaultIntents)
	}
	if IntentGroupMemberEvent != 1<<24 || IntentGroupAndC2CEvent != 1<<25 || IntentInteraction != 1<<26 {
		t.Fatalf("intent 位错误: %#x %#x %#x", IntentGroupMemberEvent, IntentGroupAndC2CEvent, IntentInteraction)
	}
}
