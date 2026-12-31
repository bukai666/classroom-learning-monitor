# 数据库脚本

导入后即可用种子账号登录，无需手工建班级、课程和演示用户。权威来源是本目录 SQL，不是各手册里的摘录。

```text
数据库脚本/
├── schema/001_init.sql          全部建表（含 alert_rule、alert_record、邮箱验证码表）
├── seed/001_seed.sql            演示账号、班级、课程、默认预警规则
├── seed/002_demo_data.sql       可选：旧统计窗示例数据
├── seed/003_load200.sql         可选：200 个并发演示学生 L200001–L200200
├── seed/004_timetable_seed.sql  虚构演示课表（教师 T8001–T8006 + 2026-2027 学年第一学期）
└── seed/005_extension_seed.sql  扩展模块演示：历史课反馈/签到/测验/笔记/名册/预警
```

## 导入顺序

先建库，再按序号导入。PowerShell 不要用 `<` 重定向，改用 `cmd /c`。

```powershell
mysql -uroot -p -e "CREATE DATABASE IF NOT EXISTS prose_class_monitor DEFAULT CHARACTER SET utf8mb4 DEFAULT COLLATE utf8mb4_unicode_ci;"

cd <仓库根>\数据库脚本
cmd /c "mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < schema\001_init.sql"
cmd /c "mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed\001_seed.sql"
cmd /c "mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed\002_demo_data.sql"
cmd /c "mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed\004_timetable_seed.sql"
cmd /c "mysql -uroot -p prose_class_monitor --default-character-set=utf8mb4 < seed\005_extension_seed.sql"
```

`001`、`004`、`005` 是主流程演示所必需的；`002`、`003` 可选。200 人并发演示再另导 `seed/003_load200.sql`。

> 签到、测验、笔记、名册、课表课堂预警等表已并入 `schema/001_init.sql`。旧库若依赖后端 AutoMigrate 自动补列建表，`discuss_message.session_id` 的可空性和 `alert_record.teacher_note` 等字段可能不一致，建议全新导入。

完整启动见 [系统安装调试手册.md](../文档/系统安装调试手册.md)。

## 种子账号

密码一律为 `Pass123456`（`001_seed.sql` 注释与 bcrypt 哈希）。

| 角色 | 学号 / 工号 | 手机号 | 姓名 |
| --- | --- | --- | --- |
| 管理员 | `A1001` | `13800000000` | 管理员 |
| 教师 | `T1001` | `13800000002` | 王老师 |
| 学生 | `2023001` | `13800000001` | 学生甲 |
| 学生 | `2023002` | `13800000003` | 学生乙 |
| 学生 | `2023003` | `13800000004` | 学生丙 |
| 教师 | `T8001` | `13800000801` | 林知远，《算法设计与分析》 |

## 演示数据说明

- `004_timetable_seed.sql` 使用的是**虚构演示课表**：学校课程、教师姓名、教室地点和学号均为演示用途构造，不对应任何真实个人或真实课表。课表为 2026-2027 学年第一学期，第 1 周从 2026-08-31 开始；`2026-09-22` 为第 4 教学周。演示学生 `2023001` 可以查看第 4 周课表并完成反馈、签到、测验、互动等流程。
- `005_extension_seed.sql` 写入 2026-09-15（第 3 教学周）两堂已结束课堂及其反馈、签到、测验、笔记和预警记录，其中反馈数据由演示学生（`2023001` 等）提交。
- `001` 里的 `T1001` 王老师没有演示课表，不要当作课表主路径。`004` 把课表时段写入 `T8001`–`T8006` 和种子学生。
- 统一身份认证登录属于可选的真实集成功能；演示不需要它，直接使用种子账号和密码登录即可。真实学号登录后写入的课表只保存在本机数据库中，不会随仓库分发。
- `001` 还写入：班级「2023级 软件2301」、课程「软件工程」、统计周期 5 分钟、王老师的连续低分规则（阈值 2、连续 2 窗）。当前页面不再提供「创建课堂」，当堂课由 `004` 的课表时段产生。
