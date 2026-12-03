package goim

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// GroupInfo 是 goim im-api 返回的群组完整信息，字段对齐 sdkws.GroupInfo。
type GroupInfo struct {
	GroupID          string
	GroupName        string
	Notification     string
	Introduction     string
	FaceURL          string
	OwnerUserID      string
	CreateTime       int64
	MemberCount      uint32
	Status           int32
	GroupType        int32
	NeedVerification int32
}

// GroupMember 是群成员条目，来自 get_group_member_list。
type GroupMember struct {
	UserID      string
	Nickname    string
	FaceURL     string
	RoleLevel   int32
	JoinTime    int64
	JoinSource  int32
	MuteEndTime int64
}

const (
	methodCreateGroup           = "create_group"
	methodSetGroupInfoEx        = "set_group_info_ex"
	methodJoinGroup             = "join_group"
	methodQuitGroup             = "quit_group"
	methodTransferGroup         = "transfer_group"
	methodDismissGroup          = "dismiss_group"
	methodGetJoinedGroupList    = "get_joined_group_list"
	methodGetGroupsInfo         = "get_groups_info"
	methodGetGroupMemberList    = "get_group_member_list"
	methodInviteUserToGroup     = "invite_user_to_group"
	methodKickGroupMember       = "kick_group_member"
	methodSetGroupMemberInfo    = "set_group_member_info"
	methodMuteGroupMember       = "mute_group_member"
	methodCancelMuteGroupMember = "cancel_mute_group_member"
	methodMuteGroup             = "mute_group"
	methodCancelMuteGroup       = "cancel_mute_group"

	methodGetRecvGroupApplicationList = "get_recv_group_applicationList"
	methodGroupApplicationResponse    = "group_application_response"
)

func groupPagination(page, size int32) relationPagination {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	return relationPagination{PageNumber: page, ShowNumber: size}
}

// CreateGroupRequest 是 /group/create_group 的请求体。
type CreateGroupRequest struct {
	GroupInfo     CreateGroupInfo `json:"groupInfo"`
	MemberUserIDs []string        `json:"memberUserIDs"`
	AdminUserIDs  []string        `json:"adminUserIDs"`
	OwnerUserID   string          `json:"ownerUserID"`
}

// CreateGroupInfo 是建群时的群信息。
type CreateGroupInfo struct {
	GroupName        string `json:"groupName"`
	Notification     string `json:"notification,omitempty"`
	Introduction     string `json:"introduction,omitempty"`
	FaceURL          string `json:"faceURL,omitempty"`
	GroupType        int32  `json:"groupType,omitempty"`
	NeedVerification int32  `json:"needVerification,omitempty"`
}

type createGroupResponse struct {
	GroupInfo GroupInfo `json:"groupInfo"`
}

// CreateGroup 调用 /group/create_group 创建群。
func (c *Client) CreateGroup(ctx context.Context, req CreateGroupRequest) (*GroupInfo, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	if strings.TrimSpace(req.GroupInfo.GroupName) == "" {
		return nil, errors.New("goim 创建群缺少 groupName")
	}
	if strings.TrimSpace(req.OwnerUserID) == "" {
		return nil, errors.New("goim 创建群缺少 ownerUserID")
	}
	var resp createGroupResponse
	if err := c.doAsUser(ctx, methodCreateGroup, "/group/create_group", req, &resp); err != nil {
		return nil, err
	}
	return &resp.GroupInfo, nil
}

// protoWrapper 是 goim wrapperspb 可选字段在 JSON 中的形态：{"value": ...}。
type protoWrapper struct {
	Value any `json:"value"`
}

// SetGroupInfoRequest 是 /group/set_group_info_ex 的请求体。
// 指针为 nil 表示不修改该字段；不要用空字符串占位，否则会把对应字段清空。
type SetGroupInfoRequest struct {
	GroupID          string  `json:"groupID"`
	GroupName        *string `json:"groupName,omitempty"`
	Notification     *string `json:"notification,omitempty"`
	Introduction     *string `json:"introduction,omitempty"`
	FaceURL          *string `json:"faceURL,omitempty"`
	NeedVerification *int32  `json:"needVerification,omitempty"`
}

// MarshalJSON 把可选字段序列化为 goim 期望的 wrapperspb 形态 {"value":...}。
// goim 的 SetGroupInfoExReq 用 wrapperspb.StringValue/Int32Value 接收可选字段，
// 直接发裸值会得到 90001「cannot unmarshal string into Go struct field ...」。
func (r SetGroupInfoRequest) MarshalJSON() ([]byte, error) {
	body := map[string]any{"groupID": r.GroupID}
	if r.GroupName != nil {
		body["groupName"] = protoWrapper{Value: *r.GroupName}
	}
	if r.Notification != nil {
		body["notification"] = protoWrapper{Value: *r.Notification}
	}
	if r.Introduction != nil {
		body["introduction"] = protoWrapper{Value: *r.Introduction}
	}
	if r.FaceURL != nil {
		body["faceURL"] = protoWrapper{Value: *r.FaceURL}
	}
	if r.NeedVerification != nil {
		body["needVerification"] = protoWrapper{Value: *r.NeedVerification}
	}
	return json.Marshal(body)
}

// SetGroupInfo 局部更新群资料。
// 必须走 set_group_info_ex：set_group_info 的请求体包在 groupInfoForSet 里且未传字段会被写成空值。
func (c *Client) SetGroupInfo(ctx context.Context, req SetGroupInfoRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" {
		return errors.New("goim set_group_info 缺少 groupID")
	}
	return c.doAsUser(ctx, methodSetGroupInfoEx, "/group/set_group_info_ex", req, nil)
}

// GetJoinedGroupListRequest 是 /group/get_joined_group_list 的请求体。
// goim 的字段名是 fromUserID，不能写成 userID，否则会被判为缺少用户 ID（1001）。
type GetJoinedGroupListRequest struct {
	FromUserID string             `json:"fromUserID"`
	Pagination relationPagination `json:"pagination"`
}

type groupListResponse struct {
	Total  int32       `json:"total"`
	Groups []GroupInfo `json:"groups"`
}

// GetJoinedGroupList 分页查询指定用户加入的群。
func (c *Client) GetJoinedGroupList(ctx context.Context, userID string, page, size int32) ([]GroupInfo, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, 0, errors.New("goim get_joined_group_list 缺少 userID")
	}
	var resp groupListResponse
	if err := c.doAsUser(ctx, methodGetJoinedGroupList, "/group/get_joined_group_list",
		GetJoinedGroupListRequest{FromUserID: userID, Pagination: groupPagination(page, size)}, &resp); err != nil {
		return nil, 0, err
	}
	return resp.Groups, resp.Total, nil
}

// GetGroupsInfoRequest 是 /group/get_groups_info 的请求体。
type GetGroupsInfoRequest struct {
	GroupIDs []string `json:"groupIDs"`
}

type groupsInfoResponse struct {
	GroupInfos []GroupInfo `json:"groupInfos"`
}

// GetGroupsInfo 批量查询群详情。
func (c *Client) GetGroupsInfo(ctx context.Context, groupIDs []string) ([]GroupInfo, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	if len(groupIDs) == 0 {
		return []GroupInfo{}, nil
	}
	var resp groupsInfoResponse
	if err := c.doAsUser(ctx, methodGetGroupsInfo, "/group/get_groups_info",
		GetGroupsInfoRequest{GroupIDs: groupIDs}, &resp); err != nil {
		return nil, err
	}
	return resp.GroupInfos, nil
}

// JoinGroupRequest 是 /group/join_group 的请求体。
type JoinGroupRequest struct {
	GroupID       string `json:"groupID"`
	ReqMessage    string `json:"reqMessage"`
	JoinSource    int32  `json:"joinSource"`
	InviterUserID string `json:"inviterUserID,omitempty"`
}

// JoinGroup 让当前用户申请/加入群。
func (c *Client) JoinGroup(ctx context.Context, req JoinGroupRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" {
		return errors.New("goim join_group 缺少 groupID")
	}
	return c.doAsUser(ctx, methodJoinGroup, "/group/join_group", req, nil)
}

// QuitGroup 退出群。
func (c *Client) QuitGroup(ctx context.Context, groupID, userID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	groupID = strings.TrimSpace(groupID)
	userID = strings.TrimSpace(userID)
	if groupID == "" || userID == "" {
		return errors.New("goim quit_group 缺少 groupID 或 userID")
	}
	return c.doAsUser(ctx, methodQuitGroup, "/group/quit_group",
		map[string]string{"groupID": groupID, "userID": userID}, nil)
}

// TransferGroupRequest 是 /group/transfer_group 的请求体。
type TransferGroupRequest struct {
	GroupID        string `json:"groupID"`
	OldOwnerUserID string `json:"oldOwnerUserID"`
	NewOwnerUserID string `json:"newOwnerUserID"`
}

// TransferGroup 转让群主。
func (c *Client) TransferGroup(ctx context.Context, req TransferGroupRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" || strings.TrimSpace(req.NewOwnerUserID) == "" {
		return errors.New("goim transfer_group 缺少 groupID 或 newOwnerUserID")
	}
	if strings.TrimSpace(req.OldOwnerUserID) == "" {
		return errors.New("goim transfer_group 缺少 oldOwnerUserID")
	}
	return c.doAsUser(ctx, methodTransferGroup, "/group/transfer_group", req, nil)
}

// DismissGroup 解散群；deleteMember=true 同时移除所有成员。
func (c *Client) DismissGroup(ctx context.Context, groupID string, deleteMember bool) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errors.New("goim dismiss_group 缺少 groupID")
	}
	return c.doAsUser(ctx, methodDismissGroup, "/group/dismiss_group",
		map[string]any{"groupID": groupID, "deleteMember": deleteMember}, nil)
}

// GroupMemberListRequest 是 /group/get_group_member_list 的请求体。
type GroupMemberListRequest struct {
	GroupID    string             `json:"groupID"`
	Pagination relationPagination `json:"pagination"`
	Filter     int32              `json:"filter"`
	Keyword    string             `json:"keyword"`
}

type groupMemberListResponse struct {
	Total   int32         `json:"total"`
	Members []GroupMember `json:"members"`
}

// GetGroupMemberList 分页查询群成员。
func (c *Client) GetGroupMemberList(ctx context.Context, groupID string, page, size int32, keyword string) ([]GroupMember, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, 0, errors.New("goim get_group_member_list 缺少 groupID")
	}
	var resp groupMemberListResponse
	if err := c.doAsUser(ctx, methodGetGroupMemberList, "/group/get_group_member_list",
		GroupMemberListRequest{
			GroupID:    groupID,
			Pagination: groupPagination(page, size),
			Keyword:    strings.TrimSpace(keyword),
		}, &resp); err != nil {
		return nil, 0, err
	}
	return resp.Members, resp.Total, nil
}

// InviteUserToGroupRequest 是 /group/invite_user_to_group 的请求体。
type InviteUserToGroupRequest struct {
	GroupID        string   `json:"groupID"`
	InvitedUserIDs []string `json:"invitedUserIDs"`
	Reason         string   `json:"reason"`
}

// InviteUserToGroup 邀请用户入群（inviteSource=2）。
func (c *Client) InviteUserToGroup(ctx context.Context, req InviteUserToGroupRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" {
		return errors.New("goim invite_user_to_group 缺少 groupID")
	}
	return c.doAsUser(ctx, methodInviteUserToGroup, "/group/invite_user_to_group", req, nil)
}

// KickGroupMemberRequest 是 /group/kick_group 的请求体。
type KickGroupMemberRequest struct {
	GroupID       string   `json:"groupID"`
	KickedUserIDs []string `json:"kickedUserIDs"`
	Reason        string   `json:"reason"`
}

// KickGroupMember 批量踢人。
func (c *Client) KickGroupMember(ctx context.Context, req KickGroupMemberRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" || len(req.KickedUserIDs) == 0 {
		return errors.New("goim kick_group 缺少 groupID 或 kickedUserIDs")
	}
	return c.doAsUser(ctx, methodKickGroupMember, "/group/kick_group", req, nil)
}

// SetGroupMemberInfoRequest 是 /group/set_group_member_info 的成员条目。
// goim 的请求体是 SetGroupMemberInfoReq{members:[...]}，成员必须放进 members 数组，
// 平铺字段会被忽略并静默返回成功（设置角色看起来“无效”就是这个原因）。
type SetGroupMemberInfoRequest struct {
	GroupID   string  `json:"groupID"`
	UserID    string  `json:"userID"`
	RoleLevel *int32  `json:"roleLevel,omitempty"`
	Nickname  *string `json:"nickname,omitempty"`
}

// MarshalJSON 把成员条目包进 members 数组，并把可选字段序列化为 wrapperspb 形态 {"value":...}。
// goim 的 SetGroupMemberInfo 用 wrapperspb.Int32Value/StringValue 接收可选字段，
// 直接发裸值会得到 90001「cannot unmarshal ... into Go struct field」。
func (r SetGroupMemberInfoRequest) MarshalJSON() ([]byte, error) {
	member := map[string]any{"groupID": r.GroupID, "userID": r.UserID}
	if r.RoleLevel != nil {
		member["roleLevel"] = protoWrapper{Value: *r.RoleLevel}
	}
	if r.Nickname != nil {
		member["nickname"] = protoWrapper{Value: *r.Nickname}
	}
	return json.Marshal(map[string]any{"members": []any{member}})
}

// SetGroupMemberInfo 更新群成员信息（roleLevel=1 为管理员，roleLevel=0 为普通成员）。
func (c *Client) SetGroupMemberInfo(ctx context.Context, req SetGroupMemberInfoRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" || strings.TrimSpace(req.UserID) == "" {
		return errors.New("goim set_group_member_info 缺少 groupID 或 userID")
	}
	return c.doAsUser(ctx, methodSetGroupMemberInfo, "/group/set_group_member_info", req, nil)
}

// MuteGroupMemberRequest 是 /group/mute_group_member 的请求体。
type MuteGroupMemberRequest struct {
	GroupID      string `json:"groupID"`
	UserID       string `json:"userID"`
	MutedSeconds uint32 `json:"mutedSeconds"`
}

// MuteGroupMember 禁言群成员；mutedSeconds=0 等价于取消禁言。
func (c *Client) MuteGroupMember(ctx context.Context, groupID, userID string, mutedSeconds uint32) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(userID) == "" {
		return errors.New("goim mute_group_member 缺少 groupID 或 userID")
	}
	return c.doAsUser(ctx, methodMuteGroupMember, "/group/mute_group_member",
		MuteGroupMemberRequest{GroupID: groupID, UserID: userID, MutedSeconds: mutedSeconds}, nil)
}

// MuteGroup 全员禁言。
func (c *Client) MuteGroup(ctx context.Context, groupID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(groupID) == "" {
		return errors.New("goim mute_group 缺少 groupID")
	}
	return c.doAsUser(ctx, methodMuteGroup, "/group/mute_group",
		map[string]string{"groupID": groupID}, nil)
}

// CancelMuteGroup 取消全员禁言。
func (c *Client) CancelMuteGroup(ctx context.Context, groupID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(groupID) == "" {
		return errors.New("goim cancel_mute_group 缺少 groupID")
	}
	return c.doAsUser(ctx, methodCancelMuteGroup, "/group/cancel_mute_group",
		map[string]string{"groupID": groupID}, nil)
}

// CancelMuteGroupMember 取消单个成员禁言。
func (c *Client) CancelMuteGroupMember(ctx context.Context, groupID, userID string) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(userID) == "" {
		return errors.New("goim cancel_mute_group_member 缺少 groupID 或 userID")
	}
	return c.doAsUser(ctx, methodCancelMuteGroupMember, "/group/cancel_mute_group_member",
		map[string]string{"groupID": groupID, "userID": userID}, nil)
}

// GroupMemberUserIDs 查询群成员用户 ID 列表，用于聊天文件的会话成员鉴权。
// 返回的是纯 userID 列表，轻量且被文件服务高频消费。
func (c *Client) GroupMemberUserIDs(ctx context.Context, groupID string) ([]string, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errors.New("goim 群成员查询缺少 groupID")
	}
	type resp struct {
		UserIDs []string `json:"userIDs"`
	}
	var r resp
	if err := c.doAsUser(ctx, methodGroupMemberUserIDs, "/group/get_group_member_user_id",
		map[string]string{"groupID": groupID}, &r); err != nil {
		return nil, err
	}
	return r.UserIDs, nil
}

// PublicUserInfo 是入群申请里的申请人公开信息，字段对齐 sdkws.PublicUserInfo。
type PublicUserInfo struct {
	UserID   string `json:"userID"`
	Nickname string `json:"nickname"`
	FaceURL  string `json:"faceURL"`
	Ex       string `json:"ex"`
}

// GroupRequest 是入群申请条目，字段对齐 sdkws.GroupRequest。
type GroupRequest struct {
	UserInfo      PublicUserInfo `json:"userInfo"`
	GroupInfo     GroupInfo      `json:"groupInfo"`
	HandleResult  int32          `json:"handleResult"`
	ReqMsg        string         `json:"reqMsg"`
	HandleMsg     string         `json:"handleMsg"`
	ReqTime       int64          `json:"reqTime"`
	HandleUserID  string         `json:"handleUserID"`
	HandleTime    int64          `json:"handleTime"`
	Ex            string         `json:"ex"`
	JoinSource    int32          `json:"joinSource"`
	InviterUserID string         `json:"inviterUserID"`
}

// GetRecvGroupApplicationListRequest 是 /group/get_recv_group_applicationList 的请求体。
type GetRecvGroupApplicationListRequest struct {
	Pagination    relationPagination `json:"pagination"`
	FromUserID    string             `json:"fromUserID"`
	GroupIDs      []string           `json:"groupIDs,omitempty"`
	HandleResults []int32            `json:"handleResults,omitempty"`
}

type groupApplicationListResponse struct {
	Total         int32          `json:"total"`
	GroupRequests []GroupRequest `json:"groupRequests"`
}

// GetRecvGroupApplicationList 查询指定群的入群申请（管理员/群主视角），按申请时间倒序。
func (c *Client) GetRecvGroupApplicationList(ctx context.Context, adminUserID, groupID string, page, size int32) ([]GroupRequest, int32, error) {
	if !c.Enabled() {
		return nil, 0, ErrDisabled
	}
	adminUserID = strings.TrimSpace(adminUserID)
	groupID = strings.TrimSpace(groupID)
	if adminUserID == "" || groupID == "" {
		return nil, 0, errors.New("goim get_recv_group_applicationList 缺少 fromUserID 或 groupID")
	}
	var resp groupApplicationListResponse
	if err := c.doAsUser(ctx, methodGetRecvGroupApplicationList, "/group/get_recv_group_applicationList",
		GetRecvGroupApplicationListRequest{
			Pagination: groupPagination(page, size),
			FromUserID: adminUserID,
			GroupIDs:   []string{groupID},
		}, &resp); err != nil {
		return nil, 0, err
	}
	return resp.GroupRequests, resp.Total, nil
}

// GroupApplicationResponseRequest 是 /group/group_application_response 的请求体。
// HandleResult 以 goim im-api 为准：1=同意，2=拒绝（落库后映射为 1/-1）。
type GroupApplicationResponseRequest struct {
	GroupID      string `json:"groupID"`
	FromUserID   string `json:"fromUserID"`
	HandledMsg   string `json:"handledMsg"`
	HandleResult int32  `json:"handleResult"`
}

// GroupApplicationResponse 处理入群申请（同意/拒绝）。
func (c *Client) GroupApplicationResponse(ctx context.Context, req GroupApplicationResponseRequest) error {
	if !c.Enabled() {
		return ErrDisabled
	}
	if strings.TrimSpace(req.GroupID) == "" || strings.TrimSpace(req.FromUserID) == "" {
		return errors.New("goim group_application_response 缺少 groupID 或 fromUserID")
	}
	return c.doAsUser(ctx, methodGroupApplicationResponse, "/group/group_application_response", req, nil)
}

// parseGoimCreateTime 把 goim 返回的 createTime 毫秒时间戳转成 time.Time UTC。
func parseGoimCreateTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
