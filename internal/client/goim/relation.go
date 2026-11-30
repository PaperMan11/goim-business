package goim

import (
	"context"
	"errors"
	"strings"
	"time"
)

// FriendInfo 是好友列表中的单条好友信息。
type FriendInfo struct {
	UserID    string
	Nickname  string
	AvatarURL string
	Remark    string
	AddSource int32
	IsPinned  bool
	CreatedAt time.Time
}

// FriendApply 是好友申请记录，handleResult 为 0 未处理 / 1 已同意 / -1 已拒绝。
type FriendApply struct {
	FromUserID    string
	FromNickname  string
	FromAvatarURL string
	ToUserID      string
	ToNickname    string
	ToAvatarURL   string
	HandleResult  int8
	ReqMsg        string
	HandlerUserID string
	HandleMsg     string
	CreatedAt     time.Time
	HandledAt     time.Time
}

// BlackInfo 是黑名单条目。
type BlackInfo struct {
	UserID    string
	Nickname  string
	AvatarURL string
	AddSource int32
	CreatedAt time.Time
}

// UserBrief 是用户搜索结果。
type UserBrief struct {
	UserID    string
	Nickname  string
	AvatarURL string
}

// relationPagination 与 goim 的 sdkws.RequestPagination 字段一致。
type relationPagination struct {
	PageNumber int32 `json:"pageNumber"`
	ShowNumber int32 `json:"showNumber"`
}

// relationUserInfo 与 goim 的 sdkws.UserInfo 字段一致。
type relationUserInfo struct {
	UserID   string `json:"userID"`
	Nickname string `json:"nickname"`
	FaceURL  string `json:"faceURL"`
}

// friendListRequest 是 /relation/get_friend_list 的请求体。
type friendListRequest struct {
	UserID     string             `json:"userID"`
	Pagination relationPagination `json:"pagination"`
}

// friendListResponse 是 /relation/get_friend_list 的响应体。
type friendListResponse struct {
	Total       int32              `json:"total"`
	FriendsInfo []friendInfoDetail `json:"friendsInfo"`
}

type friendInfoDetail struct {
	Remark      string           `json:"remark"`
	CreateTime  int64            `json:"createTime"`
	FriendUser  relationUserInfo `json:"friendUser"`
	AddSource   int32            `json:"addSource"`
	IsPinned    bool             `json:"isPinned"`
	OwnerUserID string           `json:"ownerUserID"`
}

// applyListRequest 是收到/发出的好友申请列表请求体。
type applyListRequest struct {
	UserID     string             `json:"userID"`
	Pagination relationPagination `json:"pagination"`
}

// receivedApplyListResponse 是 /relation/get_friend_apply_list 的响应体（字段首字母大写）。
type receivedApplyListResponse struct {
	Total          int32           `json:"total"`
	FriendRequests []friendRequest `json:"FriendRequests"`
}

// sentApplyListResponse 是 /relation/get_self_friend_apply_list 的响应体。
type sentApplyListResponse struct {
	Total          int32           `json:"total"`
	FriendRequests []friendRequest `json:"friendRequests"`
}

type friendRequest struct {
	FromUserID    string `json:"fromUserID"`
	FromNickname  string `json:"fromNickname"`
	FromFaceURL   string `json:"fromFaceURL"`
	ToUserID      string `json:"toUserID"`
	ToNickname    string `json:"toNickname"`
	ToFaceURL     string `json:"toFaceURL"`
	HandleResult  int32  `json:"handleResult"`
	ReqMsg        string `json:"reqMsg"`
	CreateTime    int64  `json:"createTime"`
	HandlerUserID string `json:"handlerUserID"`
	HandleMsg     string `json:"handleMsg"`
	HandleTime    int64  `json:"handleTime"`
}

// addFriendRequest 是 /relation/add_friend 的请求体。
type addFriendRequest struct {
	FromUserID string `json:"fromUserID"`
	ToUserID   string `json:"toUserID"`
	ReqMsg     string `json:"reqMsg"`
}

// respondApplyRequest 是 /relation/add_friend_response 的请求体。
// goim 只区分 handleResult=2 为拒绝，其余按同意处理。
type respondApplyRequest struct {
	FromUserID   string `json:"fromUserID"`
	ToUserID     string `json:"toUserID"`
	HandleMsg    string `json:"handleMsg"`
	HandleResult int32  `json:"handleResult"`
}

// deleteFriendRequest 是 /relation/delete_friend 的请求体。
type deleteFriendRequest struct {
	OwnerUserID  string `json:"ownerUserID"`
	FriendUserID string `json:"friendUserID"`
}

// blackRequest 是 /relation/add_black 与 /relation/remove_black 的请求体。
type blackRequest struct {
	OwnerUserID string `json:"ownerUserID"`
	BlackUserID string `json:"blackUserID"`
}

// blackListRequest 是 /relation/get_black_list 的请求体。
type blackListRequest struct {
	UserID     string             `json:"userID"`
	Pagination relationPagination `json:"pagination"`
}

// blackListResponse 是 /relation/get_black_list 的响应体。
type blackListResponse struct {
	Total  int32         `json:"total"`
	Blacks []blackDetail `json:"blacks"`
}

type blackDetail struct {
	OwnerUserID   string           `json:"ownerUserID"`
	CreateTime    int64            `json:"createTime"`
	BlackUserInfo relationUserInfo `json:"blackUserInfo"`
	AddSource     int32            `json:"addSource"`
}

// userSearchRequest 是 /user/get_users 的请求体。
type userSearchRequest struct {
	Pagination relationPagination `json:"pagination"`
	UserID     string             `json:"userID,omitempty"`
	NickName   string             `json:"nickName,omitempty"`
}

// userSearchResponse 是 /user/get_users 的响应体。
type userSearchResponse struct {
	Total int32              `json:"total"`
	Users []relationUserInfo `json:"users"`
}

// FriendList 分页查询指定用户的好友列表，需要 admin token。
func (c *Client) FriendList(ctx context.Context, userID string, page, size int32) ([]FriendInfo, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, 0, errors.New("goim 好友列表查询缺少 userID")
	}
	var resp friendListResponse
	if err := c.doWithAdminToken(ctx, methodFriendList, "/relation/get_friend_list", friendListRequest{
		UserID:     userID,
		Pagination: relationPagination{PageNumber: page, ShowNumber: size},
	}, &resp); err != nil {
		return nil, 0, err
	}
	items := make([]FriendInfo, 0, len(resp.FriendsInfo))
	for _, f := range resp.FriendsInfo {
		items = append(items, FriendInfo{
			UserID:    f.FriendUser.UserID,
			Nickname:  f.FriendUser.Nickname,
			AvatarURL: f.FriendUser.FaceURL,
			Remark:    f.Remark,
			AddSource: f.AddSource,
			IsPinned:  f.IsPinned,
			CreatedAt: timeFromUnix(f.CreateTime),
		})
	}
	return items, resp.Total, nil
}

// ReceivedFriendApplies 分页查询收到的好友申请。
func (c *Client) ReceivedFriendApplies(ctx context.Context, userID string, page, size int32) ([]FriendApply, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, 0, errors.New("goim 好友申请查询缺少 userID")
	}
	var resp receivedApplyListResponse
	if err := c.doWithAdminToken(ctx, methodFriendApplyList, "/relation/get_friend_apply_list", applyListRequest{
		UserID:     userID,
		Pagination: relationPagination{PageNumber: page, ShowNumber: size},
	}, &resp); err != nil {
		return nil, 0, err
	}
	return toFriendApplies(resp.FriendRequests), resp.Total, nil
}

// SentFriendApplies 分页查询发出的好友申请。
func (c *Client) SentFriendApplies(ctx context.Context, userID string, page, size int32) ([]FriendApply, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, 0, errors.New("goim 好友申请查询缺少 userID")
	}
	var resp sentApplyListResponse
	if err := c.doWithAdminToken(ctx, methodSelfFriendApplyList, "/relation/get_self_friend_apply_list", applyListRequest{
		UserID:     userID,
		Pagination: relationPagination{PageNumber: page, ShowNumber: size},
	}, &resp); err != nil {
		return nil, 0, err
	}
	return toFriendApplies(resp.FriendRequests), resp.Total, nil
}

// AddFriend 发起好友申请；对方已拉黑、已是好友等业务错误由上层按码映射。
func (c *Client) AddFriend(ctx context.Context, fromUserID, toUserID, reqMsg string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	fromUserID = strings.TrimSpace(fromUserID)
	toUserID = strings.TrimSpace(toUserID)
	if fromUserID == "" || toUserID == "" {
		return errors.New("goim 添加好友缺少 userId")
	}
	return c.doWithAdminToken(ctx, methodAddFriend, "/relation/add_friend", addFriendRequest{
		FromUserID: fromUserID,
		ToUserID:   toUserID,
		ReqMsg:     reqMsg,
	}, nil)
}

// RespondFriendApply 处理好友申请；agree 为 false 时按 goim 约定传 handleResult=2。
func (c *Client) RespondFriendApply(ctx context.Context, fromUserID, toUserID string, agree bool, handleMsg string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	fromUserID = strings.TrimSpace(fromUserID)
	toUserID = strings.TrimSpace(toUserID)
	if fromUserID == "" || toUserID == "" {
		return errors.New("goim 处理好友申请缺少 userId")
	}
	result := int32(1)
	if !agree {
		result = 2
	}
	return c.doWithAdminToken(ctx, methodAddFriendResponse, "/relation/add_friend_response", respondApplyRequest{
		FromUserID:   fromUserID,
		ToUserID:     toUserID,
		HandleMsg:    handleMsg,
		HandleResult: result,
	}, nil)
}

// DeleteFriend 删除好友关系。
func (c *Client) DeleteFriend(ctx context.Context, ownerUserID, friendUserID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	ownerUserID = strings.TrimSpace(ownerUserID)
	friendUserID = strings.TrimSpace(friendUserID)
	if ownerUserID == "" || friendUserID == "" {
		return errors.New("goim 删除好友缺少 userId")
	}
	return c.doWithAdminToken(ctx, methodDeleteFriend, "/relation/delete_friend", deleteFriendRequest{
		OwnerUserID:  ownerUserID,
		FriendUserID: friendUserID,
	}, nil)
}

// BlackList 分页查询黑名单。
func (c *Client) BlackList(ctx context.Context, userID string, page, size int32) ([]BlackInfo, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, 0, errors.New("goim 黑名单查询缺少 userID")
	}
	var resp blackListResponse
	if err := c.doWithAdminToken(ctx, methodBlackList, "/relation/get_black_list", blackListRequest{
		UserID:     userID,
		Pagination: relationPagination{PageNumber: page, ShowNumber: size},
	}, &resp); err != nil {
		return nil, 0, err
	}
	items := make([]BlackInfo, 0, len(resp.Blacks))
	for _, b := range resp.Blacks {
		items = append(items, BlackInfo{
			UserID:    b.BlackUserInfo.UserID,
			Nickname:  b.BlackUserInfo.Nickname,
			AvatarURL: b.BlackUserInfo.FaceURL,
			AddSource: b.AddSource,
			CreatedAt: timeFromUnix(b.CreateTime),
		})
	}
	return items, resp.Total, nil
}

// AddBlack 把目标用户加入黑名单；不会同时解除好友关系。
func (c *Client) AddBlack(ctx context.Context, ownerUserID, blackUserID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	ownerUserID = strings.TrimSpace(ownerUserID)
	blackUserID = strings.TrimSpace(blackUserID)
	if ownerUserID == "" || blackUserID == "" {
		return errors.New("goim 拉黑缺少 userId")
	}
	return c.doWithAdminToken(ctx, methodAddBlack, "/relation/add_black", blackRequest{
		OwnerUserID: ownerUserID,
		BlackUserID: blackUserID,
	}, nil)
}

// RemoveBlack 把目标用户移出黑名单。
func (c *Client) RemoveBlack(ctx context.Context, ownerUserID, blackUserID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	ownerUserID = strings.TrimSpace(ownerUserID)
	blackUserID = strings.TrimSpace(blackUserID)
	if ownerUserID == "" || blackUserID == "" {
		return errors.New("goim 解除拉黑缺少 userId")
	}
	return c.doWithAdminToken(ctx, methodRemoveBlack, "/relation/remove_black", blackRequest{
		OwnerUserID: ownerUserID,
		BlackUserID: blackUserID,
	}, nil)
}

// SearchUsers 按 userID 精确或昵称模糊搜索已开通 IM 的用户。
// userID 与 nickname 至少传一个；nickname 由 goim 直接作为正则使用，调用方需先做字符白名单校验。
func (c *Client) SearchUsers(ctx context.Context, userID, nickname string, page, size int32) ([]UserBrief, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	nickname = strings.TrimSpace(nickname)
	if userID == "" && nickname == "" {
		return nil, 0, errors.New("goim 用户搜索缺少关键词")
	}
	var resp userSearchResponse
	if err := c.doWithAdminToken(ctx, methodUserSearch, "/user/get_users", userSearchRequest{
		Pagination: relationPagination{PageNumber: page, ShowNumber: size},
		UserID:     userID,
		NickName:   nickname,
	}, &resp); err != nil {
		return nil, 0, err
	}
	items := make([]UserBrief, 0, len(resp.Users))
	for _, u := range resp.Users {
		items = append(items, UserBrief{
			UserID:    u.UserID,
			Nickname:  u.Nickname,
			AvatarURL: u.FaceURL,
		})
	}
	return items, resp.Total, nil
}

func toFriendApplies(requests []friendRequest) []FriendApply {
	items := make([]FriendApply, 0, len(requests))
	for _, r := range requests {
		apply := FriendApply{
			FromUserID:    r.FromUserID,
			FromNickname:  r.FromNickname,
			FromAvatarURL: r.FromFaceURL,
			ToUserID:      r.ToUserID,
			ToNickname:    r.ToNickname,
			ToAvatarURL:   r.ToFaceURL,
			HandleResult:  int8(r.HandleResult),
			ReqMsg:        r.ReqMsg,
			HandlerUserID: r.HandlerUserID,
			HandleMsg:     r.HandleMsg,
			CreatedAt:     timeFromUnix(r.CreateTime),
			HandledAt:     timeFromUnix(r.HandleTime),
		}
		items = append(items, apply)
	}
	return items
}

// timeFromUnix 把 goim 的秒级时间戳转为 UTC 时间；非正数返回零值。
func timeFromUnix(seconds int64) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
