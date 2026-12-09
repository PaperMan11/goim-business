package model

import (
	"time"

	"gorm.io/gorm"
)

// GroupExtension 是群组业务扩展表模型。
type GroupExtension struct {
	GroupID          string         `gorm:"column:group_id;primaryKey"`
	OwnerUserID      int64          `gorm:"column:owner_user_id"`
	BusinessCategory int8           `gorm:"column:business_category"`
	DeptID           *int64         `gorm:"column:dept_id"`
	BusinessNote     string         `gorm:"column:business_note;size:256"`
	JoinApproval     bool           `gorm:"column:join_approval"`
	CreatedAt        time.Time      `gorm:"column:created_at"`
	UpdatedAt        time.Time      `gorm:"column:updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (GroupExtension) TableName() string { return "group_extensions" }

// GroupFile 是群文件索引表模型；对象本体在 file_objects + S3。
type GroupFile struct {
	ID         int64          `gorm:"column:id;primaryKey;autoIncrement"`
	GroupID    string         `gorm:"column:group_id;size:64;not null"`
	FileID     int64          `gorm:"column:file_id;not null;uniqueIndex:uk_file"`
	UploaderID int64          `gorm:"column:uploader_id;not null"`
	FileName   string         `gorm:"column:file_name;size:255;not null"`
	Size       int64          `gorm:"column:size;not null;default:0"`
	MIME       string         `gorm:"column:mime;size:128;not null;default:''"`
	Status     int8           `gorm:"column:status;not null;default:1"`
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at"`
	DeletedBy  *int64         `gorm:"column:deleted_by"`
	CreatedAt  time.Time      `gorm:"column:created_at;not null"`
	UpdatedAt  time.Time      `gorm:"column:updated_at;not null"`
}

func (GroupFile) TableName() string { return "group_files" }
