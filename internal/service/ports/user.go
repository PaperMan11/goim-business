package ports

import "context"

// UserPublicProfile 是对外展示的用户公开资料最小集：昵称与头像对象 key。
// 头像 key 由消费方按存储配置解析为可访问 URL。
type UserPublicProfile struct {
	UserID    int64
	Nickname  string
	AvatarKey string
}

// UserProfileReader 按用户 ID 批量读取公开资料。
// 实现由账号域仓储适配而来，供群成员/好友等场景以业务侧资料覆盖 IM 返回值
// （IM 返回的群成员昵称/头像是群名片，可能为空或与全局资料不一致）。
type UserProfileReader interface {
	GetByIDs(ctx context.Context, ids []int64) ([]UserPublicProfile, error)
}
