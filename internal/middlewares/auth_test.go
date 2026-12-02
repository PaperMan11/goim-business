package middlewares

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"goim-business/internal/pkg/reqctx"
	"goim-business/internal/pkg/token"
)

type alwaysActiveSession struct{}

func (alwaysActiveSession) IsActive(_ context.Context, _ string) (bool, error) { return true, nil }

// TestAuthenticatorInjectsSessionContext 验证鉴权通过后会话被写入 Request.Context，
// adapter/service 才能不依赖 gin 拿到会话身份并兑换该会话的 IM token。
func TestAuthenticatorInjectsSessionContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	issuer := token.NewIssuer("test-secret-0123456789", "goim-business", "goim-business-api", 15*time.Minute)
	raw, _, err := issuer.Issue("42", "1001", "device-1", 5, nil)
	require.NoError(t, err)

	var (
		gotSession reqctx.Session
		gotOK      bool
	)
	engine := gin.New()
	engine.GET("/probe", NewAuthenticator(issuer, alwaysActiveSession{}, zap.NewNop()).Middleware(), func(c *gin.Context) {
		gotSession, gotOK = reqctx.From(c.Request.Context())
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)

	require.Equal(t, http.StatusNoContent, resp.Code)
	require.True(t, gotOK)
	require.Equal(t, int64(42), gotSession.UserID)
	require.Equal(t, int64(1001), gotSession.SessionID)
	require.Equal(t, int8(5), gotSession.Platform)
	require.Equal(t, "device-1", gotSession.DeviceID)
}
