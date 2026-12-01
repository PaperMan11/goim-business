// Package group 定义群组业务扩展实体与仓储端口。
// 群组事实源在 goim，本域只承载业务侧独有的群分类、组织映射与入群审批设置。
package group

import "time"

// Extension 是群组的业务扩展元数据；群组列表/详情以 goim 为准，本表只补业务字段。
type Extension struct {
	GroupID          string
	OwnerUserID      int64
	BusinessCategory int8
	DeptID           *int64
	BusinessNote     string
	JoinApproval     bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
