package model

import (
	"time"

	"gorm.io/gorm"
)

// FriendRelation 是好友业务扩展记录（备注等），不是 goim 好友关系的镜像。
// 列表读取以 goim 为准，本表按 (owner_user_id, friend_user_id) 批量取扩展字段。
type FriendRelation struct {
	ID           int64  `gorm:"column:id;primaryKey;autoIncrement"`
	OwnerUserID  int64  `gorm:"column:owner_user_id"`
	FriendUserID int64  `gorm:"column:friend_user_id"`
	Remark       string `gorm:"column:remark;size:64"`
	Source       int32  `gorm:"column:source"`
	// CreatedAt 是扩展行创建时间（业务视角的关系建立时间）。
	CreatedAt time.Time      `gorm:"column:created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (FriendRelation) TableName() string { return "friend_relations" }

// FriendBlack 是黑名单业务扩展记录；只留痕业务侧受理的拉黑动作，不参与列表组装。
type FriendBlack struct {
	ID          int64 `gorm:"column:id;primaryKey;autoIncrement"`
	OwnerUserID int64 `gorm:"column:owner_user_id"`
	BlackUserID int64 `gorm:"column:black_user_id"`
	Source      int32 `gorm:"column:source"`
	// CreatedAt 是扩展行创建时间（业务受理时间）。
	CreatedAt time.Time      `gorm:"column:created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (FriendBlack) TableName() string { return "friend_blacks" }
