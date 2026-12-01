// Package group 封装群组业务扩展表的 MySQL 数据访问。
// 本仓储只做本地扩展字段的读写，不调用远端、不做列表组装；群组事实与分页以 goim 为准。
package group

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domain "goim-business/internal/domain/group"
	"goim-business/internal/model"
	"goim-business/internal/repository"
)

// Repo 是群组业务扩展的仓储实现。
type Repo struct {
	db *gorm.DB
}

// New 构造群组业务扩展仓储。
func New(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) dbFrom(ctx context.Context) *gorm.DB {
	return repository.DBFromContext(ctx, r.db)
}

// Upsert 写入一条扩展行；已存在时覆盖并复活软删行，保证重复调用幂等。
func (r *Repo) Upsert(ctx context.Context, ext *domain.Extension) error {
	record := model.GroupExtension{
		GroupID:          ext.GroupID,
		OwnerUserID:      ext.OwnerUserID,
		BusinessCategory: ext.BusinessCategory,
		DeptID:           ext.DeptID,
		BusinessNote:     ext.BusinessNote,
		JoinApproval:     ext.JoinApproval,
		CreatedAt:        ext.CreatedAt,
		UpdatedAt:        ext.UpdatedAt,
	}
	return r.dbFrom(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "group_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"owner_user_id", "business_category", "dept_id", "business_note",
			"join_approval", "created_at", "updated_at", "deleted_at",
		}),
	}).Create(&record).Error
}

// GetByGroupID 按群组 ID 读取扩展行；未命中返回 nil, nil。
func (r *Repo) GetByGroupID(ctx context.Context, groupID string) (*domain.Extension, error) {
	var record model.GroupExtension
	if err := r.dbFrom(ctx).Where("group_id = ?", groupID).First(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return toDomain(&record), nil
}

// ListByGroupIDs 按群组 ID 批量读取扩展行；空入参返回空集。
func (r *Repo) ListByGroupIDs(ctx context.Context, groupIDs []string) ([]*domain.Extension, error) {
	if len(groupIDs) == 0 {
		return []*domain.Extension{}, nil
	}
	var records []model.GroupExtension
	if err := r.dbFrom(ctx).Where("group_id IN ?", groupIDs).Find(&records).Error; err != nil {
		return nil, err
	}
	exts := make([]*domain.Extension, 0, len(records))
	for idx := range records {
		exts = append(exts, toDomain(&records[idx]))
	}
	return exts, nil
}

// SoftDelete 软删扩展行；不存在或已删除时返回 false。
func (r *Repo) SoftDelete(ctx context.Context, groupID string, at time.Time) (bool, error) {
	result := r.dbFrom(ctx).
		Model(&model.GroupExtension{}).
		Where("group_id = ?", groupID).
		Updates(map[string]any{"deleted_at": at, "updated_at": at})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func toDomain(record *model.GroupExtension) *domain.Extension {
	return &domain.Extension{
		GroupID:          record.GroupID,
		OwnerUserID:      record.OwnerUserID,
		BusinessCategory: record.BusinessCategory,
		DeptID:           record.DeptID,
		BusinessNote:     record.BusinessNote,
		JoinApproval:     record.JoinApproval,
		CreatedAt:        record.CreatedAt,
		UpdatedAt:        record.UpdatedAt,
	}
}
