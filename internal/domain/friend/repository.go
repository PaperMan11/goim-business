package friend

import (
	"context"
	"time"
)

// Repository 是好友与黑名单业务扩展的仓储端口。
// 只承载 business 独有字段；关系事实与列表组装以 goim 为准，因此不需要全量镜像、回填或对账。
type Repository interface {
	// UpsertRelations 批量写入好友扩展行，已存在时覆盖并复活软删行。
	UpsertRelations(ctx context.Context, relations []*Relation) error
	// ListRelations 按归属用户批量读取指定好友的扩展行，用于列表补全业务字段。
	ListRelations(ctx context.Context, ownerUserID int64, friendUserIDs []int64) ([]*Relation, error)
	// DeleteRelation 软删好友扩展行；返回删除前记录是否存在。
	DeleteRelation(ctx context.Context, ownerUserID, friendUserID int64, at time.Time) (bool, error)

	// UpsertBlacks 批量写入黑名单扩展行，已存在时覆盖并复活软删行。
	UpsertBlacks(ctx context.Context, blacks []*Black) error
	// DeleteBlack 软删黑名单扩展行；返回删除前记录是否存在。
	DeleteBlack(ctx context.Context, ownerUserID, blackUserID int64, at time.Time) (bool, error)
}
