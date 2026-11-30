package ports

// Page 是端口层通用的分页结果：Total 为满足条件的总条数，Items 为当前页数据。
// 各端口按需实例化（如 Page[FriendProfile]），避免为每个域重复定义分页结构。
type Page[T any] struct {
	Total int32
	Items []T
}
