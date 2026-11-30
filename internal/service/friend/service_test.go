package friend

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	domain "goim-business/internal/domain/friend"
	"goim-business/internal/pkg/errcode"
	"goim-business/internal/service/ports"
	"goim-business/internal/types"
)

// fakeFriendClient 是 ports.IMFriendClient 的手写实现。
type fakeFriendClient struct {
	enabled bool

	friends   *ports.Page[ports.FriendProfile]
	received  *ports.Page[ports.FriendApply]
	sent      *ports.Page[ports.FriendApply]
	blacks    *ports.Page[ports.FriendBlack]
	search    *ports.Page[ports.FriendUser]
	listErr   error
	searchErr error
	actionErr error

	lastFrom  string
	lastTo    string
	lastAgree bool
	lastPage  int32
	lastSize  int32
	lastQuery [2]string
}

func (f *fakeFriendClient) Enabled() bool { return f.enabled }

func (f *fakeFriendClient) ListFriends(_ context.Context, _ string, page, size int32) (*ports.Page[ports.FriendProfile], error) {
	f.lastPage, f.lastSize = page, size
	return f.friends, f.listErr
}

func (f *fakeFriendClient) ReceivedApplies(context.Context, string, int32, int32) (*ports.Page[ports.FriendApply], error) {
	return f.received, f.listErr
}

func (f *fakeFriendClient) SentApplies(context.Context, string, int32, int32) (*ports.Page[ports.FriendApply], error) {
	return f.sent, f.listErr
}

func (f *fakeFriendClient) AddFriend(_ context.Context, fromUserID, toUserID, _ string) error {
	f.lastFrom, f.lastTo = fromUserID, toUserID
	return f.actionErr
}

func (f *fakeFriendClient) RespondApply(_ context.Context, fromUserID, toUserID string, agree bool, _ string) error {
	f.lastFrom, f.lastTo, f.lastAgree = fromUserID, toUserID, agree
	return f.actionErr
}

func (f *fakeFriendClient) DeleteFriend(_ context.Context, ownerUserID, friendUserID string) error {
	f.lastFrom, f.lastTo = ownerUserID, friendUserID
	return f.actionErr
}

func (f *fakeFriendClient) ListBlacks(context.Context, string, int32, int32) (*ports.Page[ports.FriendBlack], error) {
	return f.blacks, f.listErr
}

func (f *fakeFriendClient) AddBlack(_ context.Context, ownerUserID, blackUserID string) error {
	f.lastFrom, f.lastTo = ownerUserID, blackUserID
	return f.actionErr
}

func (f *fakeFriendClient) RemoveBlack(_ context.Context, ownerUserID, blackUserID string) error {
	f.lastFrom, f.lastTo = ownerUserID, blackUserID
	return f.actionErr
}

func (f *fakeFriendClient) SearchUsers(_ context.Context, userID, nickname string, page, size int32) (*ports.Page[ports.FriendUser], error) {
	f.lastQuery = [2]string{userID, nickname}
	f.lastPage, f.lastSize = page, size
	return f.search, f.searchErr
}

// fakeExtensionRepo 是 domain.Repository 的手写实现，模拟业务扩展表的读写。
type fakeExtensionRepo struct {
	relations []*domain.Relation
	blacks    []*domain.Black

	listErr   error
	upsertErr error
	deleteErr error

	listCalls    int
	upsertedRels []*domain.Relation
	upsertedBlks []*domain.Black
	deletedRels  [][2]int64
	deletedBlks  [][2]int64
}

func (r *fakeExtensionRepo) UpsertRelations(_ context.Context, relations []*domain.Relation) error {
	if r.upsertErr != nil {
		return r.upsertErr
	}
	r.upsertedRels = append(r.upsertedRels, relations...)
	for _, relation := range relations {
		replaced := false
		for idx, existing := range r.relations {
			if existing.OwnerUserID == relation.OwnerUserID && existing.FriendUserID == relation.FriendUserID {
				r.relations[idx] = relation
				replaced = true
				break
			}
		}
		if !replaced {
			r.relations = append(r.relations, relation)
		}
	}
	return nil
}

func (r *fakeExtensionRepo) ListRelations(_ context.Context, ownerUserID int64, friendUserIDs []int64) ([]*domain.Relation, error) {
	r.listCalls++
	if r.listErr != nil {
		return nil, r.listErr
	}
	wanted := make(map[int64]bool, len(friendUserIDs))
	for _, id := range friendUserIDs {
		wanted[id] = true
	}
	matched := make([]*domain.Relation, 0, len(r.relations))
	for _, relation := range r.relations {
		if relation.OwnerUserID == ownerUserID && wanted[relation.FriendUserID] {
			matched = append(matched, relation)
		}
	}
	return matched, nil
}

func (r *fakeExtensionRepo) DeleteRelation(_ context.Context, ownerUserID, friendUserID int64, _ time.Time) (bool, error) {
	if r.deleteErr != nil {
		return false, r.deleteErr
	}
	r.deletedRels = append(r.deletedRels, [2]int64{ownerUserID, friendUserID})
	for idx, relation := range r.relations {
		if relation.OwnerUserID == ownerUserID && relation.FriendUserID == friendUserID {
			r.relations = append(r.relations[:idx], r.relations[idx+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (r *fakeExtensionRepo) UpsertBlacks(_ context.Context, blacks []*domain.Black) error {
	if r.upsertErr != nil {
		return r.upsertErr
	}
	r.upsertedBlks = append(r.upsertedBlks, blacks...)
	for _, black := range blacks {
		replaced := false
		for idx, existing := range r.blacks {
			if existing.OwnerUserID == black.OwnerUserID && existing.BlackUserID == black.BlackUserID {
				r.blacks[idx] = black
				replaced = true
				break
			}
		}
		if !replaced {
			r.blacks = append(r.blacks, black)
		}
	}
	return nil
}

func (r *fakeExtensionRepo) DeleteBlack(_ context.Context, ownerUserID, blackUserID int64, _ time.Time) (bool, error) {
	if r.deleteErr != nil {
		return false, r.deleteErr
	}
	r.deletedBlks = append(r.deletedBlks, [2]int64{ownerUserID, blackUserID})
	for idx, black := range r.blacks {
		if black.OwnerUserID == ownerUserID && black.BlackUserID == blackUserID {
			r.blacks = append(r.blacks[:idx], r.blacks[idx+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func newTestService(client *fakeFriendClient, repo *fakeExtensionRepo) *Service {
	if repo == nil {
		repo = &fakeExtensionRepo{}
	}
	return NewService(client, repo, zap.NewNop().Sugar())
}

func requireCode(t *testing.T, err error, code int) {
	t.Helper()
	var bizErr *errcode.Error
	require.ErrorAs(t, err, &bizErr)
	require.Equal(t, code, bizErr.Code)
}

func TestListFriendsMergesLocalRemark(t *testing.T) {
	created := time.Unix(1700000000, 0).UTC()
	repo := &fakeExtensionRepo{relations: []*domain.Relation{{
		OwnerUserID: 7, FriendUserID: 42, Remark: "老同学",
	}}}
	client := &fakeFriendClient{
		enabled: true,
		friends: &ports.Page[ports.FriendProfile]{
			Total: 1,
			Items: []ports.FriendProfile{{
				UserID: "42", Nickname: "Bob", AvatarURL: "https://im.example.com/b.png",
				Remark: "IM 备注", AddSource: 1, IsPinned: true, CreatedAt: created,
			}},
		},
	}

	view, err := newTestService(client, repo).ListFriends(context.Background(), 7, 0, 0)
	require.NoError(t, err)
	require.Equal(t, int32(1), view.Total)
	require.Len(t, view.Items, 1)
	require.Equal(t, "42", view.Items[0].UserID)
	require.Equal(t, "Bob", view.Items[0].Nickname)
	require.Equal(t, "https://im.example.com/b.png", view.Items[0].AvatarURL)
	require.Equal(t, "老同学", view.Items[0].Remark, "本地业务备注优先于 IM 备注")
	require.True(t, view.Items[0].IsPinned)
	require.Equal(t, created, view.Items[0].CreatedAt)
	require.Equal(t, 1, repo.listCalls, "按当前页好友 ID 批量补全扩展字段")
}

func TestListFriendsFallsBackToIMRemark(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{
		enabled: true,
		friends: &ports.Page[ports.FriendProfile]{
			Total: 1,
			Items: []ports.FriendProfile{{UserID: "42", Remark: "IM 备注"}},
		},
	}
	view, err := newTestService(client, repo).ListFriends(context.Background(), 7, 1, 20)
	require.NoError(t, err)
	require.Equal(t, "IM 备注", view.Items[0].Remark)
}

func TestListFriendsDegradesWhenExtensionReadFails(t *testing.T) {
	repo := &fakeExtensionRepo{listErr: errors.New("db down")}
	client := &fakeFriendClient{
		enabled: true,
		friends: &ports.Page[ports.FriendProfile]{
			Total: 1,
			Items: []ports.FriendProfile{{UserID: "42", Remark: "IM 备注"}},
		},
	}
	view, err := newTestService(client, repo).ListFriends(context.Background(), 7, 1, 20)
	require.NoError(t, err, "扩展字段是可选增强，读取失败不影响列表")
	require.Equal(t, "IM 备注", view.Items[0].Remark)
}

func TestListFriendsRejectsOversizePage(t *testing.T) {
	_, err := newTestService(&fakeFriendClient{enabled: true}, nil).
		ListFriends(context.Background(), 7, 1, maxPageSize+1)
	requireCode(t, err, errcode.CodeInvalidParam)
}

func TestListFriendsMapsDependencyError(t *testing.T) {
	client := &fakeFriendClient{enabled: true, listErr: ports.ErrFriendDisabled}
	_, err := newTestService(client, nil).ListFriends(context.Background(), 7, 1, 20)
	requireCode(t, err, errcode.CodeDependency)
}

func TestFriendOperationsRequireIM(t *testing.T) {
	svc := newTestService(&fakeFriendClient{enabled: false}, nil)
	_, err := svc.ListFriends(context.Background(), 7, 1, 20)
	requireCode(t, err, errcode.CodeDependency)
	requireCode(t, svc.Apply(context.Background(), 7, types.FriendApplyRequest{UserID: "42"}), errcode.CodeDependency)
}

func TestApplyRejectsSelfAndInvalidID(t *testing.T) {
	client := &fakeFriendClient{enabled: true}
	svc := newTestService(client, nil)
	requireCode(t, svc.Apply(context.Background(), 7, types.FriendApplyRequest{UserID: "7"}), errcode.CodeInvalidParam)
	requireCode(t, svc.Apply(context.Background(), 7, types.FriendApplyRequest{UserID: "abc"}), errcode.CodeInvalidParam)
	requireCode(t, svc.Apply(context.Background(), 7, types.FriendApplyRequest{UserID: "0"}), errcode.CodeInvalidParam)
	require.Empty(t, client.lastTo, "参数非法时不应调用 IM")
}

func TestApplyMapsConflictAndNotFound(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{ports.ErrFriendAlreadyFriends, errcode.CodeConflict},
		{ports.ErrFriendApplyHandled, errcode.CodeConflict},
		{ports.ErrFriendUserNotFound, errcode.CodeNotFound},
		{ports.ErrFriendBlockedByPeer, errcode.CodeForbidden},
		{ports.ErrFriendForbidden, errcode.CodeForbidden},
		{ports.ErrFriendInvalidParam, errcode.CodeInvalidParam},
		{nil, 0},
	}
	for _, tc := range cases {
		client := &fakeFriendClient{enabled: true, actionErr: tc.err}
		err := newTestService(client, nil).Apply(context.Background(), 7, types.FriendApplyRequest{UserID: "42", Message: "hi"})
		if tc.err == nil {
			require.NoError(t, err)
			require.Equal(t, "7", client.lastFrom)
			require.Equal(t, "42", client.lastTo)
			continue
		}
		requireCode(t, err, tc.code)
	}
}

func TestRespondApplyRecordsBothExtensionsWhenAgree(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{enabled: true}
	agree := true
	require.NoError(t, newTestService(client, repo).
		RespondApply(context.Background(), 7, types.FriendApplyResponseRequest{UserID: "42", Agree: &agree}))
	require.Equal(t, "42", client.lastFrom)
	require.Equal(t, "7", client.lastTo)
	require.True(t, client.lastAgree)

	owners := map[[2]int64]bool{}
	for _, relation := range repo.upsertedRels {
		owners[[2]int64{relation.OwnerUserID, relation.FriendUserID}] = true
	}
	require.True(t, owners[[2]int64{7, 42}], "同意方应留痕扩展行")
	require.True(t, owners[[2]int64{42, 7}], "申请方应留痕反向扩展行")
}

func TestRespondApplySkipsExtensionWhenRejected(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{enabled: true}
	agree := false
	require.NoError(t, newTestService(client, repo).
		RespondApply(context.Background(), 7, types.FriendApplyResponseRequest{UserID: "42", Agree: &agree}))
	require.Empty(t, repo.upsertedRels, "拒绝申请不应写扩展行")
}

func TestRespondApplyKeepsSucceedingWhenExtensionFails(t *testing.T) {
	repo := &fakeExtensionRepo{upsertErr: errors.New("db down")}
	client := &fakeFriendClient{enabled: true}
	agree := true
	require.NoError(t, newTestService(client, repo).
		RespondApply(context.Background(), 7, types.FriendApplyResponseRequest{UserID: "42", Agree: &agree}),
		"扩展写失败只记日志，不回滚 IM 结果")
}

func TestRespondApplyRequiresAgree(t *testing.T) {
	err := newTestService(&fakeFriendClient{enabled: true}, nil).
		RespondApply(context.Background(), 7, types.FriendApplyResponseRequest{UserID: "42"})
	requireCode(t, err, errcode.CodeInvalidParam)
}

func TestDeleteFriendMapsNotFound(t *testing.T) {
	client := &fakeFriendClient{enabled: true, actionErr: ports.ErrFriendNotFriend}
	err := newTestService(client, nil).DeleteFriend(context.Background(), 7, "42")
	requireCode(t, err, errcode.CodeNotFound)
}

func TestDeleteFriendClearsBothExtensions(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{enabled: true}
	require.NoError(t, newTestService(client, repo).DeleteFriend(context.Background(), 7, "42"))
	require.ElementsMatch(t, [][2]int64{{7, 42}, {42, 7}}, repo.deletedRels)
}

func TestSearchUsersRejectsInvalidKeyword(t *testing.T) {
	svc := newTestService(&fakeFriendClient{enabled: true}, nil)
	_, err := svc.SearchUsers(context.Background(), 7, "  ", 1, 20)
	requireCode(t, err, errcode.CodeInvalidParam)
	_, err = svc.SearchUsers(context.Background(), 7, "a.*", 1, 20)
	requireCode(t, err, errcode.CodeInvalidParam)
}

func TestSearchUsersByUserIDAndNickname(t *testing.T) {
	client := &fakeFriendClient{
		enabled: true,
		search: &ports.Page[ports.FriendUser]{
			Total: 2,
			Items: []ports.FriendUser{{UserID: "7", Nickname: "Self"}, {UserID: "42", Nickname: "Bob"}},
		},
	}
	view, err := newTestService(client, nil).SearchUsers(context.Background(), 7, "42", 1, 20)
	require.NoError(t, err)
	require.Equal(t, [2]string{"42", ""}, client.lastQuery)
	require.Equal(t, int32(2), view.Total)
	require.Len(t, view.Items, 1, "搜索结果应过滤当前用户")
	require.Equal(t, "42", view.Items[0].UserID)

	_, err = newTestService(client, nil).SearchUsers(context.Background(), 7, "Bob", 1, 20)
	require.NoError(t, err)
	require.Equal(t, [2]string{"", "Bob"}, client.lastQuery)
}

func TestSearchUsersExactSelfReturnsEmpty(t *testing.T) {
	client := &fakeFriendClient{enabled: true}
	view, err := newTestService(client, nil).SearchUsers(context.Background(), 7, "7", 1, 20)
	require.NoError(t, err)
	require.Empty(t, view.Items)
	require.Zero(t, client.lastQuery[0], "搜索自己时不应调用 IM")
}

func TestRemoveBlackTreatsMissingAsSuccess(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{enabled: true, actionErr: ports.ErrFriendBlackNotFound}
	require.NoError(t, newTestService(client, repo).RemoveBlack(context.Background(), 7, "42"))
	require.Equal(t, [][2]int64{{7, 42}}, repo.deletedBlks, "IM 已无记录时仍需清理本地扩展行")

	client.actionErr = ports.ErrFriendForbidden
	err := newTestService(client, repo).RemoveBlack(context.Background(), 7, "42")
	requireCode(t, err, errcode.CodeForbidden)
	require.Len(t, repo.deletedBlks, 1, "IM 失败时不应改本地扩展行")
}

func TestAddBlackMapsBlackByPeer(t *testing.T) {
	client := &fakeFriendClient{enabled: true, actionErr: ports.ErrFriendBlackByPeer}
	err := newTestService(client, nil).AddBlack(context.Background(), 7, types.AddBlackRequest{UserID: "42"})
	requireCode(t, err, errcode.CodeForbidden)
}

func TestAddBlackRecordsExtension(t *testing.T) {
	repo := &fakeExtensionRepo{}
	client := &fakeFriendClient{enabled: true}
	require.NoError(t, newTestService(client, repo).AddBlack(context.Background(), 7, types.AddBlackRequest{UserID: "42"}))
	require.Len(t, repo.upsertedBlks, 1)
	require.Equal(t, int64(7), repo.upsertedBlks[0].OwnerUserID)
	require.Equal(t, int64(42), repo.upsertedBlks[0].BlackUserID)
}

func TestListBlacksMapsItems(t *testing.T) {
	created := time.Unix(1700000100, 0).UTC()
	client := &fakeFriendClient{
		enabled: true,
		blacks: &ports.Page[ports.FriendBlack]{
			Total: 1,
			Items: []ports.FriendBlack{{
				UserID: "42", Nickname: "Bob", AvatarURL: "https://im.example.com/b.png",
				AddSource: 2, CreatedAt: created,
			}},
		},
	}
	view, err := newTestService(client, nil).ListBlacks(context.Background(), 7, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int32(1), view.Total)
	require.Len(t, view.Items, 1)
	require.Equal(t, "42", view.Items[0].UserID)
	require.Equal(t, "Bob", view.Items[0].Nickname)
	require.Equal(t, int32(2), view.Items[0].AddSource)
	require.Equal(t, created, view.Items[0].CreatedAt)
}

func TestAppliesMapItems(t *testing.T) {
	handled := time.Unix(1700000100, 0).UTC()
	client := &fakeFriendClient{
		enabled: true,
		received: &ports.Page[ports.FriendApply]{
			Total: 1,
			Items: []ports.FriendApply{{
				FromUserID: "42", ToUserID: "7", HandleResult: 1,
				CreatedAt: time.Unix(1700000000, 0).UTC(), HandledAt: handled,
			}},
		},
		sent: &ports.Page[ports.FriendApply]{
			Total: 1,
			Items: []ports.FriendApply{{
				FromUserID: "7", ToUserID: "42", HandleResult: 0,
				CreatedAt: time.Unix(1700000000, 0).UTC(),
			}},
		},
	}
	svc := newTestService(client, nil)

	applies, err := svc.ReceivedApplies(context.Background(), 7, 1, 20)
	require.NoError(t, err)
	require.Len(t, applies.Items, 1)
	require.NotNil(t, applies.Items[0].HandledAt)
	require.Equal(t, int8(1), applies.Items[0].HandleResult)

	sent, err := svc.SentApplies(context.Background(), 7, 1, 20)
	require.NoError(t, err)
	require.Len(t, sent.Items, 1)
	require.Nil(t, sent.Items[0].HandledAt, "未处理的申请不应返回 handleAt")
}
