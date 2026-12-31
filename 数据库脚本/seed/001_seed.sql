USE prose_class_monitor;

-- 测试密码均为 Pass123456
-- hash 由 bcrypt cost=10 生成，与后端 golang.org/x/crypto/bcrypt 兼容

INSERT INTO class (id, grade, name, major) VALUES
(1, '2023级', '软件2301', '软件工程');

INSERT INTO sys_user (id, role, login_name, password_hash, name, age, gender, phone, status) VALUES
(1, 'admin', 'A1001', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '管理员', 30, '男', '13800000000', 1),
(2, 'teacher', 'T1001', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '王老师', 35, '女', '13800000002', 1),
(3, 'student', '2023001', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '学生甲', 20, '男', '13800000001', 1),
(4, 'student', '2023002', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '学生乙', 19, '女', '13800000003', 1),
(5, 'student', '2023003', '$2a$10$VfcSbxX5yubKtJkX/wV7hOjr1WApGW6KNG9GAqwlLDSBbxPZ.mDjy', '学生丙', 20, '男', '13800000004', 1);

INSERT INTO staff_profile (user_id, staff_no) VALUES
(1, 'A1001'),
(2, 'T1001');

INSERT INTO student_profile (user_id, student_no, grade, class_id, major) VALUES
(3, '2023001', '2023级', 1, '软件工程'),
(4, '2023002', '2023级', 1, '软件工程'),
(5, '2023003', '2023级', 1, '软件工程');

INSERT INTO course (id, name, description) VALUES
(1, '软件工程', '课堂学情监控演示课程');

INSERT INTO teacher_course (teacher_user_id, course_id) VALUES
(2, 1);

INSERT INTO class_session (id, course_id, class_id, teacher_user_id, start_at, status, period_minutes_snapshot) VALUES
(1, 1, 1, 2, NOW(), 'pending', 5);

INSERT INTO sys_setting (`key`, `value`) VALUES
('stat_period_minutes', '5');

INSERT INTO oauth_binding (provider, openid, user_id) VALUES
('wechat', 'mock-wechat-demo', 3),
('qq', 'mock-qq-demo', 2);

INSERT INTO alert_rule (teacher_user_id, course_id, type, threshold_score, streak_n, cooldown_windows, enabled) VALUES
(2, 1, 'student_low_streak', 2, 2, 2, 1);
