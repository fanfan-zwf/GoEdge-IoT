-- MySQL dump 10.13  Distrib 8.4.13, for Linux (x86_64)
--
-- Host: localhost    Database: iot-ai-server
-- ------------------------------------------------------
-- Server version	8.4.13-0ubuntu0.26.04.2

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;

--
-- Table structure for table `ai_conversation`
--

DROP TABLE IF EXISTS `ai_conversation`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ai_conversation` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `conversation_key` varchar(64) NOT NULL COMMENT '会话稳定标识（前端可见，随机生成）',
  `user_id` bigint unsigned NOT NULL COMMENT '归属用户 id（来自用户服务）',
  `title` varchar(120) NOT NULL COMMENT '会话标题（首条用户消息前 20 字）',
  `last_tag` varchar(255) NOT NULL DEFAULT '' COMMENT '上一轮查询的点位 Tag（未查过为空串）',
  `last_range_start` datetime DEFAULT NULL COMMENT '上一轮查询区间开始，NULL=从未查过时序',
  `last_range_end` datetime DEFAULT NULL COMMENT '上一轮查询区间结束',
  `last_intent` varchar(32) NOT NULL DEFAULT '' COMMENT '上一轮意图（ts_query 等，未查过为空串）',
  `model_used` varchar(64) NOT NULL COMMENT '最近一次使用的模型/接入点',
  `msg_count` int NOT NULL DEFAULT '0' COMMENT '消息条数（user+assistant）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间（列表按它倒序）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_conversation_key` (`conversation_key`),
  KEY `idx_user_updated` (`user_id`,`updated_at`)
) ENGINE=InnoDB AUTO_INCREMENT=27 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='AI 会话';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `ai_conversation`
--

LOCK TABLES `ai_conversation` WRITE;
/*!40000 ALTER TABLE `ai_conversation` DISABLE KEYS */;
INSERT INTO `ai_conversation` VALUES (4,'7h0hKNxGZ0L5rRneeC7eSw',1,'你好','/净水站/314/临时变量/2号泵频率反馈','2026-12-05 00:00:00','2026-12-06 07:30:00','ts_query','doubao-seed-2-1-pro-260915',32,'2026-12-07 17:54:37','2026-12-07 20:40:01'),(5,'lp9NcploV-6ibTFQpw4Bfg',1,'你好，做个连通性测试','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 17:56:56','2026-12-07 17:57:11'),(6,'fc2K5KEfu8uSzxt1x8gh8Q',1,'平台里有哪些点位？','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 17:57:17','2026-12-07 17:57:30'),(7,'BBpdaWHGyMQmkpneYn2mIw',1,'9.11和9.9哪个大？简要说明','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:03:18','2026-12-07 18:03:22'),(8,'20sg2PnRcync4WIJs2UCMA',1,'平台里有哪些点位？','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:03:29','2026-12-07 18:03:37'),(9,'I6RVwWGTSxsrYZZDA_r-tw',1,'在点位字典里搜索包含“温度”的点位','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:03:47','2026-12-07 18:03:55'),(10,'R5_nbeeiN5EQtG3Ip63MJQ',1,'你可以看看【出水流量】什么时候停止的吗','',NULL,NULL,'','doubao-seed-2-1-pro-260915',0,'2026-12-07 18:08:24','2026-12-07 18:08:24'),(11,'zGG_7gPLRwNEqbYsaAeMWw',1,'你可以看看【出水流量】什么时候停止的吗','/净水站/315/DB1/出水流量','2026-12-07 00:00:00','2026-12-07 18:09:10','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:09:10','2026-12-07 18:10:02'),(12,'kaHQizKVmij1lgNrUCsAQg',1,'你可以看看【出水流量】什么时候停止的吗','/净水站/315/DB1/出水流量','2026-12-07 00:00:00','2026-12-07 18:11:59','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:11:59','2026-12-07 18:12:26'),(13,'ChMvMUo80xt73BuoCrHleQ',1,'你先说明打算怎么查，然后查一下【出水流量','/净水站/315/DB1/出水流量','2026-12-07 00:00:00','2026-12-07 18:12:44','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:12:44','2026-12-07 18:13:50'),(14,'g2upVMVwrAhzhI0J97vTLA',1,'1#搅拌器昨天频率最高多少，超45了吗？','/净水站/315/DB1/1#絮凝搅拌器频率反馈','2026-12-06 00:00:00','2026-12-06 23:59:59','ts_query','doubao-seed-2-1-pro-260915',4,'2026-12-07 18:25:40','2026-12-07 18:29:36'),(15,'_Hbn02l_KsTZw2zynhhOWQ',1,'帮我统计1#搅拌器最近3天的频率数据，按','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 18:27:37','2026-12-07 18:27:43'),(16,'2E9ozqYAzouYN_RxEpYQMg',1,'1#絮凝搅拌器频率反馈 最近三天趋势，画','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:05:41','2026-12-07 20:06:02'),(17,'ZuYTLmHd2p56wPbqnRjSPw',1,'1#絮凝搅拌器频率反馈 最近1小时趋势，','/净水站/315/DB1/1#絮凝搅拌器频率反馈','2026-12-07 19:06:15','2026-12-07 20:06:15','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:06:15','2026-12-07 20:06:55'),(18,'xm2M_lQ-ApDNCaEFkcsQnA',1,'314的1号泵、314的2号泵、315的','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:43:31','2026-12-07 20:44:30'),(19,'YHMVWbZsq3naXteU4uttGg',1,'314的1号泵、314的2号泵、315的','',NULL,NULL,'','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:45:23','2026-12-07 20:46:05'),(20,'IngB0vbnjkK6IyiOH2FVow',1,'314的1号泵在12月6日的停止时刻是什','/净水站/314/临时变量/1号泵电流反馈','2026-12-06 06:15:06','2026-12-06 06:35:06','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:46:34','2026-12-07 20:47:38'),(21,'5JqlMmlUQl2iOn_r5Nx6IQ',1,'314的1号泵在12月6日的停止时刻是什','/净水站/314/临时变量/1号泵电流反馈','2026-12-06 06:15:06','2026-12-06 06:35:06','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:50:21','2026-12-07 20:51:22'),(22,'L1nnqwaLwmRWJF8hMZhFrQ',1,'314的1号泵、314的2号泵、315的','/净水站/315/改造/零时变量/1号出水泵电流反馈','2026-12-06 06:14:34','2026-12-06 06:34:34','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:51:38','2026-12-07 20:53:38'),(23,'3TKc0idJEDBq5AM950FIAA',1,'314的1号泵在12月6日的停止时刻是什','/净水站/314/临时变量/1号泵电流反馈','2026-12-06 06:15:06','2026-12-06 06:35:06','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:55:47','2026-12-07 20:56:43'),(24,'MbfD32vI7-a1gHvoRHl6Lw',1,'314的1号泵、314的2号泵、315的','/净水站/315/改造/零时变量/1号出水泵电流反馈','2026-12-06 06:14:34','2026-12-06 06:34:34','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 20:57:28','2026-12-07 20:58:41'),(25,'4VP2bj_DqArXxasZEusYXw',1,'314的1号泵在12月6日的停止时刻是什','/净水站/314/临时变量/1号泵电流反馈','2026-12-06 06:15:06','2026-12-06 06:35:06','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 21:03:17','2026-12-07 21:03:51'),(26,'g7kIZWK3X3fH60WgpflcZQ',1,'结论：按北京时间，本次能确认的连续停泵顺','/净水站/314/临时变量/2号泵电流反馈','2026-12-05 00:00:00','2026-12-06 07:30:00','ts_query','doubao-seed-2-1-pro-260915',2,'2026-12-07 21:05:48','2026-12-07 21:07:18');
/*!40000 ALTER TABLE `ai_conversation` ENABLE KEYS */;
UNLOCK TABLES;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

-- Dump completed on 2026-12-07 21:22:49
