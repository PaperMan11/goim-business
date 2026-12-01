-- 000009 group_extensions: 回滚群组业务扩展表
-- 注意：本表只是业务扩展字段，不承载群组事实；删除不影响 IM 群组能力，仅丢失业务元数据。

DROP TABLE IF EXISTS group_extensions;
