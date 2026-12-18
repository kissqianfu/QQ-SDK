package send

// options_test.go 覆盖 2026-10 文档新增的出站字段：is_wakeup、force_verify_image_resource、
// 按钮 anchor / permission.type / specify_role_ids，以及 @全体成员 常量。

import "testing"

func TestWakeupMutuallyExclusiveWithAnchors(t *testing.T) {
	if err := NewText("hi").IsWakeup(true).Validate(); err != nil {
		t.Fatalf("IsWakeup(true) Validate() error = %v", err)
	}
	if err := NewText("hi").IsWakeup(true).ReplyTo("m1", 1).Validate(); err == nil {
		t.Fatal("is_wakeup + msg_id 应该被拒绝")
	}
	if err := NewText("hi").IsWakeup(true).ReplyToEvent("e1", 1).Validate(); err == nil {
		t.Fatal("is_wakeup + event_id 应该被拒绝")
	}
	if m := NewText("hi").IsWakeup(true); !m.WakeupEnabled() {
		t.Fatal("WakeupEnabled() = false")
	}
}

func TestForceVerifyImageOnlyForMarkdown(t *testing.T) {
	if err := NewMarkdown("hi").ForceVerifyImageResource(true).Validate(); err != nil {
		t.Fatalf("Markdown + force verify Validate() error = %v", err)
	}
	if !NewMarkdown("hi").ForceVerifyImageResource(true).ImageVerifyEnabled() {
		t.Fatal("ImageVerifyEnabled() = false")
	}
	if err := NewText("hi").ForceVerifyImageResource(true).Validate(); err == nil {
		t.Fatal("force_verify_image_resource 只该对 Markdown 生效")
	}
}

// TestPermissionTypeConstantsSemantics 锁定权限常量的官方语义：wire 值 0/1/2/3
// 依次是指定用户/管理员/所有人/身份组，不存在"仅群主"取值（2 是所有人，勿再写反）。
func TestPermissionTypeConstantsSemantics(t *testing.T) {
	if PermissionTypeSpecifyUser != 0 || PermissionTypeAdmin != 1 ||
		PermissionTypeEveryone != 2 || PermissionTypeRole != 3 {
		t.Fatal("permission.type wire 值被改动，会破坏平台协议")
	}
	// 显式设置时被 PermissionTypeFor 原样透传（0 视为自动推断）。
	for _, v := range []int{PermissionTypeAdmin, PermissionTypeEveryone, PermissionTypeRole} {
		got := Button{PermissionType: v}.PermissionTypeFor()
		if got != v {
			t.Errorf("PermissionTypeFor(%d) = %d，应原样透传", v, got)
		}
	}
	// 无指定对象 + 0（自动推断）落到"所有人"=2。
	if got := (Button{}).PermissionTypeFor(); got != PermissionTypeEveryone {
		t.Errorf("默认 PermissionTypeFor = %d，期望所有人 %d", got, PermissionTypeEveryone)
	}
	// 有指定用户 + 0 落到"指定用户"=0。
	if got := (Button{SpecifyUserIDs: []string{"u1"}}).PermissionTypeFor(); got != PermissionTypeSpecifyUser {
		t.Errorf("指定用户 PermissionTypeFor = %d，期望 %d", got, PermissionTypeSpecifyUser)
	}
}

func TestButtonAnchorAndPermissionTypeValidate(t *testing.T) {
	kb := Keyboard{Rows: [][]Button{{
		{ID: "b1", Label: "选图", ActionType: 2, ActionData: "/选图", Anchor: 1},
		{ID: "b2", Label: "管理", ActionType: 1, ActionData: "x", PermissionType: 1, SpecifyRoleIDs: []string{"r1"}},
	}}}
	if err := NewMarkdown("hi").Keyboard(kb).Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if AtEveryone != "<qqbot-at-everyone />" {
		t.Fatalf("AtEveryone = %q", AtEveryone)
	}
}
