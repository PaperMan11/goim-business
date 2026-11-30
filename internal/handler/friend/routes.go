package friend

import (
	"github.com/gin-gonic/gin"

	"goim-business/internal/app"
	"goim-business/internal/middlewares"
)

// InitRoutes 注册好友关系域路由，全部要求登录。
func InitRoutes(r *gin.RouterGroup, a *app.App) {
	authenticator := middlewares.NewAuthenticator(a.TokenIssuer, a.SessionCache, a.Logger)

	friendRoute := r.Group("/friends")
	friendRoute.Use(authenticator.Middleware())

	friendRoute.GET("", List(a))
	friendRoute.GET("/search", Search(a))

	friendRoute.GET("/applies", ReceivedApplies(a))
	friendRoute.GET("/applies/self", SentApplies(a))
	friendRoute.POST("/applies", Apply(a))
	friendRoute.POST("/applies/response", RespondApply(a))

	// 黑名单是静态段，必须先于 /:userId 注册，否则 gin 会因通配符冲突 panic。
	friendRoute.GET("/blacks", ListBlacks(a))
	friendRoute.POST("/blacks", AddBlack(a))
	friendRoute.DELETE("/blacks/:userId", RemoveBlack(a))

	friendRoute.DELETE("/:userId", DeleteFriend(a))
}
