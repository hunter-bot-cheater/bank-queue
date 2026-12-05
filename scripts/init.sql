-- 银行窗口排队叫号系统建库脚本。
-- 用法：mysql -u root -p < scripts/init.sql，或 make db-init。
-- 表结构与 GORM AutoMigrate 的输出保持一致，先跑本脚本再启动服务不会产生结构差异。
-- 全脚本幂等，重复执行只补缺失的库表，不会清空已有数据。

-- Windows 控制台默认字符集不是 utf8mb4，不显式声明时中文窗口名会被按单字节截断。
SET NAMES utf8mb4;

CREATE DATABASE IF NOT EXISTS `bank_queue`
  DEFAULT CHARACTER SET utf8mb4
  COLLATE utf8mb4_general_ci;

USE `bank_queue`;

-- 用户表。
-- username 唯一索引兜住并发注册同名；role 与 status 存库，权限判定每次读库，
-- 这样管理员改角色后不需要等旧 token 过期。
CREATE TABLE IF NOT EXISTS `users` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `username` varchar(64) COLLATE utf8mb4_general_ci NOT NULL,
  `password_hash` varchar(128) COLLATE utf8mb4_general_ci NOT NULL,
  `role` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'normal',
  `status` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'active',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_users_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- 号票表。
-- idx_ticket_seq 带 kind，普通号 A0001 与 VIP 号 V0001 各自从 1 计数，缺少 kind 会互相撞索引。
-- idx_user_request 是取号幂等键，同一用户重复提交同一个 request_id 只落一张票。
-- ticket_no 只做普通索引，因为编号按天重置，全局唯一会让第二天的 A0001 冲突。
CREATE TABLE IF NOT EXISTS `tickets` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `ticket_no` varchar(16) COLLATE utf8mb4_general_ci NOT NULL,
  `kind` varchar(8) COLLATE utf8mb4_general_ci NOT NULL,
  `seq` bigint NOT NULL,
  `business_date` varchar(10) COLLATE utf8mb4_general_ci NOT NULL,
  `user_id` bigint unsigned NOT NULL,
  `request_id` varchar(64) COLLATE utf8mb4_general_ci NOT NULL,
  `status` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'WAITING',
  `insert_used` tinyint(1) NOT NULL DEFAULT '0',
  `window_id` bigint unsigned DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `called_at` datetime(3) DEFAULT NULL,
  `completed_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_ticket_seq` (`kind`,`seq`,`business_date`),
  UNIQUE KEY `idx_user_request` (`user_id`,`request_id`),
  KEY `idx_tickets_ticket_no` (`ticket_no`),
  KEY `idx_tickets_user_id` (`user_id`),
  KEY `idx_tickets_window_id` (`window_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- 窗口表。
-- state 取 IDLE / BUSY / PAUSED，重启时按这里的值恢复状态机。
-- name 唯一索引防止管理员重复添加同名窗口。
CREATE TABLE IF NOT EXISTS `windows` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(32) COLLATE utf8mb4_general_ci NOT NULL,
  `state` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'IDLE',
  `current_ticket` varchar(16) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_windows_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- 窗口叫号历史表。
-- idx_window_recent 按 (window_id, id) 建，服务「每个窗口最近 N 条」的倒序查询。
CREATE TABLE IF NOT EXISTS `window_logs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `window_id` bigint unsigned NOT NULL,
  `ticket_no` varchar(16) COLLATE utf8mb4_general_ci NOT NULL,
  `ticket_kind` varchar(8) COLLATE utf8mb4_general_ci NOT NULL,
  `wait_seconds` bigint NOT NULL DEFAULT '0',
  `called_at` datetime(3) NOT NULL,
  `completed_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_window_recent` (`window_id`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- 默认四个窗口。
-- 服务启动时也会用 FirstOrCreate 补一次，这里提前插入便于只建表就演示。
INSERT INTO `windows` (`name`, `state`) VALUES
  ('1号窗口', 'IDLE'),
  ('2号窗口', 'IDLE'),
  ('3号窗口', 'IDLE'),
  ('4号窗口', 'IDLE')
ON DUPLICATE KEY UPDATE `name` = `name`;
