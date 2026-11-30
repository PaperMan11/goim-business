package friend

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"goim-business/internal/app"
	"goim-business/internal/pkg/token"
)

func TestInitRoutesRegistersFriendEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	InitRoutes(r.Group("/biz-api/v1"), &app.App{
		TokenIssuer: token.NewIssuer("secret", "issuer", "audience", time.Minute),
		Logger:      zap.NewNop(),
	})

	registered := make(map[string]bool, len(r.Routes()))
	for _, route := range r.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	// 注册顺序（黑名单先于 /:userId）不能触发 gin 通配符冲突。
	for _, want := range []string{
		http.MethodGet + " /biz-api/v1/friends",
		http.MethodGet + " /biz-api/v1/friends/search",
		http.MethodGet + " /biz-api/v1/friends/applies",
		http.MethodPost + " /biz-api/v1/friends/applies",
		http.MethodGet + " /biz-api/v1/friends/applies/self",
		http.MethodPost + " /biz-api/v1/friends/applies/response",
		http.MethodDelete + " /biz-api/v1/friends/:userId",
		http.MethodGet + " /biz-api/v1/friends/blacks",
		http.MethodPost + " /biz-api/v1/friends/blacks",
		http.MethodDelete + " /biz-api/v1/friends/blacks/:userId",
	} {
		require.True(t, registered[want], "缺少路由 %s", want)
	}
}

func TestFriendRoutesRequireAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	InitRoutes(r.Group("/biz-api/v1"), &app.App{
		TokenIssuer: token.NewIssuer("secret", "issuer", "audience", time.Minute),
		Logger:      zap.NewNop(),
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/biz-api/v1/friends", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":1002`)
}
