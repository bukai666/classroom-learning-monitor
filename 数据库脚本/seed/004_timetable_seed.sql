-- 在 001/002/003 之后执行。
-- 虚构演示课表（2026-2027-1 学期，第 1 周从 2026-08-31 开始）：
--   1. 演示教师账号（登录名 T8001-T8006，密码 Pass123456）
--   2. 对应课程与授课关系
--   3. 教师与软件2301班学生的课表（timetable_entry）
-- 人物、课程时间与上课地点均为示例数据，不对应任何真实个人或真实课表。
-- 2026-09-22（周二）为第 4 教学周，可用于截图与演示。
-- 可重复执行（NOT EXISTS 幂等）。

SET NAMES utf8mb4;
USE prose_class_monitor;

-- ---------- 演示教师 ----------
-- 教师账号：登录名 T80xx，与 sys_user.name 精确匹配课表 teacher_name
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8001', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '林知远', 40, '男', '13800000801', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8001');
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8002', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '沈书瑶', 38, '女', '13800000802', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8002');
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8003', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '顾清和', 36, '男', '13800000803', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8003');
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8004', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '陆明哲', 42, '男', '13800000804', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8004');
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8005', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '苏婉宁', 35, '女', '13800000805', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8005');
INSERT INTO sys_user (role, login_name, password_hash, name, age, gender, phone, status)
SELECT 'teacher', 'T8006', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '程景行', 45, '男', '13800000806', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_user WHERE login_name = 'T8006');

INSERT INTO staff_profile (user_id, staff_no)
SELECT id, login_name FROM sys_user WHERE login_name IN ('T8001','T8002','T8003','T8004','T8005','T8006')
AND NOT EXISTS (SELECT 1 FROM staff_profile sp WHERE sp.user_id = sys_user.id);

-- ---------- 课程与授课关系 ----------
INSERT INTO course (name, description)
SELECT '算法设计与分析', '演示课程：分治、动态规划与复杂度分析' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '算法设计与分析');
INSERT INTO course (name, description)
SELECT '高级软件工程', '演示课程：需求、架构与敏捷迭代' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '高级软件工程');
INSERT INTO course (name, description)
SELECT '软件体系结构', '演示课程：架构风格与质量属性' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '软件体系结构');
INSERT INTO course (name, description)
SELECT '软件测试方法和技术', '演示课程：黑盒、白盒与自动化测试' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '软件测试方法和技术');
INSERT INTO course (name, description)
SELECT '深度学习实践', '演示课程：神经网络与工程实践' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '深度学习实践');
INSERT INTO course (name, description)
SELECT '数据仓库与数据挖掘', '演示课程：数据建模与挖掘方法' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '数据仓库与数据挖掘');
INSERT INTO course (name, description)
SELECT '新时代中国特色社会主义理论与实践', '演示课程：专题研讨' WHERE NOT EXISTS (SELECT 1 FROM course WHERE name = '新时代中国特色社会主义理论与实践');

INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name = '算法设计与分析' WHERE u.login_name = 'T8001'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);
INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name IN ('高级软件工程','深度学习实践') WHERE u.login_name = 'T8002'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);
INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name = '软件体系结构' WHERE u.login_name = 'T8003'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);
INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name = '软件测试方法和技术' WHERE u.login_name = 'T8004'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);
INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name = '数据仓库与数据挖掘' WHERE u.login_name = 'T8005'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);
INSERT INTO teacher_course (teacher_user_id, course_id)
SELECT u.id, c.id FROM sys_user u JOIN course c ON c.name = '新时代中国特色社会主义理论与实践' WHERE u.login_name = 'T8006'
AND NOT EXISTS (SELECT 1 FROM teacher_course tc WHERE tc.teacher_user_id = u.id AND tc.course_id = c.id);

-- ---------- 课表（教师 + 软件班全体学生） ----------
-- 虚构示例时段（weekday: 1=周一…7=周日；节次按 13 节制时刻）
INSERT INTO timetable_entry
  (user_id, semester, source, course_name, teacher_name, place, weekday, start_hm, end_hm, period_start, period_end, weeks)
SELECT u.id, '2026-2027-1', 'ustc', t.course_name, t.teacher_name, t.place, t.weekday, t.start_hm, t.end_hm, t.period_start, t.period_end, t.weeks
FROM (
  SELECT '算法设计与分析' course_name, '林知远' teacher_name, '东区教学楼 A201' place, 2 weekday, '14:00' start_hm, '16:40' end_hm, 6 period_start, 8 period_end, '2~5,7~12' weeks
  UNION ALL SELECT '算法设计与分析', '林知远', '东区计算机楼 305 机房', 2, '18:30', '21:30', 11, 13, '7~13'
  UNION ALL SELECT '算法设计与分析', '林知远', '东区教学楼 A201', 3, '09:45', '12:10', 3, 5, '2~5,7~13'
  UNION ALL SELECT '高级软件工程', '沈书瑶', '东区教学楼 A305', 2, '09:45', '12:10', 3, 5, '2~5,7~12'
  UNION ALL SELECT '高级软件工程', '沈书瑶', '东区教学楼 A305', 4, '09:45', '12:10', 3, 5, '2~4,6~11'
  UNION ALL SELECT '软件体系结构', '顾清和', '东区教学楼 A201', 1, '09:45', '12:10', 3, 5, '2~5,7~16'
  UNION ALL SELECT '软件体系结构', '顾清和', '东区计算机楼 305 机房', 4, '18:30', '21:30', 11, 13, '9~14'
  UNION ALL SELECT '软件体系结构', '顾清和', '东区教学楼 A201', 5, '08:00', '09:35', 1, 2, '2~3,6~7'
  UNION ALL SELECT '软件测试方法和技术', '陆明哲', '东区计算机楼 305 机房', 3, '18:30', '21:30', 11, 13, '10~14'
  UNION ALL SELECT '软件测试方法和技术', '陆明哲', '东区教学楼 A305', 4, '14:00', '16:40', 6, 8, '7~13'
  UNION ALL SELECT '软件测试方法和技术', '陆明哲', '东区教学楼 A305', 5, '09:45', '12:10', 3, 5, '7~13'
  UNION ALL SELECT '深度学习实践', '沈书瑶', '东区教学楼 A305', 2, '14:00', '16:40', 6, 8, '13~17'
  UNION ALL SELECT '深度学习实践', '沈书瑶', '东区计算机楼 305 机房', 3, '14:00', '17:00', 6, 9, '14~17'
  UNION ALL SELECT '深度学习实践', '沈书瑶', '东区教学楼 A305', 4, '09:45', '12:10', 3, 5, '14~17'
  UNION ALL SELECT '数据仓库与数据挖掘', '苏婉宁', '东区教学楼 A201', 1, '19:00', '21:25', 11, 13, '2~5,7~10'
  UNION ALL SELECT '数据仓库与数据挖掘', '苏婉宁', '东区计算机楼 305 机房', 3, '15:40', '17:00', 8, 9, '2~5,7~11'
  UNION ALL SELECT '新时代中国特色社会主义理论与实践', '程景行', '东区教学楼 A201', 1, '14:00', '16:40', 6, 8, '8~16'
) t
JOIN sys_user u ON (
  (u.role = 'teacher' AND u.login_name IN ('T8001','T8002','T8003','T8004','T8005','T8006')
   AND u.name = t.teacher_name)
  OR u.id IN (SELECT user_id FROM student_profile)
)
WHERE NOT EXISTS (
  SELECT 1 FROM timetable_entry te
  WHERE te.user_id = u.id AND te.semester = '2026-2027-1'
    AND te.weekday = t.weekday AND te.start_hm = t.start_hm AND te.course_name = t.course_name
);
