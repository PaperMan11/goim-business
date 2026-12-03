package im

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRoleLevelMapping 锁定业务角色值与 goim 角色常量的映射：
// goim 用 60 管理员、100 群主、20 普通成员，直接下发业务值 1/0 会被当成普通成员。
func TestRoleLevelMapping(t *testing.T) {
	require.Equal(t, int32(60), toGoimRoleLevel(1))
	require.Equal(t, int32(100), toGoimRoleLevel(2))
	require.Equal(t, int32(20), toGoimRoleLevel(0))
	require.Equal(t, int32(20), toGoimRoleLevel(99))

	require.Equal(t, int32(1), toBizRoleLevel(60))
	require.Equal(t, int32(2), toBizRoleLevel(100))
	require.Equal(t, int32(0), toBizRoleLevel(20))
	require.Equal(t, int32(0), toBizRoleLevel(0))
}
