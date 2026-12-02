// Package friend 实现好友关系域：好友列表、好友申请、删除好友、用户搜索与黑名单。
// 关系事实源与列表分页都以 goim 为准，本域只做参数校验、编排与错误码映射；
// 本地表仅存业务扩展字段（备注、来源留痕），读列表时按好友 ID 批量补全，不做全量镜像与回填。
package friend

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	domain "goim-business/internal/domain/friend"
	"goim-business/internal/pkg/convert"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/pkg/logger"
	"goim-business/internal/pkg/timex"
	"goim-business/internal/service/ports"
	"goim-business/internal/types"
)

const (
	defaultPageSize  = 20
	maxPageSize      = 100
	maxKeywordLength = 64
)

// regexMetaPattern 命中正则元字符：goim 把昵称关键词直接当正则使用，边界层必须拒绝。
var regexMetaPattern = regexp.MustCompile(`[\\^$|?*+()\[\]{}]`)

// Service 是好友关系域服务。
type Service struct {
	friends    ports.IMFriendClient
	extensions domain.Repository
	now        func() time.Time
	log        logger.Logger
}

// NewService 构造好友关系服务。
func NewService(friends ports.IMFriendClient, extensions domain.Repository, log logger.Logger) *Service {
	return &Service{
		friends:    friends,
		extensions: extensions,
		now:        timex.Now,
		log:        log,
	}
}

// ListFriends 分页查询当前用户的好友列表；列表以 IM 为准，本表只补业务备注。
func (s *Service) ListFriends(ctx context.Context, userID int64, page, size int32) (*types.FriendListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.friends.ListFriends(ctx, formatUserID(userID), page, size)
	if err != nil {
		return nil, s.friendErr("查询好友列表", err)
	}
	remarks := s.localRemarks(ctx, userID, result.Items)
	items := make([]types.FriendView, 0, len(result.Items))
	for _, item := range result.Items {
		remark := item.Remark
		if local, ok := remarks[item.UserID]; ok {
			remark = local
		}
		items = append(items, types.FriendView{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
			Remark:    remark,
			AddSource: item.AddSource,
			IsPinned:  item.IsPinned,
			CreatedAt: item.CreatedAt,
		})
	}
	return &types.FriendListView{Total: result.Total, Items: items}, nil
}

// ReceivedApplies 分页查询收到的好友申请。
func (s *Service) ReceivedApplies(ctx context.Context, userID int64, page, size int32) (*types.FriendApplyListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.friends.ReceivedApplies(ctx, formatUserID(userID), page, size)
	if err != nil {
		return nil, s.friendErr("查询收到的好友申请", err)
	}
	return &types.FriendApplyListView{Total: result.Total, Items: toApplyViews(result.Items)}, nil
}

// SentApplies 分页查询发出的好友申请。
func (s *Service) SentApplies(ctx context.Context, userID int64, page, size int32) (*types.FriendApplyListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.friends.SentApplies(ctx, formatUserID(userID), page, size)
	if err != nil {
		return nil, s.friendErr("查询发出的好友申请", err)
	}
	return &types.FriendApplyListView{Total: result.Total, Items: toApplyViews(result.Items)}, nil
}

// Apply 向指定用户发起好友申请。
func (s *Service) Apply(ctx context.Context, userID int64, in types.FriendApplyRequest) error {
	target, err := targetUserID(userID, in.UserID)
	if err != nil {
		return err
	}
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if err := s.friends.AddFriend(ctx, formatUserID(userID), target, strings.TrimSpace(in.Message)); err != nil {
		return s.friendErr("发起好友申请", err)
	}
	return nil
}

// RespondApply 处理收到的好友申请：agree 为 true 同意，false 拒绝。
// 同意后双向关系生效，两侧各留一条业务扩展行，后续备注等字段直接落在这行上。
func (s *Service) RespondApply(ctx context.Context, userID int64, in types.FriendApplyResponseRequest) error {
	from, err := targetUserID(userID, in.UserID)
	if err != nil {
		return err
	}
	if in.Agree == nil {
		return errcode.ErrInvalidParam.WithMessage("agree 不能为空")
	}
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	agree := *in.Agree
	if err := s.friends.RespondApply(ctx, from, formatUserID(userID), agree, strings.TrimSpace(in.Message)); err != nil {
		return s.friendErr("处理好友申请", err)
	}
	if !agree {
		return nil
	}
	fromID, ok := parseUserID(from)
	if !ok {
		return nil
	}
	s.recordRelation(ctx, userID, fromID)
	s.recordRelation(ctx, fromID, userID)
	return nil
}

// DeleteFriend 删除好友关系；关系不存在时返回 1004。
func (s *Service) DeleteFriend(ctx context.Context, userID int64, rawTarget string) error {
	target, err := targetUserID(userID, rawTarget)
	if err != nil {
		return err
	}
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if err := s.friends.DeleteFriend(ctx, formatUserID(userID), target); err != nil {
		return s.friendErr("删除好友", err)
	}
	if targetID, ok := parseUserID(target); ok {
		s.dropRelation(ctx, userID, targetID)
		s.dropRelation(ctx, targetID, userID)
	}
	return nil
}

// SearchUsers 按 userID（纯数字）精确或昵称模糊搜索用户；结果不含当前用户。
func (s *Service) SearchUsers(ctx context.Context, userID int64, keyword string, page, size int32) (*types.FriendUserSearchView, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errcode.ErrInvalidParam.WithMessage("keyword 不能为空")
	}
	if len([]rune(keyword)) > maxKeywordLength {
		return nil, errcode.ErrInvalidParam.WithMessage("keyword 超出长度上限")
	}
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}

	var (
		exactUserID string
		nickname    string
	)
	if isDigits(keyword) {
		if keyword == formatUserID(userID) {
			return &types.FriendUserSearchView{Items: []types.FriendUserView{}}, nil
		}
		exactUserID = keyword
	} else {
		if regexMetaPattern.MatchString(keyword) {
			return nil, errcode.ErrInvalidParam.WithMessage("keyword 不能包含正则元字符")
		}
		nickname = keyword
	}

	result, err := s.friends.SearchUsers(ctx, exactUserID, nickname, page, size)
	if err != nil {
		return nil, s.friendErr("搜索用户", err)
	}
	self := formatUserID(userID)
	items := make([]types.FriendUserView, 0, len(result.Items))
	for _, item := range result.Items {
		if item.UserID == self {
			continue
		}
		items = append(items, types.FriendUserView{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
		})
	}
	return &types.FriendUserSearchView{Total: result.Total, Items: items}, nil
}

// ListBlacks 分页查询黑名单；列表以 IM 为准，本地扩展行不参与组装。
func (s *Service) ListBlacks(ctx context.Context, userID int64, page, size int32) (*types.BlackListView, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}
	page, size, err := normalizePage(page, size)
	if err != nil {
		return nil, err
	}
	result, err := s.friends.ListBlacks(ctx, formatUserID(userID), page, size)
	if err != nil {
		return nil, s.friendErr("查询黑名单", err)
	}
	items := make([]types.BlackUserView, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, types.BlackUserView{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
			AddSource: item.AddSource,
			CreatedAt: item.CreatedAt,
		})
	}
	return &types.BlackListView{Total: result.Total, Items: items}, nil
}

// AddBlack 把目标用户加入黑名单；不会解除好友关系。
func (s *Service) AddBlack(ctx context.Context, userID int64, in types.AddBlackRequest) error {
	target, err := targetUserID(userID, in.UserID)
	if err != nil {
		return err
	}
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if err := s.friends.AddBlack(ctx, formatUserID(userID), target); err != nil {
		return s.friendErr("拉黑用户", err)
	}
	if targetID, ok := parseUserID(target); ok {
		s.recordBlack(ctx, userID, targetID)
	}
	return nil
}

// RemoveBlack 把目标用户移出黑名单；记录不存在时按幂等成功处理。
func (s *Service) RemoveBlack(ctx context.Context, userID int64, rawTarget string) error {
	target, err := targetUserID(userID, rawTarget)
	if err != nil {
		return err
	}
	if err := s.ensureEnabled(); err != nil {
		return err
	}
	if err := s.friends.RemoveBlack(ctx, formatUserID(userID), target); err != nil {
		if !errors.Is(err, ports.ErrFriendBlackNotFound) {
			return s.friendErr("解除拉黑", err)
		}
	}
	if targetID, ok := parseUserID(target); ok {
		s.dropBlack(ctx, userID, targetID)
	}
	return nil
}

// localRemarks 批量读取当前页好友的业务备注。
// 扩展表只是可选增强：读取失败时降级为 IM 返回的备注，不影响列表可用性。
func (s *Service) localRemarks(ctx context.Context, userID int64, items []ports.FriendProfile) map[string]string {
	friendIDs := make([]int64, 0, len(items))
	for _, item := range items {
		if friendID, ok := parseUserID(item.UserID); ok {
			friendIDs = append(friendIDs, friendID)
		}
	}
	if len(friendIDs) == 0 {
		return nil
	}
	relations, err := s.extensions.ListRelations(ctx, userID, friendIDs)
	if err != nil {
		s.log.Errorf("好友扩展字段读取失败: userID=%d, err=%v", userID, err)
		return nil
	}
	remarks := make(map[string]string, len(relations))
	for _, relation := range relations {
		if relation.Remark == "" {
			continue
		}
		remarks[formatUserID(relation.FriendUserID)] = relation.Remark
	}
	return remarks
}

// recordRelation 尽力留痕一条业务扩展行，供后续备注等字段挂载。
func (s *Service) recordRelation(ctx context.Context, ownerID, friendID int64) {
	at := s.now()
	err := s.extensions.UpsertRelations(ctx, []*domain.Relation{{
		OwnerUserID:  ownerID,
		FriendUserID: friendID,
		CreatedAt:    at,
		UpdatedAt:    at,
	}})
	if err != nil {
		s.log.Errorf("好友扩展行写入失败: owner=%d, friend=%d, err=%v", ownerID, friendID, err)
	}
}

// dropRelation 尽力软删一端好友扩展行；关系事实以 IM 为准，失败不影响删除结果。
func (s *Service) dropRelation(ctx context.Context, ownerID, friendID int64) {
	if _, err := s.extensions.DeleteRelation(ctx, ownerID, friendID, s.now()); err != nil {
		s.log.Errorf("好友扩展行删除失败: owner=%d, friend=%d, err=%v", ownerID, friendID, err)
	}
}

// recordBlack 尽力留痕一条拉黑扩展行，供审计与风控使用。
func (s *Service) recordBlack(ctx context.Context, ownerID, blackID int64) {
	at := s.now()
	err := s.extensions.UpsertBlacks(ctx, []*domain.Black{{
		OwnerUserID: ownerID,
		BlackUserID: blackID,
		CreatedAt:   at,
		UpdatedAt:   at,
	}})
	if err != nil {
		s.log.Errorf("黑名单扩展行写入失败: owner=%d, black=%d, err=%v", ownerID, blackID, err)
	}
}

// dropBlack 尽力软删黑名单扩展行。
func (s *Service) dropBlack(ctx context.Context, ownerID, blackID int64) {
	if _, err := s.extensions.DeleteBlack(ctx, ownerID, blackID, s.now()); err != nil {
		s.log.Errorf("黑名单扩展行删除失败: owner=%d, black=%d, err=%v", ownerID, blackID, err)
	}
}

// ensureEnabled 在 IM 未配置时快速失败，避免无意义的下游调用。
func (s *Service) ensureEnabled() error {
	if s.friends == nil || !s.friends.Enabled() {
		return errcode.ErrDependency.WithMessage("IM 未启用，好友功能不可用")
	}
	return nil
}

// friendErr 把端口错误映射为稳定的业务错误码。
func (s *Service) friendErr(op string, err error) error {
	switch {
	case errors.Is(err, ports.ErrFriendDisabled):
		return errcode.ErrDependency.WithMessage("IM 未启用，好友功能不可用")
	case errors.Is(err, ports.ErrNoSession):
		return errcode.ErrDependency.WithMessage("登录会话已失效，请重新登录后重试")
	case errors.Is(err, ports.ErrIMNotReady):
		return errcode.ErrDependency.WithMessage("IM 未启用，好友功能不可用")
	case errors.Is(err, ports.ErrFriendSelf):
		return errcode.ErrInvalidParam.WithMessage("不能对自己执行好友操作")
	case errors.Is(err, ports.ErrFriendUserNotFound):
		return errcode.ErrNotFound.WithMessage("用户不存在")
	case errors.Is(err, ports.ErrFriendAlreadyFriends):
		return errcode.ErrConflict.WithMessage("已经是好友")
	case errors.Is(err, ports.ErrFriendApplyHandled):
		return errcode.ErrConflict.WithMessage("好友申请已处理")
	case errors.Is(err, ports.ErrFriendBlockedByPeer), errors.Is(err, ports.ErrFriendBlackByPeer):
		return errcode.ErrForbidden.WithMessage("已被对方拉黑")
	case errors.Is(err, ports.ErrFriendNotFriend):
		return errcode.ErrNotFound.WithMessage("好友关系不存在")
	case errors.Is(err, ports.ErrFriendBlackNotFound):
		return errcode.ErrNotFound.WithMessage("拉黑记录不存在")
	case errors.Is(err, ports.ErrFriendForbidden):
		return errcode.ErrForbidden
	case errors.Is(err, ports.ErrFriendInvalidParam):
		return errcode.ErrInvalidParam
	default:
		s.log.Errorf("好友服务调用失败: op=%s, err=%v", op, err)
		return errcode.ErrDependency
	}
}

// targetUserID 校验目标用户：必须是正整数 ID 且不等于当前用户。
func targetUserID(self int64, raw string) (string, error) {
	id, ok := parseUserID(raw)
	if !ok {
		return "", errcode.ErrInvalidParam.WithMessage("userId 格式非法")
	}
	if id == self {
		return "", errcode.ErrInvalidParam.WithMessage("不能对自己执行好友操作")
	}
	return convert.ToString(id), nil
}

// parseUserID 把 IM 返回或客户端传入的字符串 userID 解析为正整数；非法时返回 false。
func parseUserID(raw string) (int64, bool) {
	id, err := convert.ToInt64E(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// normalizePage 归一化分页参数：页码缺省 1，页大小缺省 20、上限 100。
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

func formatUserID(userID int64) string {
	return convert.ToString(userID)
}

func isDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}

func toApplyViews(items []ports.FriendApply) []types.FriendApplyView {
	views := make([]types.FriendApplyView, 0, len(items))
	for _, item := range items {
		view := types.FriendApplyView{
			FromUserID:    item.FromUserID,
			FromNickname:  item.FromNickname,
			FromAvatarURL: item.FromAvatarURL,
			ToUserID:      item.ToUserID,
			ToNickname:    item.ToNickname,
			ToAvatarURL:   item.ToAvatarURL,
			HandleResult:  item.HandleResult,
			ReqMsg:        item.ReqMsg,
			HandlerUserID: item.HandlerUserID,
			HandleMsg:     item.HandleMsg,
			CreatedAt:     item.CreatedAt,
		}
		if !item.HandledAt.IsZero() {
			handledAt := item.HandledAt
			view.HandledAt = &handledAt
		}
		views = append(views, view)
	}
	return views
}
