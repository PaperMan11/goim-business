package ports

import (
	"context"
	"errors"
	"time"

	domain "goim-business/internal/domain/account"
)

// ErrIMUserAlreadyExists 表示 IM 侧账号已存在：开通视为成功，但注册不更新既有资料，需补一次同步。
var ErrIMUserAlreadyExists = errors.New("IM 账号已存在")

// ErrIMUserNotFound 表示 IM 侧没有该用户：注销占位可视为已完成。
var ErrIMUserNotFound = errors.New("IM 账号不存在")

// ErrNoSession 表示当前调用没有可用的登录会话，无法以用户身份访问 IM。
// 用户侧调用不得回退 admin token，缺会话时必须失败。
var ErrNoSession = errors.New("缺少登录会话，无法以用户身份访问 IM")

// ErrIMNotReady 表示 IM 适配器未装配用户 token 来源，用户侧调用不可用。
var ErrIMNotReady = errors.New("IM 用户身份调用未就绪")

// IMToken 是 IM 侧签发的用户 token 及到期时间。
type IMToken struct {
	Value    string
	ExpireAt time.Time
}

// IMEnabled 表示 IM 能力是否可用；未配置时调用方应跳过同步，且不视为失败。
type IMEnabled interface {
	Enabled() bool
}

// IMAccountClient 负责 IM 侧账号开通与资料同步。
type IMAccountClient interface {
	IMEnabled
	RegisterUser(ctx context.Context, userID, nickname, avatarURL string) error
	UpdateUserInfo(ctx context.Context, userID, nickname, avatarURL string) error
}

// IMTokenClient 负责向 IM 兑换用户 token。
type IMTokenClient interface {
	IMEnabled
	UserToken(ctx context.Context, userID string, platformID int) (*IMToken, error)
}

// IMKickClient 负责把业务侧的会话撤销同步到 IM。
type IMKickClient interface {
	IMEnabled
	// KickDevice 断开目标设备的连接并使其 IM token 失效。
	KickDevice(ctx context.Context, userID string, platform int8, deviceID string) error
}

// IMClient 是 IM 侧全部能力的聚合端口：账号开通、资料同步、用户 token 兑换、会话撤销、好友关系与群组管理。
// 各能力按子接口（IMAccountClient / IMTokenClient / IMKickClient / IMFriendClient / IMGroupClient）拆分，
// 调用方应只依赖自己需要的窄端口，需要完整 IM 适配器时才使用 IMClient。
// 实现必须幂等：设备不在线或 IM 未启用时不应报错。
type IMClient interface {
	IMAccountClient
	IMTokenClient
	IMKickClient
	IMFriendClient
	IMGroupClient
}

// IMProvisioner 是账号域消费的 IM 同步编排能力，实现位于 internal/job/im。
// 与 IMClient 的分工：IMClient 是单次远端调用，IMProvisioner 负责开通/资料/注销占位的编排与 outbox 落定。
type IMProvisioner interface {
	Provision(ctx context.Context, user *domain.User) error
	SyncProfile(ctx context.Context, user *domain.User) error
	// Purge 把 IM 侧资料置为注销占位；IM 侧没有投影时同样视为成功。
	Purge(ctx context.Context, user *domain.User) error
	// Settle 按任务 ID 落定本次同步结果，避免并发请求交叉落定。
	Settle(ctx context.Context, entryID int64, cause error)
}

// IMTokenCache 缓存按会话（sid）维度的 IM token。
// 同一用户在同一平台可能有多个会话，token 必须按会话隔离，不能跨会话复用；
// userID 参与键的构成，仅用于排查时按用户定位，隔离维度仍是 sessionID。
type IMTokenCache interface {
	Get(ctx context.Context, userID string, sessionID int64) (token string, expireAt time.Time, ok bool, err error)
	Set(ctx context.Context, userID string, sessionID int64, token string, expireAt time.Time, ttl time.Duration) error
	// Delete 清除指定会话的缓存；注销或撤销会话时按会话逐个删除，不使用 SCAN。
	Delete(ctx context.Context, userID string, sessionID int64) error
}
