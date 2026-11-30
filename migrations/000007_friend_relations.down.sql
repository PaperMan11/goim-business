-- 000007_friend_relations: 回滚好友业务扩展表
-- 注意：本表只是业务扩展字段，不承载好友关系事实；删除不影响好友功能，仅丢失备注等扩展数据。

DROP TABLE IF EXISTS friend_relations;
