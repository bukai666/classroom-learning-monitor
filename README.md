# 课堂学情监控管理系统（ProSE）

面向高校课堂的轻量化学情监控系统：学生用表情反馈对课堂内容的理解程度，系统按统计周期汇总实时学情并推送给教师；同时提供课表导入、签到考勤、随堂测验、课堂互动、笔记共享、学情预警与历史统计导出等扩展能力。

仓库为整理后的公开版本，包含系统运行所需的主要源代码、数据库脚本与说明文档，种子数据均为虚构演示数据。

## 功能概览

- **学情反馈与实时统计**：学生 6 档表情提交，教师查看实时四项指标、柱状图与饼图
- **历史查询与导出**：按上课时间、课程名称查询历史学情并导出 Excel
- **课堂互动**：文字/图片讨论、回复点赞、弹幕式实时提问
- **课程表与当堂课**：支持统一认证课表导入与周次识别，按课表时段自动生成当堂课
- **签到考勤与随堂测验**：验证码签到、缺勤物化；建卷发布、限时交卷、自动判分与正确率统计
- **笔记共享**：图片/文件上传、班级或私有可见、教师精选置顶
- **学情预警**：连续低分、班级均分过低、测验得分率过低、缺勤率过高等规则触发并实时推送
- **学生个人学情**：反馈、测验、考勤、预警等数据聚合追踪
- **用户与基础管理**：管理员维护用户、班级、课程与统计周期；支持密码、短信、邮箱、微信/QQ（模拟）及统一身份认证登录

## 技术栈

| 层 | 技术 |
| --- | --- |
| 前端 | Vue 3.5、Vite 5、Pinia、Vue Router、Element Plus、Vant、ECharts |
| 后端 | Go 1.25、Gin、GORM、REST + WebSocket |
| 数据库 | MySQL 8（单测使用内存 SQLite） |

## 仓库结构

```text
.
├── 源代码/
│   ├── backend/       # Go 后端（入口 cmd/server，配置模板 configs/config.example.yaml）
│   └── frontend/      # Vue 3 前端
├── 数据库脚本/
│   ├── schema/        # 建表脚本
│   └── seed/          # 虚构演示数据
├── 文档/
│   ├── 用户使用手册.md
│   ├── 系统安装调试手册.md
│   ├── 新增业务模块说明文档.md
│   ├── PRD-产品需求规格说明书.md
│   ├── SRS-软件需求规格说明书.md
│   ├── 前端设计方案.md
│   └── 中科大课表导入说明.md
└── README.md
```

## 快速开始

环境要求：Go 1.25+、Node.js 18+、MySQL 8.x。

### 1. 获取代码并创建数据库

```bash
git clone <你的仓库地址>
cd <仓库目录>/数据库脚本

mysql -uroot -p -e "CREATE DATABASE IF NOT EXISTS prose_class_monitor DEFAULT CHARACTER SET utf8mb4 DEFAULT COLLATE utf8mb4_unicode_ci;"
mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < schema/001_init.sql
mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed/001_seed.sql
mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed/002_demo_data.sql
mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed/004_timetable_seed.sql
mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed/005_extension_seed.sql
```

Windows PowerShell 不支持 `<` 重定向，请使用 `cmd /c "mysql ... < 文件"`，详见 [数据库脚本说明](数据库脚本/README.md)。

### 2. 启动后端

```bash
cd ../源代码/backend
cp configs/config.example.yaml configs/config.yaml   # 填入本机 MySQL 用户名、密码，并修改 jwt_secret
go test ./...
go run ./cmd/server                                   # 默认监听 :8080
```

### 3. 启动前端

```bash
cd ../frontend
npm install
npm run dev                                           # 默认 http://localhost:5173，/api 代理到 8080
```

### 4. 登录演示

种子账号密码统一为 `Pass123456`，完整列表见 [数据库脚本说明](数据库脚本/README.md#种子账号)。

| 角色 | 账号 | 说明 |
| --- | --- | --- |
| 管理员 | `A1001` | 用户、班级、课程、统计周期管理 |
| 教师 | `T8001` | 林知远，演示课表教师 |
| 学生 | `2023001` | 演示学生，可查看 2026 年秋季学期第 4 周课表 |

## 文档

- [用户使用手册](文档/用户使用手册.md)：各角色操作流程与功能说明
- [系统安装调试手册](文档/系统安装调试手册.md)：完整环境搭建、配置与排错
- [新增业务模块说明](文档/新增业务模块说明文档.md)：签到、测验、笔记、预警等扩展设计
- [产品需求规格说明书](文档/PRD-产品需求规格说明书.md)
- [软件需求规格说明书](文档/SRS-软件需求规格说明书.md)
- [前端设计方案](文档/前端设计方案.md)
- [中科大课表导入说明](文档/中科大课表导入说明.md)：可选的真实统一认证课表导入

## 数据与隐私说明

- 仓库内所有账号、姓名、学号、手机号、课程表、反馈与讨论内容均为虚构演示数据，不对应任何真实个人。
- 不包含真实师生个人信息、真实课表、真实数据库备份或真实登录凭据。
- `configs/config.yaml`、`.env`、上传文件、日志、依赖目录与构建产物已由 `.gitignore` 排除，请勿提交本机配置或密钥。
- 统一身份认证课表导入为可选真实集成功能，需要可用的校园网与统一身份认证环境；导入的课表仅保存在本机数据库，不会随仓库分发。
- 本仓库不随附界面截图、演示视频、AI 使用记录与课程提交材料。

## 许可证

[MIT License](LICENSE)
