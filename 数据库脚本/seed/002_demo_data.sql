-- 在 001_seed.sql 之后执行。
-- 补充合理演示数据：更多学生/班级/课程、已结束课堂的学情窗、讨论、预警。
-- 密码一律 Pass123456（与 001 相同 bcrypt）。
-- 使用 10+ 号段，避免和联调临时数据冲突；可重复执行。

SET NAMES utf8mb4;
USE prose_class_monitor;

-- ---------- 清理联调残留 ----------
DELETE FROM discuss_message WHERE content LIKE 'e2e-%';
DELETE FROM discuss_message WHERE type = 'image' AND (content IS NULL OR content = '');
DELETE FROM upload_file WHERE storage_path LIKE '%e2e%' OR id NOT IN (
  SELECT file_id FROM (SELECT file_id FROM discuss_message WHERE file_id IS NOT NULL) t
);

DELETE FROM feedback WHERE student_user_id = 6;
DELETE FROM discuss_message WHERE sender_user_id = 6;
DELETE FROM alert_record WHERE student_user_id = 6;
DELETE FROM student_profile WHERE user_id = 6;
DELETE FROM oauth_binding WHERE user_id = 6;
DELETE FROM refresh_token WHERE user_id = 6;
DELETE FROM sys_user WHERE id = 6;

DELETE FROM teacher_course WHERE course_id IN (2, 3);
DELETE FROM alert_rule WHERE course_id IN (2, 3);
DELETE FROM course WHERE id IN (2, 3) AND id NOT IN (SELECT course_id FROM class_session);
DELETE FROM class WHERE id IN (2, 3) AND id NOT IN (SELECT class_id FROM class_session) AND id NOT IN (SELECT class_id FROM student_profile);

-- ---------- 组织 ----------
INSERT INTO class (id, grade, name, major) VALUES
(10, '2023级', '软件2302', '软件工程')
ON DUPLICATE KEY UPDATE grade = VALUES(grade), name = VALUES(name), major = VALUES(major);

INSERT INTO course (id, name, description) VALUES
(10, '数据结构', '线性表、树与图，配合学情监控演示')
ON DUPLICATE KEY UPDATE name = VALUES(name), description = VALUES(description);

INSERT INTO teacher_course (teacher_user_id, course_id) VALUES
(2, 10)
ON DUPLICATE KEY UPDATE teacher_user_id = VALUES(teacher_user_id);

-- ---------- 学生（软件2301：11–16；软件2302：17–20）----------
INSERT INTO sys_user (id, role, login_name, password_hash, name, age, gender, phone, status) VALUES
(11, 'student', '2023011', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '周明轩', 20, '男', '13800000011', 1),
(12, 'student', '2023012', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '吴雨桐', 19, '女', '13800000012', 1),
(13, 'student', '2023013', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '郑浩然', 20, '男', '13800000013', 1),
(14, 'student', '2023014', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '孙佳琪', 19, '女', '13800000014', 1),
(15, 'student', '2023015', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '马俊杰', 21, '男', '13800000015', 1),
(16, 'student', '2023016', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '何思琪', 20, '女', '13800000016', 1),
(17, 'student', '2023201', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '刘子涵', 20, '男', '13800000017', 1),
(18, 'student', '2023202', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '黄诗涵', 19, '女', '13800000018', 1),
(19, 'student', '2023203', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '徐晨阳', 20, '男', '13800000019', 1),
(20, 'student', '2023204', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '高婉清', 19, '女', '13800000020', 1)
ON DUPLICATE KEY UPDATE name = VALUES(name), age = VALUES(age), gender = VALUES(gender), phone = VALUES(phone);

INSERT INTO student_profile (user_id, student_no, grade, class_id, major) VALUES
(11, '2023011', '2023级', 1, '软件工程'),
(12, '2023012', '2023级', 1, '软件工程'),
(13, '2023013', '2023级', 1, '软件工程'),
(14, '2023014', '2023级', 1, '软件工程'),
(15, '2023015', '2023级', 1, '软件工程'),
(16, '2023016', '2023级', 1, '软件工程'),
(17, '2023201', '2023级', 10, '软件工程'),
(18, '2023202', '2023级', 10, '软件工程'),
(19, '2023203', '2023级', 10, '软件工程'),
(20, '2023204', '2023级', 10, '软件工程')
ON DUPLICATE KEY UPDATE student_no = VALUES(student_no), class_id = VALUES(class_id), major = VALUES(major);

-- ---------- 旧统计窗演示（教师端历史已改读课表课堂，这里不再作为主数据）----------
INSERT INTO class_session (id, course_id, class_id, teacher_user_id, start_at, end_at, status, period_minutes_snapshot) VALUES
(20, 1, 1, 2,
  TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:00:00'),
  TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:20:00'),
  'ended', 5)
ON DUPLICATE KEY UPDATE
  start_at = VALUES(start_at), end_at = VALUES(end_at), status = 'ended', period_minutes_snapshot = 5;

INSERT INTO class_session (id, course_id, class_id, teacher_user_id, start_at, end_at, status, period_minutes_snapshot) VALUES
(21, 10, 10, 2,
  TIMESTAMP(DATE_ADD(CURDATE(), INTERVAL 1 DAY), '14:00:00'),
  NULL, 'pending', 5)
ON DUPLICATE KEY UPDATE
  course_id = 10, class_id = 10, status = 'pending', start_at = VALUES(start_at);

-- 窗 1：整体较好  avg 5.00  var 0.67
-- 窗 2：开始分化  avg 3.50  var 1.58
-- 窗 3：甲、周明轩连续低分  avg 3.67  var 2.89
INSERT INTO stat_window (id, session_id, seq, window_start, window_end, submit_count, cnt_1, cnt_2, cnt_3, cnt_4, cnt_5, cnt_6, avg, variance, settled) VALUES
(20, 20, 1, TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:00:00'), TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:05:00'),
  6, 0, 0, 0, 2, 2, 2, 5.00, 0.67, 1),
(21, 20, 2, TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:05:00'), TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:10:00'),
  6, 0, 2, 1, 1, 2, 0, 3.50, 1.58, 1),
(22, 20, 3, TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:10:00'), TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:15:00'),
  6, 1, 1, 0, 2, 1, 1, 3.67, 2.89, 1)
ON DUPLICATE KEY UPDATE
  submit_count = VALUES(submit_count), cnt_1 = VALUES(cnt_1), cnt_2 = VALUES(cnt_2), cnt_3 = VALUES(cnt_3),
  cnt_4 = VALUES(cnt_4), cnt_5 = VALUES(cnt_5), cnt_6 = VALUES(cnt_6),
  avg = VALUES(avg), variance = VALUES(variance), settled = 1;

DELETE FROM feedback WHERE session_id = 20;
INSERT INTO feedback (session_id, window_id, student_user_id, score) VALUES
(20, 20, 3, 5), (20, 20, 4, 6), (20, 20, 5, 4), (20, 20, 11, 5), (20, 20, 12, 6), (20, 20, 13, 4),
(20, 21, 3, 2), (20, 21, 4, 4), (20, 21, 5, 5), (20, 21, 11, 2), (20, 21, 12, 3), (20, 21, 13, 5),
(20, 22, 3, 1), (20, 22, 4, 5), (20, 22, 5, 4), (20, 22, 11, 2), (20, 22, 12, 4), (20, 22, 13, 6);

-- ---------- 讨论 ----------
DELETE FROM discuss_message WHERE session_id = 20;
INSERT INTO discuss_message (session_id, sender_user_id, type, content, created_at) VALUES
(20, 3, 'text', '老师，需求建模那一段我没跟上，能再讲一遍用例图吗？', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:06:10')),
(20, 4, 'text', '我也是，刚在画参与者的时候走神了。', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:06:40')),
(20, 2, 'text', '好，下半节我们用订餐系统把用例再走一遍，没跟上的先看第 12 页。', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:07:15')),
(20, 12, 'text', '图讲得很清楚，谢谢老师。', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:08:02')),
(20, 11, 'text', '我连续两轮都选了低分，讨论区问一下会不会被记名？', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:12:20')),
(20, 2, 'text', '学情是匿名汇总给老师看趋势的，有问题直接在这里问就行。', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:12:50'));

INSERT INTO discuss_message (session_id, sender_user_id, type, content, created_at)
SELECT 4, 2, 'text', '这节先看当前时段提交情况，没提交的同学打开学生端点一下表情。', NOW()
FROM class_session WHERE id = 4 AND status = 'ongoing'
  AND NOT EXISTS (SELECT 1 FROM discuss_message WHERE session_id = 4 AND content LIKE '这节先看当前时段%');

INSERT INTO discuss_message (session_id, sender_user_id, type, content, created_at)
SELECT 4, 4, 'text', '老师，方差突然变大是不是说明班里两极分化了？', NOW()
FROM class_session WHERE id = 4 AND status = 'ongoing'
  AND NOT EXISTS (SELECT 1 FROM discuss_message WHERE session_id = 4 AND content LIKE '老师，方差突然变大%');

-- ---------- 预警规则与记录 ----------
INSERT INTO alert_rule (id, teacher_user_id, course_id, type, threshold_score, streak_n, cooldown_windows, enabled) VALUES
(10, 2, 1, 'class_avg_low', 3.00, 1, 2, 1)
ON DUPLICATE KEY UPDATE threshold_score = 3.00, enabled = 1;

DELETE FROM alert_record WHERE session_id = 20;
INSERT INTO alert_record (rule_id, session_id, window_id, student_user_id, reason, status, created_at) VALUES
(1, 20, 22, 3, '学生连续2个时段分数不超过2', 'unread', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:15:05')),
(1, 20, 22, 11, '学生连续2个时段分数不超过2', 'read', TIMESTAMP(DATE_SUB(CURDATE(), INTERVAL 3 DAY), '10:15:06'));

-- ---------- 自增起点，避免以后再撞号 ----------
ALTER TABLE sys_user AUTO_INCREMENT = 100;
ALTER TABLE class AUTO_INCREMENT = 100;
ALTER TABLE course AUTO_INCREMENT = 100;
ALTER TABLE class_session AUTO_INCREMENT = 100;
ALTER TABLE stat_window AUTO_INCREMENT = 100;
ALTER TABLE alert_rule AUTO_INCREMENT = 100;
