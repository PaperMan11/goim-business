package im

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"goim-business/internal/client/goim"
	"goim-business/internal/pkg/reqctx"
	"goim-business/internal/service/ports"
)

// fakeTokenCache 是 ports.IMTokenCache 的内存实现，按会话隔离。
type fakeTokenCache struct {
	mu      sync.Mutex
	entries map[string]fakeTokenEntry
}

type fakeTokenEntry struct {
	token    string
	expireAt time.Time
	ttl      time.Duration
}

func newFakeTokenCache() *fakeTokenCache {
	return &fakeTokenCache{entries: make(map[string]fakeTokenEntry)}
}

func fakeTokenKey(userID string, sessionID int64) string {
	return userID + ":sid:" + strconv.FormatInt(sessionID, 10)
}

func (f *fakeTokenCache) Get(_ context.Context, userID string, sessionID int64) (string, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.entries[fakeTokenKey(userID, sessionID)]
	return entry.token, entry.expireAt, ok, nil
}

func (f *fakeTokenCache) Set(_ context.Context, userID string, sessionID int64, token string, expireAt time.Time, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[fakeTokenKey(userID, sessionID)] = fakeTokenEntry{token: token, expireAt: expireAt, ttl: ttl}
	return nil
}

func (f *fakeTokenCache) Delete(_ context.Context, userID string, sessionID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.entries, fakeTokenKey(userID, sessionID))
	return nil
}

// newUserTokenServer 返回统计用户 token 兑换次数、并回显 platformID 的测试服务。
func newUserTokenServer(t *testing.T, exchanges *int32, platforms *atomic.Value) *httptest.Server {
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
			atomic.AddInt32(exchanges, 1)
			var body struct {
				UserID     string `json:"userID"`
				PlatformID int    `json:"platformID"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if platforms != nil {
				platforms.Store(body.PlatformID)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "ok",
				"data": map[string]any{"token": "user-token-" + body.UserID, "expireTimeSeconds": 3600},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSessionTokenExchangesAndCaches(t *testing.T) {
	var exchanges int32
	var platform atomic.Value
	srv := newUserTokenServer(t, &exchanges, &platform)
	client := goim.New(goim.Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
	cache := newFakeTokenCache()
	source := NewSessionTokenSource(client, cache)

	ctx := reqctx.WithSession(context.Background(), reqctx.Session{UserID: 42, SessionID: 1001, Platform: 5})

	token, err := source.SessionToken(ctx)
	require.NoError(t, err)
	require.Equal(t, "user-token-42", token)
	require.Equal(t, int32(1), atomic.LoadInt32(&exchanges))
	require.Equal(t, 5, platform.Load(), "兑换 token 时应使用会话的平台")

	// 第二次命中缓存，不再兑换。
	token, err = source.SessionToken(ctx)
	require.NoError(t, err)
	require.Equal(t, "user-token-42", token)
	require.Equal(t, int32(1), atomic.LoadInt32(&exchanges))
}

func TestSessionTokenIsolatesSessions(t *testing.T) {
	var exchanges int32
	srv := newUserTokenServer(t, &exchanges, nil)
	client := goim.New(goim.Config{BaseURL: srv.URL, AdminUserID: "admin", AdminSecret: "secret"})
	cache := newFakeTokenCache()
	source := NewSessionTokenSource(client, cache)

	first := reqctx.WithSession(context.Background(), reqctx.Session{UserID: 42, SessionID: 1001, Platform: 5})
	second := reqctx.WithSession(context.Background(), reqctx.Session{UserID: 42, SessionID: 1002, Platform: 5})

	_, err := source.SessionToken(first)
	require.NoError(t, err)
	_, err = source.SessionToken(second)
	require.NoError(t, err)
	require.Equal(t, int32(2), atomic.LoadInt32(&exchanges), "不同会话必须各自兑换，不能复用")

	_, _, ok, err := cache.Get(context.Background(), "42", 1001)
	require.NoError(t, err)
	require.True(t, ok)
	_, _, ok, err = cache.Get(context.Background(), "42", 1002)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestSessionTokenRequiresSession(t *testing.T) {
	source := NewSessionTokenSource(goim.New(goim.Config{BaseURL: "http://example.invalid"}), newFakeTokenCache())

	_, err := source.SessionToken(context.Background())
	require.ErrorIs(t, err, ports.ErrNoSession)
}

func TestAsCallerErrors(t *testing.T) {
	ctx := context.Background()

	// token 来源未装配。
	_, err := asCaller(ctx, nil)
	require.ErrorIs(t, err, ports.ErrIMNotReady)

	// 缺少会话：即使已装配来源也必须失败，不得回退 admin token。
	source := NewSessionTokenSource(goim.New(goim.Config{BaseURL: "http://example.invalid"}), nil)
	_, err = asCaller(ctx, source)
	require.ErrorIs(t, err, ports.ErrNoSession)
}

// TestGroupClientRequiresSession 验证群组接口在缺少会话时快速失败，不发起远端调用。
func TestGroupClientRequiresSession(t *testing.T) {
	client := NewClient(goim.New(goim.Config{BaseURL: "http://example.invalid"}),
		WithSessionTokens(NewSessionTokenSource(goim.New(goim.Config{BaseURL: "http://example.invalid"}), nil)))

	_, err := client.GetGroupsInfo(context.Background(), []string{"1001"})
	require.ErrorIs(t, err, ports.ErrNoSession)

	err = client.SetGroupInfo(context.Background(), "1001", ports.GroupInfoUpdate{})
	require.ErrorIs(t, err, ports.ErrNoSession)
}
