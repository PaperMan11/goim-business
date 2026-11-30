// Package friend 封装好友与黑名单业务扩展表的 MySQL 数据访问。
// 本仓储只做本地扩展字段的读写，不调用远端、不做列表组装；关系事实与分页以 goim 为准。
package friend

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domain "goim-business/internal/domain/friend"
	"goim-business/internal/model"
	"goim-business/internal/repository"
)

// Repo 是好友与黑名单业务扩展的仓储实现。
type Repo struct {
	db *gorm.DB
}

// New 构造业务扩展仓储。
func New(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) dbFrom(ctx context.Context) *gorm.DB {
	return repository.DBFromContext(ctx, r.db)
}

// UpsertRelations 批量写入好友扩展行；已存在时覆盖并复活软删行，保证重复受理幂等。
func (r *Repo) UpsertRelations(ctx context.Context, relations []*domain.Relation) error {
	if len(relations) == 0 {
		return nil
	}
	records := make([]model.FriendRelation, 0, len(relations))
	for _, relation := range relations {
		records = append(records, model.FriendRelation{
			OwnerUserID:  relation.OwnerUserID,
			FriendUserID: relation.FriendUserID,
			Remark:       relation.Remark,
			Source:       relation.Source,
			CreatedAt:    relation.CreatedAt,
			UpdatedAt:    relation.UpdatedAt,
		})
	}
	return r.dbFrom(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "owner_user_id"}, {Name: "friend_user_id"}},
		// 按行取 VALUES：批量 upsert 不能用固定赋值，否则整批会被首行覆盖。
		DoUpdates: clause.AssignmentColumns([]string{
			"remark", "source", "created_at", "updated_at", "deleted_at",
		}),
	}).Create(&records).Error
}

// ListRelations 按归属用户批量读取指定好友的扩展行；friendUserIDs 为空时直接返回空集。
func (r *Repo) ListRelations(ctx context.Context, ownerUserID int64, friendUserIDs []int64) ([]*domain.Relation, error) {
	if len(friendUserIDs) == 0 {
		return []*domain.Relation{}, nil
	}
	var records []model.FriendRelation
	if err := r.dbFrom(ctx).
		Where("owner_user_id = ? AND friend_user_id IN ?", ownerUserID, friendUserIDs).
		Find(&records).Error; err != nil {
		return nil, err
	}
	relations := make([]*domain.Relation, 0, len(records))
	for _, record := range records {
		relations = append(relations, &domain.Relation{
			OwnerUserID:  record.OwnerUserID,
			FriendUserID: record.FriendUserID,
			Remark:       record.Remark,
			Source:       record.Source,
			CreatedAt:    record.CreatedAt,
			UpdatedAt:    record.UpdatedAt,
		})
	}
	return relations, nil
}

// DeleteRelation 软删好友扩展行；不存在或已删除时返回 false。
func (r *Repo) DeleteRelation(ctx context.Context, ownerUserID, friendUserID int64, at time.Time) (bool, error) {
	result := r.dbFrom(ctx).
		Model(&model.FriendRelation{}).
		Where("owner_user_id = ? AND friend_user_id = ?", ownerUserID, friendUserID).
		Updates(map[string]any{"deleted_at": at, "updated_at": at})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// UpsertBlacks 批量写入黑名单扩展行；已存在时覆盖并复活软删行。
func (r *Repo) UpsertBlacks(ctx context.Context, blacks []*domain.Black) error {
	if len(blacks) == 0 {
		return nil
	}
	records := make([]model.FriendBlack, 0, len(blacks))
	for _, black := range blacks {
		records = append(records, model.FriendBlack{
			OwnerUserID: black.OwnerUserID,
			BlackUserID: black.BlackUserID,
			Source:      black.Source,
			CreatedAt:   black.CreatedAt,
			UpdatedAt:   black.UpdatedAt,
		})
	}
	return r.dbFrom(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "owner_user_id"}, {Name: "black_user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"source", "created_at", "updated_at", "deleted_at",
		}),
	}).Create(&records).Error
}

// DeleteBlack 软删黑名单扩展行；不存在或已删除时返回 false。
func (r *Repo) DeleteBlack(ctx context.Context, ownerUserID, blackUserID int64, at time.Time) (bool, error) {
	result := r.dbFrom(ctx).
		Model(&model.FriendBlack{}).
		Where("owner_user_id = ? AND black_user_id = ?", ownerUserID, blackUserID).
		Updates(map[string]any{"deleted_at": at, "updated_at": at})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}
