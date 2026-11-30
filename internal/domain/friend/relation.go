// Package friend 定义好友与黑名单的 business 扩展模型。
// 关系事实源在 goim，本域只承载备注、来源留痕等业务独有字段。
package friend

import "time"

// Relation 是好友的业务扩展；列表读取以 goim 为准，本模型只提供扩展字段。
type Relation struct {
	OwnerUserID  int64
	FriendUserID int64
	// Remark 是业务好友备注，当前接口未开放设置入口。
	Remark string
	// Source 是关系建立来源留痕，读取不依赖。
	Source int32
	// CreatedAt 是扩展行创建时间（业务视角的关系建立时间）。
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Black 是黑名单的业务扩展，只留痕业务侧受理的拉黑动作。
type Black struct {
	OwnerUserID int64
	BlackUserID int64
	Source      int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
