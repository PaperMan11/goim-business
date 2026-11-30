// Package friend 承载好友关系域 HTTP 接口：好友列表、好友申请、删除好友、用户搜索与黑名单。
package friend

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goim-business/internal/app"
	"goim-business/internal/middlewares"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/pkg/httpx"
	"goim-business/internal/pkg/response"
	"goim-business/internal/types"
)

// List GET /biz-api/v1/friends
func List(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.FriendService.ListFriends(c.Request.Context(), middlewares.UserIDFrom(c), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// Search GET /biz-api/v1/friends/search
func Search(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.FriendService.SearchUsers(c.Request.Context(), middlewares.UserIDFrom(c), c.Query("keyword"), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// ReceivedApplies GET /biz-api/v1/friends/applies
func ReceivedApplies(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.FriendService.ReceivedApplies(c.Request.Context(), middlewares.UserIDFrom(c), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// SentApplies GET /biz-api/v1/friends/applies/self
func SentApplies(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.FriendService.SentApplies(c.Request.Context(), middlewares.UserIDFrom(c), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// Apply POST /biz-api/v1/friends/applies
func Apply(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in types.FriendApplyRequest
		if err := httpx.BindJSON(c, &in); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.FriendService.Apply(c.Request.Context(), middlewares.UserIDFrom(c), in); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// RespondApply POST /biz-api/v1/friends/applies/response
func RespondApply(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in types.FriendApplyResponseRequest
		if err := httpx.BindJSON(c, &in); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.FriendService.RespondApply(c.Request.Context(), middlewares.UserIDFrom(c), in); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// DeleteFriend DELETE /biz-api/v1/friends/:userId
func DeleteFriend(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.FriendService.DeleteFriend(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("userId")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// ListBlacks GET /biz-api/v1/friends/blacks
func ListBlacks(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size, err := pageParams(c)
		if err != nil {
			response.Abort(c, err)
			return
		}
		view, err := a.FriendService.ListBlacks(c.Request.Context(), middlewares.UserIDFrom(c), page, size)
		if err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, view)
	}
}

// AddBlack POST /biz-api/v1/friends/blacks
func AddBlack(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in types.AddBlackRequest
		if err := httpx.BindJSON(c, &in); err != nil {
			response.Abort(c, err)
			return
		}
		if err := a.FriendService.AddBlack(c.Request.Context(), middlewares.UserIDFrom(c), in); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// RemoveBlack DELETE /biz-api/v1/friends/blacks/:userId
func RemoveBlack(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.FriendService.RemoveBlack(c.Request.Context(), middlewares.UserIDFrom(c), c.Param("userId")); err != nil {
			response.Abort(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// pageParams 解析 page 与 pageSize；缺省由服务层归一化，非数字直接拒绝。
func pageParams(c *gin.Context) (int32, int32, error) {
	page, err := queryInt32(c, "page")
	if err != nil {
		return 0, 0, err
	}
	size, err := queryInt32(c, "pageSize")
	if err != nil {
		return 0, 0, err
	}
	return page, size, nil
}

func queryInt32(c *gin.Context, key string) (int32, error) {
	raw := c.Query(key)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, errcode.ErrInvalidParam.WithMessage(key + " 必须为整数")
	}
	return int32(value), nil
}
