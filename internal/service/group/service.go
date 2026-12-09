// Package group 实现群组管理域：群 CRUD、成员管理、群主/管理员管理。
// 群组事实源与成员列表都以 goim 为准，本域只做参数校验、编排、错误码映射；
// 本地表 group_extensions 仅存业务元数据（分类、组织映射、入群审批），不做群组镜像。
package group

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	filedomain "goim-business/internal/domain/file"
	domain "goim-business/internal/domain/group"
	"goim-business/internal/pkg/convert"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/pkg/logger"
	"goim-business/internal/pkg/timex"
	"goim-business/internal/service/file"
	"goim-business/internal/service/ports"
	"goim-business/internal/types"
)

const (
	defaultPageSize    = 20
	maxPageSize        = 100
	maxGroupNameLen    = 64
	maxNotificationLen = 256
	maxIntroductionLen = 1024
	maxBusinessNoteLen = 256
	maxHandleMsgLen    = 256
	maxUserIDsPerOp    = 50
	maxFileNameLen     = 255
)

// Service 是群组管理域服务。
type Service struct {
	groups     ports.IMGroupClient
	extensions domain.Repository
	// files 是群文件索引仓储。
	files domain.FileRepository
	// fileSvc 是文件服务（主链），提供 PresignUpload/Complete/URL/Delete/DeleteAsOwner；
	// 群文件走 purpose=group_file，跨 owner 代删用 DeleteAsOwner。
	fileSvc *file.Service
	// tx 是显式事务边界，用于群文件索引落库与 file_objects ready 标记的原子提交。
	tx ports.TxManager
	// profiles 读取业务侧用户公开资料，用于覆盖 IM 返回的群名片（昵称/头像可能为空或不一致）。
	profiles ports.UserProfileReader
	// avatarURL 把头像对象 key 解析为公开访问 URL；可为 nil（此时仅接受已是 http(s) 的地址）。
	avatarURL func(string) string
	log       logger.Logger
	now       func() time.Time
}

// NewService 构造群组管理服务。
func NewService(
	groups ports.IMGroupClient,
	extensions domain.Repository,
	files domain.FileRepository,
	fileSvc *file.Service,
	tx ports.TxManager,
	profiles ports.UserProfileReader,
	avatarURL func(string) string,
	log logger.Logger,
) *Service {
	return &Service{
		groups:     groups,
		extensions: extensions,
		files:      files,
		fileSvc:    fileSvc,
		tx:         tx,
		profiles:   profiles,
		avatarURL:  avatarURL,
		now:        timex.Now,
		log:        log,
	}
}

// Create 创建群并尽力写入本地业务扩展行。
func (s *Service) Create(ctx context.Context, userID int64, in types.GroupCreateRequest) (*types.GroupView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	if err := validateCreate(&in); err != nil {
		return nil, err
	}
	info, err := s.groups.CreateGroup(ctx,
		strings.TrimSpace(in.GroupName),
		strings.TrimSpace(in.Notification),
		strings.TrimSpace(in.Introduction),
		strings.TrimSpace(in.FaceURL),
		in.MemberUserIDs, in.AdminUserIDs,
		formatUserID(userID),
		in.GroupType, in.NeedVerification,
	)
	if err != nil {
		return nil, s.groupErr("创建群", err)
	}
	// 写业务扩展行：尽力而为，失败只记日志。
	s.recordExtension(ctx, info.GroupID, userID, in.BusinessCategory, in.DeptID,
		strings.TrimSpace(in.BusinessNote), in.JoinApproval)
	return &types.GroupView{
		GroupID:          info.GroupID,
		GroupName:        info.GroupName,
		Notification:     info.Notification,
		Introduction:     info.Introduction,
		FaceURL:          info.FaceURL,
		OwnerUserID:      info.OwnerUserID,
		CreateTime:       info.CreateTime,
		MemberCount:      info.MemberCount,
		GroupType:        info.GroupType,
		NeedVerification: info.NeedVerification,
		BusinessCategory: in.BusinessCategory,
		DeptID:           in.DeptID,
		BusinessNote:     strings.TrimSpace(in.BusinessNote),
		JoinApproval:     in.JoinApproval,
	}, nil
}

// List 分页查询当前用户加入的群，按 group_id 批量补业务扩展字段。
func (s *Service) List(ctx context.Context, userID int64, page, size int32) (*types.GroupListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.groups.GetJoinedGroupList(ctx, formatUserID(userID), page, size)
	if err != nil {
		return nil, s.groupErr("查询群列表", err)
	}
	exts := s.localExtensions(ctx, collectGroupIDs(result.Items))
	items := make([]types.GroupView, 0, len(result.Items))
	for _, g := range result.Items {
		ext := exts[g.GroupID]
		items = append(items, types.GroupView{
			GroupID:          g.GroupID,
			GroupName:        g.GroupName,
			Notification:     g.Notification,
			Introduction:     g.Introduction,
			FaceURL:          g.FaceURL,
			OwnerUserID:      g.OwnerUserID,
			CreateTime:       g.CreateTime,
			MemberCount:      g.MemberCount,
			GroupType:        g.GroupType,
			NeedVerification: g.NeedVerification,
			BusinessCategory: ext.BusinessCategory,
			DeptID:           ext.DeptID,
			BusinessNote:     ext.BusinessNote,
			JoinApproval:     ext.JoinApproval,
		})
	}
	return &types.GroupListView{Total: result.Total, Items: items}, nil
}

// Get 查询群详情，按 group_id 补业务扩展字段。
func (s *Service) Get(ctx context.Context, userID int64, groupID string) (*types.GroupView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	infos, err := s.groups.GetGroupsInfo(ctx, []string{groupID})
	if err != nil {
		return nil, s.groupErr("查询群详情", err)
	}
	if len(infos) == 0 {
		return nil, errcode.ErrNotFound.WithMessage("群组不存在")
	}
	g := infos[0]
	ext := s.localExtension(ctx, groupID)
	return &types.GroupView{
		GroupID:          g.GroupID,
		GroupName:        g.GroupName,
		Notification:     g.Notification,
		Introduction:     g.Introduction,
		FaceURL:          g.FaceURL,
		OwnerUserID:      g.OwnerUserID,
		CreateTime:       g.CreateTime,
		MemberCount:      g.MemberCount,
		GroupType:        g.GroupType,
		NeedVerification: g.NeedVerification,
		BusinessCategory: ext.BusinessCategory,
		DeptID:           ext.DeptID,
		BusinessNote:     ext.BusinessNote,
		JoinApproval:     ext.JoinApproval,
	}, nil
}

// Update 更新群资料（IM 侧 + 本地业务扩展字段按需更新）。
func (s *Service) Update(ctx context.Context, userID int64, groupID string, in types.GroupUpdateRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := validateUpdate(&in); err != nil {
		return err
	}
	// IM 侧：只提交传入的字段，未传字段保持不变。
	if in.GroupName != nil || in.Notification != nil || in.Introduction != nil || in.FaceURL != nil || in.NeedVerification != nil {
		if err := s.groups.SetGroupInfo(ctx, groupID, ports.GroupInfoUpdate{
			GroupName:        trimPtr(in.GroupName),
			Notification:     trimPtr(in.Notification),
			Introduction:     trimPtr(in.Introduction),
			FaceURL:          trimPtr(in.FaceURL),
			NeedVerification: in.NeedVerification,
		}); err != nil {
			s.log.Errorf("群资料更新失败: groupID=%s, err=%v", groupID, err)
			return s.groupErr("更新群资料", err)
		}
	}
	// 本地扩展字段：只要有更新就写。
	if in.BusinessCategory != nil || in.DeptID != nil || in.BusinessNote != nil || in.JoinApproval != nil {
		// 先读现有的，不存在就新建空的。
		ext, err := s.extensions.GetByGroupID(ctx, groupID)
		if err != nil {
			s.log.Errorf("群扩展字段读取失败: groupID=%s, err=%v", groupID, err)
			// 读失败时仍尝试写——更新路径假设调用方有权限。
		}
		if ext == nil {
			// 需要 ownerUserID：先查 IM。
			infos, err := s.groups.GetGroupsInfo(ctx, []string{groupID})
			if err != nil || len(infos) == 0 {
				return nil // IM 已成功，扩展字段尽力而为
			}
			ownerID, _ := parseUserID(infos[0].OwnerUserID)
			ext = &domain.Extension{GroupID: groupID, OwnerUserID: ownerID}
		}
		at := s.now()
		if in.BusinessCategory != nil {
			ext.BusinessCategory = *in.BusinessCategory
		}
		if in.DeptID != nil {
			ext.DeptID = in.DeptID
		}
		if in.BusinessNote != nil {
			ext.BusinessNote = strings.TrimSpace(*in.BusinessNote)
		}
		if in.JoinApproval != nil {
			ext.JoinApproval = *in.JoinApproval
		}
		ext.CreatedAt = at
		ext.UpdatedAt = at
		if err := s.extensions.Upsert(ctx, ext); err != nil {
			s.log.Errorf("群扩展字段写入失败: groupID=%s, err=%v", groupID, err)
		}
	}
	return nil
}

// Dismiss 解散群并尽力清理本地扩展行。
func (s *Service) Dismiss(ctx context.Context, userID int64, groupID string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.groups.DismissGroup(ctx, groupID); err != nil {
		return s.groupErr("解散群", err)
	}
	if _, err := s.extensions.SoftDelete(ctx, groupID, s.now()); err != nil {
		s.log.Errorf("群扩展行清理失败: groupID=%s, err=%v", groupID, err)
	}
	return nil
}

// Join 申请/加入群。
func (s *Service) Join(ctx context.Context, userID int64, groupID string, req types.GroupJoinRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	reqMsg := strings.TrimSpace(req.ReqMessage)
	if err := s.groups.JoinGroup(ctx, groupID, reqMsg, 0); err != nil {
		return s.groupErr("加入群", err)
	}
	return nil
}

// Leave 退出群。
func (s *Service) Leave(ctx context.Context, userID int64, groupID string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.groups.QuitGroup(ctx, groupID, formatUserID(userID)); err != nil {
		return s.groupErr("退出群", err)
	}
	return nil
}

// ListMembers 分页查询群成员。
// 成员事实（谁在群内、角色、入群时间、禁言）以 goim 为准；昵称/头像与关键词搜索都以 biz 账号资料为准
// （goim 匹配的是群名片 member.Nickname，可能为空或与业务资料不一致），故关键词过滤与分页都在 biz 侧完成。
func (s *Service) ListMembers(ctx context.Context, userID int64, groupID string, page, size int32, keyword string) (*types.GroupMemberListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	keyword = strings.TrimSpace(keyword)
	if len([]rune(keyword)) > 64 {
		return nil, errcode.ErrInvalidParam.WithMessage("keyword 超出长度上限")
	}
	// 不传 keyword：goim 当前返回全量成员且不做分页切片，过滤与分页统一放到 biz 侧用业务昵称处理。
	result, err := s.groups.GetGroupMemberList(ctx, groupID, page, size, "")
	if err != nil {
		return nil, s.groupErr("查询群成员", err)
	}
	items := s.enrichMembers(ctx, result.Items)
	if keyword != "" {
		items = filterMembersByKeyword(items, keyword)
	}
	total := int32(len(items))
	return &types.GroupMemberListView{Total: total, Items: paginateMembers(items, page, size)}, nil
}

// ListApplications 分页查询群的入群申请（管理员/群主视角）。
// 申请事实以 goim 为准，昵称/头像优先取业务侧账号资料。
func (s *Service) ListApplications(ctx context.Context, userID int64, groupID string, page, size int32) (*types.GroupApplicationListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.groups.GetRecvGroupApplicationList(ctx, formatUserID(userID), groupID, page, size)
	if err != nil {
		return nil, s.groupErr("查询入群申请", err)
	}
	return &types.GroupApplicationListView{
		Total: result.Total,
		Items: s.enrichApplications(ctx, result.Items),
	}, nil
}

// HandleApplication 处理入群申请：approve=true 同意，false 拒绝。
func (s *Service) HandleApplication(ctx context.Context, userID int64, groupID, applicantID string, in types.GroupApplicationHandleRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	applicantID = strings.TrimSpace(applicantID)
	if _, ok := parseUserID(applicantID); !ok {
		return errcode.ErrInvalidParam.WithMessage("userId 格式非法")
	}
	msg := strings.TrimSpace(in.HandleMsg)
	if len([]rune(msg)) > maxHandleMsgLen {
		return errcode.ErrInvalidParam.WithMessage("handleMsg 超出长度上限")
	}
	if err := s.groups.HandleGroupApplication(ctx, groupID, applicantID, msg, in.Approve); err != nil {
		return s.groupErr("处理入群申请", err)
	}
	return nil
}

// Invite 批量邀请用户入群。
func (s *Service) Invite(ctx context.Context, userID int64, groupID string, in types.GroupInviteRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := validateUserIDs(in.InvitedUserIDs); err != nil {
		return err
	}
	if err := s.groups.InviteUserToGroup(ctx, groupID, in.InvitedUserIDs, strings.TrimSpace(in.Reason)); err != nil {
		return s.groupErr("邀请入群", err)
	}
	return nil
}

// Kick 踢人（支持 reason）。
func (s *Service) Kick(ctx context.Context, userID int64, groupID, target string, in types.GroupKickRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errcode.ErrInvalidParam.WithMessage("userId 不能为空")
	}
	if _, ok := parseUserID(target); !ok {
		return errcode.ErrInvalidParam.WithMessage("userId 格式非法")
	}
	if err := s.groups.KickGroupMember(ctx, groupID, []string{target}, strings.TrimSpace(in.Reason)); err != nil {
		return s.groupErr("踢人", err)
	}
	return nil
}

// Transfer 转让群主。
func (s *Service) Transfer(ctx context.Context, userID int64, groupID string, in types.GroupTransferRequest) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	newOwner := strings.TrimSpace(in.NewOwnerUserID)
	if _, ok := parseUserID(newOwner); !ok {
		return errcode.ErrInvalidParam.WithMessage("newOwnerUserID 格式非法")
	}
	if err := s.groups.TransferGroup(ctx, groupID, formatUserID(userID), newOwner); err != nil {
		return s.groupErr("转让群主", err)
	}
	// 更新本地扩展行 ownerUserID。
	ext, err := s.extensions.GetByGroupID(ctx, groupID)
	if err == nil && ext != nil {
		ownerID, _ := parseUserID(newOwner)
		ext.OwnerUserID = ownerID
		ext.UpdatedAt = s.now()
		if err := s.extensions.Upsert(ctx, ext); err != nil {
			s.log.Errorf("群扩展行 owner 更新失败: groupID=%s, err=%v", groupID, err)
		}
	}
	return nil
}

// AddAdmins 批量设置群管理员（roleLevel=1）。
func (s *Service) AddAdmins(ctx context.Context, userID int64, groupID string, in types.GroupAdminRequest) error {
	return s.setAdmins(ctx, userID, groupID, in.UserIDs, true)
}

// RemoveAdmins 批量解除群管理员（roleLevel=0）。
func (s *Service) RemoveAdmins(ctx context.Context, userID int64, groupID string, in types.GroupAdminRequest) error {
	return s.setAdmins(ctx, userID, groupID, in.UserIDs, false)
}

func (s *Service) setAdmins(ctx context.Context, userID int64, groupID string, userIDs []string, isAdmin bool) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := validateUserIDs(userIDs); err != nil {
		return err
	}
	roleLevel := int32(1)
	if !isAdmin {
		roleLevel = 0
	}
	for _, uid := range userIDs {
		if err := s.groups.SetGroupMemberRole(ctx, groupID, uid, roleLevel); err != nil {
			return s.groupErr("更新群成员角色", err)
		}
	}
	return nil
}

// MuteGroup 全员禁言（仅群主可操作，权限由 IM 侧校验）。
func (s *Service) MuteGroup(ctx context.Context, userID int64, groupID string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.groups.MuteGroup(ctx, groupID); err != nil {
		return s.groupErr("全员禁言", err)
	}
	return nil
}

// CancelMuteGroup 解除全员禁言（仅群主可操作）。
func (s *Service) CancelMuteGroup(ctx context.Context, userID int64, groupID string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.groups.CancelMuteGroup(ctx, groupID); err != nil {
		return s.groupErr("解除全员禁言", err)
	}
	return nil
}

// MuteGroupMember 禁言群成员；seconds=0 表示取消禁言（群主/管理员可操作，权限由 IM 侧校验）。
func (s *Service) MuteGroupMember(ctx context.Context, userID int64, groupID, target string, seconds uint32) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errcode.ErrInvalidParam.WithMessage("userId 不能为空")
	}
	if _, ok := parseUserID(target); !ok {
		return errcode.ErrInvalidParam.WithMessage("userId 格式非法")
	}
	if err := s.groups.MuteGroupMember(ctx, groupID, target, seconds); err != nil {
		return s.groupErr("禁言成员", err)
	}
	return nil
}

// ensureEnabled 在 IM 未配置时快速失败。
func (s *Service) ensureEnabled() error {
	if s.groups == nil || !s.groups.Enabled() {
		return errcode.ErrDependency.WithMessage("IM 未启用，群组功能不可用")
	}
	return nil
}

// groupErr 把端口错误映射为稳定的业务错误码。
func (s *Service) groupErr(op string, err error) error {
	switch {
	case errors.Is(err, ports.ErrGroupDisabled):
		return errcode.ErrDependency.WithMessage("IM 未启用，群组功能不可用")
	case errors.Is(err, ports.ErrNoSession):
		return errcode.ErrDependency.WithMessage("登录会话已失效，请重新登录后重试")
	case errors.Is(err, ports.ErrIMNotReady):
		return errcode.ErrDependency.WithMessage("IM 未启用，群组功能不可用")
	case errors.Is(err, ports.ErrGroupNotFound), errors.Is(err, ports.ErrGroupDismissed), errors.Is(err, ports.ErrGroupAlreadyDismissed):
		return errcode.ErrNotFound.WithMessage("群组不存在或已解散")
	case errors.Is(err, ports.ErrGroupNotMember):
		return errcode.ErrForbidden.WithMessage("不是群成员")
	case errors.Is(err, ports.ErrGroupForbidden):
		return errcode.ErrForbidden
	case errors.Is(err, ports.ErrGroupInvalidParam):
		return errcode.ErrInvalidParam
	case errors.Is(err, ports.ErrGroupMuted):
		return errcode.ErrForbidden.WithMessage("群组已被全员禁言")
	case errors.Is(err, ports.ErrGroupMemberMuted):
		return errcode.ErrForbidden.WithMessage("成员已被禁言")
	case errors.Is(err, ports.ErrGroupRequestHandled):
		return errcode.ErrConflict.WithMessage("入群申请已处理")
	default:
		s.log.Errorf("群组服务调用失败: op=%s, err=%v", op, err)
		return errcode.ErrDependency
	}
}

// localExtensions 按群 ID 批量读取本地业务扩展字段；未命中时返回空值对象。
// 扩展表是可选增强，读取失败只记日志、返回空值，不影响列表可用性。
func (s *Service) localExtensions(ctx context.Context, groupIDs []string) map[string]domain.Extension {
	result := make(map[string]domain.Extension, len(groupIDs))
	for _, id := range groupIDs {
		result[id] = domain.Extension{GroupID: id}
	}
	if len(groupIDs) == 0 {
		return result
	}
	exts, err := s.extensions.ListByGroupIDs(ctx, groupIDs)
	if err != nil {
		s.log.Errorf("群扩展字段批量读取失败: err=%v", err)
		return result
	}
	for _, ext := range exts {
		result[ext.GroupID] = *ext
	}
	return result
}

// localExtension 按单个群 ID 读取业务扩展字段；未命中返回零值对象。
func (s *Service) localExtension(ctx context.Context, groupID string) domain.Extension {
	ext, err := s.extensions.GetByGroupID(ctx, groupID)
	if err != nil {
		s.log.Errorf("群扩展字段读取失败: groupID=%s, err=%v", groupID, err)
		return domain.Extension{GroupID: groupID}
	}
	if ext == nil {
		return domain.Extension{GroupID: groupID}
	}
	return *ext
}

// localProfiles 批量读取指定用户的业务侧公开资料，用于覆盖 IM 返回的昵称/头像。
// 资料读取是可选增强：失败只记日志、返回空 map，展示仍以 IM 值兜底。
func (s *Service) localProfiles(ctx context.Context, userIDs []string) map[int64]ports.UserPublicProfile {
	if s.profiles == nil {
		return nil
	}
	ids := make([]int64, 0, len(userIDs))
	seen := make(map[int64]struct{}, len(userIDs))
	for _, uid := range userIDs {
		id, ok := parseUserID(uid)
		if !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	profiles, err := s.profiles.GetByIDs(ctx, ids)
	if err != nil {
		s.log.Errorf("群成员业务资料读取失败: err=%v", err)
		return nil
	}
	out := make(map[int64]ports.UserPublicProfile, len(profiles))
	for _, p := range profiles {
		out[p.UserID] = p
	}
	return out
}

// resolveAvatarURL 把头像 key 解析为公开访问 URL；已是 http(s) 地址时原样返回。
func (s *Service) resolveAvatarURL(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	if s.avatarURL == nil {
		return ""
	}
	return s.avatarURL(key)
}

// enrichMembers 用业务侧账号资料覆盖成员的昵称/头像；biz 未命中时回退 IM 群名片值。
func (s *Service) enrichMembers(ctx context.Context, members []ports.GroupMember) []types.GroupMemberView {
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	profiles := s.localProfiles(ctx, ids)
	items := make([]types.GroupMemberView, 0, len(members))
	for _, m := range members {
		nickname, faceURL := m.Nickname, m.FaceURL
		if uid, ok := parseUserID(m.UserID); ok {
			if p, hit := profiles[uid]; hit {
				if p.Nickname != "" {
					nickname = p.Nickname
				}
				if url := s.resolveAvatarURL(p.AvatarKey); url != "" {
					faceURL = url
				}
			}
		}
		items = append(items, types.GroupMemberView{
			UserID:      m.UserID,
			Nickname:    nickname,
			FaceURL:     faceURL,
			RoleLevel:   m.RoleLevel,
			JoinTime:    m.JoinTime,
			JoinSource:  m.JoinSource,
			MuteEndTime: m.MuteEndTime,
		})
	}
	return items
}

// enrichApplications 用业务侧账号资料覆盖申请人的昵称/头像；biz 未命中时回退 IM 值。
func (s *Service) enrichApplications(ctx context.Context, apps []ports.GroupApplication) []types.GroupApplicationView {
	ids := make([]string, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.UserID)
	}
	profiles := s.localProfiles(ctx, ids)
	items := make([]types.GroupApplicationView, 0, len(apps))
	for _, a := range apps {
		nickname, faceURL := a.Nickname, a.FaceURL
		if uid, ok := parseUserID(a.UserID); ok {
			if p, hit := profiles[uid]; hit {
				if p.Nickname != "" {
					nickname = p.Nickname
				}
				if url := s.resolveAvatarURL(p.AvatarKey); url != "" {
					faceURL = url
				}
			}
		}
		items = append(items, types.GroupApplicationView{
			UserID:        a.UserID,
			Nickname:      nickname,
			FaceURL:       faceURL,
			ReqMsg:        a.ReqMsg,
			ReqTime:       a.ReqTime,
			HandleResult:  a.HandleResult,
			HandleMsg:     a.HandleMsg,
			HandleTime:    a.HandleTime,
			JoinSource:    a.JoinSource,
			InviterUserID: a.InviterUserID,
		})
	}
	return items
}

// filterMembersByKeyword 用业务侧昵称做大小写不敏感的包含匹配；纯数字关键词同时匹配 userID。
func filterMembersByKeyword(items []types.GroupMemberView, keyword string) []types.GroupMemberView {
	kw := strings.ToLower(keyword)
	matchUserID := userIDPattern.MatchString(keyword)
	filtered := make([]types.GroupMemberView, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Nickname), kw) {
			filtered = append(filtered, item)
			continue
		}
		if matchUserID && strings.Contains(item.UserID, keyword) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// paginateMembers 按页码/页大小切片；越界返回空切片。
func paginateMembers(items []types.GroupMemberView, page, size int32) []types.GroupMemberView {
	start := int((page - 1) * size)
	if start >= len(items) {
		return []types.GroupMemberView{}
	}
	end := start + int(size)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}

// recordExtension 尽力写入一条业务扩展行。
func (s *Service) recordExtension(ctx context.Context, groupID string, ownerUserID int64, cat int8, deptID *int64, note string, approval bool) {
	at := s.now()
	if err := s.extensions.Upsert(ctx, &domain.Extension{
		GroupID:          groupID,
		OwnerUserID:      ownerUserID,
		BusinessCategory: cat,
		DeptID:           deptID,
		BusinessNote:     note,
		JoinApproval:     approval,
		CreatedAt:        at,
		UpdatedAt:        at,
	}); err != nil {
		s.log.Errorf("群扩展行写入失败: groupID=%s, err=%v", groupID, err)
	}
}

func collectGroupIDs(groups []ports.GroupInfo) []string {
	ids := make([]string, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.GroupID)
	}
	return ids
}

func validateCreate(in *types.GroupCreateRequest) error {
	name := strings.TrimSpace(in.GroupName)
	if name == "" {
		return errcode.ErrInvalidParam.WithMessage("groupName 不能为空")
	}
	if len([]rune(name)) > maxGroupNameLen {
		return errcode.ErrInvalidParam.WithMessage("groupName 超出长度上限")
	}
	if len([]rune(strings.TrimSpace(in.Notification))) > maxNotificationLen {
		return errcode.ErrInvalidParam.WithMessage("notification 超出长度上限")
	}
	if len([]rune(strings.TrimSpace(in.Introduction))) > maxIntroductionLen {
		return errcode.ErrInvalidParam.WithMessage("introduction 超出长度上限")
	}
	if err := validateUserIDs(in.MemberUserIDs); err != nil {
		return err
	}
	if err := validateUserIDs(in.AdminUserIDs); err != nil {
		return err
	}
	return nil
}

func validateUpdate(in *types.GroupUpdateRequest) error {
	if in.GroupName != nil {
		name := strings.TrimSpace(*in.GroupName)
		if name == "" {
			return errcode.ErrInvalidParam.WithMessage("groupName 不能为空")
		}
		if len([]rune(name)) > maxGroupNameLen {
			return errcode.ErrInvalidParam.WithMessage("groupName 超出长度上限")
		}
	}
	if in.Notification != nil && len([]rune(strings.TrimSpace(*in.Notification))) > maxNotificationLen {
		return errcode.ErrInvalidParam.WithMessage("notification 超出长度上限")
	}
	if in.Introduction != nil && len([]rune(strings.TrimSpace(*in.Introduction))) > maxIntroductionLen {
		return errcode.ErrInvalidParam.WithMessage("introduction 超出长度上限")
	}
	if in.BusinessNote != nil && len([]rune(strings.TrimSpace(*in.BusinessNote))) > maxBusinessNoteLen {
		return errcode.ErrInvalidParam.WithMessage("businessNote 超出长度上限")
	}
	return nil
}

var userIDPattern = regexp.MustCompile(`^\d+$`)

func validateUserIDs(ids []string) error {
	if len(ids) > maxUserIDsPerOp {
		return errcode.ErrInvalidParam.WithMessage("userIDs 超出数量上限")
	}
	for _, id := range ids {
		if !userIDPattern.MatchString(strings.TrimSpace(id)) {
			return errcode.ErrInvalidParam.WithMessage("userId 格式非法")
		}
	}
	return nil
}

func normalizePage(page, size int32) (int32, int32, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		return 0, 0, errcode.ErrInvalidParam.WithMessage("pageSize 超出上限 100")
	}
	return page, size, nil
}

func parseUserID(raw string) (int64, bool) {
	id, err := convert.ToInt64E(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func formatUserID(userID int64) string {
	return convert.ToString(userID)
}

// trimPtr 去空格并保留 nil 语义：nil 表示不修改该字段，空串表示显式清空。
func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	value := strings.TrimSpace(*p)
	return &value
}

// ===== 群文件 =====

// UploadFilePresign 申请群文件直传 URL；内部走 file.Service.PresignUpload，
// conversationID 由 groupID 构造（g_<id>/sg_<id>），对象键走 groupID 维度。
// 客户端拿 presigned URL 直传 S3 后再调 CompleteUploadFile 收尾。
func (s *Service) UploadFilePresign(ctx context.Context, userID int64, groupID string, in types.GroupFilePresignRequest) (*types.GroupFilePresignResp, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	fileName := strings.TrimSpace(in.FileName)
	if fileName == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 不能为空")
	}
	if len([]rune(fileName)) > maxFileNameLen {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 超出长度上限")
	}
	if err := s.ensureFileService(); err != nil {
		return nil, err
	}

	// conversationID 直接传 groupID，file 域的 BindConversation 会校验合法性。
	conversationID := filedomain.GroupConversationPrefix + groupID

	presign, err := s.fileSvc.PresignUpload(ctx, userID, types.FilePresignRequest{
		Purpose:        filedomain.PurposeGroupFile,
		ConversationID: conversationID,
		FileName:       fileName,
		MIME:           in.MIME,
		Size:           in.Size,
		SHA256:         in.SHA256,
	})
	if err != nil {
		return nil, err
	}
	return &types.GroupFilePresignResp{
		FileID:    presign.FileID,
		UploadURL: presign.UploadURL,
		Method:    presign.Method,
		Headers:   presign.Headers,
		ExpiresAt: time.Unix(presign.ExpiresAt, 0),
	}, nil
}

// UploadMultipartPresign 申请群文件分片上传预签名；内部走 file.Service.MultipartPresign，
// purpose 固定为 group_file，conversationID 由 groupID 构造。
// 客户端逐片 PUT 后再调 CompleteMultipartUploadFile 合并 + 落群索引。
func (s *Service) UploadMultipartPresign(ctx context.Context, userID int64, groupID string, in types.GroupFilePresignRequest) (*types.MultipartPresignResp, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	fileName := strings.TrimSpace(in.FileName)
	if fileName == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 不能为空")
	}
	if len([]rune(fileName)) > maxFileNameLen {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 超出长度上限")
	}
	if err := s.ensureFileService(); err != nil {
		return nil, err
	}

	conversationID := filedomain.GroupConversationPrefix + groupID
	return s.fileSvc.MultipartPresign(ctx, userID, types.MultipartPresignRequest{
		Purpose:        filedomain.PurposeGroupFile,
		ConversationID: conversationID,
		FileName:       fileName,
		MIME:           in.MIME,
		Size:           in.Size,
		SHA256:         in.SHA256,
	})
}

// CompleteUploadFile 校验 S3 对象已上传并落群文件索引；幂等，重复调用返回已存在的索引。
// fileName 是群内展示名（客户端在 presign 和 complete 时都应带上，避免服务端猜文件名）。
// 整个幂等检查 → file_objects ready 标记 → 群文件索引落库 放进同一个事务，保证原子性。
func (s *Service) CompleteUploadFile(ctx context.Context, userID int64, groupID, fileID, fileName string) (*types.GroupFileView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 不能为空")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	if err := s.ensureFileService(); err != nil {
		return nil, err
	}
	if err := s.ensureTx(); err != nil {
		return nil, err
	}

	now := s.now()
	fileIDInt64 := convert.ToInt64(fileID)

	var result *types.GroupFileView
	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		// 幂等：如果已存在群索引，直接返回。
		if existing, _ := s.files.GetByFileID(ctx, fileIDInt64); existing != nil {
			result = s.toGroupFileView(existing, nil, s.resolveUploaderBrief(ctx, existing.UploaderID))
			return nil
		}

		// 校验对象已上传并置 file_objects 为 ready（内部调 repo.MarkReady，走事务连接）。
		view, err := s.fileSvc.Complete(ctx, userID, fileID)
		if err != nil {
			return err
		}

		// 落群文件索引（走同一个事务）。
		gf := &domain.GroupFile{
			GroupID:    groupID,
			FileID:     fileIDInt64,
			UploaderID: userID,
			FileName:   fileName,
			Size:       view.Size,
			MIME:       view.MIME,
			Status:     1,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.files.Create(ctx, gf); err != nil {
			// 并发插入时按 file_id 唯一键兜底幂等。
			if dup, err2 := s.files.GetByFileID(ctx, fileIDInt64); err2 == nil && dup != nil {
				result = s.toGroupFileView(dup, nil, s.resolveUploaderBrief(ctx, dup.UploaderID))
				return nil
			}
			s.log.Errorf("落群文件索引失败: groupID=%s, fileID=%s, err=%v", groupID, fileID, err)
			return errcode.ErrInternal
		}
		result = s.toGroupFileView(gf, nil, s.resolveUploaderBrief(ctx, gf.UploaderID))
		return nil
	})
	if err != nil {
		if errors.Is(err, errcode.ErrInternal) {
			return nil, err
		}
		// fileSvc.Complete 内部返回的错误（对象不存在、大小不匹配等）已包装成 errcode。
		return nil, err
	}
	return result, nil
}

// CompleteMultipartUploadFile 合并群文件分片上传并落群文件索引。
// fileName 是群内展示名（客户端在 presign 和 complete 时都应带上）。
// 整个幂等检查 → S3 分片合并 → file_objects ready 标记 → 群文件索引落库 放进同一个事务。
func (s *Service) CompleteMultipartUploadFile(ctx context.Context, userID int64, groupID, fileID, fileName string, parts []types.MultipartCompletedPart) (*types.GroupFileView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("fileName 不能为空")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	if err := s.ensureFileService(); err != nil {
		return nil, err
	}
	if err := s.ensureTx(); err != nil {
		return nil, err
	}

	now := s.now()
	fileIDInt64 := convert.ToInt64(fileID)

	var result *types.GroupFileView
	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		// 幂等。
		if existing, _ := s.files.GetByFileID(ctx, fileIDInt64); existing != nil {
			result = s.toGroupFileView(existing, nil, s.resolveUploaderBrief(ctx, existing.UploaderID))
			return nil
		}

		// 合并分片 + HeadObject 校验 + MarkReady（file.Service.MultipartComplete 内部走事务连接）。
		view, err := s.fileSvc.MultipartComplete(ctx, userID, fileID, types.MultipartCompleteRequest{Parts: parts})
		if err != nil {
			return err
		}

		gf := &domain.GroupFile{
			GroupID:    groupID,
			FileID:     fileIDInt64,
			UploaderID: userID,
			FileName:   fileName,
			Size:       view.Size,
			MIME:       view.MIME,
			Status:     1,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.files.Create(ctx, gf); err != nil {
			if dup, err2 := s.files.GetByFileID(ctx, fileIDInt64); err2 == nil && dup != nil {
				result = s.toGroupFileView(dup, nil, s.resolveUploaderBrief(ctx, dup.UploaderID))
				return nil
			}
			s.log.Errorf("落群文件索引失败: groupID=%s, fileID=%s, err=%v", groupID, fileID, err)
			return errcode.ErrInternal
		}
		result = s.toGroupFileView(gf, nil, s.resolveUploaderBrief(ctx, gf.UploaderID))
		return nil
	})
	if err != nil {
		if errors.Is(err, errcode.ErrInternal) {
			return nil, err
		}
		return nil, err
	}
	return result, nil
}

// AbortMultipartUploadFile 放弃未完成的群文件分片上传；已 ready 或已落群索引的文件不允许 abort。
func (s *Service) AbortMultipartUploadFile(ctx context.Context, userID int64, groupID, fileID string) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return err
	}
	if err := s.ensureFileService(); err != nil {
		return err
	}
	return s.fileSvc.MultipartAbort(ctx, userID, fileID)
}

// ListFiles 分页列出群文件；keyword 在 file_name 上做 LIKE。
func (s *Service) ListFiles(ctx context.Context, userID int64, groupID, keyword string, page, pageSize int32) (*types.GroupFileListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("groupId 不能为空")
	}
	page, pageSize, err := normalizePage(page, pageSize)
	if err != nil {
		return nil, errcode.ErrInvalidParam.WithMessage(err.Error())
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}

	keyword = strings.TrimSpace(keyword)
	total, items, err := s.files.ListByGroup(ctx, groupID, keyword, page, pageSize)
	if err != nil {
		s.log.Errorf("群文件列表查询失败: groupID=%s, err=%v", groupID, err)
		return nil, errcode.ErrInternal
	}

	// 批量读上传者资料。
	uploaderIDs := make([]int64, 0, len(items))
	seen := make(map[int64]struct{}, len(items))
	for _, gf := range items {
		if _, dup := seen[gf.UploaderID]; dup {
			continue
		}
		seen[gf.UploaderID] = struct{}{}
		uploaderIDs = append(uploaderIDs, gf.UploaderID)
	}
	uploaderBriefs := map[int64]*types.GroupFileUploaderBrief{}
	if len(uploaderIDs) > 0 {
		profiles, perr := s.profiles.GetByIDs(ctx, uploaderIDs)
		if perr != nil {
			s.log.Warnf("读取群文件上传者资料失败: err=%v", perr)
		} else {
			for _, p := range profiles {
				brief := &types.GroupFileUploaderBrief{
					UserID:   convert.ToString(p.UserID),
					Nickname: p.Nickname,
					FaceURL:  s.resolveAvatarURL(p.AvatarKey),
				}
				uploaderBriefs[p.UserID] = brief
			}
		}
	}

	views := make([]*types.GroupFileView, 0, len(items))
	for _, gf := range items {
		views = append(views, s.toGroupFileView(gf, nil, uploaderBriefs[gf.UploaderID]))
	}
	return &types.GroupFileListView{Page: page, PageSize: pageSize, Total: total, Items: views}, nil
}

// GetFile 获取群文件详情（含下载预签名 URL）。
func (s *Service) GetFile(ctx context.Context, userID int64, groupID string, fileID int64) (*types.GroupFileView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" || fileID <= 0 {
		return nil, errcode.ErrInvalidParam.WithMessage("参数非法")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	if err := s.ensureFileService(); err != nil {
		return nil, err
	}

	gf, err := s.files.GetByFileID(ctx, fileID)
	if err != nil {
		if errors.Is(err, domain.ErrGroupFileNotFound) {
			return nil, errcode.ErrNotFound.WithMessage("群文件不存在或已删除")
		}
		return nil, errcode.ErrInternal
	}
	if gf.GroupID != groupID {
		return nil, errcode.ErrNotFound.WithMessage("群文件不存在或已删除")
	}

	var url *types.FileURLResp
	if u, err := s.fileSvc.URL(ctx, userID, convert.ToString(gf.FileID)); err == nil {
		url = u
	} else {
		s.log.Warnf("换取群文件下载 URL 失败: fileID=%d, err=%v", gf.FileID, err)
	}
	return s.toGroupFileView(gf, url, s.resolveUploaderBrief(ctx, gf.UploaderID)), nil
}

// DeleteFile 删除群文件（群主/管理员或上传者本人可操作）。
func (s *Service) DeleteFile(ctx context.Context, userID int64, groupID string, fileID int64) error {
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" || fileID <= 0 {
		return errcode.ErrInvalidParam.WithMessage("参数非法")
	}
	if err := s.ensureGroupMember(ctx, groupID, userID); err != nil {
		return err
	}
	if err := s.ensureFileService(); err != nil {
		return err
	}

	gf, err := s.files.GetByFileID(ctx, fileID)
	if err != nil {
		if errors.Is(err, domain.ErrGroupFileNotFound) {
			return errcode.ErrNotFound.WithMessage("群文件不存在或已删除")
		}
		return errcode.ErrInternal
	}
	if gf.GroupID != groupID {
		return errcode.ErrNotFound.WithMessage("群文件不存在或已删除")
	}

	ownerUserID := s.getGroupOwnerUserID(ctx, groupID)
	isOwner := ownerUserID > 0 && ownerUserID == userID
	isAdmin, _ := s.isGroupAdmin(ctx, groupID, userID)
	if !isOwner && !isAdmin && gf.UploaderID != userID {
		return errcode.ErrForbidden.WithMessage("无权删除此文件")
	}

	if _, err := s.files.SoftDeleteFile(ctx, fileID, userID, s.now()); err != nil {
		s.log.Errorf("群文件索引软删失败: fileID=%d, err=%v", fileID, err)
		return errcode.ErrInternal
	}
	fileIDStr := convert.ToString(gf.FileID)
	if gf.UploaderID == userID {
		// 上传者自删：owner 校验天然过。
		if err := s.fileSvc.Delete(ctx, userID, fileIDStr); err != nil {
			s.log.Warnf("群文件对象删除失败(owner): fileID=%d, err=%v", gf.FileID, err)
		}
	} else {
		// 群主/管理员代删：按上传者 owner 放行，auditUser 记录操作人。
		if err := s.fileSvc.DeleteAsOwner(ctx, userID, gf.UploaderID, fileIDStr); err != nil {
			s.log.Warnf("群文件对象删除失败代删: fileID=%d, uploaderID=%d, err=%v", gf.FileID, gf.UploaderID, err)
		}
	}
	return nil
}

// ensureGroupMember 校验用户是否在指定群内。
func (s *Service) ensureGroupMember(ctx context.Context, groupID string, userID int64) error {
	page, err := s.groups.GetGroupMemberList(ctx, groupID, 1, 100, "")
	if err != nil {
		return s.groupErr("校验群成员", err)
	}
	target := convert.ToString(userID)
	for _, m := range page.Items {
		if m.UserID == target {
			return nil
		}
	}
	return errcode.ErrForbidden.WithMessage("非群成员")
}

// ensureFileService 校验文件服务端口已装配。
func (s *Service) ensureFileService() error {
	if s.fileSvc == nil {
		return errcode.ErrDependency.WithMessage("对象存储未配置")
	}
	return nil
}

func (s *Service) ensureTx() error {
	if s.tx == nil {
		return errcode.ErrDependency.WithMessage("事务管理器未配置")
	}
	return nil
}

// getGroupOwnerUserID 读取群主 userID；查不到返回 0。
func (s *Service) getGroupOwnerUserID(ctx context.Context, groupID string) int64 {
	infos, err := s.groups.GetGroupsInfo(ctx, []string{groupID})
	if err != nil || len(infos) == 0 {
		return 0
	}
	ownerID, _ := parseUserID(infos[0].OwnerUserID)
	return ownerID
}

// isGroupAdmin 判断用户是否在群内角色为管理员（goim roleLevel=60）。
func (s *Service) isGroupAdmin(ctx context.Context, groupID string, userID int64) (bool, error) {
	page, err := s.groups.GetGroupMemberList(ctx, groupID, 1, 100, "")
	if err != nil {
		return false, err
	}
	target := convert.ToString(userID)
	for _, m := range page.Items {
		if m.UserID == target {
			return m.RoleLevel == 60, nil
		}
	}
	return false, nil
}

// toGroupFileView 把 domain.GroupFile 转为对外响应。
func (s *Service) toGroupFileView(gf *domain.GroupFile, url *types.FileURLResp, uploader *types.GroupFileUploaderBrief) *types.GroupFileView {
	view := &types.GroupFileView{
		GroupFileID: convert.ToString(gf.ID),
		FileID:      convert.ToString(gf.FileID),
		FileName:    gf.FileName,
		Size:        gf.Size,
		MIME:        gf.MIME,
		Status:      int32(gf.Status),
		UploaderID:  convert.ToString(gf.UploaderID),
		Uploader:    uploader,
		CreatedAt:   gf.CreatedAt,
	}
	if url != nil {
		view.DownloadURL = url.URL
		view.URLExpireAt = time.Unix(url.ExpiresAt, 0)
	}
	return view
}

// resolveUploaderBrief 读取单个用户的公开资料并格式化为上传者简要视图；找不到或出错返回 nil。
func (s *Service) resolveUploaderBrief(ctx context.Context, uploaderID int64) *types.GroupFileUploaderBrief {
	profiles, err := s.profiles.GetByIDs(ctx, []int64{uploaderID})
	if err != nil || len(profiles) == 0 {
		return nil
	}
	p := profiles[0]
	return &types.GroupFileUploaderBrief{
		UserID:   convert.ToString(p.UserID),
		Nickname: p.Nickname,
		FaceURL:  s.resolveAvatarURL(p.AvatarKey),
	}
}
