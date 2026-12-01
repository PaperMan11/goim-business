package group

import (
	"context"
	"time"
)

// Repository 是群组业务扩展的仓储端口。
// 只承载 business 独有元数据，不做群组事实镜像；群组与成员查询以 goim 为准。
type Repository interface {
	// Upsert 写入一条扩展行；已存在时覆盖并复活软删行。
	Upsert(ctx context.Context, ext *Extension) error
	// GetByGroupID 按群组 ID 读取扩展行；未命中返回 nil, nil。
	GetByGroupID(ctx context.Context, groupID string) (*Extension, error)
	// ListByGroupIDs 按群组 ID 批量读取扩展行。
	ListByGroupIDs(ctx context.Context, groupIDs []string) ([]*Extension, error)
	// SoftDelete 软删扩展行；不存在时返回 false。
	SoftDelete(ctx context.Context, groupID string, at time.Time) (bool, error)
}
