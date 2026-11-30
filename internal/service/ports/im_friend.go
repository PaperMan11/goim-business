package ports

import (
	"context"
	"errors"
	"time"
)

// 关系域端口错误：适配器把 im-api 业务码映射为这些错误，服务层再转成业务错误码。
var (
	// ErrFriendDisabled 表示 IM 未配置，关系能力不可用。
	ErrFriendDisabled = errors.New("IM 关系服务未启用")
	// ErrFriendSelf 表示把目标用户误设为自己。
	ErrFriendSelf = errors.New("不能对自己执行好友操作")
	// ErrFriendBlockedByPeer 表示已被对方拉黑，无法发起申请。
	ErrFriendBlockedByPeer = errors.New("已被对方拉黑")
	// ErrFriendBlackByPeer 表示对方已把自己拉黑。
	ErrFriendBlackByPeer = errors.New("已被对方拉黑")
	// ErrFriendAlreadyFriends 表示双方已经是好友。
	ErrFriendAlreadyFriends = errors.New("已经是好友")
	// ErrFriendNotFriend 表示好友关系不存在。
	ErrFriendNotFriend = errors.New("好友关系不存在")
	// ErrFriendApplyHandled 表示好友申请已被处理。
	ErrFriendApplyHandled = errors.New("好友申请已处理")
	// ErrFriendUserNotFound 表示目标用户未在 IM 注册。
	ErrFriendUserNotFound = errors.New("用户不存在")
	// ErrFriendBlackNotFound 表示黑名单中没有该记录。
	ErrFriendBlackNotFound = errors.New("拉黑记录不存在")
	// ErrFriendForbidden 表示 IM 侧拒绝了本次操作的权限校验。
	ErrFriendForbidden = errors.New("无权操作该用户的好友关系")
	// ErrFriendInvalidParam 表示 IM 侧判定参数非法。
	ErrFriendInvalidParam = errors.New("好友关系参数非法")
)

// FriendProfile 是好友列表条目。
type FriendProfile struct {
	UserID    string
	Nickname  string
	AvatarURL string
	Remark    string
	AddSource int32
	IsPinned  bool
	CreatedAt time.Time
}

// FriendApply 是好友申请记录，HandleResult 为 0 未处理 / 1 已同意 / -1 已拒绝。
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

// FriendBlack 是黑名单条目。
type FriendBlack struct {
	UserID    string
	Nickname  string
	AvatarURL string
	AddSource int32
	CreatedAt time.Time
}

// FriendUser 是用户搜索结果。
type FriendUser struct {
	UserID    string
	Nickname  string
	AvatarURL string
}

// IMFriendClient 是 IMClient 的子接口，封装 IM 侧的好友与黑名单能力；
// 实现必须把 im-api 业务码映射为上述端口错误。
type IMFriendClient interface {
	IMEnabled
	ListFriends(ctx context.Context, userID string, page, size int32) (*Page[FriendProfile], error)
	ReceivedApplies(ctx context.Context, userID string, page, size int32) (*Page[FriendApply], error)
	SentApplies(ctx context.Context, userID string, page, size int32) (*Page[FriendApply], error)
	AddFriend(ctx context.Context, fromUserID, toUserID, reqMsg string) error
	RespondApply(ctx context.Context, fromUserID, toUserID string, agree bool, handleMsg string) error
	DeleteFriend(ctx context.Context, ownerUserID, friendUserID string) error
	ListBlacks(ctx context.Context, userID string, page, size int32) (*Page[FriendBlack], error)
	AddBlack(ctx context.Context, ownerUserID, blackUserID string) error
	RemoveBlack(ctx context.Context, ownerUserID, blackUserID string) error
	SearchUsers(ctx context.Context, userID, nickname string, page, size int32) (*Page[FriendUser], error)
}
