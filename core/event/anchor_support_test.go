package event

// anchor_support_test.go 锁定"被动回复 event_id 锚点"的支持事件集合（官方文档口径）。

import "testing"

func TestParseC2CMsgReceiveSetsEventID(t *testing.T) {
	raw := `{"id":"EV-C2C-1","op":0,"t":"C2C_MSG_RECEIVE","d":{"user_openid":"u1","openid":"u1","timestamp":"2026-07-21T10:30:00+08:00"}}`
	ev, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if ev.EventID != "EV-C2C-1" {
		t.Fatalf("EventID = %q, want EV-C2C-1", ev.EventID)
	}
	if ev.Scene != SceneC2C || ev.TargetID != "u1" {
		t.Fatalf("scene/target = %v/%q", ev.Scene, ev.TargetID)
	}
}

func TestParseFriendAddSetsEventID(t *testing.T) {
	raw := `{"id":"EV-FRIEND-1","op":0,"t":"FRIEND_ADD","d":{"openid":"u2","timestamp":1700000000}}`
	ev, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if ev.EventID != "EV-FRIEND-1" {
		t.Fatalf("EventID = %q, want EV-FRIEND-1", ev.EventID)
	}
	if ev.Scene != SceneC2C || ev.TargetID != "u2" {
		t.Fatalf("scene/target = %v/%q", ev.Scene, ev.TargetID)
	}
}

func TestParseGroupBotRecvScopeChangeKeepsEventID(t *testing.T) {
	raw := `{"id":"EV-G-1","op":0,"t":"GROUP_BOT_RECV_SCOPE_CHANGE","d":{
		"group_openid":"g1","bot_openid":"b1","op_member_openid":"m1",
		"recv_msg_setting":"all","previous_recv_msg_setting":"only_mention"}}`
	ev, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if ev.EventID != "EV-G-1" || ev.Scene != SceneGroup || ev.TargetID != "g1" {
		t.Fatalf("event = %+v", ev)
	}
	if ev.GroupBotChange == nil || ev.GroupBotChange.RecvMsgSetting != "all" ||
		ev.GroupBotChange.PreviousRecvMsgSetting != "only_mention" {
		t.Fatalf("GroupBotChange = %+v", ev.GroupBotChange)
	}
	anchors := ev.ReplyAnchors()
	if len(anchors) != 1 || anchors[0] != (Anchor{AnchorEventID, "EV-G-1"}) {
		t.Fatalf("ReplyAnchors = %v, want event_id 锚点", anchors)
	}
}
