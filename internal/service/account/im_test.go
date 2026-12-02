package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "goim-business/internal/domain/account"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/service/ports"
	"goim-business/internal/types"
)

func TestRegisterProvisionIM(t *testing.T) {
	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	ctx := context.Background()

	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.Token.AccessToken)
	require.NotEmpty(t, resp.RefreshToken)

	userID := idOf(t, resp.User.UserID)
	stored, err := env.users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusReady, stored.IMStatus)
	require.NotNil(t, stored.IMSyncedAt)

	calls, gotUserID, gotNickname := env.provisioner.last()
	require.Equal(t, 1, calls)
	require.Equal(t, "1", gotUserID)
	require.Equal(t, "alice", gotNickname)
}

func TestRegisterIMFailureKeepsRegistration(t *testing.T) {
	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	env.provisioner.setErr(errors.New("im 不可用"))
	ctx := context.Background()

	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.Token.AccessToken)
	require.NotEmpty(t, resp.RefreshToken)

	stored, err := env.users.GetByID(ctx, idOf(t, resp.User.UserID))
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusFailed, stored.IMStatus)
	require.Nil(t, stored.IMSyncedAt)
}

func TestRegisterIMDisabled(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)

	stored, err := env.users.GetByID(ctx, idOf(t, resp.User.UserID))
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusPending, stored.IMStatus)
	require.Nil(t, stored.IMSyncedAt)
	require.Equal(t, 0, env.provisioner.callCount())
}

func TestRetryIMProvisionSucceeds(t *testing.T) {
	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	env.provisioner.setErr(errors.New("im 不可用"))
	ctx := context.Background()

	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	userID := idOf(t, resp.User.UserID)

	stored, err := env.users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusFailed, stored.IMStatus)

	env.provisioner.setErr(nil)
	require.NoError(t, env.svc.RetryIMProvision(ctx, userID))

	stored, err = env.users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusReady, stored.IMStatus)
	require.NotNil(t, stored.IMSyncedAt)
}

func TestRetryIMProvisionSendsAvatar(t *testing.T) {
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AvatarURL = func(objectKey string) string {
			return "https://files.example.com/goim-business/" + objectKey
		}
	})
	env.provisioner.setEnabled(true)
	env.provisioner.setErr(errors.New("im 不可用"))
	ctx := context.Background()

	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	userID := idOf(t, resp.User.UserID)

	avatarKey := "public/avatar/1/file_0198c2f0.png"
	_, err = env.svc.UpdateProfile(ctx, userID, types.UpdateProfileRequest{AvatarKey: &avatarKey})
	require.NoError(t, err)

	// 开通重试时用户已有头像，注册请求应一并携带 faceURL，而不是等下一次资料同步。
	env.provisioner.setErr(nil)
	require.NoError(t, env.svc.RetryIMProvision(ctx, userID))

	calls, gotUserID, gotNickname, gotAvatar := env.provisioner.lastRegister()
	require.Equal(t, 2, calls)
	require.Equal(t, "1", gotUserID)
	require.Equal(t, "alice", gotNickname)
	require.Equal(t, "https://files.example.com/goim-business/public/avatar/1/file_0198c2f0.png", gotAvatar)
}

func TestRetryIMProvisionSyncsProfileWhenUserAlreadyExists(t *testing.T) {
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AvatarURL = func(objectKey string) string {
			return "https://files.example.com/goim-business/" + objectKey
		}
	})
	ctx := context.Background()

	// IM 未启用时注册保持 Pending，先落一个头像再重试开通。
	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	userID := idOf(t, resp.User.UserID)

	avatarKey := "public/avatar/1/file_0198c2f0.png"
	_, err = env.svc.UpdateProfile(ctx, userID, types.UpdateProfileRequest{AvatarKey: &avatarKey})
	require.NoError(t, err)

	// IM 侧账号已存在（如其他系统预建）：注册命中 1102，应补一次全量资料同步而不是直接标记完成。
	env.provisioner.setEnabled(true)
	env.provisioner.setErr(ports.ErrIMUserAlreadyExists)
	require.NoError(t, env.svc.RetryIMProvision(ctx, userID))

	stored, err := env.users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, domain.IMStatusReady, stored.IMStatus)

	updateCalls, _, gotNickname, gotAvatar := env.provisioner.lastUpdate()
	require.Equal(t, 1, updateCalls)
	require.Equal(t, "alice", gotNickname)
	require.Equal(t, "https://files.example.com/goim-business/public/avatar/1/file_0198c2f0.png", gotAvatar)
	require.Equal(t, 1, env.provisioner.callCount())
}

func TestRetryIMProvisionErrors(t *testing.T) {
	ctx := context.Background()

	env := newTestEnv(t, nil)
	requireCode(t, env.svc.RetryIMProvision(ctx, 999), errcode.CodeNotFound)

	env.provisioner.setEnabled(false)
	resp, err := env.svc.Register(ctx, types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	requireCode(t, env.svc.RetryIMProvision(ctx, idOf(t, resp.User.UserID)), errcode.CodeDependency)
}

func registerIMReadySession(t *testing.T, env *testEnv) (userID, sessionID int64) {
	t.Helper()
	resp, err := env.svc.Register(context.Background(), types.RegisterRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  testDevice,
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	return idOf(t, resp.User.UserID), idOf(t, resp.SessionID)
}

func registerIMReadyUser(t *testing.T, env *testEnv) int64 {
	t.Helper()
	userID, _ := registerIMReadySession(t, env)
	return userID
}

func TestIMTokenCacheHitSkipsClient(t *testing.T) {
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IMAPIBaseURL = "https://im.example.com/api/v1"
		cfg.IMWSURL = "wss://im.example.com/ws"
	})
	env.provisioner.setEnabled(true)
	ctx := context.Background()
	userID, sessionID := registerIMReadySession(t, env)

	expireAt := env.svc.now().Add(20 * time.Minute)
	env.imTokens.seed("1", sessionID, "cached-token", expireAt)

	resp, err := env.svc.IMToken(ctx, userID, testPlatform, sessionID)
	require.NoError(t, err)
	require.Equal(t, "cached-token", resp.Token)
	require.Equal(t, "1", resp.UserID)
	require.Equal(t, testPlatform, resp.PlatformID)
	require.Equal(t, "https://im.example.com/api/v1", resp.APIBaseURL)
	require.Equal(t, "wss://im.example.com/ws", resp.WSURL)
	require.InDelta(t, float64(20*time.Minute/time.Second), float64(resp.ExpireTimeSeconds), 2)
	require.Equal(t, 0, env.provisioner.tokenCallCount())
}

func TestIMTokenCacheMissFetchesAndWrites(t *testing.T) {
	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	ctx := context.Background()
	userID, sessionID := registerIMReadySession(t, env)

	expireAt := env.svc.now().Add(40 * time.Minute)
	env.provisioner.setToken(&ports.IMToken{Value: "fresh-token", ExpireAt: expireAt}, nil)

	resp, err := env.svc.IMToken(ctx, userID, testPlatform, sessionID)
	require.NoError(t, err)
	require.Equal(t, "fresh-token", resp.Token)
	require.Equal(t, 1, env.provisioner.tokenCallCount())

	entry, ok := env.imTokens.entry("1", sessionID)
	require.True(t, ok, "未命中时应回写缓存")
	require.Equal(t, "fresh-token", entry.token)
	require.Equal(t, expireAt, entry.expireAt)
	// TTL = 剩余有效期 - 10 分钟。
	require.InDelta(t, float64(30*time.Minute/time.Second), float64(entry.ttl/time.Second), 2)
}

// TestIMTokenIsolatesSessions 验证同一用户在同一平台的两个会话各自持有独立的 IM token：
// 一个会话命中缓存时不会复用另一个会话的 token，也不会额外兑换。
func TestIMTokenIsolatesSessions(t *testing.T) {
	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	ctx := context.Background()
	userID, firstSID := registerIMReadySession(t, env)

	second, err := env.svc.Login(ctx, types.LoginRequest{
		LoginName: "alice",
		Password:  testPassword,
		DeviceID:  "device-2",
		Platform:  testPlatform,
	})
	require.NoError(t, err)
	secondSID := idOf(t, second.SessionID)
	require.NotEqual(t, firstSID, secondSID)

	expireAt := env.svc.now().Add(20 * time.Minute)
	env.imTokens.seed("1", firstSID, "token-session-1", expireAt)
	env.provisioner.setToken(&ports.IMToken{Value: "token-session-2", ExpireAt: expireAt}, nil)

	first, err := env.svc.IMToken(ctx, userID, testPlatform, firstSID)
	require.NoError(t, err)
	require.Equal(t, "token-session-1", first.Token)
	require.Equal(t, 0, env.provisioner.tokenCallCount(), "会话 1 命中缓存时不应兑换")

	other, err := env.svc.IMToken(ctx, userID, testPlatform, secondSID)
	require.NoError(t, err)
	require.Equal(t, "token-session-2", other.Token)
	require.Equal(t, 1, env.provisioner.tokenCallCount(), "会话 2 未命中缓存时应单独兑换")

	// 两个会话的缓存互不覆盖。
	firstEntry, ok := env.imTokens.entry("1", firstSID)
	require.True(t, ok)
	require.Equal(t, "token-session-1", firstEntry.token)
	secondEntry, ok := env.imTokens.entry("1", secondSID)
	require.True(t, ok)
	require.Equal(t, "token-session-2", secondEntry.token)
}

func TestIMTokenErrors(t *testing.T) {
	ctx := context.Background()

	env := newTestEnv(t, nil)
	_, err := env.svc.IMToken(ctx, 1, testPlatform, 1)
	requireCode(t, err, errcode.CodeDependency)

	env.provisioner.setEnabled(true)
	_, err = env.svc.IMToken(ctx, 999, testPlatform, 1)
	requireCode(t, err, errcode.CodeNotFound)

	_, err = env.svc.IMToken(ctx, 999, 10, 1)
	requireCode(t, err, errcode.CodeInvalidParam)

	// 缺少会话时不能兑换 IM token。
	_, err = env.svc.IMToken(ctx, 999, testPlatform, 0)
	requireCode(t, err, errcode.CodeUnauthenticated)

	// IM 未启用的注册会保持 Pending，开通完成前不允许兑换 token。
	env.provisioner.setEnabled(false)
	pendingUserID, pendingSID := registerIMReadySession(t, env)
	env.provisioner.setEnabled(true)
	_, err = env.svc.IMToken(ctx, pendingUserID, testPlatform, pendingSID)
	requireCode(t, err, errcode.CodeDependency)
}

func TestIMStatus(t *testing.T) {
	ctx := context.Background()

	env := newTestEnv(t, nil)
	env.provisioner.setEnabled(true)
	userID := registerIMReadyUser(t, env)

	resp, err := env.svc.IMStatus(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, "1", resp.UserID)
	require.Equal(t, int8(1), resp.Status)
	require.NotNil(t, resp.SyncedAt)

	_, err = env.svc.IMStatus(ctx, 999)
	requireCode(t, err, errcode.CodeNotFound)
}
