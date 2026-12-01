// Package account 把账号域仓储适配为 service/ports 定义的用户资料读取端口，
// 供群成员等场景以业务侧资料覆盖 IM 返回值。
package account

import (
	"context"

	domain "goim-business/internal/domain/account"
	"goim-business/internal/service/ports"
)

// ProfileReader 实现 ports.UserProfileReader，数据源是账号域仓储。
type ProfileReader struct {
	repo domain.UserRepository
}

// NewProfileReader 构造用户公开资料读取适配器。
func NewProfileReader(repo domain.UserRepository) *ProfileReader {
	return &ProfileReader{repo: repo}
}

// GetByIDs 批量读取用户公开资料；不存在或已注销（注销中/已注销）的账号直接跳过，
// 与账号域公开资料接口的可见性策略保持一致。
func (r *ProfileReader) GetByIDs(ctx context.Context, ids []int64) ([]ports.UserPublicProfile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	users, err := r.repo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ports.UserPublicProfile, 0, len(users))
	for _, u := range users {
		if u.Status == domain.StatusDeleting || u.Status == domain.StatusDeleted {
			continue
		}
		out = append(out, ports.UserPublicProfile{
			UserID:    u.ID,
			Nickname:  u.Nickname,
			AvatarKey: u.AvatarKey,
		})
	}
	return out, nil
}
