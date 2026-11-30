-- 000008_friend_blacks: 黑名单业务扩展表
-- 定位：只留痕 business 侧受理的拉黑动作（来源、时间），不是 goim 黑名单的镜像。
-- 读取：黑名单列表仍以 goim 为准，本表不参与列表组装；无记录不影响任何读取结果。
-- 用途：审计与风控（谁在何时拉黑了谁）、后续拉黑原因/备注等业务字段的落点。

CREATE TABLE friend_blacks (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '主键',
  owner_user_id BIGINT UNSIGNED NOT NULL COMMENT '拉黑发起用户 ID，逻辑关联 account_users.id（无数据库外键）',
  black_user_id BIGINT UNSIGNED NOT NULL COMMENT '被拉黑用户 ID，逻辑关联 account_users.id（无数据库外键）',
  source        INT         NOT NULL DEFAULT 0 COMMENT '拉黑来源快照，仅留痕',
  created_at    DATETIME(3) NOT NULL COMMENT '扩展行创建时间（业务受理时间，UTC）',
  updated_at    DATETIME(3) NOT NULL COMMENT '扩展行更新时间（UTC）',
  deleted_at    DATETIME(3) NULL COMMENT '软删时间；解除拉黑后清理，重复拉黑时复用同一行复活',
  UNIQUE KEY uk_owner_black (owner_user_id, black_user_id) COMMENT '同一归属用户下拉黑唯一，保证扩展写入幂等',
  KEY idx_black_user (black_user_id) COMMENT '按被拉黑用户反查，支撑风控与统计'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='黑名单业务扩展表';
