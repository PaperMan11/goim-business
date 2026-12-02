package goim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Token 是 im-api 签发的用户 token 及到期时间。
type Token struct {
	Value    string
	ExpireAt time.Time
}

// adminTokenRequest 是 /auth/get_admin_token 的请求体。
type adminTokenRequest struct {
	Secret string `json:"secret"`
	UserID string `json:"userID"`
}

// userTokenRequest 是 /auth/get_user_token 的请求体。
type userTokenRequest struct {
	UserID     string `json:"userID"`
	PlatformID int    `json:"platformID"`
}

// ErrUserTokenMissing 表示需要以用户身份调用，但 ctx 未携带用户 IM token。
var ErrUserTokenMissing = errors.New("goim 用户 token 缺失")

// UserToken 为指定用户与平台兑换 IM token，需要 admin token。
func (c *Client) UserToken(ctx context.Context, userID string, platformID int) (*Token, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	var resp tokenResponse
	if err := c.doAsAdmin(ctx, methodUserToken, "/auth/get_user_token", userTokenRequest{
		UserID:     userID,
		PlatformID: platformID,
	}, &resp); err != nil {
		return nil, err
	}
	return &Token{
		Value:    resp.Token,
		ExpireAt: c.now().Add(durationFromSeconds(resp.ExpireTimeSeconds)),
	}, nil
}

// userTokenKey 是 ctx 中携带调用者 IM token 的键。
type userTokenKey struct{}

// WithUserToken 让本次调用以指定用户的 IM token 发起。
// goim 按 token 所属用户的身份鉴权，因此用户发起的调用必须携带其会话 token。
func WithUserToken(ctx context.Context, token string) context.Context {
	if token == "" {
		return ctx
	}
	return context.WithValue(ctx, userTokenKey{}, token)
}

func userTokenFrom(ctx context.Context) string {
	token, _ := ctx.Value(userTokenKey{}).(string)
	return token
}

// doAsAdmin 携带 admin token 调用接口；业务码 1002 视为 token 失效，
// 失效缓存后重新取 token 并只重试一次。
// 仅用于后台/系统侧的调用（开通、资料同步、踢人、token 兑换），不用于用户发起的请求。
func (c *Client) doAsAdmin(ctx context.Context, method, path string, body, out any) error {
	token, err := c.adminTokenValue(ctx)
	if err != nil {
		return err
	}

	data, err := c.post(ctx, method, path, token, body)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Code == codeNoPermission {
			c.invalidateAdminToken(token)
			token, err = c.adminTokenValue(ctx)
			if err != nil {
				return err
			}
			data, err = c.post(ctx, method, path, token, body)
		}
		if err != nil {
			return err
		}
	}

	return decodeResponse(data, out)
}

// doAsUser 携带 ctx 中的用户 IM token 调用接口；缺少 token 时直接失败，不回退 admin token。
func (c *Client) doAsUser(ctx context.Context, method, path string, body, out any) error {
	token := userTokenFrom(ctx)
	if token == "" {
		return ErrUserTokenMissing
	}
	data, err := c.post(ctx, method, path, token, body)
	if err != nil {
		return err
	}
	return decodeResponse(data, out)
}

// decodeResponse 把响应体解析到 out；out 为 nil 或响应为空时跳过。
func decodeResponse(data []byte, out any) error {
	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("goim 响应解析失败: %w", err)
	}
	return nil
}

// adminTokenValue 返回有效的 admin token，必要时在锁内换取并缓存。
func (c *Client) adminTokenValue(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 锁内二次检查：并发请求中只有一个会真正发起换取。
	if c.adminToken != "" && c.now().Before(c.adminTokenExpireAt.Add(-c.tokenRefreshAhead)) {
		return c.adminToken, nil
	}
	return c.fetchAdminToken(ctx)
}

// fetchAdminToken 调用 /auth/get_admin_token，调用方必须持有锁。
func (c *Client) fetchAdminToken(ctx context.Context) (string, error) {
	data, err := c.post(ctx, methodAdminToken, "/auth/get_admin_token", "", adminTokenRequest{
		Secret: c.adminSecret,
		UserID: c.adminUserID,
	})
	if err != nil {
		return "", err
	}

	var resp tokenResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("goim 响应解析失败: %w", err)
	}
	if resp.Token == "" {
		return "", errors.New("goim admin token 响应缺少 token")
	}

	c.adminToken = resp.Token
	c.adminTokenExpireAt = c.now().Add(durationFromSeconds(resp.ExpireTimeSeconds))
	return c.adminToken, nil
}

// invalidateAdminToken 仅清除与失效请求匹配的缓存，避免并发刷新时误删新 token。
func (c *Client) invalidateAdminToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.adminToken == token {
		c.adminToken = ""
		c.adminTokenExpireAt = time.Time{}
	}
}
