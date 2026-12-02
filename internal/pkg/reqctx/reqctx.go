// Package reqctx 在 context 中携带当前请求的登录会话信息。
// service 与 adapter 层不依赖 gin，通过它拿到会话身份，用于按会话访问 IM 等下游系统。
package reqctx

import "context"

// Session 是当前请求的登录会话。
type Session struct {
	UserID    int64
	SessionID int64
	Platform  int8
	DeviceID  string
}

// sessionKey 是 ctx 中存放会话的键。
type sessionKey struct{}

// WithSession 把登录会话写入 context。
func WithSession(ctx context.Context, session Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// From 读取登录会话；未认证的请求返回 ok=false。
func From(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(sessionKey{}).(Session)
	if !ok {
		return Session{}, false
	}
	return session, true
}
