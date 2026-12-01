-- 000009 group_extensions: 群组业务扩展表
-- 定位：只存 business 独有的群组元数据（业务分类、组织架构映射、入群审批设置），不是 goim 群组的镜像。
-- 读取：群列表/详情以 goim 为准，本表只按 group_id 补业务字段，未命中时使用默认值。
-- 写入：创建群时 upsert、解散群时软删；全部尽力而为，失败只记日志不影响 IM 结果。
-- 用途：业务侧群分类筛选、组织架构映射、风控审计、后续入群审批钩子。

CREATE TABLE group_extensions (
  group_id          VARCHAR(64)     NOT NULL COMMENT 'goim 群 ID（g_<id>/sg_<id>），逻辑主键',
  owner_user_id     BIGINT UNSIGNED NOT NULL COMMENT '群主业务用户 ID，便于业务侧反查',
  business_category TINYINT         NOT NULL DEFAULT 0 COMMENT '业务分类：0 未标记 / 1 内部团队 / 2 外部项目 / 3 客服群 / 4 通知群',
  dept_id           BIGINT UNSIGNED NULL COMMENT '组织架构映射：关联部门 ID（可为空）',
  business_note     VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '业务用途说明',
  join_approval     TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '入群是否需要业务侧额外审批（与 IM NeedVerification 解耦）',
  created_at        DATETIME(3)     NOT NULL COMMENT '扩展行创建时间（业务受理时间，UTC）',
  updated_at        DATETIME(3)     NOT NULL COMMENT '扩展行更新时间（UTC）',
  deleted_at        DATETIME(3)     NULL COMMENT '软删时间；群解散或业务侧清理时标记',
  UNIQUE KEY uk_group (group_id),
  KEY idx_owner (owner_user_id),
  KEY idx_dept (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='群组业务扩展表';
