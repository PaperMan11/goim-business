package im

import (
	"context"
	"errors"
	"time"

	"goim-business/internal/client/goim"
	"goim-business/internal/pkg/convert"
	"goim-business/internal/pkg/reqctx"
	"goim-business/internal/service/ports"
)

// 群组域 im-api 业务码（goim errx）。
const (
	codeGroupNoPermission     = 1002
	codeGroupArgsError        = 1001
	codeGroupIDNotFound       = 1201
	codeGroupIDExisted        = 1202
	codeGroupNotInGroup       = 1203
	codeGroupDismissedAlready = 1204
	codeGroupTypeNotSupport   = 1205
	codeGroupRequestHandled   = 1206
	codeGroupNotFound         = 1207
	codeGroupMuted            = 1208
	codeGroupMemberMuted      = 1209
	codeGroupDismissed        = 1210
	codeGroupUserNotFound     = 1101
)

// 群成员角色等级：业务侧 1 管理员、2 群主、其余为普通成员；
// goim 侧使用 constant.GroupAdmin=60、GroupOwner=100、GroupOrdinaryUsers=20。
// 适配器负责双向转换，避免把业务值直接写进 goim（会被当成普通成员，表现为设置/取消管理员无效）。
const (
	roleLevelMember int32 = 0
	roleLevelAdmin  int32 = 1
	roleLevelOwner  int32 = 2

	goimRoleLevelMember int32 = 20
	goimRoleLevelAdmin  int32 = 60
	goimRoleLevelOwner  int32 = 100
)

// toGoimRoleLevel 把业务角色值转换为 goim 角色值。
func toGoimRoleLevel(roleLevel int32) int32 {
	switch roleLevel {
	case roleLevelAdmin:
		return goimRoleLevelAdmin
	case roleLevelOwner:
		return goimRoleLevelOwner
	default:
		return goimRoleLevelMember
	}
}

// toBizRoleLevel 把 goim 角色值转换为业务角色值。
func toBizRoleLevel(roleLevel int32) int32 {
	switch roleLevel {
	case goimRoleLevelAdmin:
		return roleLevelAdmin
	case goimRoleLevelOwner:
		return roleLevelOwner
	default:
		return roleLevelMember
	}
}

// CreateGroup 封装 /group/create_group；以群主（当前会话用户）身份调用。
func (c *Client) CreateGroup(ctx context.Context, name, notification, introduction, faceURL string, memberIDs, adminIDs []string, ownerUserID string, groupType, needVerification int32) (*ports.GroupInfo, error) {
	if !c.Enabled() {
		return nil, ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	info, err := c.client.CreateGroup(ctx, goim.CreateGroupRequest{
		GroupInfo: goim.CreateGroupInfo{
			GroupName:        name,
			Notification:     notification,
			Introduction:     introduction,
			FaceURL:          faceURL,
			GroupType:        groupType,
			NeedVerification: needVerification,
		},
		MemberUserIDs: memberIDs,
		AdminUserIDs:  adminIDs,
		OwnerUserID:   ownerUserID,
	})
	if err != nil {
		return nil, mapGroupErr(err)
	}
	return toPortGroupInfo(info), nil
}

// GetJoinedGroupList 封装 /group/get_joined_group_list。
func (c *Client) GetJoinedGroupList(ctx context.Context, userID string, page, size int32) (*ports.Page[ports.GroupInfo], error) {
	if !c.Enabled() {
		return nil, ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	groups, total, err := c.client.GetJoinedGroupList(ctx, userID, page, size)
	if err != nil {
		return nil, mapGroupErr(err)
	}
	infos := make([]ports.GroupInfo, 0, len(groups))
	for i := range groups {
		infos = append(infos, *toPortGroupInfo(&groups[i]))
	}
	return &ports.Page[ports.GroupInfo]{Total: total, Items: infos}, nil
}

// GetGroupsInfo 封装 /group/get_groups_info。
func (c *Client) GetGroupsInfo(ctx context.Context, groupIDs []string) ([]ports.GroupInfo, error) {
	if !c.Enabled() {
		return nil, ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	groups, err := c.client.GetGroupsInfo(ctx, groupIDs)
	if err != nil {
		return nil, mapGroupErr(err)
	}
	infos := make([]ports.GroupInfo, 0, len(groups))
	for i := range groups {
		infos = append(infos, *toPortGroupInfo(&groups[i]))
	}
	return infos, nil
}

// SetGroupInfo 封装 /group/set_group_info_ex（局部更新，未传字段保持不变）。
func (c *Client) SetGroupInfo(ctx context.Context, groupID string, in ports.GroupInfoUpdate) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.SetGroupInfo(ctx, goim.SetGroupInfoRequest{
		GroupID:          groupID,
		GroupName:        in.GroupName,
		Notification:     in.Notification,
		Introduction:     in.Introduction,
		FaceURL:          in.FaceURL,
		NeedVerification: in.NeedVerification,
	}))
}

// JoinGroup 封装 /group/join_group。
// 注意：goim 把 inviterUserID 当作「入群用户」使用，而不是邀请人，因此必须传当前会话用户本身。
func (c *Client) JoinGroup(ctx context.Context, groupID, reqMessage string, joinSource int32) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	session, ok := reqctx.From(ctx)
	if !ok || session.UserID <= 0 {
		// asCaller 已保证会话存在，这里仅作防御，避免把空 userID 发给 goim。
		return ports.ErrNoSession
	}
	return mapGroupErr(c.client.JoinGroup(ctx, goim.JoinGroupRequest{
		GroupID:       groupID,
		ReqMessage:    reqMessage,
		JoinSource:    joinSource,
		InviterUserID: convert.ToString(session.UserID),
	}))
}

// QuitGroup 封装 /group/quit_group。
func (c *Client) QuitGroup(ctx context.Context, groupID, userID string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.QuitGroup(ctx, groupID, userID))
}

// GetGroupMemberList 封装 /group/get_group_member_list。
func (c *Client) GetGroupMemberList(ctx context.Context, groupID string, page, size int32, keyword string) (*ports.Page[ports.GroupMember], error) {
	if !c.Enabled() {
		return nil, ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	members, total, err := c.client.GetGroupMemberList(ctx, groupID, page, size, keyword)
	if err != nil {
		return nil, mapGroupErr(err)
	}
	items := make([]ports.GroupMember, 0, len(members))
	for i := range members {
		m := members[i]
		var muteEnd time.Time
		if m.MuteEndTime > 0 {
			muteEnd = parseGoimMs(m.MuteEndTime)
		}
		items = append(items, ports.GroupMember{
			UserID:      m.UserID,
			Nickname:    m.Nickname,
			FaceURL:     m.FaceURL,
			RoleLevel:   toBizRoleLevel(m.RoleLevel),
			JoinTime:    parseGoimMs(m.JoinTime),
			JoinSource:  m.JoinSource,
			MuteEndTime: muteEnd,
		})
	}
	return &ports.Page[ports.GroupMember]{Total: total, Items: items}, nil
}

// GetRecvGroupApplicationList 封装 /group/get_recv_group_applicationList。
func (c *Client) GetRecvGroupApplicationList(ctx context.Context, adminUserID, groupID string, page, size int32) (*ports.Page[ports.GroupApplication], error) {
	if !c.Enabled() {
		return nil, ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	requests, total, err := c.client.GetRecvGroupApplicationList(ctx, adminUserID, groupID, page, size)
	if err != nil {
		return nil, mapGroupErr(err)
	}
	items := make([]ports.GroupApplication, 0, len(requests))
	for _, r := range requests {
		items = append(items, ports.GroupApplication{
			UserID:        r.UserInfo.UserID,
			Nickname:      r.UserInfo.Nickname,
			FaceURL:       r.UserInfo.FaceURL,
			ReqMsg:        r.ReqMsg,
			ReqTime:       parseGoimMs(r.ReqTime),
			HandleResult:  r.HandleResult,
			HandleMsg:     r.HandleMsg,
			HandleTime:    parseGoimMs(r.HandleTime),
			JoinSource:    r.JoinSource,
			InviterUserID: r.InviterUserID,
		})
	}
	return &ports.Page[ports.GroupApplication]{Total: total, Items: items}, nil
}

// HandleGroupApplication 封装 /group/group_application_response。
// im-api 的 handleResult 取值为 1=同意、2=拒绝。
func (c *Client) HandleGroupApplication(ctx context.Context, groupID, fromUserID, handledMsg string, approve bool) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	handleResult := int32(1)
	if !approve {
		handleResult = 2
	}
	return mapGroupErr(c.client.GroupApplicationResponse(ctx, goim.GroupApplicationResponseRequest{
		GroupID:      groupID,
		FromUserID:   fromUserID,
		HandledMsg:   handledMsg,
		HandleResult: handleResult,
	}))
}

// InviteUserToGroup 封装 /group/invite_user_to_group。
func (c *Client) InviteUserToGroup(ctx context.Context, groupID string, userIDs []string, reason string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.InviteUserToGroup(ctx, goim.InviteUserToGroupRequest{
		GroupID:        groupID,
		InvitedUserIDs: userIDs,
		Reason:         reason,
	}))
}

// KickGroupMember 封装 /group/kick_group。
func (c *Client) KickGroupMember(ctx context.Context, groupID string, userIDs []string, reason string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.KickGroupMember(ctx, goim.KickGroupMemberRequest{
		GroupID:       groupID,
		KickedUserIDs: userIDs,
		Reason:        reason,
	}))
}

// TransferGroup 封装 /group/transfer_group；以原群主身份调用。
func (c *Client) TransferGroup(ctx context.Context, groupID, oldOwnerUserID, newOwnerUserID string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.TransferGroup(ctx, goim.TransferGroupRequest{
		GroupID:        groupID,
		OldOwnerUserID: oldOwnerUserID,
		NewOwnerUserID: newOwnerUserID,
	}))
}

// DismissGroup 封装 /group/dismiss_group；以操作者身份调用。
func (c *Client) DismissGroup(ctx context.Context, groupID string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.DismissGroup(ctx, groupID, true))
}

// SetGroupMemberRole 封装 /group/set_group_member_info，只写 roleLevel。
// roleLevel 为业务值：1 管理员、2 群主、其余普通成员，写入 goim 前转换为 60/100/20。
func (c *Client) SetGroupMemberRole(ctx context.Context, groupID, userID string, roleLevel int32) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	r := toGoimRoleLevel(roleLevel)
	return mapGroupErr(c.client.SetGroupMemberInfo(ctx, goim.SetGroupMemberInfoRequest{
		GroupID:   groupID,
		UserID:    userID,
		RoleLevel: &r,
	}))
}

// MuteGroupMember 封装 /group/mute_group_member 与 cancel_mute_group_member。
func (c *Client) MuteGroupMember(ctx context.Context, groupID, userID string, mutedSeconds uint32) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.MuteGroupMember(ctx, groupID, userID, mutedSeconds))
}

// MuteGroup / CancelMuteGroup 封装 /group/mute_group 与 cancel_mute_group。
func (c *Client) MuteGroup(ctx context.Context, groupID string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.MuteGroup(ctx, groupID))
}

func (c *Client) CancelMuteGroup(ctx context.Context, groupID string) error {
	if !c.Enabled() {
		return ports.ErrGroupDisabled
	}
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapGroupErr(c.client.CancelMuteGroup(ctx, groupID))
}

// mapGroupErr 把 im-api 群组域业务码映射为端口错误；未识别的错误原样返回。
func mapGroupErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, goim.ErrDisabled) {
		return ports.ErrGroupDisabled
	}
	var apiErr *goim.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case codeGroupArgsError:
		return ports.ErrGroupInvalidParam
	case codeGroupNoPermission:
		return ports.ErrGroupForbidden
	case codeGroupIDNotFound, codeGroupNotFound:
		return ports.ErrGroupNotFound
	case codeGroupIDExisted:
		return ports.ErrGroupInvalidParam
	case codeGroupNotInGroup:
		return ports.ErrGroupNotMember
	case codeGroupDismissedAlready, codeGroupDismissed:
		return ports.ErrGroupDismissed
	case codeGroupTypeNotSupport:
		return ports.ErrGroupInvalidParam
	case codeGroupRequestHandled:
		return ports.ErrGroupRequestHandled
	case codeGroupMuted:
		return ports.ErrGroupMuted
	case codeGroupMemberMuted:
		return ports.ErrGroupMemberMuted
	case codeGroupUserNotFound:
		return ports.ErrGroupInvalidParam
	default:
		return err
	}
}

func toPortGroupInfo(info *goim.GroupInfo) *ports.GroupInfo {
	if info == nil {
		return &ports.GroupInfo{}
	}
	return &ports.GroupInfo{
		GroupID:          info.GroupID,
		GroupName:        info.GroupName,
		Notification:     info.Notification,
		Introduction:     info.Introduction,
		FaceURL:          info.FaceURL,
		OwnerUserID:      info.OwnerUserID,
		CreateTime:       parseGoimMs(info.CreateTime),
		MemberCount:      info.MemberCount,
		GroupType:        info.GroupType,
		NeedVerification: info.NeedVerification,
	}
}

// parseGoimMs 把 goim 的毫秒时间戳转为 UTC 时间；非正数返回零值。
func parseGoimMs(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
