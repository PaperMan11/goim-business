package group

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	domain "goim-business/internal/domain/group"
	"goim-business/internal/model"
	"goim-business/internal/repository"
)

// Create 插入一条群文件索引；file_id 有数据库 uk_file 保证唯一，重复写入会被拒绝。
func (r *Repo) Create(ctx context.Context, f *domain.GroupFile) error {
	record := model.GroupFile{
		GroupID:    f.GroupID,
		FileID:     f.FileID,
		UploaderID: f.UploaderID,
		FileName:   f.FileName,
		Size:       f.Size,
		MIME:       f.MIME,
		Status:     f.Status,
		CreatedAt:  f.CreatedAt,
		UpdatedAt:  f.UpdatedAt,
	}
	return r.dbFrom(ctx).Create(&record).Error
}

// GetByID 按群文件 ID 读取；未命中或已软删返回 ErrGroupFileNotFound。
func (r *Repo) GetByID(ctx context.Context, id int64) (*domain.GroupFile, error) {
	var record model.GroupFile
	err := r.dbFrom(ctx).
		Where("id = ?", id).
		First(&record).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.ErrGroupFileNotFound
		}
		return nil, err
	}
	if record.Status != 1 {
		return nil, domain.ErrGroupFileNotFound
	}
	return toDomainFile(&record), nil
}

// GetByFileID 按 file_objects.id 读取；用于 CompleteUpload 幂等判断。
func (r *Repo) GetByFileID(ctx context.Context, fileID int64) (*domain.GroupFile, error) {
	var record model.GroupFile
	err := r.dbFrom(ctx).
		Where("file_id = ?", fileID).
		First(&record).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return toDomainFile(&record), nil
}

// ListByGroup 按群 ID 分页列出群文件；keyword 在 file_name 上做 LIKE（%keyword%）。
// 同时过滤两类已删除：群索引自身软删（status=2 / deleted_at 非空），
// 以及 file_objects 已被删除的幽灵记录（上传者可通过通用文件删除接口绕过群索引）。
// total 是符合条件的总数，便于前端分页。
func (r *Repo) ListByGroup(ctx context.Context, groupID, keyword string, page, pageSize int32) (int64, []*domain.GroupFile, error) {
	q := r.dbFrom(ctx).
		Model(&model.GroupFile{}).
		Joins("JOIN file_objects ON file_objects.id = group_files.file_id").
		Where("group_files.group_id = ? AND group_files.status = 1 AND group_files.deleted_at IS NULL AND file_objects.status = ?",
			groupID, model.FileStatusReady)
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		q = q.Where("group_files.file_name LIKE ?", "%"+keyword+"%")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}

	var records []model.GroupFile
	offset := (page - 1) * pageSize
	// 显式限定列与排序列：file_objects 与 group_files 存在同名列，不能依赖 SELECT *。
	if err := q.Select("group_files.*").
		Order("group_files.created_at DESC").
		Limit(int(pageSize)).Offset(int(offset)).
		Find(&records).Error; err != nil {
		return 0, nil, err
	}

	items := make([]*domain.GroupFile, 0, len(records))
	for idx := range records {
		items = append(items, toDomainFile(&records[idx]))
	}
	return total, items, nil
}

// UpdateFileName 更新群内展示名；不存在返回 0, nil。
func (r *Repo) UpdateFileName(ctx context.Context, id int64, fileName string, at time.Time) (int64, error) {
	result := r.dbFrom(ctx).
		Model(&model.GroupFile{}).
		Where("id = ? AND status = 1", id).
		Updates(map[string]any{"file_name": fileName, "updated_at": at})
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// SoftDeleteFile 软删一条群文件索引并记录操作人；不存在或已删返回 0, nil。
func (r *Repo) SoftDeleteFile(ctx context.Context, fileID int64, deletedBy int64, at time.Time) (int64, error) {
	updates := map[string]any{"status": int8(2), "deleted_at": at, "updated_at": at}
	if deletedBy > 0 {
		updates["deleted_by"] = deletedBy
	}
	result := r.dbFrom(ctx).
		Model(&model.GroupFile{}).
		Where("file_id = ? AND status = 1", fileID).
		Updates(updates)
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// SoftDeleteByGroup 按群 ID 软删全部群文件；群解散清理时调用。
func (r *Repo) SoftDeleteByGroup(ctx context.Context, groupID string, at time.Time) (int64, error) {
	result := r.dbFrom(ctx).
		Model(&model.GroupFile{}).
		Where("group_id = ? AND status = 1", groupID).
		Updates(map[string]any{"status": int8(2), "deleted_at": at, "updated_at": at})
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// ListSoftDeletedByGroup 返回群内所有已软删的群文件（群解散清理时，用于同步置 file_objects 状态）。
func (r *Repo) ListSoftDeletedByGroup(ctx context.Context, groupID string) ([]*domain.GroupFile, error) {
	var records []model.GroupFile
	err := r.dbFrom(ctx).
		Where("group_id = ? AND status = 2", groupID).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	items := make([]*domain.GroupFile, 0, len(records))
	for idx := range records {
		items = append(items, toDomainFile(&records[idx]))
	}
	return items, nil
}

func toDomainFile(record *model.GroupFile) *domain.GroupFile {
	return &domain.GroupFile{
		ID:         record.ID,
		GroupID:    record.GroupID,
		FileID:     record.FileID,
		UploaderID: record.UploaderID,
		FileName:   record.FileName,
		Size:       record.Size,
		MIME:       record.MIME,
		Status:     record.Status,
		DeletedBy:  record.DeletedBy,
		CreatedAt:  record.CreatedAt,
		UpdatedAt:  record.UpdatedAt,
	}
}

// 类型断言验证 Repo 同时实现 Repository 和 FileRepository。
var (
	_ domain.Repository     = (*Repo)(nil)
	_ domain.FileRepository = (*Repo)(nil)
)

// 确保 repository 包被引用，避免 import 未使用。
var _ = repository.DBFromContext
