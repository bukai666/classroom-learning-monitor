# 课堂学情监控管理系统 · 软件需求规格说明书（SRS）

| 项目 | 内容 |
| --- | --- |
| 文档名称 | 课堂学情监控管理系统软件需求规格说明书 |
| 文档版本 | V1.0 |
| 状态 | 已确认 |
| 对应 PRD | `文档/PRD-产品需求规格说明书.md` |
| 依据 | 已确认技术栈 Vue + Go + MySQL |

本文档规定实现必须满足的软件需求：架构、模块、接口、数据、权限、非功能与验收方法。页面文案与业务口径以 PRD 为准。若冲突，业务口径服从 PRD，实现方式服从本文档。

读法：本文是实现规格（可查找的事实）。业务为什么这样做见 PRD。操作见 [用户使用手册.md](./用户使用手册.md)。部署见 [系统安装调试手册.md](./系统安装调试手册.md)。预警设计见 [新增业务模块说明文档.md](./新增业务模块说明文档.md)。

---

## 1. 引言

### 1.1 目的

为前端、后端、数据库脚本、测试与安装手册提供同一套可实现规格，避免各端对“当前时段、统计口径、三种登录、导出、预警”理解不一致。

### 1.2 范围

本系统名称：**课堂学情监控管理系统**。范围覆盖 PRD 中的 P0 / P1 / P2。交付形态为可本地编译运行的 Web 系统：Vue 单页应用 + Go HTTP API + MySQL。

### 1.3 定义与缩写

| 缩写 | 含义 |
| --- | --- |
| SPA | 单页应用 |
| JWT | JSON Web Token，登录凭证 |
| RBAC | 基于角色的访问控制 |
| WS | WebSocket |
| ORM | 对象关系映射（本项目使用 GORM） |
| CRUD | 增删改查 |
| xlsx | Office Open XML 电子表格 |

### 1.4 参考

- IEEE 830 软件需求规格结构（章节裁剪）

---

## 2. 总体描述

### 2.1 产品视角

```text
[学生浏览器] ──┐
[教师浏览器] ──┼── Vue SPA ── HTTPS/JSON ── Go API ── MySQL
[管理员浏览器]─┘              └── WebSocket ──┘
                                      │
                                      ├── 对象存储或本地 uploads/（讨论图片）
                                      └── 定时任务（统计切片、预警检测）
```

系统不依赖校内统一身份平台。短信与微信 / QQ 在演示环境使用**可切换 Provider**（模拟实现为默认）。

### 2.2 用户特征

| 角色 | 并发画像 | 客户端 |
| --- | --- | --- |
| 学生 | 单课堂最多约 200 | 手机浏览器 + PC |
| 教师 | 每课堂 1 人为主 | PC |
| 管理员 | 极少 | PC |

### 2.3 约束

| 约束 | 规定 |
| --- | --- |
| 前端 | Vue 3（Composition API）+ Vite |
| 后端 | Go 1.22+ |
| 数据库 | MySQL 8.0 |
| 字符集 | utf8mb4 |
| 接口风格 | REST，JSON，UTF-8 |
| 鉴权 | JWT（Authorization: Bearer） |
| 实时通道 | WebSocket，同一套 JWT |
| 禁止 | 前端写死统计结果；匿名业务接口；SQL 拼接用户输入 |

### 2.4 假设与依赖

- 开发机可安装 Node.js 20+、Go 1.22+、MySQL 8。
- 演示用种子账号密码公开写在安装手册，不用于生产。
- 模拟短信把验证码写入服务日志或返回给开发环境，正式环境换短信网关即可。

### 2.5 技术栈明细（已确认）

**前端 `源代码/frontend`**

| 用途 | 选型 |
| --- | --- |
| 框架 | Vue 3 |
| 构建 | Vite |
| 路由 | Vue Router 4 |
| 状态 | Pinia |
| HTTP | Axios |
| PC 组件 | Element Plus |
| 学生移动端组件 | Vant 4（同一工程，按路由懒加载） |
| 图表 | ECharts 5（柱状图、饼图） |
| 实时 | 原生 WebSocket 封装 |

三角色共用一个 Vue 工程，路由前缀：`/student`、`/teacher`、`/admin`、`/login`。学生路由使用移动端组件库并做 PC 居中；教师 / 管理员只用 PC 布局。

**后端 `源代码/backend`**

| 用途 | 选型 |
| --- | --- |
| HTTP | gin |
| ORM | gorm + MySQL driver |
| 配置 | viper（`config.yaml` + 环境变量） |
| 认证 | golang-jwt |
| 密码 | bcrypt |
| Excel | excelize |
| 校验 | go-playground/validator |
| 定时 | robfig/cron 或进程内 ticker |
| 日志 | zap 或 slog，请求带 request_id |
| 文件 | 本地 `uploads/`，生产可换 OSS |

**数据库**

- MySQL 8.0，库名建议 `prose_class_monitor`
- InnoDB，utf8mb4_unicode_ci
- 脚本位置：`数据库脚本/schema/`、`数据库脚本/seed/`

---

## 3. 体系结构与模块

### 3.1 逻辑模块

| 模块 | 职责 | 主要端 |
| --- | --- | --- |
| auth | 密码 / 短信 / OAuth、JWT 签发与刷新、绑定 | 全端 |
| user | 三类用户资料与管理员 CRUD | 管理端 |
| org | 班级、课程、教师授课关系 | 管理 / 教师 |
| session | 课堂会话开结课、当前课 | 教师 / 学生 |
| feedback | 表情提交、有效分查询 | 学生 |
| stat | 周期切分、四项指标、当前时段、历史列表 | 教师 |
| export | 历史结果 xlsx | 教师 |
| discuss | 文字 / 图片消息、WS 推送 | 师生 |
| config | 统计周期等系统参数 | 管理员 |
| alert | 预警规则、检测、记录、已读 | 教师 / 学生 |
| file | 图片上传与访问鉴权 | 师生 |

### 3.2 后端目录建议

```text
源代码/backend/
├── cmd/server/          # 入口
├── internal/
│   ├── auth/
│   ├── user/
│   ├── org/
│   ├── session/
│   ├── feedback/
│   ├── stat/
│   ├── discuss/
│   ├── alert/
│   ├── configx/
│   ├── middleware/      # JWT、RBAC、CORS、限流
│   └── pkg/             # 错误码、分页、响应
├── configs/
└── uploads/
```

### 3.3 前端目录建议

```text
源代码/frontend/
├── src/
│   ├── views/student|teacher|admin|auth/
│   ├── api/
│   ├── stores/
│   ├── router/
│   └── components/      # 表情选择、统计卡片、图表
```

### 3.4 运行时进程

1. `frontend` 开发服务器或 Nginx 静态资源  
2. `backend` 单一进程：HTTP + WS + 定时任务  
3. `mysqld`

不强制拆微服务。

---

## 4. 功能需求（软件级）

编号规则：`FR-<模块>-<序号>`。每条必须可测试。

### 4.1 认证 FR-AUTH

| ID | 需求 | 优先级 |
| --- | --- | --- |
| FR-AUTH-01 | 支持 `password`：学号或工号 + 密码 | P0 |
| FR-AUTH-02 | 支持 `sms`：手机号 + 6 位验证码 | P0 |
| FR-AUTH-03 | 支持 `wechat`、`qq` 授权登录与账号绑定 | P0 |
| FR-AUTH-04 | 登录成功返回 access_token、refresh_token、角色、用户摘要 | P0 |
| FR-AUTH-05 | 除登录、发验证码、OAuth 回调、健康检查外，业务 API 必须带有效 JWT | P0 |
| FR-AUTH-06 | 角色与路径不一致返回 403 | P0 |
| FR-AUTH-07 | 登出使 refresh 失效（access 短过期） | P0 |
| FR-AUTH-08 | 密码使用 bcrypt，cost ≥ 10 | P0 |
| FR-AUTH-09 | 短信：60 秒内同一手机不可重复发送；验证码 5 分钟有效；错误不超过 5 次作废 | P0 |
| FR-AUTH-10 | Provider 可配置 `mock` / `real`，默认 mock | P0 |

### 4.2 用户 FR-USER

| ID | 需求 |
| --- | --- |
| FR-USER-01 | 管理员对学生、教师、管理员 CRUD，字段覆盖 PRD 3.2 |
| FR-USER-02 | 学号、教师工号、管理员工号全局唯一 |
| FR-USER-03 | 删除自己或删除最后一名启用管理员必须失败 |
| FR-USER-04 | 学生按学号 / 姓名 / 班级筛选；教师 / 管理员按工号 / 姓名筛选 |
| FR-USER-05 | 列表分页，默认 10 条 |
| FR-USER-06 | 新建账号默认随机或指定初始密码，状态启用 |

### 4.3 组织与课堂 FR-ORG / FR-SES

| ID | 需求 |
| --- | --- |
| FR-ORG-01 | 班级：年级、名称、专业 |
| FR-ORG-02 | 课程：名称、授课教师 |
| FR-ORG-03 | 教师与课程多对多（一名教师多门课） |
| FR-SES-01 | 课堂会话含 course_id、class_id、start_at、end_at、status |
| FR-SES-02 | 教师将会话置为 `ongoing` 后，该班学生可见 |
| FR-SES-03 | `ended` 后禁止反馈与发新讨论（历史消息只读） |
| FR-SES-04 | 同一班级同一时刻最多一个 `ongoing` |

### 4.4 反馈 FR-FB

| ID | 需求 |
| --- | --- |
| FR-FB-01 | 学生提交 score ∈ {1,2,3,4,5,6} 到当前 ongoing 会话 |
| FR-FB-02 | 同一学生同一统计时段仅保留最后一条有效分（可用 upsert） |
| FR-FB-03 | 提交写入时段 ID，便于统计与预警 |
| FR-FB-04 | 非本班或无 ongoing 返回业务错误 |

### 4.5 统计 FR-STAT

| ID | 需求 |
| --- | --- |
| FR-STAT-01 | 系统参数 `stat_period_minutes` ∈ [5,10] 整数 |
| FR-STAT-02 | 会话开始后按周期生成 `stat_window`：window_start、window_end |
| FR-STAT-03 | 窗口结束或教师查询当前窗时，计算：submit_count、cnt_1…cnt_6、avg、variance |
| FR-STAT-04 | 方差口径与 PRD 4.3 一致（总体方差；n=1 为 0；n=0 空） |
| FR-STAT-05 | 当前窗结果单独接口，供教师首页 |
| FR-STAT-06 | 历史按 `start_at` 范围与 `course_name` 模糊或精确组合筛选 |
| FR-STAT-07 | 教师只能访问自己授课的 course_id |
| FR-STAT-08 | 修改周期只影响尚未创建的下一窗 |

### 4.6 导出 FR-EXP

| ID | 需求 |
| --- | --- |
| FR-EXP-01 | `GET` 导出与列表同一套 filter |
| FR-EXP-02 | 生成 xlsx，中文表头，含课程、班级、上课时间、时段、四项指标、六段人数 |
| FR-EXP-03 | Content-Disposition 附件名含日期 |

### 4.7 讨论 FR-DIS

| ID | 需求 |
| --- | --- |
| FR-DIS-01 | 文字消息 content 1–500 字 |
| FR-DIS-02 | 图片：先上传得 file_id，再发 type=image |
| FR-DIS-03 | 图片 jpeg/png/webp，单张 ≤ 5MB |
| FR-DIS-04 | 拉取历史分页，按 id 升序 |
| FR-DIS-05 | 新消息经 WS 推给该 session 房间内师生 |
| FR-DIS-06 | 核心发送 / 拉取接口 P95 < 1s（本机局域网、200 人量级数据） |

### 4.8 配置 FR-CFG

| ID | 需求 |
| --- | --- |
| FR-CFG-01 | 管理员读写统计周期 |
| FR-CFG-02 | 非法周期返回 400 |

### 4.9 预警 FR-ALT（P1）

| ID | 需求 |
| --- | --- |
| FR-ALT-01 | 规则类型至少两种：`student_low_streak`（连续 N 窗分数 ≤ T）、`class_avg_low`（窗均分 < M） |
| FR-ALT-02 | 规则含 course_id 或 session 级、阈值、启用开关 |
| FR-ALT-03 | 每窗统计完成后异步检测 |
| FR-ALT-04 | 命中则写 alert_record，同一学生同一规则冷却 K 窗（默认 2）不重复刷屏 |
| FR-ALT-05 | 教师分页查看、标记 read / handled |
| FR-ALT-06 | 学生只能读与自己相关的、已脱敏文案 |

---

## 5. 外部接口

### 5.1 约定

- Base URL：`/api/v1`
- 成功：`{ "code": 0, "message": "ok", "data": ... }`
- 失败：`code != 0`，HTTP 用 400/401/403/404/409/500 之一
- 时间：ISO8601，时区 Asia/Shanghai
- 分页：`page` 从 1，`page_size` 默认 10，最大 100；列表 `data: { items, total }`

**错误码（节选）**

| code | 含义 |
| --- | --- |
| 0 | 成功 |
| 10001 | 未登录或 token 无效 |
| 10003 | 无权限 |
| 11001 | 验证码错误 / 过期 |
| 12001 | 学号或工号重复 |
| 13001 | 无进行中课堂 |
| 13002 | 分数非法 |
| 14001 | 周期非法 |
| 15001 | 文件类型或大小非法 |

### 5.2 REST 一览

**认证**

| 方法 | 路径 | 说明 | 鉴权 |
| --- | --- | --- | --- |
| POST | `/auth/login/password` | 账号密码 | 无 |
| POST | `/auth/sms/send` | 发验证码 | 无 |
| POST | `/auth/login/sms` | 短信登录 | 无 |
| GET | `/auth/oauth/{wechat\|qq}/url` | 获取授权 URL | 无 |
| GET | `/auth/oauth/{wechat\|qq}/callback` | 回调 | 无 |
| POST | `/auth/oauth/bind` | 绑定已有账号 | 临时票或 JWT |
| POST | `/auth/refresh` | 刷新 | refresh |
| POST | `/auth/logout` | 登出 | JWT |
| GET | `/auth/me` | 当前用户 | JWT |

**用户（管理员）**

| 方法 | 路径 |
| --- | --- |
| GET | `/admin/users?role=student\|teacher\|admin` |
| POST | `/admin/users` |
| PUT | `/admin/users/{id}` |
| DELETE | `/admin/users/{id}` |

**组织与课堂**

| 方法 | 路径 | 角色 |
| --- | --- | --- |
| GET/POST/PUT/DELETE | `/admin/classes`、`/admin/courses` | 管理员 |
| GET | `/teacher/courses` | 教师 |
| GET/POST | `/teacher/sessions` | 教师 |
| POST | `/teacher/sessions/{id}/start` `/end` | 教师 |
| GET | `/student/current-session` | 学生 |

**学情**

| 方法 | 路径 | 角色 |
| --- | --- | --- |
| POST | `/student/feedbacks` body:`{ "score": 1-6 }` | 学生 |
| GET | `/student/feedbacks/me` | 学生 |
| GET | `/teacher/stats/current` | 教师 |
| GET | `/teacher/stats/history?from=&to=&course_name=` | 教师 |
| GET | `/teacher/stats/history/export` 同上 query | 教师 |

**讨论与文件**

| 方法 | 路径 |
| --- | --- |
| GET | `/sessions/{id}/messages?page=` |
| POST | `/sessions/{id}/messages` `{ type, content, file_id }` |
| POST | `/files` multipart |
| GET | `/files/{id}` 鉴权后输出 |

**配置与预警**

| 方法 | 路径 | 角色 |
| --- | --- | --- |
| GET/PUT | `/admin/settings/stat-period` `{ minutes }` | 管理员 |
| GET/POST/PUT | `/teacher/alert-rules` | 教师 |
| GET | `/teacher/alerts` | 教师 |
| POST | `/teacher/alerts/{id}/status` `{ status }` | 教师 |
| GET | `/student/alerts` | 学生 |

### 5.3 关键请求 / 响应示例

`POST /student/feedbacks`

```json
{ "score": 4 }
```

`GET /teacher/stats/current` → `data`

```json
{
  "session_id": 12,
  "course_name": "软件工程",
  "class_name": "软件2301",
  "window_start": "2026-09-11T08:00:00+08:00",
  "window_end": "2026-09-11T08:05:00+08:00",
  "is_current": true,
  "submit_count": 3,
  "expected_count": 40,
  "score_dist": { "1": 0, "2": 1, "3": 0, "4": 1, "5": 0, "6": 1 },
  "avg": 4.00,
  "variance": 2.67
}
```

### 5.4 WebSocket

- URL：`/ws?token=` 或 Sec-WebSocket 前先 HTTP 升级并校验 JWT  
- 客户端发送：`{ "action": "join", "session_id": 12 }`  
- 服务端推送：

```json
{ "event": "discuss.message", "data": { "id": 1, "session_id": 12, "..." } }
{ "event": "stat.updated", "data": { "session_id": 12 } }
{ "event": "alert.created", "data": { "id": 9 } }
```

教师收到 `stat.updated` 后重新拉 `stats/current`。不强制把整表统计塞进 WS。

### 5.5 前端路由（软件约束）

| 路径 | 角色 | 对应 PRD 页面 |
| --- | --- | --- |
| `/login` | 匿名 | 三种登录 |
| `/student/feedback` | 学生 | 6 档表情 |
| `/student/discuss` | 学生 | 讨论 |
| `/student/alerts` | 学生 | 个人预警 |
| `/teacher/dashboard` | 教师 | 实时学情默认首页 |
| `/teacher/history` | 教师 | 查询导出 |
| `/teacher/discuss` | 教师 | 讨论 |
| `/teacher/alerts` | 教师 | 预警 |
| `/teacher/sessions` | 教师 | 开课 |
| `/admin/users` | 管理员 | 用户 |
| `/admin/settings` | 管理员 | 周期 |
| `/admin/org` | 管理员 | 课程班级 |

路由守卫：无 token → `/login`；角色不匹配 → 403 页。

---

## 6. 数据需求

### 6.1 实体关系（逻辑）

```text
sys_user 1──1 student_profile
sys_user 1──1 teacher_profile
sys_user 1──1 admin_profile
sys_user 1──N oauth_binding
class 1──N student_profile
teacher_profile N──N course
course 1──N class_session
class 1──N class_session
class_session 1──N stat_window
class_session 1──N discuss_message
student_profile + stat_window → feedback（唯一）
alert_rule → course / teacher
alert_record → rule + student + window
sys_setting（kv）
```

### 6.2 表结构

以下为逻辑表，物理 SQL 在 `数据库脚本/schema/` 落地时保持字段语义一致。主键均为 `BIGINT` 自增，另含 `created_at`、`updated_at`；需软删的表含 `deleted_at`。

#### sys_user

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | BIGINT | PK | 编号 |
| role | VARCHAR(16) | NOT NULL | student / teacher / admin |
| login_name | VARCHAR(64) | UNIQUE | 学生=学号，其余=工号 |
| password_hash | VARCHAR(255) | NOT NULL | bcrypt |
| name | VARCHAR(64) | NOT NULL | 姓名 |
| age | INT | NOT NULL | 年龄 |
| gender | VARCHAR(8) | NOT NULL | 男 / 女 |
| phone | VARCHAR(20) | UNIQUE | 联系方式 |
| status | TINYINT | 默认 1 | 1 启用 0 停用 |

#### student_profile

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| user_id | BIGINT PK/FK | 对 sys_user |
| student_no | VARCHAR(64) UNIQUE | 与 login_name 一致 |
| grade | VARCHAR(32) | 年级 |
| class_id | BIGINT FK | 班级 |
| major | VARCHAR(64) | 专业 |

教师 / 管理员资料表可仅存 `user_id`、`staff_no`，其余字段已在 `sys_user`。

#### class

| 字段 | 说明 |
| --- | --- |
| id | PK |
| grade | 年级 |
| name | 班级名 |
| major | 专业 |
| UNIQUE(grade, name) | 防重 |

#### course / teacher_course

- course：id, name, description  
- teacher_course：teacher_user_id, course_id, UNIQUE(teacher, course)

#### class_session

| 字段 | 说明 |
| --- | --- |
| id | PK |
| course_id | FK |
| class_id | FK |
| teacher_user_id | FK |
| start_at / end_at | 上课时间 |
| status | pending / ongoing / ended |
| period_minutes_snapshot | 开课时复制当时周期，避免中途改参搅乱本课已切窗口 |

#### stat_window

| 字段 | 说明 |
| --- | --- |
| id | PK |
| session_id | FK |
| seq | 本课第几个窗，从 1 |
| window_start / window_end | 闭开或闭闭需在实现中统一，建议 [start, end) |
| submit_count, cnt_1..cnt_6, avg, variance | 可空，未结算为 NULL |
| settled | 是否已冻结 |

当前窗：`settled=0` 且时间落在 [start, end) 的一行；若还没有行，首次访问时按开课时间切出来。

#### feedback

| 字段 | 说明 |
| --- | --- |
| id | PK |
| session_id | FK |
| window_id | FK |
| student_user_id | FK |
| score | TINYINT 1–6 |
| UNIQUE(window_id, student_user_id) | 保证一时段一生一分 |

#### discuss_message / upload_file

- message：session_id, sender_user_id, type(text/image), content, file_id, created_at  
- file：uploader_id, mime, size, storage_path, created_at

#### sms_code / oauth_binding / refresh_token

支撑三种登录。sms_code 存 phone, code_hash, expire_at, used。oauth_binding 存 provider, openid, user_id。

#### sys_setting

| key | value 示例 |
| --- | --- |
| stat_period_minutes | 5 |

#### alert_rule

| 字段 | 说明 |
| --- | --- |
| id | PK |
| teacher_user_id | 创建者 |
| course_id | 作用课程 |
| type | student_low_streak / class_avg_low |
| threshold_score | T 或 M |
| streak_n | N，仅连续低分用 |
| cooldown_windows | 默认 2 |
| enabled | 0/1 |

#### alert_record

| 字段 | 说明 |
| --- | --- |
| id | PK |
| rule_id | FK |
| session_id / window_id | 触发上下文 |
| student_user_id | 可空（班级均分预警） |
| reason | 可读说明 |
| status | unread / read / handled |
| UNIQUE 建议 | (rule_id, window_id, student_user_id) 防重复插入 |

### 6.3 索引

- feedback(session_id, window_id)  
- feedback(student_user_id, session_id)  
- class_session(teacher_user_id, start_at)  
- class_session(course_id, start_at)  
- discuss_message(session_id, id)  
- alert_record(teacher 经 rule 关联, status, created_at)

### 6.4 种子数据最低集

| 数据 | 要求 |
| --- | --- |
| 账号 | 学生 ≥ 3、教师 1、管理员 1，密码写入手册 |
| 班级课程 | 至少 1 班 1 课 |
| 会话 | 1 个可立即 start 的会话或已 ongoing |
| 学情 | 若干不同分数，保证图表非空 |
| 讨论 | 文字 + 图片各至少 1 |
| 预警 | 1 条规则 + 1 条记录（或可用低分种子触发） |

---

## 7. 统计与预警算法

### 7.1 窗口切分

开课时刻 \(T_0\)，周期 \(P\) 分钟。第 \(k\) 窗（k 从 0）：

\([T_0+kP,\ T_0+(k+1)P)\)

结课时间截断最后一窗的 end。改周期不回溯已生成窗。

### 7.2 指标

对窗内 feedback 去重后的 score 集合 \(\{x_i\}_{1..n}\)：

- submit_count = n  
- cnt_s = # { x | x = s }  
- avg = round(sum/n, 2)，n=0 则 NULL  
- variance = 0（n=1）；n≥2 时 round(\(\frac{1}{n}\sum(x_i-mean)^2\), 2)

结算：窗结束后冻结写入 stat_window，此后该窗反馈不改历史（迟到提交只进当前未结算窗）。

### 7.3 预警

**student_low_streak：** 该生在本课最近 N 个**已结算**窗均有提交且 score≤T。  
**class_avg_low：** 刚结算窗 avg 非空且 avg < M。  
冷却：同一 rule + 同一学生（或班级规则的 session）在最近 cooldown 个窗已有未撤销记录则跳过。

---

## 8. 权限与安全

### 8.1 RBAC

中间件：`MustAuth` → `MustRole(student|teacher|admin)` → 资源级校验（课是否属于该教师、学生是否本班）。

| 资源 | 学生 | 教师 | 管理员 |
| --- | --- | --- | --- |
| 自己的反馈 | 写当前窗 / 读自己 | 读本课聚合 | 无业务入口 |
| 他人单条分数 | 否 | 预警与名单需要时可见学号姓名+分 | 否 |
| 历史导出 | 否 | 本课 | 否 |
| 用户 CRUD | 否 | 否 | 是 |
| 周期 | 否 | 否 | 是 |
| 讨论 | 本课 | 本课 | 否 |

### 8.2 安全需求

| ID | 要求 |
| --- | --- |
| SR-01 | 业务禁止匿名 |
| SR-02 | 密码哈希存储 |
| SR-03 | JWT 有效期建议 access 2h，refresh 7d |
| SR-04 | 水平越权：改 URL 中的 session_id / user_id 必须 403 |
| SR-05 | 上传目录不可执行，下载需鉴权 |
| SR-06 | 管理接口防 CSRF：SPA + JWT 放 Authorization，不依赖 Cookie 作为唯一凭证 |
| SR-07 | SQL 全部参数化 |
| SR-08 | 接口限流：发短信、登录按 IP+账号 |

---

## 9. 非功能需求

| ID | 类别 | 指标 | 验证建议 |
| --- | --- | --- | --- |
| NFR-01 | 并发 | 200 在线 | 压测：200 连接登录 + 反馈 + 拉消息 |
| NFR-02 | 时延 | 讨论发送 / 历史拉取 / 当前统计 GET 的 P95 < 1s | 本机或局域网，数据量约单课 200 人、消息数千 |
| NFR-03 | 容量 | 单课 200 学生、单窗 200 条反馈 | 表有索引 |
| NFR-04 | 可用 | 后端进程挂掉后重启可恢复；进行中窗不丢已提交反馈 | 反馈先落库 |
| NFR-05 | 兼容 | Chrome / Edge 近两版本；学生 375px 可用 | 手工 |
| NFR-06 | 可部署 | 按安装手册导入 SQL 后前后端可启动 | 手册与脚本同步 |
| NFR-07 | 可维护 | 关键业务中文注释；配置不写死在代码 | 评审看目录 |
| NFR-08 | 演示 | 周期默认 5；开发可设 `STAT_PERIOD_OVERRIDE_SECONDS` 缩短演示等待，**不得**让默认生产值超出 5–10 分钟 | 配置项 |

图表渲染属前端，不计入 1 秒接口时延，但首屏统计接口仍受 NFR-02 约束。

---

## 10. 用例规约（摘要）

### UC-01 学生提交学情

1. 学生登录 → GET current-session → 选分 → POST feedbacks。  
2. 扩展：无课堂 → 提示。重复提交 → 覆盖。  
3. 后置：feedback 一行；可选 WS 通知教师刷新。

### UC-02 教师看当前时段

1. 教师登录 → 默认 dashboard → GET stats/current。  
2. 前端渲染数字、表情、ECharts bar/pie。  
3. 定时或 WS 触发重新拉取。

### UC-03 历史查询导出

1. 填 from/to、course_name → GET history → GET export 下载 xlsx。

### UC-04 讨论发图

1. POST /files → POST messages type=image → WS 广播。

### UC-05 管理员改周期

1. PUT stat-period minutes=8 → 新开课快照为 8。

### UC-06 预警触发

1. 窗结算 → 检测规则 → INSERT alert_record → WS alert.created → 教师列表可见。

---

## 11. 部署与配置

### 11.1 环境变量 / 配置项

| 键 | 含义 | 示例 |
| --- | --- | --- |
| APP_PORT | API 端口 | 8080 |
| MYSQL_USER / MYSQL_PASSWORD | 数据库账密 | 也可写在 `源代码/backend/configs/config.yaml` 的 `mysql.user` / `mysql.password` |
| MYSQL_HOST / MYSQL_PORT / MYSQL_DATABASE | 连接信息 | 默认 `127.0.0.1:3306` / `prose_class_monitor` |
| JWT_SECRET | 签名密钥 | 随机长串 |
| AUTH_SMS_PROVIDER | mock / aliyun | mock |
| AUTH_OAUTH_PROVIDER | mock / official | mock |
| UPLOAD_DIR | 图片目录 | ./uploads |
| CORS_ORIGINS | 前端源 | http://localhost:5173 |
| STAT_PERIOD_OVERRIDE_SECONDS | 仅开发演示 | 空 |

前端 `.env`：`VITE_API_BASE=http://localhost:8080/api/v1`，`VITE_WS_BASE=ws://localhost:8080/ws`。

### 11.2 启动顺序

1. 创建库并执行 schema、seed  
2. 启动 backend  
3. 启动 frontend  
4. 用种子账号验收 UC-01～06  

细节写入 `文档/系统安装调试手册.md`（实现后补命令）。

---

## 12. 接口与模块对交付物的追溯

| 交付物 | 本 SRS 对应 |
| --- | --- |
| 源代码 frontend/backend | 第 2.5、3、5、8 章 |
| 数据库脚本 | 第 6 章 |
| 用户手册 | 第 5.5 路由 + PRD 流程 |
| 安装手册 | 第 11 章 |
| 新增模块说明 | 第 4.9、6.2 alert_*、7.3 |
| 界面说明 | PRD 第 12 章 |

---

## 13. 待实现时的设计决策（已拍板）

1. 单库单后端，不用 Redis（200 人可用内存维护 WS 房间）。  
2. 统计可“查询时计算当前未结算窗 + 结束时落库”，避免只靠前端加总。  
3. 第三方登录默认 mock：点击后跳转本站回调页并绑定演示 openid。  
4. ~~拓展模块固定为学情预警，不再并列做签到 / 测验。~~（V2.0 修订：扩展模块落地为七件套——签到考勤、随堂测验、学生学情历史追踪、教师课程班级管理、课堂实时提问/弹幕、学情预警（增强）、笔记共享，详见《新增业务模块说明文档》。）  
5. 学生端不做独立小程序工程，以 Vue 响应式 H5 满足移动端浏览器。  
6. （V2.0）扩展模块统一以课表课堂 live_lesson 为锚点：花名册按“同学期+星期+开始时间+课程名”的课表匹配推导；旧 class_session 流程保留但不扩展。  
7. （V2.0）学生端支持可选的“学号登录”：以统一身份认证（与课表导入同一套账密）直登，本地无账号则自动开通并回填课表；本地密码与邮箱/微信/QQ 绑定能力保留。

---

## 14. 修订记录

| 版本 | 日期 | 说明 |
| --- | --- | --- |
| V1.0 | 2026-09-11 | 首版：Vue3 + Gin/GORM + MySQL8；REST/WS；表结构与统计 / 预警算法 |
| V2.0 | 2026-09-22 | 扩展七模块（签到/测验/学情追踪/课程班级/弹幕提问/预警增强/笔记共享）；新增学号登录（USTC 统一认证）；错误码段 18xxx-22xxx |
