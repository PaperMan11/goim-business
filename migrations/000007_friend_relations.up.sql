-- 000007_friend_relations: 好友业务扩展表
-- 定位：只存 business 独有的好友扩展字段（备注、来源留痕），不是 goim 好友关系的镜像。
-- 读取：好友列表仍以 goim 为准，按 (owner_user_id, friend_user_id) 批量取本表补业务字段；
-- 本表没有记录表示使用默认值，因此不存在“本地与 IM 漂移”问题，也无需回填与对账。
-- 写入：仅由业务侧在同意好友/删除好友等路径按需 upsert 或软删，纯留痕与扩展用途。
-- 用途：后续好友备注、分组、星标、离职交接、反向查询（idx_friend_user）等业务需求。

CREATE TABLE friend_relations (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '主键',
  owner_user_id  BIGINT UNSIGNED NOT NULL COMMENT '好友归属用户 ID，逻辑关联 account_users.id（无数据库外键）',
  friend_user_id BIGINT UNSIGNED NOT NULL COMMENT '好友用户 ID，逻辑关联 account_users.id（无数据库外键）',
  remark         VARCHAR(64) NOT NULL DEFAULT '' COMMENT '好友备注；业务扩展字段，当前接口未开放设置入口',
  source         INT         NOT NULL DEFAULT 0 COMMENT '建立来源快照，仅留痕，读取不依赖',
  created_at     DATETIME(3) NOT NULL COMMENT '扩展行创建时间（业务视角的关系建立时间，UTC）',
  updated_at     DATETIME(3) NOT NULL COMMENT '扩展行更新时间（UTC）',
  deleted_at     DATETIME(3) NULL COMMENT '软删时间；解除好友后清理，重新加回时复用同一行复活',
  UNIQUE KEY uk_owner_friend (owner_user_id, friend_user_id) COMMENT '同一归属用户下好友唯一，保证扩展写入幂等',
  KEY idx_friend_user (friend_user_id) COMMENT '按被加好友反查，支撑反向查询与关系统计'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='好友业务扩展表';
