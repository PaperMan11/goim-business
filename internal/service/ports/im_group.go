package ports

import (
	"context"
	"errors"
	"time"
)

// 群组域端口错误：适配器把 im-api 群组业务码映射为这些错误，服务层再转成业务错误码。
var (
	// ErrGroupDisabled 表示 IM 未配置，群组能力不可用。
	ErrGroupDisabled = errors.New("IM 群组服务未启用")
	// ErrGroupNotFound 表示群组不存在或已解散。
	ErrGroupNotFound = errors.New("群组不存在")
	// ErrGroupDismissed 表示群组已被解散。
	ErrGroupDismissed = errors.New("群组已解散")
	// ErrGroupAlreadyDismissed 表示重复解散。
	ErrGroupAlreadyDismissed = errors.New("群组已解散")
	// ErrGroupNotMember 表示当前用户不在群内。
	ErrGroupNotMember = errors.New("不是群成员")
	// ErrGroupRequestHandled 表示入群申请已被处理。
	ErrGroupRequestHandled = errors.New("入群申请已处理")
	// ErrGroupMuted 表示群组被全员禁言。
	ErrGroupMuted = errors.New("群组已被全员禁言")
	// ErrGroupMemberMuted 表示成员被禁言。
	ErrGroupMemberMuted = errors.New("成员被禁言")
	// ErrGroupForbidden 表示 IM 侧拒绝了本次操作的权限校验。
	ErrGroupForbidden = errors.New("无权操作该群组")
	// ErrGroupInvalidParam 表示 IM 侧判定参数非法。
	ErrGroupInvalidParam = errors.New("群组参数非法")
)

// GroupInfo 是 IM 侧返回的群组信息。
type GroupInfo struct {
	GroupID          string
	GroupName        string
	Notification     string
	Introduction     string
	FaceURL          string
	OwnerUserID      string
	CreateTime       time.Time
	MemberCount      uint32
	GroupType        int32
	NeedVerification int32
}

// GroupMember 是 IM 侧返回的群成员。
type GroupMember struct {
	UserID      string
	Nickname    string
	FaceURL     string
	RoleLevel   int32
	JoinTime    time.Time
	JoinSource  int32
	MuteEndTime time.Time
}

// GroupInfoUpdate 是群资料局部更新参数；指针为 nil 表示不修改该字段。
type GroupInfoUpdate struct {
	GroupName        *string
	Notification     *string
	Introduction     *string
	FaceURL          *string
	NeedVerification *int32
}

// GroupApplication 是 IM 侧返回的入群申请。
type GroupApplication struct {
	UserID        string
	Nickname      string
	FaceURL       string
	ReqMsg        string
	ReqTime       time.Time
	HandleResult  int32
	HandleMsg     string
	HandleTime    time.Time
	JoinSource    int32
	InviterUserID string
}

// IMGroupClient 是 IMClient 的子接口，封装 IM 侧的群组能力。
// 实现必须把 im-api 业务码映射为上述端口错误。
// 调用者身份由 ctx 中的登录会话决定：实现必须以该会话的 IM token 调用，不得回退 admin token。
type IMGroupClient interface {
	IMEnabled

	// CreateGroup 创建群，返回新建群的完整信息；ownerUserID 为群主，即当前会话用户。
	CreateGroup(ctx context.Context, name, notification, introduction, faceURL string, memberIDs, adminIDs []string, ownerUserID string, groupType, needVerification int32) (*GroupInfo, error)
	// GetJoinedGroupList 分页查询指定用户加入的群。
	GetJoinedGroupList(ctx context.Context, userID string, page, size int32) (*Page[GroupInfo], error)
	// GetGroupsInfo 批量查询群详情。
	GetGroupsInfo(ctx context.Context, groupIDs []string) ([]GroupInfo, error)
	// SetGroupInfo 局部更新群资料，只更新 in 中非 nil 的字段。
	SetGroupInfo(ctx context.Context, groupID string, in GroupInfoUpdate) error
	// JoinGroup 申请/加入群，入群用户为当前会话用户。
	JoinGroup(ctx context.Context, groupID, reqMessage string, joinSource int32) error
	// QuitGroup 退出群。
	QuitGroup(ctx context.Context, groupID, userID string) error
	// GetGroupMemberList 分页查询群成员。
	GetGroupMemberList(ctx context.Context, groupID string, page, size int32, keyword string) (*Page[GroupMember], error)
	// GetRecvGroupApplicationList 分页查询指定群的入群申请（管理员/群主视角）。
	GetRecvGroupApplicationList(ctx context.Context, adminUserID, groupID string, page, size int32) (*Page[GroupApplication], error)
	// HandleGroupApplication 处理入群申请；approve=true 同意，false 拒绝。
	HandleGroupApplication(ctx context.Context, groupID, fromUserID, handledMsg string, approve bool) error
	// InviteUserToGroup 批量邀请用户入群。
	InviteUserToGroup(ctx context.Context, groupID string, userIDs []string, reason string) error
	// KickGroupMember 批量踢人。
	KickGroupMember(ctx context.Context, groupID string, userIDs []string, reason string) error
	// TransferGroup 转让群主（oldOwner → newOwner）。
	TransferGroup(ctx context.Context, groupID, oldOwnerUserID, newOwnerUserID string) error
	// DismissGroup 解散群（须为群主）。
	DismissGroup(ctx context.Context, groupID string) error
	// SetGroupMemberRole 调整群成员角色：roleLevel 1 管理员、2 群主、其余普通成员。
	SetGroupMemberRole(ctx context.Context, groupID, userID string, roleLevel int32) error
	// MuteGroupMember 禁言群成员；seconds=0 表示取消禁言。
	MuteGroupMember(ctx context.Context, groupID, userID string, mutedSeconds uint32) error
	// MuteGroup / CancelMuteGroup 全员禁言与解除。
	MuteGroup(ctx context.Context, groupID string) error
	CancelMuteGroup(ctx context.Context, groupID string) error
}
