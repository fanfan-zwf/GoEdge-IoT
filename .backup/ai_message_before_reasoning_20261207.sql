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
-- Table structure for table `ai_message`
--

DROP TABLE IF EXISTS `ai_message`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ai_message` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键（assistant 消息即 SSE meta.messageId）',
  `conversation_id` bigint unsigned NOT NULL COMMENT '所属会话 id',
  `seq` int NOT NULL DEFAULT '0' COMMENT '会话内序号，从 1 开始',
  `role` varchar(16) NOT NULL COMMENT 'user / assistant / system / tool',
  `content` mediumtext NOT NULL COMMENT '消息正文（assistant 流式结束后回写）',
  `content_type` varchar(16) NOT NULL COMMENT 'text（二期 markdown）',
  `status` tinyint NOT NULL DEFAULT '0' COMMENT '0=生成中 1=正常 2=中断 3=错误',
  `citations` json DEFAULT NULL COMMENT '引用（二期 RAG 预留）',
  `actions` json DEFAULT NULL COMMENT '动作卡片（二期预留）',
  `tokens_in` int NOT NULL DEFAULT '0' COMMENT '输入 token 数',
  `tokens_out` int NOT NULL DEFAULT '0' COMMENT '输出 token 数',
  `latency_ms` int NOT NULL DEFAULT '0' COMMENT '本轮耗时（毫秒）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_conversation_seq` (`conversation_id`,`seq`)
) ENGINE=InnoDB AUTO_INCREMENT=37 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='AI 消息';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `ai_message`
--

LOCK TABLES `ai_message` WRITE;
/*!40000 ALTER TABLE `ai_message` DISABLE KEYS */;
INSERT INTO `ai_message` VALUES (11,4,1,'user','你好','text',1,NULL,NULL,0,0,0,'2026-12-07 17:54:37'),(12,4,2,'assistant','','text',3,NULL,NULL,0,0,115,'2026-12-07 17:54:37'),(13,5,1,'user','你好，做个连通性测试','text',1,NULL,NULL,0,0,0,'2026-12-07 17:56:56'),(14,5,2,'assistant','如果是测试与本问答助手的连通，当前交互正常。\n我仅支持查询平台内点位字典、历史时序数据并做解释，没有权限执行设备、采集链路的连通性测试操作，这类测试请你在组态画面或采集器管理页面操作。\n如果你需要通过查询点位历史数据验证数据上报是否正常，可以告诉我具体的设备/点位名称（例如“1#搅拌器频率”）以及查询时间段，我会帮你检索数据。','text',1,NULL,NULL,1561,530,14898,'2026-12-07 17:56:56'),(15,6,1,'user','平台里有哪些点位？','text',1,NULL,NULL,0,0,0,'2026-12-07 17:57:17'),(16,6,2,'assistant','抱歉，目前点位字典查询服务暂时不可用（采集服务连接失败），我暂时无法列出平台中的点位，请稍后再试。\n\n你也可以直接告诉我想查询的设备或参数名称，例如「1#搅拌器频率」「进水流量」等，等服务恢复后我可以帮你定位对应点位并查询历史数据。','text',1,NULL,NULL,3263,429,12396,'2026-12-07 17:57:17'),(17,4,3,'user','你好','text',1,NULL,NULL,0,0,0,'2026-12-07 17:58:17'),(18,4,4,'assistant','你好！我可以帮你查询 GoEdge 平台内的设备点位和历史数据，例如温度、压力、频率、流量等，并说明极值、平均值和趋势。请告诉我要查询的设备或点位，以及时间范围。','text',1,NULL,NULL,1561,79,3844,'2026-12-07 17:58:17'),(19,4,5,'user','你可以看看【出水流量】什么时候停止的吗','text',1,NULL,NULL,0,0,0,'2026-12-07 17:58:40'),(20,4,6,'assistant','抱歉，点位字典服务暂时连接失败（采集服务无响应），目前无法查询“出水流量”的点位和停止时间。请稍后再试；如果你知道该点位的精确 Tag，也可以直接发给我，我再尝试查询历史数据。','text',1,NULL,NULL,3398,145,5777,'2026-12-07 17:58:40'),(21,7,1,'user','9.11和9.9哪个大？简要说明','text',1,NULL,NULL,0,0,0,'2026-12-07 18:03:18'),(22,7,2,'assistant','9.9 更大。\n\n比较小数部分：9.11 的十分位是 1，9.9 的十分位是 9，因此 9.9 > 9.11。','text',1,NULL,NULL,1566,135,4281,'2026-12-07 18:03:18'),(23,8,1,'user','平台里有哪些点位？','text',1,NULL,NULL,0,0,0,'2026-12-07 18:03:29'),(24,8,2,'assistant','请告诉我要查询的设备或关键词，例如“搅拌器”“温度”“FIC101”，我再帮您查找对应点位。','text',1,NULL,NULL,1559,177,8060,'2026-12-07 18:03:29'),(25,9,1,'user','在点位字典里搜索包含“温度”的点位','text',1,NULL,NULL,0,0,0,'2026-12-07 18:03:47'),(26,9,2,'assistant','在点位字典中未搜索到名称或描述包含“温度”的点位。你可以尝试提供更具体的关键词，例如设备名称（如“反应釜”）、位号（如“TI”开头的编号）或其他相关描述，我再帮你查询。','text',1,NULL,NULL,3202,210,7929,'2026-12-07 18:03:47'),(27,4,7,'user','你可以看看【出水流量】什么时候停止的吗','text',1,NULL,NULL,0,0,0,'2026-12-07 18:05:38'),(28,4,8,'assistant','','text',3,NULL,NULL,7555,1274,45004,'2026-12-07 18:05:38'),(29,10,1,'user','你可以看看【出水流量】什么时候停止的吗','text',1,NULL,NULL,0,0,0,'2026-12-07 18:08:24'),(30,10,2,'assistant','','text',3,NULL,NULL,0,0,0,'2026-12-07 18:08:24'),(31,11,1,'user','你可以看看【出水流量】什么时候停止的吗','text',1,NULL,NULL,0,0,0,'2026-12-07 18:09:10'),(32,11,2,'assistant','数据有些异常，我再用原始数据细看一下今天的变化情况。\n今天 10:00 之后就没有新数据了。我再往前查几天，看看数值是什么时候变成 8 的。\n采集服务暂时超时，我缩小范围再试一次。','text',1,NULL,NULL,18647,1848,52275,'2026-12-07 18:09:10'),(33,12,1,'user','你可以看看【出水流量】什么时候停止的吗','text',1,NULL,NULL,0,0,0,'2026-12-07 18:11:59'),(34,12,2,'assistant','查到了，点位是 /净水站/315/DB1/出水流量。\n\n今天（2026-12-07）该点位最后一个有效数据出现在 10:00，数值为 8；10:00 之后到现在（18:11）没有再返回数据。在有数据的时段内，数值一直稳定在 8，没有出现降到 0 的情况。\n\n因此目前只能确认数据在 10:00 后中断，无法区分是出水真的停止了，还是采集/通讯中断。另外该区间非数值样本较多（840 个，缺失率约 31.94%）。\n\n需要我进一步查 10:00 前后更细粒度（1 分钟）的原始数据，或者换一个相关的泵运行状态点位来交叉确认吗？','text',1,NULL,NULL,7120,1112,27800,'2026-12-07 18:11:59'),(35,13,1,'user','你先说明打算怎么查，然后查一下【出水流量】什么时候停止的','text',1,NULL,NULL,0,0,0,'2026-12-07 18:12:44'),(36,13,2,'assistant','经查询，2026年12月7日00:00至18:12期间，净水站315 DB1出水流量的所有有效采集数值均为8，未检测到流量降为0的停止记录。\n该点位本次查询区间内数据缺失率为31.99%，存在840条无效/非数值采集数据。若你判定出水停止的标准不是流量为0，请告知具体的流量阈值，我可重新定位对应时间。','text',1,NULL,NULL,10503,3079,66583,'2026-12-07 18:12:44');
/*!40000 ALTER TABLE `ai_message` ENABLE KEYS */;
UNLOCK TABLES;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

-- Dump completed on 2026-12-07 18:16:34
