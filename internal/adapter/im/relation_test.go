package im

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"goim-business/internal/client/goim"
	"goim-business/internal/service/ports"
)

func TestMapRelationErr(t *testing.T) {
	cases := []struct {
		err  error
		want error
	}{
		{goim.ErrDisabled, ports.ErrFriendDisabled},
		{&goim.APIError{Code: 1001}, ports.ErrFriendInvalidParam},
		{&goim.APIError{Code: 1002}, ports.ErrFriendForbidden},
		{&goim.APIError{Code: 1101}, ports.ErrFriendUserNotFound},
		{&goim.APIError{Code: 1301}, ports.ErrFriendSelf},
		{&goim.APIError{Code: 1302}, ports.ErrFriendBlockedByPeer},
		{&goim.APIError{Code: 1303}, ports.ErrFriendNotFriend},
		{&goim.APIError{Code: 1304}, ports.ErrFriendAlreadyFriends},
		{&goim.APIError{Code: 1305}, ports.ErrFriendApplyHandled},
		{&goim.APIError{Code: 1306}, ports.ErrFriendBlackByPeer},
		{&goim.APIError{Code: 1307}, ports.ErrFriendBlackNotFound},
	}
	for _, tc := range cases {
		require.ErrorIs(t, mapRelationErr(tc.err), tc.want)
	}
	require.NoError(t, mapRelationErr(nil))

	// 未识别的业务码与网络错误原样返回，由服务层按依赖故障处理。
	unknown := &goim.APIError{Code: 500}
	require.True(t, errors.Is(mapRelationErr(unknown), unknown))
}
