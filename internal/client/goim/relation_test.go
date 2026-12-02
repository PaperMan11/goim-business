package goim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// newRelationServer 构造带 admin token 与用户 token 的 im-api 桩服务。
// 关系域接口以用户身份调用，桩服务会校验请求携带的是用户 token。
func newRelationServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, path string)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case apiPrefix + "/auth/get_admin_token":
			writeResponse(w, 0, "ok", map[string]any{"token": "admin-token", "expireTimeSeconds": 300})
			return
		case apiPrefix + "/auth/get_user_token":
			writeResponse(w, 0, "ok", map[string]any{"token": "user-token", "expireTimeSeconds": 3600})
			return
		}
		require.Equal(t, "user-token", r.Header.Get(headerToken))
		handler(w, r, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
}

// relationCtx 返回携带用户 token 的 ctx：关系域接口必须以用户身份调用。
func relationCtx() context.Context {
	return WithUserToken(context.Background(), "user-token")
}

func TestFriendListParsesFriends(t *testing.T) {
	var body friendListRequest
	c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
		require.Equal(t, apiPrefix+"/relation/get_friend_list", path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		writeResponse(w, 0, "ok", friendListResponse{
			Total: 1,
			FriendsInfo: []friendInfoDetail{{
				Remark:     "老同学",
				CreateTime: 1700000000,
				AddSource:  1,
				IsPinned:   true,
				FriendUser: relationUserInfo{UserID: "42", Nickname: "Bob", FaceURL: "https://cdn/bob.png"},
			}},
		})
	})

	items, total, err := c.FriendList(relationCtx(), " 7 ", 2, 30)
	require.NoError(t, err)
	require.Equal(t, int32(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "42", items[0].UserID)
	require.Equal(t, "Bob", items[0].Nickname)
	require.Equal(t, "https://cdn/bob.png", items[0].AvatarURL)
	require.Equal(t, "老同学", items[0].Remark)
	require.True(t, items[0].IsPinned)
	require.EqualValues(t, 1700000000, items[0].CreatedAt.Unix())

	require.Equal(t, "7", body.UserID)
	require.Equal(t, int32(2), body.Pagination.PageNumber)
	require.Equal(t, int32(30), body.Pagination.ShowNumber)
}

func TestReceivedFriendAppliesParsesCapitalizedField(t *testing.T) {
	c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
		require.Equal(t, apiPrefix+"/relation/get_friend_apply_list", path)
		// goim 该接口的列表字段首字母大写，解析必须兼容。
		writeResponse(w, 0, "ok", map[string]any{
			"total": 1,
			"FriendRequests": []friendRequest{{
				FromUserID:   "42",
				FromNickname: "Bob",
				ToUserID:     "7",
				HandleResult: -1,
				ReqMsg:       "加个好友",
				CreateTime:   1700000000,
				HandleTime:   1700000100,
			}},
		})
	})

	items, total, err := c.ReceivedFriendApplies(relationCtx(), "7", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int32(1), total)
	require.Len(t, items, 1)
	require.Equal(t, int8(-1), items[0].HandleResult)
	require.Equal(t, "加个好友", items[0].ReqMsg)
	require.False(t, items[0].HandledAt.IsZero())
}

func TestRespondFriendApplyMapsAgreeFlag(t *testing.T) {
	cases := []struct {
		agree  bool
		result float64
	}{
		{agree: true, result: 1},
		{agree: false, result: 2},
	}
	for _, tc := range cases {
		var body map[string]any
		c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
			require.Equal(t, apiPrefix+"/relation/add_friend_response", path)
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			writeResponse(w, 0, "ok", nil)
		})
		require.NoError(t, c.RespondFriendApply(relationCtx(), "42", "7", tc.agree, "好的"))
		require.Equal(t, tc.result, body["handleResult"])
		require.Equal(t, "42", body["fromUserID"])
		require.Equal(t, "7", body["toUserID"])
	}
}

func TestSearchUsersSendsUserIDOrNickname(t *testing.T) {
	var body userSearchRequest
	c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
		require.Equal(t, apiPrefix+"/user/get_users", path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		writeResponse(w, 0, "ok", userSearchResponse{
			Total: 1,
			Users: []relationUserInfo{{UserID: "42", Nickname: "Bob"}},
		})
	})

	items, total, err := c.SearchUsers(relationCtx(), "42", "", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int32(1), total)
	require.Equal(t, "Bob", items[0].Nickname)
	require.Equal(t, "42", body.UserID)
	require.Empty(t, body.NickName)
}

func TestDeleteFriendAndBlacksPayload(t *testing.T) {
	var paths []string
	c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "7", body["ownerUserID"])
		if path == apiPrefix+"/relation/delete_friend" {
			require.Equal(t, "42", body["friendUserID"])
		} else {
			require.Equal(t, "42", body["blackUserID"])
		}
		paths = append(paths, path)
		writeResponse(w, 0, "ok", nil)
	})

	require.NoError(t, c.DeleteFriend(relationCtx(), "7", "42"))
	require.NoError(t, c.AddBlack(relationCtx(), "7", "42"))
	require.NoError(t, c.RemoveBlack(relationCtx(), "7", "42"))
	require.Equal(t, []string{
		apiPrefix + "/relation/delete_friend",
		apiPrefix + "/relation/add_black",
		apiPrefix + "/relation/remove_black",
	}, paths)
}

func TestBlackListParsesBlacks(t *testing.T) {
	c := newRelationServer(t, func(w http.ResponseWriter, r *http.Request, path string) {
		require.Equal(t, apiPrefix+"/relation/get_black_list", path)
		writeResponse(w, 0, "ok", map[string]any{
			"total": 1,
			"blacks": []blackDetail{{
				CreateTime:    1700000000,
				AddSource:     2,
				BlackUserInfo: relationUserInfo{UserID: "42", Nickname: "Bob"},
			}},
		})
	})

	items, total, err := c.BlackList(relationCtx(), "7", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int32(1), total)
	require.Equal(t, "42", items[0].UserID)
	require.Equal(t, int32(2), items[0].AddSource)
}

func TestRelationCallsRejectEmptyUserID(t *testing.T) {
	c := New(Config{BaseURL: "http://example.invalid", AdminUserID: "admin", AdminSecret: "secret"})
	_, _, err := c.FriendList(relationCtx(), "  ", 1, 20)
	require.Error(t, err)
	require.Error(t, c.AddFriend(relationCtx(), "7", " ", ""))
	require.Error(t, c.AddBlack(relationCtx(), " ", "42"))
}

func TestRelationCallsDisabled(t *testing.T) {
	c := New(Config{})
	_, _, err := c.FriendList(relationCtx(), "7", 1, 20)
	require.ErrorIs(t, err, ErrDisabled)
	require.ErrorIs(t, c.DeleteFriend(relationCtx(), "7", "42"), ErrDisabled)
}
