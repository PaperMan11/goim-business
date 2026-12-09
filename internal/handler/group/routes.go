package group

import (
	"github.com/gin-gonic/gin"

	"goim-business/internal/app"
	"goim-business/internal/middlewares"
)

// InitRoutes 在 /biz-api/v1/groups 下注册群组管理路由，全部要求登录。
func InitRoutes(r *gin.RouterGroup, a *app.App) {
	authenticator := middlewares.NewAuthenticator(a.TokenIssuer, a.SessionCache, a.Logger)

	groupRoute := r.Group("/groups")
	groupRoute.Use(authenticator.Middleware())

	groupRoute.POST("", Create(a))
	groupRoute.GET("", List(a))
	groupRoute.GET("/:id", Get(a))
	groupRoute.PATCH("/:id", Update(a))
	groupRoute.DELETE("/:id", Delete(a))

	groupRoute.POST("/:id/join", Join(a))
	groupRoute.POST("/:id/leave", Leave(a))

	groupRoute.GET("/:id/members", ListMembers(a))
	groupRoute.POST("/:id/members", Invite(a))
	groupRoute.DELETE("/:id/members/:userId", Kick(a))
	groupRoute.POST("/:id/members/:userId/mute", MuteGroupMember(a))
	groupRoute.DELETE("/:id/members/:userId/mute", CancelMuteGroupMember(a))

	groupRoute.POST("/:id/mute", MuteGroup(a))
	groupRoute.DELETE("/:id/mute", CancelMuteGroup(a))

	groupRoute.GET("/:id/applications", ListApplications(a))
	groupRoute.POST("/:id/applications/:userId", HandleApplication(a))

	groupRoute.POST("/:id/transfer", Transfer(a))

	groupRoute.POST("/:id/admins", AddAdmins(a))
	groupRoute.DELETE("/:id/admins", RemoveAdmins(a))

	// 群文件（扁平列表，暂不开放目录）。
	groupRoute.POST("/:id/files/presign", PresignFile(a))
	groupRoute.POST("/:id/files/complete", CompleteFile(a))
	groupRoute.GET("/:id/files", ListFiles(a))
	groupRoute.GET("/:id/files/:fileId", GetFile(a))
	groupRoute.DELETE("/:id/files/:fileId", DeleteFile(a))

	// 群文件分片上传（客户端逐片 PUT 后 complete 合并）。
	groupRoute.POST("/:id/files/multipart/presign", PresignMultipartFile(a))
	groupRoute.POST("/:id/files/multipart/complete", CompleteMultipartFile(a))
	groupRoute.POST("/:id/files/multipart/abort", AbortMultipartFile(a))
}
