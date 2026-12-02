package im

import (
	"context"
	"time"

	"goim-business/internal/client/goim"
	"goim-business/internal/pkg/convert"
	"goim-business/internal/pkg/reqctx"
	"goim-business/internal/service/ports"
)

// sessionTokenTTLGuard 在 token 到期前提前刷新，避免临界过期导致调用失败。
// 与账号服务写缓存的口径一致：命中缓存时 token 至少还有 10 分钟有效期。
const sessionTokenTTLGuard = 10 * time.Minute

// SessionTokenSource 按登录会话兑换并缓存 IM token。
// 同一用户在同一平台可能有多个会话，token 必须按 sid 隔离，不能跨会话复用；
// 平台取自会话，保证与用户接入端一致。缓存读取失败按未命中处理，不因 Redis 异常阻断调用。
type SessionTokenSource struct {
	client *goim.Client
	cache  ports.IMTokenCache
	now    func() time.Time
}

// NewSessionTokenSource 构造会话 token 来源；cache 可为 nil。
func NewSessionTokenSource(client *goim.Client, cache ports.IMTokenCache) *SessionTokenSource {
	return &SessionTokenSource{client: client, cache: cache, now: time.Now}
}

// SessionToken 返回当前会话的 IM token：优先复用缓存，未命中时用 admin token 兑换并按 sid 回写。
func (s *SessionTokenSource) SessionToken(ctx context.Context) (string, error) {
	session, ok := reqctx.From(ctx)
	if !ok || session.UserID <= 0 || session.SessionID <= 0 {
		return "", ports.ErrNoSession
	}
	userID := convert.ToString(session.UserID)
	if s.cache != nil {
		token, expireAt, hit, err := s.cache.Get(ctx, userID, session.SessionID)
		if err == nil && hit && expireAt.After(s.now()) {
			return token, nil
		}
	}
	token, err := s.client.UserToken(ctx, userID, int(session.Platform))
	if err != nil {
		return "", err
	}
	if s.cache != nil {
		if ttl := token.ExpireAt.Sub(s.now()) - sessionTokenTTLGuard; ttl > 0 {
			_ = s.cache.Set(ctx, userID, session.SessionID, token.Value, token.ExpireAt, ttl)
		}
	}
	return token.Value, nil
}

// asCaller 把当前会话的 IM token 注入 ctx，供 goim 客户端以用户身份调用。
// 缺少会话或 token 来源未装配时返回端口错误，绝不回退 admin token。
func asCaller(ctx context.Context, tokens *SessionTokenSource) (context.Context, error) {
	if tokens == nil {
		return nil, ports.ErrIMNotReady
	}
	token, err := tokens.SessionToken(ctx)
	if err != nil {
		return nil, err
	}
	return goim.WithUserToken(ctx, token), nil
}
