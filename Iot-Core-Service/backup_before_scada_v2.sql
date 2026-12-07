-- MySQL dump 10.13  Distrib 8.4.13, for Linux (x86_64)
--
-- Host: 127.0.0.1    Database: iot-core-server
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
-- Table structure for table `log_operate`
--

DROP TABLE IF EXISTS `log_operate`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `log_operate` (
  `Id` int unsigned NOT NULL AUTO_INCREMENT,
  `Type` varchar(20) NOT NULL COMMENT '操作对象：all/account/rbac/log/system',
  `Operate` varchar(20) NOT NULL COMMENT '操作方式：add/del/update/query/login/logout',
  `Operator` varchar(64) NOT NULL COMMENT '操作人：user:1',
  `Content` text COMMENT '详情 JSON（NULL=无详情）',
  `Create_Time` datetime NOT NULL COMMENT '时间戳（Go 写入）',
  `Ip` varchar(45) NOT NULL COMMENT '来源 IP（兼容 IPv6）',
  PRIMARY KEY (`Id`),
  KEY `idx_type` (`Type`),
  KEY `idx_operate` (`Operate`),
  KEY `idx_operator` (`Operator`),
  KEY `idx_create_time` (`Create_Time`)
) ENGINE=InnoDB AUTO_INCREMENT=111 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='操作日志表（登录+增删改审计）';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `log_operate`
--

LOCK TABLES `log_operate` WRITE;
/*!40000 ALTER TABLE `log_operate` DISABLE KEYS */;
INSERT INTO `log_operate` VALUES (1,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-22 19:48:27','192.168.220.10'),(2,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-22 20:40:13','192.168.220.10'),(3,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-22 22:52:40','192.168.220.10'),(4,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-22 23:09:54','192.168.220.10'),(5,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-22 23:26:00','192.168.220.10'),(6,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:20:39','192.168.220.10'),(7,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:22:09','192.168.220.10'),(8,'scada','add','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_project_add\",\"name\":\"测试工程\",\"projectKey\":\"123\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/project/add\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:22:50','192.168.220.10'),(9,'scada','add','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_add\",\"projectKey\":\"123\",\"screenKey\":\"ceshuam\",\"screenType\":\"screen\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/add\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:23:17','192.168.220.10'),(10,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":31,\"draftId\":1,\"editBytes\":1112,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":1580,\"version\":1,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:28:11','192.168.220.10'),(11,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":1,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:28:26','192.168.220.10'),(12,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:28:30','192.168.220.10'),(13,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:28:42','192.168.220.10'),(14,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:28:44','192.168.220.10'),(15,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:32:29','192.168.220.10'),(16,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-23 00:34:54','192.168.220.10'),(17,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-24 23:41:38','192.168.220.10'),(18,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-24 23:42:09','192.168.220.10'),(19,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-24 23:57:56','192.168.220.10'),(20,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 00:02:55','192.168.220.10'),(21,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 00:03:18','192.168.220.10'),(22,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 00:03:36','192.168.220.10'),(23,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 00:03:49','192.168.220.10'),(24,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 00:16:23','192.168.220.10'),(25,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 01:02:28','192.168.220.10'),(26,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-25 11:56:06','192.168.220.10'),(27,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 16:52:22','192.168.220.10'),(28,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 16:52:28','192.168.220.10'),(29,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 18:01:21','192.168.220.10'),(30,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 18:32:52','192.168.220.10'),(31,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 19:00:36','192.168.220.10'),(32,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 19:01:31','192.168.220.10'),(33,'scada','add','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_add\",\"baseUrl\":\"http://192.168.31.41:8103\",\"collectorKey\":\"c0-ubuntu-scada01\",\"name\":\"c0-ubuntu-scada01\",\"status\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/add\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 19:01:31','192.168.220.10'),(34,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:15:11','192.168.220.10'),(35,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:16:45','192.168.220.10'),(36,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:31:37','192.168.220.10'),(37,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:31:37','192.168.220.10'),(38,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:31:57','192.168.220.10'),(39,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:32:13','192.168.220.10'),(40,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:32:26','192.168.220.10'),(41,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:32:36','192.168.220.10'),(42,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:33:08','192.168.220.10'),(43,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:49:17','192.168.220.10'),(44,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 20:49:27','192.168.220.10'),(45,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 21:00:19','192.168.220.10'),(46,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 21:06:01','192.168.220.10'),(47,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 21:25:28','192.168.220.10'),(48,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 21:42:11','192.168.220.10'),(49,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 21:57:14','192.168.220.10'),(50,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 23:05:44','192.168.220.10'),(51,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 23:09:28','192.168.220.10'),(52,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 23:27:14','192.168.220.10'),(53,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-26 23:42:22','192.168.220.10'),(54,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:01:13','192.168.220.10'),(55,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:01:19','192.168.220.10'),(56,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:02:11','192.168.220.10'),(57,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:05:19','192.168.220.10'),(58,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:09:47','192.168.220.10'),(59,'scada','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_collector_token\",\"collectorId\":\"c0-ubuntu-scada01\",\"error\":\"采集服务返回 403: 无权限访问该资源\",\"force\":false,\"status\":502},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/collector/token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:09:54','192.168.220.10'),(60,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:21:23','192.168.220.10'),(61,'scada','add','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_tag_add\",\"collectorId\":\"c0-ubuntu-scada01\",\"tagKey\":\"/净水站/315/DB1/出水流量\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/tag/add\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:22:14','192.168.220.10'),(62,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":91,\"draftId\":2,\"editBytes\":3570,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":2822,\"version\":2,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:22:17','192.168.220.10'),(63,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":2,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:22:18','192.168.220.10'),(64,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":2},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:22:59','192.168.220.10'),(65,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":91,\"draftId\":3,\"editBytes\":5059,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":3084,\"version\":3,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:23:21','192.168.220.10'),(66,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":3,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:23:21','192.168.220.10'),(67,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":91,\"draftId\":4,\"editBytes\":3569,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":2795,\"version\":4,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:23:24','192.168.220.10'),(68,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":4,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:23:27','192.168.220.10'),(69,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":4},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:23:31','192.168.220.10'),(70,'scada','add','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_tag_add\",\"collectorId\":\"c0-ubuntu-scada01\",\"tagKey\":\"/净水站/314/DB1/进水流量\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/tag/add\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:24:29','192.168.220.10'),(71,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":91,\"draftId\":5,\"editBytes\":10667,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":4230,\"version\":5,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:24:31','192.168.220.10'),(72,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":5,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:24:33','192.168.220.10'),(73,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":5},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:24:36','192.168.220.10'),(74,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":197,\"draftId\":6,\"editBytes\":10650,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":4230,\"version\":6,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:25:49','192.168.220.10'),(75,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":6,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:26:01','192.168.220.10'),(76,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":6},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:26:04','192.168.220.10'),(77,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_save\",\"bindBytes\":197,\"draftId\":7,\"editBytes\":10671,\"errors\":0,\"screenKey\":\"ceshuam\",\"snapshotBytes\":0,\"svgBytes\":4226,\"version\":7,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/save\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:26:38','192.168.220.10'),(78,'scada','update','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_publish\",\"screenKey\":\"ceshuam\",\"version\":7,\"warns\":1},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/publish\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:26:39','192.168.220.10'),(79,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:26:42','192.168.220.10'),(80,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:27:12','192.168.220.10'),(81,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 00:46:35','192.168.220.10'),(82,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 01:03:22','192.168.220.10'),(83,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 01:29:45','192.168.220.10'),(84,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 13:54:26','192.168.220.10'),(85,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 14:20:51','192.168.220.10'),(86,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 14:47:16','192.168.220.10'),(87,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 15:04:06','192.168.220.10'),(88,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 15:18:20','192.168.220.10'),(89,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 15:18:23','192.168.220.10'),(90,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 15:18:31','192.168.220.10'),(91,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 15:26:15','192.168.220.10'),(92,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 20:34:56','192.168.220.10'),(93,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 22:21:13','192.168.220.10'),(94,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 22:58:08','192.168.220.10'),(95,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 23:19:58','192.168.220.10'),(96,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 23:35:48','192.168.220.10'),(97,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-27 23:55:05','192.168.220.10'),(98,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 00:26:14','192.168.220.10'),(99,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 00:59:27','192.168.220.10'),(100,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 21:21:31','192.168.220.10'),(101,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 21:55:10','192.168.220.10'),(102,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:13:10','192.168.220.10'),(103,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:27:44','192.168.220.10'),(104,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"refresh_token\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/refresh-token\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:43:19','192.168.220.10'),(105,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:43:19','192.168.220.10'),(106,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:43:23','192.168.220.10'),(107,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:43:29','192.168.220.10'),(108,'scada','query','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"scada_screen_content\",\"screenKey\":\"ceshuam\",\"version\":7},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/config/scada/screen/content\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 22:43:38','192.168.220.10'),(109,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-28 23:01:30','192.168.220.10'),(110,'account','login','user:1','{\"access_key\":\"admin\",\"channel\":\"http\",\"detail\":{\"action\":\"password_login\"},\"ip\":\"192.168.220.10\",\"method\":\"POST\",\"operator\":\"user:1\",\"path\":\"/api/v1.0/auth/login\",\"user_agent\":\"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36\"}','2026-11-29 00:20:59','192.168.220.10');
/*!40000 ALTER TABLE `log_operate` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_biz_role`
--

DROP TABLE IF EXISTS `t_biz_role`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_biz_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `role_code` varchar(64) NOT NULL COMMENT '角色编码，唯一',
  `role_name` varchar(128) NOT NULL DEFAULT '' COMMENT '角色名称',
  `sort` int NOT NULL DEFAULT '0' COMMENT '排序，数字越小优先级越高',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态：1启用 0禁用',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz_role_code` (`role_code`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='业务角色表：经 t_role_permission.role_type=1 关联到全局权限主表';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_biz_role`
--

LOCK TABLES `t_biz_role` WRITE;
/*!40000 ALTER TABLE `t_biz_role` DISABLE KEYS */;
INSERT INTO `t_biz_role` VALUES (1,'super_admin','超级管理员',0,1,'内置：拥有权限字典全部主题','2026-11-22 19:46:54','2026-11-22 19:46:54');
/*!40000 ALTER TABLE `t_biz_role` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_biz_user_role`
--

DROP TABLE IF EXISTS `t_biz_user_role`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_biz_user_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `user_id` bigint unsigned NOT NULL COMMENT '关联业务用户 id（user_account.Id）',
  `role_id` bigint unsigned NOT NULL COMMENT '关联业务角色 id（t_biz_role.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '是否启用：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz_user_role` (`user_id`,`role_id`),
  KEY `idx_biz_user_role_role` (`role_id`)
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='业务用户-角色关联表：唯一(user_id,role_id)';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_biz_user_role`
--

LOCK TABLES `t_biz_user_role` WRITE;
/*!40000 ALTER TABLE `t_biz_user_role` DISABLE KEYS */;
INSERT INTO `t_biz_user_role` VALUES (1,1,1,1,NULL,'2026-11-22 19:46:54');
/*!40000 ALTER TABLE `t_biz_user_role` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_collector`
--

DROP TABLE IF EXISTS `t_collector`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_collector` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `collector_key` varchar(64) NOT NULL COMMENT '实例业务标识，唯一（原 COLLECTORS[].id）',
  `name` varchar(128) NOT NULL DEFAULT '' COMMENT '显示名',
  `base_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 HTTP 地址',
  `ws_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 WS 地址，空则由 base_url 推导',
  `access_key` varchar(128) NOT NULL DEFAULT '' COMMENT 'HMAC AK，仅后端',
  `secret_key` varchar(255) NOT NULL DEFAULT '' COMMENT 'HMAC SK，仅后端、脱敏',
  `access_ttl` varchar(32) NOT NULL DEFAULT '15m0s' COMMENT '短令牌时长（time.Duration 字符串），上限 12h',
  `refresh_ttl` varchar(32) NOT NULL DEFAULT '168h0m0s' COMMENT '长令牌时长，须长于 access_ttl',
  `timeout` varchar(32) NOT NULL DEFAULT '10s' COMMENT '单次 HTTP 请求超时',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0停用',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_collector_key` (`collector_key`),
  KEY `idx_collector_status` (`status`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采集服务实例表：AK/SK 代持令牌接入，动态增删改取代 YAML COLLECTORS 段';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_collector`
--

LOCK TABLES `t_collector` WRITE;
/*!40000 ALTER TABLE `t_collector` DISABLE KEYS */;
INSERT INTO `t_collector` VALUES (1,'c0-ubuntu-scada01','c0-ubuntu-scada01','http://192.168.31.41:8103','ws://192.168.31.41:8103','key','_32dWGcQeRBAnKxC2RZJWhIx4t_vqBkg','15m0s','168h0m0s','10s',1,'','2026-11-26 19:01:31','2026-11-26 19:01:31');
/*!40000 ALTER TABLE `t_collector` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_direct_permission`
--

DROP TABLE IF EXISTS `t_direct_permission`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_direct_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `subject_type` tinyint NOT NULL COMMENT '主体类型：1=业务用户（核心服务仅此一类）',
  `subject_id` bigint unsigned NOT NULL COMMENT '主体 id（user_account.Id）',
  `perm_id` bigint unsigned NOT NULL COMMENT '关联权限主表 id（t_permission.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_direct_permission` (`subject_type`,`subject_id`,`perm_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='直接授权表（预留）：唯一(subject_type,subject_id,perm_id)';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_direct_permission`
--

LOCK TABLES `t_direct_permission` WRITE;
/*!40000 ALTER TABLE `t_direct_permission` DISABLE KEYS */;
/*!40000 ALTER TABLE `t_direct_permission` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_permission`
--

DROP TABLE IF EXISTS `t_permission`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `perm_code` varchar(64) NOT NULL COMMENT '权限编码，唯一',
  `topic_key` varchar(255) NOT NULL COMMENT '类 MQTT 主题路径，斜杠分段，支持单层 + 与尾部 #',
  `match_sort` int NOT NULL DEFAULT '0' COMMENT '匹配优先级，数字越小优先级越高',
  `effect` tinyint NOT NULL DEFAULT '1' COMMENT '效果：1允许allow 0拒绝deny',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '说明描述',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_permission_code` (`perm_code`),
  KEY `idx_permission_topic` (`topic_key`)
) ENGINE=InnoDB AUTO_INCREMENT=55 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='权限主表（全局权限字典）：topic_key 为接口路径主题，effect 允许/拒绝，match_sort 控制优先级';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_permission`
--

LOCK TABLES `t_permission` WRITE;
/*!40000 ALTER TABLE `t_permission` DISABLE KEYS */;
INSERT INTO `t_permission` VALUES (1,'config:user:query','/config/user/query',0,1,'查询用户账号列表',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(2,'config:user:count','/config/user/count',0,1,'统计用户账号数量',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(3,'config:user:add','/config/user/add',0,1,'新增用户账号',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(4,'config:user:update','/config/user/update',0,1,'修改用户账号',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(5,'config:user:del','/config/user/del',0,1,'删除用户账号',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(6,'config:rbac:role:query','/config/rbac/role/query',0,1,'查询角色列表',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(7,'config:rbac:role:count','/config/rbac/role/count',0,1,'统计角色数量',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(8,'config:rbac:role:add','/config/rbac/role/add',0,1,'新增角色',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(9,'config:rbac:role:update','/config/rbac/role/update',0,1,'修改角色',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(10,'config:rbac:role:del','/config/rbac/role/del',0,1,'删除角色',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(11,'config:rbac:perm:query','/config/rbac/perm/query',0,1,'查询权限字典列表',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(12,'config:rbac:perm:count','/config/rbac/perm/count',0,1,'统计权限字典数量',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(13,'config:rbac:perm:add','/config/rbac/perm/add',0,1,'新增权限字典项',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(14,'config:rbac:perm:update','/config/rbac/perm/update',0,1,'修改权限字典项',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(15,'config:rbac:perm:del','/config/rbac/perm/del',0,1,'删除权限字典项',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(16,'config:rbac:role:perms','/config/rbac/role/perms',0,1,'读取角色已授予的权限',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(17,'config:rbac:role:perms:set','/config/rbac/role/perms/set',0,1,'设置角色权限',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(18,'config:rbac:subject:roles','/config/rbac/subject/roles',0,1,'读取主体已绑定的角色',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(19,'config:rbac:subject:roles:set','/config/rbac/subject/roles/set',0,1,'设置主体角色绑定',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(20,'config:rbac:subject:perms','/config/rbac/subject/perms',0,1,'读取主体的直接权限',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(21,'config:rbac:subject:perms:set','/config/rbac/subject/perms/set',0,1,'设置主体直接权限',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(22,'config:log:query','/config/log/query',0,1,'查询操作/登录日志',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(23,'config:log:count','/config/log/count',0,1,'统计日志数量',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(24,'config:log:del','/config/log/del',0,1,'清理日志',1,'2026-11-22 19:46:54','2026-11-22 19:46:54'),(25,'config:media:query','/config/media/query',0,1,'浏览媒体文件',1,'2026-11-22 20:21:26','2026-11-22 20:21:26'),(26,'config:media:add','/config/media/add',0,1,'上传媒体文件',1,'2026-11-22 20:21:26','2026-11-22 20:21:26'),(27,'config:media:url','/config/media/url',0,1,'获取媒体读取地址',1,'2026-11-22 20:21:26','2026-11-22 20:21:26'),(28,'config:media:del','/config/media/del',0,1,'删除媒体文件',1,'2026-11-22 20:21:26','2026-11-22 20:21:26'),(29,'scada:project:query','/config/scada/project/query',0,1,'查询组态工程',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(30,'scada:project:add','/config/scada/project/add',0,1,'新增组态工程',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(31,'scada:project:update','/config/scada/project/update',0,1,'修改组态工程',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(32,'scada:project:del','/config/scada/project/del',0,1,'删除组态工程',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(33,'scada:screen:query','/config/scada/screen/query',0,1,'查询组态画面列表',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(34,'scada:screen:add','/config/scada/screen/add',0,1,'新增组态画面',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(35,'scada:screen:update','/config/scada/screen/update',0,1,'修改画面基本信息',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(36,'scada:screen:save','/config/scada/screen/save',0,1,'保存画面内容(写草稿)',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(37,'scada:screen:publish','/config/scada/screen/publish',0,1,'发布画面',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(38,'scada:screen:rollback','/config/scada/screen/rollback',0,1,'回滚到历史版本',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(39,'scada:screen:del','/config/scada/screen/del',0,1,'删除组态画面',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(40,'scada:screen:content','/config/scada/screen/content',0,1,'查看组态(取发布版内容)',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(41,'scada:screen:versions','/config/scada/screen/versions',0,1,'查询画面版本历史',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(42,'scada:screen:edit','/config/scada/screen/edit',0,1,'编辑组态(取可编辑工程)',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(43,'scada:tag:query','/config/scada/tag/query',0,1,'查询点位字典',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(44,'scada:tag:add','/config/scada/tag/add',0,1,'新增点位字典',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(45,'scada:tag:update','/config/scada/tag/update',0,1,'修改点位字典',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(46,'scada:tag:del','/config/scada/tag/del',0,1,'删除点位字典',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(47,'scada:collector:list','/config/scada/collector/list',0,1,'查询采集服务实例列表',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(48,'scada:collector:token','/config/scada/collector/token',0,1,'获取采集服务访问令牌',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(49,'scada:screen:draft','/config/scada/screen/draft',0,1,'丢弃画面未发布草稿',1,'2026-11-22 22:13:03','2026-11-22 22:13:03'),(50,'scada:collector:query','/config/scada/collector/query',0,1,'查询采集服务实例(含脱敏)',1,'2026-11-26 18:19:23','2026-11-26 18:19:23'),(51,'scada:collector:add','/config/scada/collector/add',0,1,'新增采集服务实例',1,'2026-11-26 18:19:23','2026-11-26 18:19:23'),(52,'scada:collector:update','/config/scada/collector/update',0,1,'修改采集服务实例',1,'2026-11-26 18:19:23','2026-11-26 18:19:23'),(53,'scada:collector:del','/config/scada/collector/del',0,1,'删除采集服务实例',1,'2026-11-26 18:19:23','2026-11-26 18:19:23'),(54,'scada:collector:test','/config/scada/collector/test',0,1,'测试采集服务连接/鉴权',1,'2026-11-26 18:19:23','2026-11-26 18:19:23');
/*!40000 ALTER TABLE `t_permission` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_project`
--

DROP TABLE IF EXISTS `t_project`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_project` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `project_key` varchar(64) NOT NULL COMMENT '工程业务标识，唯一，画面 key 以其为前缀',
  `name` varchar(128) NOT NULL COMMENT '工程名称',
  `description` varchar(512) NOT NULL DEFAULT '' COMMENT '工程说明',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0停用',
  `sort_no` int NOT NULL DEFAULT '0' COMMENT '排序，小在前',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '创建人 access_key',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_project_key` (`project_key`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态工程表';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_project`
--

LOCK TABLES `t_project` WRITE;
/*!40000 ALTER TABLE `t_project` DISABLE KEYS */;
INSERT INTO `t_project` VALUES (1,'123','测试工程','',1,0,'admin','2026-11-23 00:22:49','2026-11-23 00:22:49');
/*!40000 ALTER TABLE `t_project` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_role_permission`
--

DROP TABLE IF EXISTS `t_role_permission`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_role_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `role_type` tinyint NOT NULL COMMENT '角色类型：1=业务角色（核心服务仅此一类）',
  `role_id` bigint unsigned NOT NULL COMMENT '对应业务角色 id（t_biz_role.id）',
  `perm_id` bigint unsigned NOT NULL COMMENT '关联权限主表 id（t_permission.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_permission` (`role_type`,`role_id`,`perm_id`),
  KEY `idx_role_permission_perm` (`perm_id`)
) ENGINE=InnoDB AUTO_INCREMENT=77 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='角色-权限关联表：唯一(role_type,role_id,perm_id)';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_role_permission`
--

LOCK TABLES `t_role_permission` WRITE;
/*!40000 ALTER TABLE `t_role_permission` DISABLE KEYS */;
INSERT INTO `t_role_permission` VALUES (1,1,1,1,1,NULL,'2026-11-22 19:46:54'),(2,1,1,2,1,NULL,'2026-11-22 19:46:54'),(3,1,1,3,1,NULL,'2026-11-22 19:46:54'),(4,1,1,4,1,NULL,'2026-11-22 19:46:54'),(5,1,1,5,1,NULL,'2026-11-22 19:46:54'),(6,1,1,6,1,NULL,'2026-11-22 19:46:54'),(7,1,1,7,1,NULL,'2026-11-22 19:46:54'),(8,1,1,8,1,NULL,'2026-11-22 19:46:54'),(9,1,1,9,1,NULL,'2026-11-22 19:46:54'),(10,1,1,10,1,NULL,'2026-11-22 19:46:54'),(11,1,1,11,1,NULL,'2026-11-22 19:46:54'),(12,1,1,12,1,NULL,'2026-11-22 19:46:54'),(13,1,1,13,1,NULL,'2026-11-22 19:46:54'),(14,1,1,14,1,NULL,'2026-11-22 19:46:54'),(15,1,1,15,1,NULL,'2026-11-22 19:46:54'),(16,1,1,16,1,NULL,'2026-11-22 19:46:54'),(17,1,1,17,1,NULL,'2026-11-22 19:46:54'),(18,1,1,18,1,NULL,'2026-11-22 19:46:54'),(19,1,1,19,1,NULL,'2026-11-22 19:46:54'),(20,1,1,20,1,NULL,'2026-11-22 19:46:54'),(21,1,1,21,1,NULL,'2026-11-22 19:46:54'),(22,1,1,22,1,NULL,'2026-11-22 19:46:54'),(23,1,1,23,1,NULL,'2026-11-22 19:46:54'),(24,1,1,24,1,NULL,'2026-11-22 19:46:54'),(32,1,1,25,1,NULL,'2026-11-22 20:21:26'),(33,1,1,26,1,NULL,'2026-11-22 20:21:26'),(34,1,1,27,1,NULL,'2026-11-22 20:21:26'),(35,1,1,28,1,NULL,'2026-11-22 20:21:26'),(39,1,1,29,1,NULL,'2026-11-22 22:13:03'),(40,1,1,30,1,NULL,'2026-11-22 22:13:03'),(41,1,1,31,1,NULL,'2026-11-22 22:13:03'),(42,1,1,32,1,NULL,'2026-11-22 22:13:03'),(43,1,1,33,1,NULL,'2026-11-22 22:13:03'),(44,1,1,34,1,NULL,'2026-11-22 22:13:03'),(45,1,1,35,1,NULL,'2026-11-22 22:13:03'),(46,1,1,36,1,NULL,'2026-11-22 22:13:03'),(47,1,1,37,1,NULL,'2026-11-22 22:13:03'),(48,1,1,38,1,NULL,'2026-11-22 22:13:03'),(49,1,1,39,1,NULL,'2026-11-22 22:13:03'),(50,1,1,40,1,NULL,'2026-11-22 22:13:03'),(51,1,1,41,1,NULL,'2026-11-22 22:13:03'),(52,1,1,42,1,NULL,'2026-11-22 22:13:03'),(53,1,1,43,1,NULL,'2026-11-22 22:13:03'),(54,1,1,44,1,NULL,'2026-11-22 22:13:03'),(55,1,1,45,1,NULL,'2026-11-22 22:13:03'),(56,1,1,46,1,NULL,'2026-11-22 22:13:03'),(57,1,1,47,1,NULL,'2026-11-22 22:13:03'),(58,1,1,48,1,NULL,'2026-11-22 22:13:03'),(59,1,1,49,1,NULL,'2026-11-22 22:13:03'),(70,1,1,50,1,NULL,'2026-11-26 18:19:23'),(71,1,1,51,1,NULL,'2026-11-26 18:19:23'),(72,1,1,52,1,NULL,'2026-11-26 18:19:23'),(73,1,1,53,1,NULL,'2026-11-26 18:19:23'),(74,1,1,54,1,NULL,'2026-11-26 18:19:23');
/*!40000 ALTER TABLE `t_role_permission` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_screen`
--

DROP TABLE IF EXISTS `t_screen`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_screen` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `screen_key` varchar(64) NOT NULL COMMENT '画面业务标识，唯一，形如 valve-line-01',
  `project_key` varchar(64) NOT NULL COMMENT '所属工程（t_project.project_key）',
  `screen_type` varchar(16) NOT NULL DEFAULT 'screen' COMMENT '类型：screen 整屏 / panel 弹出面板',
  `name` varchar(128) NOT NULL COMMENT '画面名称',
  `code` varchar(64) NOT NULL DEFAULT '' COMMENT '画面跳转码，供 openScreen 引用（可空）',
  `svg_key` varchar(512) NOT NULL DEFAULT '' COMMENT '当前发布版 SVG 对象 key（空=从未发布）',
  `bind_key` varchar(512) NOT NULL DEFAULT '' COMMENT '当前发布版绑定规则 JSON 对象 key',
  `edit_key` varchar(512) NOT NULL DEFAULT '' COMMENT '当前发布版编辑器工程对象 key',
  `snapshot_key` varchar(512) NOT NULL DEFAULT '' COMMENT '当前发布版缩略图对象 key',
  `current_version` int NOT NULL DEFAULT '0' COMMENT '当前发布版本号，0=从未发布；运行时只认它',
  `draft_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '当前草稿行 id（t_screen_version.id），0=无草稿',
  `panel_width` int NOT NULL DEFAULT '0' COMMENT 'panel 专用：浮层宽 px',
  `panel_height` int NOT NULL DEFAULT '0' COMMENT 'panel 专用：浮层高 px',
  `panel_modal` tinyint NOT NULL DEFAULT '1' COMMENT 'panel 专用：1=模态带遮罩 0=非模态',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0停用（与是否发布无关，发布态看 current_version）',
  `sort_no` int NOT NULL DEFAULT '0' COMMENT '排序，小在前',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '创建人 access_key',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_screen_key` (`screen_key`),
  KEY `idx_screen_project_type` (`project_key`,`screen_type`),
  KEY `idx_screen_status` (`status`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面表：存发布版指针与对象 key，内容在 RustFS';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_screen`
--

LOCK TABLES `t_screen` WRITE;
/*!40000 ALTER TABLE `t_screen` DISABLE KEYS */;
INSERT INTO `t_screen` VALUES (1,'ceshuam','123','screen','测试画面','','screens/123/ceshuam/7/screen.svg','screens/123/ceshuam/7/bind.json','screens/123/ceshuam/7/edit.json','',7,0,480,320,0,1,0,'','admin','2026-11-23 00:23:17','2026-11-27 00:26:39');
/*!40000 ALTER TABLE `t_screen` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_screen_version`
--

DROP TABLE IF EXISTS `t_screen_version`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_screen_version` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `screen_key` varchar(64) NOT NULL COMMENT '所属画面（t_screen.screen_key）',
  `version` int NOT NULL COMMENT '版本号，画面内递增',
  `svg_key` varchar(512) NOT NULL DEFAULT '' COMMENT '本版本 SVG 对象 key',
  `bind_key` varchar(512) NOT NULL DEFAULT '' COMMENT '本版本绑定规则 JSON 对象 key',
  `edit_key` varchar(512) NOT NULL DEFAULT '' COMMENT '本版本编辑器工程对象 key',
  `snapshot_key` varchar(512) NOT NULL DEFAULT '' COMMENT '本版本缩略图对象 key',
  `svg_sha256` varchar(64) NOT NULL DEFAULT '' COMMENT 'SVG 内容哈希，用于校验"成对保存"未被局部覆盖',
  `bind_sha256` varchar(64) NOT NULL DEFAULT '' COMMENT '规则 JSON 内容哈希',
  `status` tinyint NOT NULL DEFAULT '0' COMMENT '状态：0草稿(可覆盖) 1已发布(当前) 2历史(不可变)',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '版本说明',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '写入人 access_key',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_screen_version` (`screen_key`,`version`),
  KEY `idx_version_status` (`screen_key`,`status`)
) ENGINE=InnoDB AUTO_INCREMENT=8 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='画面版本表：唯一(screen_key,version)；同一画面至多一条 status=0 的草稿';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_screen_version`
--

LOCK TABLES `t_screen_version` WRITE;
/*!40000 ALTER TABLE `t_screen_version` DISABLE KEYS */;
INSERT INTO `t_screen_version` VALUES (1,'ceshuam',1,'screens/123/ceshuam/1/screen.svg','screens/123/ceshuam/1/bind.json','screens/123/ceshuam/1/edit.json','','fa79d3f3aada95fdf4812852f812711edc4a7fcec2002925ed394f82b86c2ae8','9243afb7fb7a614179c02140a998783dcb71a542226da542b51ecde9d85eb3c0',2,'','admin','2026-11-23 00:28:11','2026-11-27 00:22:17'),(2,'ceshuam',2,'screens/123/ceshuam/2/screen.svg','screens/123/ceshuam/2/bind.json','screens/123/ceshuam/2/edit.json','','de528e3473c067624a0c93767d63574b9d0d2d7d06a9d4ba9211b99fe920ec16','a718a3d7f3865f1390f9f42f8b25f9d64bcaf32fd7957d393893342f3fd104c2',2,'','admin','2026-11-27 00:22:17','2026-11-27 00:23:20'),(3,'ceshuam',3,'screens/123/ceshuam/3/screen.svg','screens/123/ceshuam/3/bind.json','screens/123/ceshuam/3/edit.json','','1055451a52408948a660c56c6c8a781cc78fc50d1170f49ae62d329bc8c0de79','a718a3d7f3865f1390f9f42f8b25f9d64bcaf32fd7957d393893342f3fd104c2',2,'','admin','2026-11-27 00:23:20','2026-11-27 00:23:27'),(4,'ceshuam',4,'screens/123/ceshuam/4/screen.svg','screens/123/ceshuam/4/bind.json','screens/123/ceshuam/4/edit.json','','7665ba5b75f644893e6e23fcdad2efc84b860051d1d622af7f1518a092291a30','a718a3d7f3865f1390f9f42f8b25f9d64bcaf32fd7957d393893342f3fd104c2',2,'','admin','2026-11-27 00:23:24','2026-11-27 00:24:32'),(5,'ceshuam',5,'screens/123/ceshuam/5/screen.svg','screens/123/ceshuam/5/bind.json','screens/123/ceshuam/5/edit.json','','e0978518e5e23524c6bdb461b08ddbd312f6ada55b9b8e970c4f6295dc18b11d','12620050bb907aef4bd9596693dbf0fba38f6b06cb20a69b2a61d67d4aed6edb',2,'','admin','2026-11-27 00:24:30','2026-11-27 00:26:00'),(6,'ceshuam',6,'screens/123/ceshuam/6/screen.svg','screens/123/ceshuam/6/bind.json','screens/123/ceshuam/6/edit.json','','e0978518e5e23524c6bdb461b08ddbd312f6ada55b9b8e970c4f6295dc18b11d','81039c6862ee1a9120014f205aca3f9f3863e31201c598c242b8f817f28311d2',2,'','admin','2026-11-27 00:25:49','2026-11-27 00:26:39'),(7,'ceshuam',7,'screens/123/ceshuam/7/screen.svg','screens/123/ceshuam/7/bind.json','screens/123/ceshuam/7/edit.json','','69d78ce039945229e342fade30b19c3e38677d55b5209b20f5cb84416bcf1f55','81039c6862ee1a9120014f205aca3f9f3863e31201c598c242b8f817f28311d2',1,'','admin','2026-11-27 00:26:37','2026-11-27 00:26:39');
/*!40000 ALTER TABLE `t_screen_version` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `t_tag`
--

DROP TABLE IF EXISTS `t_tag`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `t_tag` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `tag_key` varchar(128) NOT NULL COMMENT '采集器侧点位标识，按不透明字符串存（兼容 //0001//AI01），Core 不校验格式',
  `collector_id` varchar(64) NOT NULL COMMENT '归属采集器实例（config.COLLECTORS[].id）',
  `name` varchar(128) NOT NULL DEFAULT '' COMMENT '显示名',
  `unit` varchar(32) NOT NULL DEFAULT '' COMMENT '工程单位',
  `data_type` varchar(32) NOT NULL DEFAULT '' COMMENT '值类型：bool/int32/float64/string…',
  `access_mode` varchar(16) NOT NULL DEFAULT 'read' COMMENT '读写性：read/write/readwrite，决定前端是否允许下发',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tag_key` (`tag_key`),
  KEY `idx_tag_collector` (`collector_id`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态点位字典表：tag_key 唯一并路由到具体采集器';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `t_tag`
--

LOCK TABLES `t_tag` WRITE;
/*!40000 ALTER TABLE `t_tag` DISABLE KEYS */;
INSERT INTO `t_tag` VALUES (1,'/净水站/315/DB1/出水流量','c0-ubuntu-scada01','DB1.DBD28 Real','','int','read','','2026-11-27 00:22:13','2026-11-27 00:22:13'),(2,'/净水站/314/DB1/进水流量','c0-ubuntu-scada01','DB1.DBD30 Real','','int','read','','2026-11-27 00:24:29','2026-11-27 00:24:29');
/*!40000 ALTER TABLE `t_tag` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `user_account`
--

DROP TABLE IF EXISTS `user_account`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_account` (
  `Id` int unsigned NOT NULL AUTO_INCREMENT,
  `Access_Key` varchar(64) NOT NULL COMMENT '登录用户名（唯一）',
  `Login_Pwd_Hash` varchar(100) NOT NULL COMMENT 'bcrypt 登录密码哈希',
  `Enable` tinyint NOT NULL DEFAULT '1' COMMENT '1=启用 0=禁用',
  `Expire_At` datetime DEFAULT NULL COMMENT '到期时间，NULL=永不过期',
  `Access_Token_TTL` varchar(32) NOT NULL DEFAULT '15m0s' COMMENT 'access 令牌时效（time.Duration 字符串）',
  `Refresh_Token_TTL` varchar(32) NOT NULL DEFAULT '168h0m0s' COMMENT 'refresh 令牌时效（time.Duration 字符串）',
  `Create_Time` datetime NOT NULL COMMENT '创建时间（Go 写入）',
  `Update_Time` datetime NOT NULL COMMENT '更新时间（Go 写入）',
  PRIMARY KEY (`Id`),
  UNIQUE KEY `uk_access_key` (`Access_Key`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='网页登录用户账号表（Bearer token 通路）';
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `user_account`
--

LOCK TABLES `user_account` WRITE;
/*!40000 ALTER TABLE `user_account` DISABLE KEYS */;
INSERT INTO `user_account` VALUES (1,'admin','$2a$10$nUNBsRkpDxww092h/ZwUEO5PgvrVWBeTN0biAEdBl001dVNWhVlnq',1,NULL,'15m0s','168h0m0s','2026-11-22 19:46:54','2026-11-22 19:46:54');
/*!40000 ALTER TABLE `user_account` ENABLE KEYS */;
UNLOCK TABLES;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

-- Dump completed on 2026-11-29  1:52:29
