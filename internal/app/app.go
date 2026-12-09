// Package app 提供进程级应用容器：作为组合根统一装配配置、连接、仓储与业务服务，
// 并负责资源释放，供 handler 层注入使用。
package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"

	accountadapter "goim-business/internal/adapter/account"
	imadapter "goim-business/internal/adapter/im"
	"goim-business/internal/cache"
	"goim-business/internal/client/goim"
	"goim-business/internal/config"
	imjob "goim-business/internal/job/im"
	"goim-business/internal/pkg/lock"
	redislock "goim-business/internal/pkg/lock/redis"
	"goim-business/internal/pkg/ratelimit"
	"goim-business/internal/pkg/storage/s3"
	"goim-business/internal/pkg/timex"
	"goim-business/internal/pkg/token"
	"goim-business/internal/repository"
	accountrepo "goim-business/internal/repository/account"
	clientconfigrepo "goim-business/internal/repository/clientconfig"
	filerepo "goim-business/internal/repository/file"
	friendrepo "goim-business/internal/repository/friend"
	grouprepo "goim-business/internal/repository/group"
	outboxrepo "goim-business/internal/repository/outbox"
	"goim-business/internal/service/account"
	clientconfigsvc "goim-business/internal/service/clientconfig"
	filesvc "goim-business/internal/service/file"
	friendsvc "goim-business/internal/service/friend"
	groupsvc "goim-business/internal/service/group"
)

// App 是进程级应用容器：持有配置、基础设施连接与业务服务。
type App struct {
	Config *config.Config
	Logger *zap.Logger

	DB    *gorm.DB
	SQLDB *sql.DB
	Redis *redis.Client

	// KeyPrefix 是 Redis 键前缀（含环境隔离）。
	KeyPrefix string

	// 仓储层。
	Tx          *repository.TxManager
	Users       *accountrepo.UserRepo
	Credentials *accountrepo.CredentialRepo
	Sessions    *accountrepo.SessionRepo
	Devices     *accountrepo.DeviceRepo
	Outbox      *outboxrepo.Repo

	// ClientConfigs 是客户端配置仓储。
	ClientConfigs *clientconfigrepo.Repo

	// Files 是文件对象元数据仓储。
	Files *filerepo.Repo

	// FriendRelations 是好友与黑名单业务扩展仓储。
	FriendRelations *friendrepo.Repo

	// GroupExtensions 是群组业务扩展仓储。
	GroupExtensions *grouprepo.Repo

	// GroupFiles 是群文件索引仓储；与 GroupExtensions 共享同一个 Repo 实例。
	GroupFiles *grouprepo.Repo

	// 基础设施。
	SessionCache *cache.SessionCache
	IMTokenCache *cache.IMTokenCache
	TokenIssuer  *token.Issuer
	RateLimiter  *ratelimit.Limiter
	IM           *goim.Client
	Storage      s3.S3Client

	// 业务服务。
	AccountService      *account.Service
	ClientConfigService *clientconfigsvc.Service
	FileService         *filesvc.Service
	FriendService       *friendsvc.Service
	GroupService        *groupsvc.Service
}

// NewApp 装配数据库、Redis、仓储、缓存与业务服务。
func NewApp(ctx context.Context, cfg *config.Config, log *zap.Logger) (*App, error) {
	db, sqlDB, err := repository.NewDB(ctx, cfg.MySQL, log)
	if err != nil {
		return nil, fmt.Errorf("连接 MySQL 失败: %w", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		_ = sqlDB.Close()
		return nil, fmt.Errorf("连接 Redis 失败: %w", err)
	}

	keyPrefix := fmt.Sprintf("%s:%s", cfg.Redis.KeyPrefix, cfg.Env)

	a := &App{
		Config:        cfg,
		Logger:        log,
		DB:            db,
		SQLDB:         sqlDB,
		Redis:         rdb,
		KeyPrefix:     keyPrefix,
		Tx:            repository.NewTxManager(db),
		Users:         accountrepo.NewUserRepo(db),
		Credentials:   accountrepo.NewCredentialRepo(db),
		Sessions:      accountrepo.NewSessionRepo(db),
		Devices:       accountrepo.NewDeviceRepo(db),
		Outbox:        outboxrepo.New(db),
		ClientConfigs: clientconfigrepo.New(db),
		Files:         filerepo.New(db),
		// 好友与黑名单业务扩展：事实源在 goim，本仓储只存备注与来源留痕。
		FriendRelations: friendrepo.New(db),
		// 群组业务扩展：事实源在 goim，本仓储只存业务分类与组织映射；
		// 群文件索引也复用同一个 Repo 实例。
		GroupExtensions: grouprepo.New(db),
		GroupFiles:      grouprepo.New(db),
		SessionCache:    cache.NewSessionCache(rdb, keyPrefix),
		IMTokenCache:    cache.NewIMTokenCache(rdb, keyPrefix),
		TokenIssuer: token.NewIssuer(
			cfg.Auth.JWTSecret,
			cfg.Auth.Issuer,
			cfg.Auth.Audience,
			cfg.Auth.AccessTTL,
		),
		RateLimiter: ratelimit.New(rdb, keyPrefix),
		IM: goim.New(goim.Config{
			BaseURL:           cfg.IM.BaseURL,
			AdminUserID:       cfg.IM.AdminUserID,
			AdminSecret:       cfg.IM.AdminSecret,
			Timeout:           cfg.IM.Timeout,
			TokenRefreshAhead: cfg.IM.TokenRefreshAhead,
		}),
	}
	if !a.IM.Enabled() {
		log.Warn("IM 未配置，注册跳过开通")
	}

	// api_base_url 未显式配置时，按 im-api 的统一前缀从 base_url 推导。
	imAPIBaseURL := strings.TrimSpace(cfg.IM.APIBaseURL)
	if imAPIBaseURL == "" && cfg.IM.BaseURL != "" {
		imAPIBaseURL = strings.TrimRight(cfg.IM.BaseURL, "/") + "/api/v1"
	}

	// 头像 key 转公开 URL：只认 public/ 命名空间，附件等私有 key 不会生成匿名地址。
	avatarURL := func(objectKey string) string {
		return cfg.Storage.PublicObjectURL(objectKey)
	}

	// 按用户串行化 IM 开通/资料同步/注销占位，避免 outbox 与同步调用交错。
	imLocker := redislock.NewRedisLocker(
		rdb,
		lock.WithDefaultTTL(15*time.Second),
		lock.WithRetryStrategy(lock.ExponentialBackoff(50*time.Millisecond, 500*time.Millisecond)),
		lock.WithMaxRetries(5),
	)
	// 用户发起的 IM 调用统一以当前登录会话的身份发起：token 按 sid 兑换与缓存。
	sessionTokens := imadapter.NewSessionTokenSource(a.IM, a.IMTokenCache)
	imAdapter := imadapter.NewClient(a.IM, imadapter.WithSessionTokens(sessionTokens))

	a.AccountService = account.NewService(
		a.Users,
		a.Credentials,
		a.Sessions,
		a.Devices,
		a.Tx,
		a.SessionCache,
		a.SessionCache,
		imAdapter,
		a.IMTokenCache,
		a.Outbox,
		imjob.NewWorker(a.Users, imAdapter, a.Outbox, cfg.IM.OutboxBatchSize, timex.Now, log.Sugar(),
			imjob.WithAvatarURL(avatarURL),
			imjob.WithUserLock(imLocker, imjob.UserLockKeyPrefix(keyPrefix)),
		),
		a.TokenIssuer,
		account.Config{
			AccessTTL:              cfg.Auth.AccessTTL,
			RefreshTTL:             cfg.Auth.RefreshTTL,
			MaxSessionsPerUser:     cfg.Auth.MaxSessionsPerUser,
			MaxSessionsPerPlatform: cfg.Auth.MaxSessionsPerPlatform,
			LoginLockThreshold:     cfg.Auth.LoginLockThreshold,
			LoginLockWindow:        cfg.Auth.LoginLockWindow,
			IMAPIBaseURL:           imAPIBaseURL,
			IMWSURL:                cfg.IM.WSURL,
			DeletionCooldown:       cfg.Account.DeletionCooldown,
			AvatarURL:              avatarURL,
		},
		log.Sugar(),
	)

	a.ClientConfigService = clientconfigsvc.NewService(
		a.ClientConfigs,
		clientconfigsvc.Config{IMAPIBaseURL: imAPIBaseURL, IMWSURL: cfg.IM.WSURL},
		log.Sugar(),
	)

	// 好友关系的事实源在 goim；业务侧只落备注等扩展字段，列表以 IM 为准。
	a.FriendService = friendsvc.NewService(imAdapter, a.FriendRelations, log.Sugar())

	if cfg.Storage.Enabled() {
		storageClient, err := s3.NewS3Client(ctx, &s3.Config{
			Endpoint:       cfg.Storage.Endpoint,
			PublicEndpoint: cfg.Storage.PublicEndpoint,
			AccessKey:      cfg.Storage.AccessKey,
			SecretKey:      cfg.Storage.SecretKey,
			Region:         cfg.Storage.Region,
			Bucket:         cfg.Storage.Bucket,
			UsePathStyle:   cfg.Storage.UsePathStyle,
			PresignExpire:  cfg.Storage.PresignExpire,
		})
		if err != nil {
			return nil, fmt.Errorf("初始化对象存储失败: %w", err)
		}
		a.Storage = storageClient
	} else {
		log.Warn("对象存储未配置，文件上传接口将返回不可用")
	}
	a.FileService = filesvc.NewService(
		a.Files,
		a.Storage,
		filesvc.Config{
			PresignExpire:          cfg.Storage.PresignExpire,
			MultipartPresignExpire: cfg.Storage.MultipartPresignExpire,
			PublicObjectURL:        cfg.Storage.PublicObjectURL,
			GroupMembers:           imadapter.NewGroupMembers(a.IM, sessionTokens, cache.NewGroupMemberCache(a.Redis, a.KeyPrefix)),
		},
		log.Sugar(),
	)

	// 群组管理的事实源在 goim；业务侧只落业务分类、组织映射与群文件索引，列表/成员以 IM 为准。
	a.GroupService = groupsvc.NewService(
		imAdapter,
		a.GroupExtensions,
		a.GroupFiles,
		a.FileService,
		a.Tx,
		accountadapter.NewProfileReader(a.Users),
		avatarURL,
		log.Sugar(),
	)

	return a, nil
}

// Close 释放连接资源。
func (a *App) Close() {
	if a.Redis != nil {
		if err := a.Redis.Close(); err != nil {
			a.Logger.Warn("关闭 Redis 失败", zap.Error(err))
		}
	}
	if a.SQLDB != nil {
		if err := a.SQLDB.Close(); err != nil {
			a.Logger.Warn("关闭 MySQL 失败", zap.Error(err))
		}
	}
}
