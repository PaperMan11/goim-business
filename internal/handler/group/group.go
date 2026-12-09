// Package group 承载群组管理域 HTTP 接口：群 CRUD、成员管理、群主/管理员管理。
package group

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"goim-business/internal/app"
	"goim-business/internal/middlewares"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/pkg/httpx"
	"goim-business/internal/pkg/response"
	"goim-business/internal/types"
)

// Create POST /biz-api/v1/groups
func Create(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupCreateRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.GroupService.Create(c.Request.Context(), middlewares.UserIDFrom(c), req)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// List GET /biz-api/v1/groups
func List(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.GroupService.List(c.Request.Context(), middlewares.UserIDFrom(c), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// Get GET /biz-api/v1/groups/:id
func Get(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		view, err := a.GroupService.Get(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"))
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// Update PATCH /biz-api/v1/groups/:id
func Update(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupUpdateRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.Update(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// Delete DELETE /biz-api/v1/groups/:id
func Delete(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.GroupService.Dismiss(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// Join POST /biz-api/v1/groups/:id/join
func Join(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupJoinRequest
		// 请求体可选：没有 ReqMessage 字段时 body 可以为空。
		_ = httpx.BindJSON(c, &req)
		if err := a.GroupService.Join(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// Leave POST /biz-api/v1/groups/:id/leave
func Leave(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.GroupService.Leave(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// ListMembers GET /biz-api/v1/groups/:id/members
func ListMembers(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		keyword := c.Query("keyword")
		view, err := a.GroupService.ListMembers(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), page, size, keyword)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// Invite POST /biz-api/v1/groups/:id/members
func Invite(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupInviteRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.Invite(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// Kick DELETE /biz-api/v1/groups/:id/members/:userId
func Kick(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupKickRequest
		_ = httpx.BindJSON(c, &req) // reason 可选
		if err := a.GroupService.Kick(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), c.Param("userId"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// Transfer POST /biz-api/v1/groups/:id/transfer
func Transfer(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupTransferRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.Transfer(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// AddAdmins POST /biz-api/v1/groups/:id/admins
func AddAdmins(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupAdminRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.AddAdmins(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// RemoveAdmins DELETE /biz-api/v1/groups/:id/admins
func RemoveAdmins(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupAdminRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.RemoveAdmins(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// MuteGroup POST /biz-api/v1/groups/:id/mute
func MuteGroup(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.GroupService.MuteGroup(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// CancelMuteGroup DELETE /biz-api/v1/groups/:id/mute
func CancelMuteGroup(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.GroupService.CancelMuteGroup(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// MuteGroupMember POST /biz-api/v1/groups/:id/members/:userId/mute
func MuteGroupMember(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupMuteMemberRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.MuteGroupMember(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), c.Param("userId"), req.MutedSeconds); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// CancelMuteGroupMember DELETE /biz-api/v1/groups/:id/members/:userId/mute
func CancelMuteGroupMember(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		// seconds=0 表示取消禁言
		if err := a.GroupService.MuteGroupMember(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), c.Param("userId"), 0); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// ListApplications GET /biz-api/v1/groups/:id/applications
func ListApplications(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.GroupService.ListApplications(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// HandleApplication POST /biz-api/v1/groups/:id/applications/:userId
func HandleApplication(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupApplicationHandleRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.HandleApplication(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), c.Param("userId"), req); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

func pageParams(c *gin.Context) (int32, int32, error) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return int32(page), int32(size), nil
}

// ===== 群文件 =====

// PresignFile POST /biz-api/v1/groups/:id/files/presign
func PresignFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupFilePresignRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		resp, err := a.GroupService.UploadFilePresign(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// CompleteFile POST /biz-api/v1/groups/:id/files/complete
func CompleteFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupFileCompleteRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		resp, err := a.GroupService.CompleteUploadFile(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req.FileID, req.FileName)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// ListFiles GET /biz-api/v1/groups/:id/files
func ListFiles(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
		keyword := strings.TrimSpace(c.Query("keyword"))
		resp, err := a.GroupService.ListFiles(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), keyword, int32(page), int32(pageSize))
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// GetFile GET /biz-api/v1/groups/:id/files/:fileId
func GetFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		fileID, err := strconv.ParseInt(c.Param("fileId"), 10, 64)
		if err != nil || fileID <= 0 {
			response.Abort(c, errcode.ErrInvalidParam.WithMessage("fileId 格式非法"))
			return
		}
		resp, err := a.GroupService.GetFile(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), fileID)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// DeleteFile DELETE /biz-api/v1/groups/:id/files/:fileId
func DeleteFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		fileID, err := strconv.ParseInt(c.Param("fileId"), 10, 64)
		if err != nil || fileID <= 0 {
			response.Abort(c, errcode.ErrInvalidParam.WithMessage("fileId 格式非法"))
			return
		}
		if err := a.GroupService.DeleteFile(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), fileID); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// ===== 群文件分片上传 =====

// PresignMultipartFile POST /biz-api/v1/groups/:id/files/multipart/presign
func PresignMultipartFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupFilePresignRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		resp, err := a.GroupService.UploadMultipartPresign(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// CompleteMultipartFile POST /biz-api/v1/groups/:id/files/multipart/complete
func CompleteMultipartFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupFileMultipartCompleteRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		resp, err := a.GroupService.CompleteMultipartUploadFile(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req.FileID, req.FileName, req.Parts)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, resp)
	}
}

// AbortMultipartFile POST /biz-api/v1/groups/:id/files/multipart/abort
func AbortMultipartFile(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req types.GroupFileAbortMultipartRequest
		if err := httpx.BindJSON(c, &req); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.GroupService.AbortMultipartUploadFile(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("id"), req.FileID); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}
