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
