# 源代码

导入 `../数据库脚本/` 种子后，按文末步骤即可编译运行。

- **后端** `backend/`：Go 1.25 + Gin + GORM + MySQL 8，REST + 双 WebSocket 通道
- **前端** `frontend/`：Vue 3.5 + Vite + Pinia。学生宽屏与教师、管理员同一套顶栏加左侧导航；窄于 900px 才是 Vant 底栏。教师和管理员是 Element Plus 桌面端。

## backend

```text
backend/
├── cmd/
│   └── server/main.go      # 入口：加载配置 → 连库 AutoMigrate → router.New → :8080
├── configs/config.example.yaml # 配置模板；config.yaml 不入库
└── internal/
```

### internal 包地图

| 分组 | 包 | 职责 |
| --- | --- | --- |
| 基础 | `model` | 全部 GORM 模型，表结构唯一权威（AutoMigrate） |
| | `config` / `pkg/resp` / `pkg/ctxid` / `middleware` | YAML 配置；`{code,message,data}` 响应信封与错误码段；用户上下文；JWT + RBAC + CORS |
| | `router` | 所有 Service 装配与路由注册的**唯一入口**（依赖注入、预警回调挂载都在这） |
| 账号 | `auth` | 密码/短信/邮箱/微信/QQ/统一身份认证学号登录；令牌签发；绑定管理 |
| 课堂底座 | `ustc` → `timetable` → `live` | 统一认证客户端（CAS）→ 课表抓取与折叠（逐堂周次为权威）→ 当堂课惰性物化状态机（ongoing→collecting→closed） |
| | `notify` | 按用户的全局推送 WebSocket hub（下课/签到/测验/预警提醒） |
| 核心流程 | `classroom` | 旧手动开课流程：class_session + stat_window + 1–6 分反馈 + 实时/历史统计 + Excel 导出 |
| | `discuss` | 课堂互动：session/lesson 双作用域消息、回复、点赞、**弹幕提问**（匿名/已答/置顶）、发言限流 |
| 扩展模块 | `attendance` | 签到考勤：验证码场次 → 推送 → 输码签到 → 关闭时按课表花名册物化缺勤 |
| | `quiz` | 随堂测验：建卷发布 → 限时交卷 → 客观题判分 → 逐题正确率 + Excel 导出 |
| | `notes` | 笔记共享：学生上传图片或文件，私有/班级可见、点赞、教师精选置顶 |
| | `coursemgmt` | 课程与名册接口仍在。页面上课程和班级只在管理员「课程班级」；教师 `/teacher/courses` 重定向到实时学情 |
| | `analytics` | 学生个人学情追踪：五类数据聚合（反馈/测验/考勤/预警 × 双链路） |
| | `alert` | 学情预警：四规则（连续低分/班级均分/测验得分率/缺勤率），session+lesson 双链路检测，触发即实时推送学生 |
| 辅助 | `stat` / `admin` | 纯统计计算；管理员控制台（用户/班级/课程/统计周期） |

### 关键约定

- **错误码段**：10xxx 通用 · 11xxx 短信 · 12xxx OAuth · 13–15xxx 旧课堂流程 · 16xxx 课表导入 · 17xxx 当堂课 · 18xxx 签到 · 19xxx 测验 · 20xxx 笔记 · 21xxx 课堂互动 · 22xxx 统一身份认证登录
- **表结构三处同步**：`internal/model/models.go` + `cmd/server` 的 AutoMigrate + `../数据库脚本/schema/001_init.sql`（新表配套 `数据库脚本/seed/` 演示数据）
- **课堂锚点**：扩展模块统一挂课表课堂 `live_lesson`；花名册按「同学期 + 星期 + 开始时间 + 课程名」课表匹配推导，不依赖教务选课接口；旧 `class_session` 流程保留不再扩展
- **周次权威源**：逐堂接口的官方 `weekIndex` > 文本 weekText > 日期推算（weekText 表达不了组↔时段的覆盖关系）
- **虚拟时钟**（测试/演示辅助）：`internal/pkg/vclock` 可把「现在」固定到课表时段，当堂课/签到/测验由课表驱动、无需伪造数据。管理端 `PUT /api/v1/admin/settings/virtual-now` 运行时设置（空串恢复），或启动时 `CM_VIRTUAL_NOW="YYYY-MM-DD HH:MM"`；重启自动恢复真实时钟。仅影响业务墙钟判定（上课窗口/周次/签到期限），不影响 JWT、WS 心跳
- **测试**：每包 sqlite 内存单测（`*_test.go`），`go test ./...` 可作为提交前检查

> 说明：公开仓库移除了开发期的接口抓包诊断工具（`cmd/ustcprobe`、`抓包.bat`）以及运行时生成的抓包文件。它们不属于系统运行所需的主要代码；若需要排查真实学校的课表接口，请自行基于 `internal/ustc` 编写诊断程序，并注意不要提交任何个人课表数据。

## frontend

```text
frontend/src/
├── api/http.js        # axios 单例：Bearer 注入 + 信封解包（视图直接 http.get/post）
├── stores/            # Pinia：auth（含学号登录）/ theme（明暗主题）
├── router/index.js    # 路由 + 角色守卫（meta.role）
├── layouts/           # StudentLayout：宽屏复用桌面侧栏，窄屏 Vant 底栏；两条都接 notify ws
│                      # DeskLayout：教师/管理员侧栏 + notify ws，cm-notify 事件分发
├── components/        # BrandMark / CodeSendBtn / CountUp / EmptyState / KpiCard / PageHead / DanmakuOverlay
├── views/
│   ├── student/       # 学情(反馈+签到+测验入口) / 课表 / 互动(弹幕提问) / 笔记 / 我的学情 / 测验答题
│   ├── teacher/       # 实时学情(弹幕+签到) / 我的课堂 / 历史查询 / 课后讨论 / 随堂测验 / 笔记共享 / 学情预警
│   ├── admin/         # 用户 / 统计周期 / 课程班级
│   └── oauth · login · profile · 403
└── styles/base.css    # CSS 变量 + Element/Vant 主题覆盖 + 明暗双主题
```

### WebSocket 通道

| 端点 | 用途 | 使用方 |
| --- | --- | --- |
| `/api/v1/ws?session_id=` | 旧开课流程讨论 | 旧 Discuss（API 保留） |
| `/api/v1/lesson-ws?lesson_id=` | 课表课堂弹幕/提问 | 学生互动页、教师实时学情与课后讨论 |
| `/api/v1/notify/ws?token=` | 全局按用户推送（lesson_end / attendance_open / quiz_start / alert_new / attendance_signed） | StudentLayout、DeskLayout |

## 本地运行

```bash
# 1. 建库导种子（顺序见 ../数据库脚本/README.md：001_init → seed 001..005）
# 2. 后端（先在 configs/config.yaml 填 mysql 密码）
cd backend && go test ./... && go run ./cmd/server   # :8080
# 3. 前端
cd frontend && npm install && npm run dev             # :5173，/api 代理到 8080
```

演示账号见 `../数据库脚本/README.md`。密码登录用 `Pass123456`：管理员 `A1001`，课表教师 `T8001`，种子学生 `2023001`。统一身份认证登录属于可选的真实集成功能，需要校园网和统一身份认证可用；演示直接使用种子账号即可。真实登录产生的课表只写入本机数据库，不要提交到仓库。
