// Package group 定义群组业务扩展实体与仓储端口。
// 群组事实源在 goim，本域只承载业务侧独有的群分类、组织映射、入群审批与群文件索引。
package group

import (
	"errors"
	"time"
)

// 领域错误。
var (
	// ErrGroupFileNotFound 表示群文件不存在或已删除。
	ErrGroupFileNotFound = errors.New("群文件不存在")
)

// GroupFile 是群文件索引领域对象；对象本体在 file_objects + S3，本表只存群级组织元数据。
type GroupFile struct {
	ID         int64
	GroupID    string
	FileID     int64
	UploaderID int64
	FileName   string
	Size       int64
	MIME       string
	Status     int8
	// DeletedBy 是删除操作人 userID；nil 表示群解散等系统行为。
	DeletedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IsDeleted 表示群文件已被软删。
func (f *GroupFile) IsDeleted() bool { return f.Status == 2 }
