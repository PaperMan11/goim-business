package types

import "time"

// FriendView 是好友列表条目。
type FriendView struct {
	UserID    string `json:"userId"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
	// Remark 是好友备注；当前版本未开放设置入口，恒为空字符串。
	Remark    string    `json:"remark"`
	AddSource int32     `json:"addSource"`
	IsPinned  bool      `json:"isPinned"`
	CreatedAt time.Time `json:"createdAt"`
}

// FriendListView 是好友列表响应。
type FriendListView struct {
	Total int32        `json:"total"`
	Items []FriendView `json:"items"`
}

// FriendApplyView 是好友申请条目，handleResult 为 0 未处理、1 已同意、-1 已拒绝。
type FriendApplyView struct {
	FromUserID    string     `json:"fromUserId"`
	FromNickname  string     `json:"fromNickname"`
	FromAvatarURL string     `json:"fromAvatarUrl"`
	ToUserID      string     `json:"toUserId"`
	ToNickname    string     `json:"toNickname"`
	ToAvatarURL   string     `json:"toAvatarUrl"`
	HandleResult  int8       `json:"handleResult"`
	ReqMsg        string     `json:"reqMsg"`
	HandlerUserID string     `json:"handlerUserId"`
	HandleMsg     string     `json:"handleMsg"`
	CreatedAt     time.Time  `json:"createdAt"`
	HandledAt     *time.Time `json:"handledAt"`
}

// FriendApplyListView 是好友申请列表响应。
type FriendApplyListView struct {
	Total int32             `json:"total"`
	Items []FriendApplyView `json:"items"`
}

// FriendApplyRequest 是发起好友申请的请求。
type FriendApplyRequest struct {
	UserID  string `json:"userId" binding:"required,max=32"`
	Message string `json:"message" binding:"max=255"`
}

// FriendApplyResponseRequest 是处理好友申请的请求；agree=true 同意，false 拒绝。
type FriendApplyResponseRequest struct {
	UserID  string `json:"userId" binding:"required,max=32"`
	Agree   *bool  `json:"agree" binding:"required"`
	Message string `json:"message" binding:"max=255"`
}

// FriendUserView 是用户搜索结果条目。
type FriendUserView struct {
	UserID    string `json:"userId"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
}

// FriendUserSearchView 是用户搜索响应。
type FriendUserSearchView struct {
	Total int32            `json:"total"`
	Items []FriendUserView `json:"items"`
}

// BlackUserView 是黑名单条目。
type BlackUserView struct {
	UserID    string    `json:"userId"`
	Nickname  string    `json:"nickname"`
	AvatarURL string    `json:"avatarUrl"`
	AddSource int32     `json:"addSource"`
	CreatedAt time.Time `json:"createdAt"`
}

// BlackListView 是黑名单响应。
type BlackListView struct {
	Total int32           `json:"total"`
	Items []BlackUserView `json:"items"`
}

// AddBlackRequest 是拉黑请求。
type AddBlackRequest struct {
	UserID string `json:"userId" binding:"required,max=32"`
}
