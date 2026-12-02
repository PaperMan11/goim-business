package im

import (
	"context"
	"errors"

	"goim-business/internal/client/goim"
	"goim-business/internal/service/ports"
)

// 关系域 im-api 业务码。
const (
	codeRelationNoPermission = 1002
	codeArgsError            = 1001
	codeUserNotFound         = 1101
	codeAddYourself          = 1301
	codeBlockedByPeer        = 1302
	codeNotPeersFriend       = 1303
	codeRelationshipAlready  = 1304
	codeFriendRequestHandled = 1305
	codeBlackByPeer          = 1306
	codeBlackNotFound        = 1307
)

// ListFriends 分页查询好友列表。
func (c *Client) ListFriends(ctx context.Context, userID string, page, size int32) (*ports.Page[ports.FriendProfile], error) {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	items, total, err := c.client.FriendList(ctx, userID, page, size)
	if err != nil {
		return nil, mapRelationErr(err)
	}
	profiles := make([]ports.FriendProfile, 0, len(items))
	for _, item := range items {
		profiles = append(profiles, ports.FriendProfile{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
			Remark:    item.Remark,
			AddSource: item.AddSource,
			IsPinned:  item.IsPinned,
			CreatedAt: item.CreatedAt,
		})
	}
	return &ports.Page[ports.FriendProfile]{Total: total, Items: profiles}, nil
}

// ReceivedApplies 分页查询收到的好友申请。
func (c *Client) ReceivedApplies(ctx context.Context, userID string, page, size int32) (*ports.Page[ports.FriendApply], error) {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	items, total, err := c.client.ReceivedFriendApplies(ctx, userID, page, size)
	if err != nil {
		return nil, mapRelationErr(err)
	}
	return &ports.Page[ports.FriendApply]{Total: total, Items: toPortApplies(items)}, nil
}

// SentApplies 分页查询发出的好友申请。
func (c *Client) SentApplies(ctx context.Context, userID string, page, size int32) (*ports.Page[ports.FriendApply], error) {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	items, total, err := c.client.SentFriendApplies(ctx, userID, page, size)
	if err != nil {
		return nil, mapRelationErr(err)
	}
	return &ports.Page[ports.FriendApply]{Total: total, Items: toPortApplies(items)}, nil
}

// AddFriend 发起好友申请。
func (c *Client) AddFriend(ctx context.Context, fromUserID, toUserID, reqMsg string) error {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapRelationErr(c.client.AddFriend(ctx, fromUserID, toUserID, reqMsg))
}

// RespondApply 同意或拒绝好友申请。
func (c *Client) RespondApply(ctx context.Context, fromUserID, toUserID string, agree bool, handleMsg string) error {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapRelationErr(c.client.RespondFriendApply(ctx, fromUserID, toUserID, agree, handleMsg))
}

// DeleteFriend 删除好友关系。
func (c *Client) DeleteFriend(ctx context.Context, ownerUserID, friendUserID string) error {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapRelationErr(c.client.DeleteFriend(ctx, ownerUserID, friendUserID))
}

// ListBlacks 分页查询黑名单。
func (c *Client) ListBlacks(ctx context.Context, userID string, page, size int32) (*ports.Page[ports.FriendBlack], error) {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	items, total, err := c.client.BlackList(ctx, userID, page, size)
	if err != nil {
		return nil, mapRelationErr(err)
	}
	blacks := make([]ports.FriendBlack, 0, len(items))
	for _, item := range items {
		blacks = append(blacks, ports.FriendBlack{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
			AddSource: item.AddSource,
			CreatedAt: item.CreatedAt,
		})
	}
	return &ports.Page[ports.FriendBlack]{Total: total, Items: blacks}, nil
}

// AddBlack 把目标用户加入黑名单。
func (c *Client) AddBlack(ctx context.Context, ownerUserID, blackUserID string) error {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapRelationErr(c.client.AddBlack(ctx, ownerUserID, blackUserID))
}

// RemoveBlack 把目标用户移出黑名单。
func (c *Client) RemoveBlack(ctx context.Context, ownerUserID, blackUserID string) error {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return err
	}
	return mapRelationErr(c.client.RemoveBlack(ctx, ownerUserID, blackUserID))
}

// SearchUsers 按 userID 精确或昵称模糊搜索用户。
func (c *Client) SearchUsers(ctx context.Context, userID, nickname string, page, size int32) (*ports.Page[ports.FriendUser], error) {
	ctx, err := asCaller(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	items, total, err := c.client.SearchUsers(ctx, userID, nickname, page, size)
	if err != nil {
		return nil, mapRelationErr(err)
	}
	users := make([]ports.FriendUser, 0, len(items))
	for _, item := range items {
		users = append(users, ports.FriendUser{
			UserID:    item.UserID,
			Nickname:  item.Nickname,
			AvatarURL: item.AvatarURL,
		})
	}
	return &ports.Page[ports.FriendUser]{Total: total, Items: users}, nil
}

// mapRelationErr 把 im-api 关系域业务码映射为端口错误；未识别的错误原样返回，由服务层按依赖故障处理。
func mapRelationErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, goim.ErrDisabled) {
		return ports.ErrFriendDisabled
	}
	var apiErr *goim.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case codeArgsError:
		return ports.ErrFriendInvalidParam
	case codeRelationNoPermission:
		return ports.ErrFriendForbidden
	case codeUserNotFound:
		return ports.ErrFriendUserNotFound
	case codeAddYourself:
		return ports.ErrFriendSelf
	case codeBlockedByPeer:
		return ports.ErrFriendBlockedByPeer
	case codeNotPeersFriend:
		return ports.ErrFriendNotFriend
	case codeRelationshipAlready:
		return ports.ErrFriendAlreadyFriends
	case codeFriendRequestHandled:
		return ports.ErrFriendApplyHandled
	case codeBlackByPeer:
		return ports.ErrFriendBlackByPeer
	case codeBlackNotFound:
		return ports.ErrFriendBlackNotFound
	default:
		return err
	}
}

func toPortApplies(items []goim.FriendApply) []ports.FriendApply {
	applies := make([]ports.FriendApply, 0, len(items))
	for _, item := range items {
		applies = append(applies, ports.FriendApply{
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
			HandledAt:     item.HandledAt,
		})
	}
	return applies
}
