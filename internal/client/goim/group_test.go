package goim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupMemberUserIDs(t *testing.T) {
	var body map[string]string
	var token string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case apiPrefix + "/auth/get_admin_token":
			writeResponse(w, 0, "ok", map[string]any{"token": "admin-token", "expireTimeSeconds": 300})
		case apiPrefix + "/group/get_group_member_user_id":
			token = r.Header.Get(headerToken)
			_ = json.NewDecoder(r.Body).Decode(&body)
			writeResponse(w, 0, "ok", map[string]any{"userIDs": []string{"42", "99"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
	ctx := WithUserToken(context.Background(), "user-token")
	members, err := c.GroupMemberUserIDs(ctx, " 1001 ")
	require.NoError(t, err)
	require.Equal(t, []string{"42", "99"}, members)
	require.Equal(t, "1001", body["groupID"])
	require.Equal(t, "user-token", token)
}

// TestUserAPIRequiresUserToken 验证用户侧接口不会回退 admin token。
func TestUserAPIRequiresUserToken(t *testing.T) {
	c := New(Config{BaseURL: "http://example.invalid", AdminUserID: "admin", AdminSecret: "secret"})
	_, err := c.GroupMemberUserIDs(context.Background(), "1001")
	require.ErrorIs(t, err, ErrUserTokenMissing)

	err = c.SetGroupInfo(context.Background(), SetGroupInfoRequest{GroupID: "1001"})
	require.ErrorIs(t, err, ErrUserTokenMissing)
}

func TestGroupMemberUserIDsDisabled(t *testing.T) {
	c := New(Config{})
	_, err := c.GroupMemberUserIDs(context.Background(), "1001")
	require.ErrorIs(t, err, ErrDisabled)
}

func TestGroupMemberUserIDsRejectsEmptyGroupID(t *testing.T) {
	c := New(Config{BaseURL: "http://example.invalid", AdminUserID: "admin", AdminSecret: "secret"})
	_, err := c.GroupMemberUserIDs(context.Background(), "   ")
	require.Error(t, err)
}

// TestSetGroupMemberInfoWrapsMembers 验证 set_group_member_info 按 goim 契约把成员放进 members 数组，
// 平铺字段会被 goim 忽略并静默成功（设置/取消管理员无效的根因）。
func TestSetGroupMemberInfoWrapsMembers(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPrefix+"/group/set_group_member_info" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		writeResponse(w, 0, "ok", map[string]any{})
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
	role := int32(60)
	err := c.SetGroupMemberInfo(WithUserToken(context.Background(), "user-token"),
		SetGroupMemberInfoRequest{GroupID: "1001", UserID: "42", RoleLevel: &role})
	require.NoError(t, err)

	members, ok := body["members"].([]any)
	require.True(t, ok, "请求体必须是 {members:[...]}")
	require.Len(t, members, 1)
	member, ok := members[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "1001", member["groupID"])
	require.Equal(t, "42", member["userID"])
	roleWrapper, ok := member["roleLevel"].(map[string]any)
	require.True(t, ok, "roleLevel 必须是 wrapperspb 形态")
	require.EqualValues(t, 60, roleWrapper["value"])
	require.NotContains(t, body, "groupID", "成员字段不能平铺在顶层")
}

// TestGetJoinedGroupListUsesFromUserID 验证 get_joined_group_list 使用 goim 的 fromUserID 字段名。
func TestGetJoinedGroupListUsesFromUserID(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPrefix+"/group/get_joined_group_list" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		writeResponse(w, 0, "ok", map[string]any{"total": 0, "groups": []any{}})
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
	_, _, err := c.GetJoinedGroupList(WithUserToken(context.Background(), "user-token"), "42", 1, 20)
	require.NoError(t, err)
	require.Equal(t, "42", body["fromUserID"])
	require.NotContains(t, body, "userID")
}
