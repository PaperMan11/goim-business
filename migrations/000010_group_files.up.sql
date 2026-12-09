-- 000010_group_files: 群文件索引表
-- 定位：业务侧对群文件做组织（重命名、后续目录），对象本体与元数据仍在 file_objects。
-- 读取：群文件列表直接查本表，详情回显时补 file_objects.file_name/size/mime。
-- 写入：CompleteUpload 成功后 upsert 一条；删除时同步置 file_objects.status=deleted。
-- 清理：群解散时 outbox worker 扫描本表软删并回收 file_objects + S3 对象。

CREATE TABLE group_files (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  group_id     VARCHAR(64)     NOT NULL COMMENT 'goim 群 ID（g_/sg_ 前缀）',
  file_id      BIGINT UNSIGNED NOT NULL COMMENT '关联 file_objects.id',
  uploader_id  BIGINT UNSIGNED NOT NULL COMMENT '上传者 userID（冗余，便于审计）',
  file_name    VARCHAR(255)    NOT NULL COMMENT '群内展示名（可重命名，与 file_objects.file_name 解耦）',
  size         BIGINT          NOT NULL DEFAULT 0 COMMENT '冗余大小，便于列表排序/统计',
  mime         VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '冗余 MIME，便于类型筛选',
  status       TINYINT         NOT NULL DEFAULT 1 COMMENT '状态：1 正常 2 已删除',
  deleted_at   DATETIME(3)     NULL COMMENT '软删时间；群解散或手动删除时标记',
  deleted_by   BIGINT UNSIGNED NULL COMMENT '删除操作人 userID；NULL 表示群解散等系统行为',
  created_at   DATETIME(3)     NOT NULL,
  updated_at   DATETIME(3)     NOT NULL,
  UNIQUE KEY uk_file (file_id) COMMENT '一个 file_objects 只能归属一个群文件',
  KEY idx_group_created (group_id, status, created_at),
  KEY idx_uploader (uploader_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='群文件索引（业务侧组织层，对象本体在 file_objects）';
