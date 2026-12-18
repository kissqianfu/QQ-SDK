package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGetGroupInfo(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/groups/G1/info" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, `{"group_openid":"G1","group_name":"读书分享会","group_finger_memo":"每周共读一本好书","group_class_text":"文化","group_tags":["阅读","文学"],"group_member_num":256,"union_group_openid":"UG1","owner_openid":"O1","owner_union_openid":"UO1"}`)
	})
	c := newClient(t, srv, seededToken(t))

	info, err := c.GetGroupInfo(context.Background(), "G1")
	if err != nil {
		t.Fatalf("GetGroupInfo() error = %v", err)
	}
	if info.GroupName != "读书分享会" || info.GroupMemberNum != 256 ||
		len(info.GroupTags) != 2 || info.GroupClassText != "文化" {
		t.Fatalf("info = %+v", info)
	}
	if info.UnionGroupOpenID != "UG1" || info.OwnerOpenID != "O1" || info.OwnerUnionOpenID != "UO1" {
		t.Fatalf("union/owner = %+v", info)
	}
}

func TestGetGroupBotState(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/groups/G1/bot_state" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, `{"member_openid":"B1","joined_at":"2025-06-15T14:30:00+08:00","allow_proactive_msg":false,"recv_msg_setting":"only_mention","member_role":"admin","admin_permissions":[{"permission":"remove_member","group_authorized":true},{"permission":"recall_others_message","group_authorized":true},{"permission":"at_all_members","group_authorized":false}]}`)
	})
	c := newClient(t, srv, seededToken(t))

	st, err := c.GetGroupBotState(context.Background(), "G1")
	if err != nil {
		t.Fatalf("GetGroupBotState() error = %v", err)
	}
	if st.MemberOpenID != "B1" || st.RecvMsgSetting != "only_mention" || st.MemberRole != "admin" {
		t.Fatalf("state = %+v", st)
	}
	if len(st.AdminPermissions) != 3 || st.AdminPermissions[0].Permission != "remove_member" ||
		!st.AdminPermissions[0].GroupAuthorized || st.AdminPermissions[2].GroupAuthorized {
		t.Fatalf("admin_permissions = %+v", st.AdminPermissions)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z07:00", st.JoinedAt); err != nil {
		t.Fatalf("joined_at 非 RFC3339: %v", err)
	}
}

func TestListGroupAnnounces(t *testing.T) {
	var gotQuery string
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/groups/G1/announces" {
			http.NotFound(w, r)
			return
		}
		gotQuery = r.URL.RawQuery
		writeJSON(w, 200, `{"announces":[
			{"content":"入群须知","publish_time":"2026-12-03T16:20:34+08:00","pinned":false,"publisher_openid":"P1","publisher_name":"abc","read_count":0,"images":[],"type":"instruction"},
			{"content":"公告","publish_time":"2026-12-03T16:31:08+08:00","pinned":true,"publisher_openid":"P2","publisher_name":"xyz","read_count":2,"images":["https://example.com/a.png"],"type":"announcement"}
		],"next_cursor":"cur-2"}`)
	})
	c := newClient(t, srv, seededToken(t))

	list, err := c.ListGroupAnnounces(context.Background(), "G1", "cur-1", 60)
	if err != nil {
		t.Fatalf("ListGroupAnnounces() error = %v", err)
	}
	if strings.Contains(gotQuery, "cursor=cur-1") == false || strings.Contains(gotQuery, "limit=50") == false {
		t.Fatalf("query = %q, want cursor=cur-1&limit=50（limit 截到 50）", gotQuery)
	}
	if len(list.Announces) != 2 || list.NextCursor != "cur-2" {
		t.Fatalf("list = %+v", list)
	}
	a := list.Announces[1]
	if a.Type != GroupAnnounceTypeAnnouncement || !a.Pinned || a.ReadCount != 2 ||
		len(a.Images) != 1 || a.PublisherOpenID != "P2" {
		t.Fatalf("announcement = %+v", a)
	}
	if list.Announces[0].Type != GroupAnnounceTypeInstruction || list.Announces[0].Pinned {
		t.Fatalf("instruction = %+v", list.Announces[0])
	}
}

func TestListGroupAnnouncesAll(t *testing.T) {
	var cursors []string
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/groups/G1/announces" {
			http.NotFound(w, r)
			return
		}
		cursor := r.URL.Query().Get("cursor")
		cursors = append(cursors, cursor)
		switch cursor {
		case "":
			writeJSON(w, 200, `{"announces":[{"content":"a","type":"announcement"}],"next_cursor":"next"}`)
		case "next":
			writeJSON(w, 200, `{"announces":[{"content":"b","type":"instruction"}],"next_cursor":""}`)
		default:
			t.Errorf("unexpected cursor %q", cursor)
		}
	})
	c := newClient(t, srv, seededToken(t))

	all, err := c.ListGroupAnnouncesAll(context.Background(), "G1")
	if err != nil {
		t.Fatalf("ListGroupAnnouncesAll() error = %v", err)
	}
	if len(all) != 2 || all[0].Content != "a" || all[1].Content != "b" {
		t.Fatalf("all = %+v", all)
	}
	if len(cursors) != 2 || cursors[0] != "" || cursors[1] != "next" {
		t.Fatalf("cursors = %v", cursors)
	}
}

func TestGetGroupRestrictSetting(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/groups/G1/restrict_chat_setting" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, `{
			"global_rule": {
				"mode": "schedule",
				"schedule_rules": [{"task_id":"t1","start_at":"2026-07-22T10:44:00+08:00","end_at":"2026-07-22T11:44:00+08:00","enabled":false}],
				"recurring_rules": [{"task_id":"t2","weekdays":[1,2,3],"start_time":"13:05","end_time":"14:05","enabled":true}]
			},
			"members": [{"member_openid":"M1","mute_expire_at":"2026-08-05T11:23:04+08:00","username":"小明","union_openid":"U1"}]
		}`)
	})
	c := newClient(t, srv, seededToken(t))

	rs, err := c.GetGroupRestrictSetting(context.Background(), "G1")
	if err != nil {
		t.Fatalf("GetGroupRestrictSetting() error = %v", err)
	}
	if rs.GlobalRule == nil || rs.GlobalRule.Mode != "schedule" {
		t.Fatalf("global_rule = %+v", rs.GlobalRule)
	}
	if len(rs.GlobalRule.ScheduleRules) != 1 || len(rs.GlobalRule.RecurringRules) != 1 {
		t.Fatalf("rules = %+v", rs.GlobalRule)
	}
	rec := rs.GlobalRule.RecurringRules[0]
	if rec.TaskID != "t2" || len(rec.Weekdays) != 3 || rec.StartTime != "13:05" || !rec.Enabled {
		t.Fatalf("recurring = %+v", rec)
	}
	if len(rs.Members) != 1 || rs.Members[0].MemberOpenID != "M1" || rs.Members[0].Username != "小明" {
		t.Fatalf("members = %+v", rs.Members)
	}
}

func TestGroupEmptyOpenID(t *testing.T) {
	c := newClient(t, testServer(t, func(w http.ResponseWriter, _ *http.Request) {}), seededToken(t))
	if _, err := c.GetGroupInfo(context.Background(), ""); err == nil {
		t.Fatal("GetGroupInfo(\"\") error = nil, want 校验错误")
	}
	if _, err := c.GetGroupBotState(context.Background(), ""); err == nil {
		t.Fatal("GetGroupBotState(\"\") error = nil, want 校验错误")
	}
	if _, err := c.GetGroupRestrictSetting(context.Background(), ""); err == nil {
		t.Fatal("GetGroupRestrictSetting(\"\") error = nil, want 校验错误")
	}
	if _, err := c.ListGroupAnnounces(context.Background(), "", "", 0); err == nil {
		t.Fatal("ListGroupAnnounces(\"\") error = nil, want 校验错误")
	}
}
