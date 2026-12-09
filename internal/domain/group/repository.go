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

// FileRepository 是群文件索引的仓储端口。
type FileRepository interface {
	// Create 插入一条群文件索引；file_id 必须唯一（数据库 uk_file 保证）。
	Create(ctx context.Context, f *GroupFile) error
	// GetByID 按群文件 ID 读取；未命中或已删除返回 ErrGroupFileNotFound。
	GetByID(ctx context.Context, id int64) (*GroupFile, error)
	// GetByFileID 按 file_objects.id 读取；用于 CompleteUpload 后的 upsert 幂等判断。
	GetByFileID(ctx context.Context, fileID int64) (*GroupFile, error)
	// ListByGroup 按群 ID 分页列出群文件；keyword 在 file_name 上做 LIKE。
	// 必须过滤已软删的群索引与已删除的 file_objects（status=2），避免列表出现幽灵文件。
	// total 是符合条件的总数（忽略 limit/offset），便于前端分页。
	ListByGroup(ctx context.Context, groupID, keyword string, page, pageSize int32) (total int64, items []*GroupFile, err error)
	// UpdateFileName 更新群内展示名；返回受影响行数。
	UpdateFileName(ctx context.Context, id int64, fileName string, at time.Time) (int64, error)
	// SoftDeleteFile 软删一条群文件索引并记录操作人；不存在或已删返回 0, nil。
	SoftDeleteFile(ctx context.Context, fileID int64, deletedBy int64, at time.Time) (int64, error)
	// SoftDeleteByGroup 按群 ID 软删全部群文件；群解散清理时调用，deleted_by 记 NULL。
	SoftDeleteByGroup(ctx context.Context, groupID string, at time.Time) (int64, error)
}
