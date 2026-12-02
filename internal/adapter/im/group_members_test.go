package im

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"goim-business/internal/cache"
	"goim-business/internal/client/goim"
	"goim-business/internal/pkg/reqctx"
	"goim-business/internal/service/ports"
)

// newGroupMemberServer 返回计数群成员查询次数的 im-api 测试服务。
func newGroupMemberServer(t *testing.T, calls *int32, members []string, code int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/auth/get_admin_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "ok",
				"data": map[string]any{"token": "admin-token", "expireTimeSeconds": 300},
			})
		case "/api/v1/auth/get_user_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "ok",
				"data": map[string]any{"token": "user-token", "expireTimeSeconds": 3600},
			})
		case "/api/v1/group/get_group_member_user_id":
			if r.Header.Get("token") != "user-token" {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 1002, "msg": "no permission"})
				return
			}
			atomic.AddInt32(calls, 1)
			if code != 0 {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": "failed"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "ok",
				"data": map[string]any{"userIDs": members},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestGroupMembers(t *testing.T, srvURL string) *GroupMembers {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	client := goim.New(goim.Config{BaseURL: srvURL, AdminUserID: "admin", AdminSecret: "secret"})
	return NewGroupMembers(
		client,
		NewSessionTokenSource(client, cache.NewIMTokenCache(rdb, "test")),
		cache.NewGroupMemberCache(rdb, "test"),
	)
}

// sessionCtx 返回携带登录会话的 ctx；群成员查询必须以用户身份调用 im-api。
func sessionCtx() context.Context {
	return reqctx.WithSession(context.Background(), reqctx.Session{
		UserID:    42,
		SessionID: 1001,
		Platform:  5,
		DeviceID:  "device-1",
	})
}

func TestGroupMembersCachesMembers(t *testing.T) {
	var calls int32
	srv := newGroupMemberServer(t, &calls, []string{"42", "99"}, 0)
	dir := newTestGroupMembers(t, srv.URL)

	members, err := dir.MemberUserIDs(sessionCtx(), "1001")
	require.NoError(t, err)
	require.Equal(t, []string{"42", "99"}, members)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))

	members, err = dir.MemberUserIDs(sessionCtx(), "1001")
	require.NoError(t, err)
	require.Equal(t, []string{"42", "99"}, members)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls), "缓存命中时不应重复调用 goim")
}

func TestGroupMembersDoesNotCacheFailure(t *testing.T) {
	var calls int32
	srv := newGroupMemberServer(t, &calls, nil, 5000)
	dir := newTestGroupMembers(t, srv.URL)

	_, err := dir.MemberUserIDs(sessionCtx(), "1001")
	require.Error(t, err)
	_, err = dir.MemberUserIDs(sessionCtx(), "1001")
	require.Error(t, err)
	require.Equal(t, int32(2), atomic.LoadInt32(&calls), "失败结果不写缓存，下次需重新查询")
}

// TestGroupMembersRequiresSession 验证缺少会话时不会回退 admin token。
func TestGroupMembersRequiresSession(t *testing.T) {
	var calls int32
	srv := newGroupMemberServer(t, &calls, []string{"42"}, 0)
	dir := newTestGroupMembers(t, srv.URL)

	_, err := dir.MemberUserIDs(context.Background(), "1001")
	require.ErrorIs(t, err, ports.ErrNoSession)
	require.Equal(t, int32(0), atomic.LoadInt32(&calls))
}
