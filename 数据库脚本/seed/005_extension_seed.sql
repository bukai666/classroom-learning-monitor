-- 在 001/004 之后执行（002/003 可选）。
-- 扩展模块演示数据：两堂已结束的课表课堂（2026-09-15，第 3 教学周），
-- 含课后反馈、签到考勤、随堂测验（已收卷）、共享笔记、课程名关联与名册、
-- 课表课堂预警记录。全部幂等（NOT EXISTS），可重复执行。

SET NAMES utf8mb4;
USE prose_class_monitor;

-- ---------- 已结束的课表课堂 ----------
-- 林知远《算法设计与分析》周二 14:00（第 3 周在 2~5 周内）
INSERT INTO live_lesson (course_name, teacher_user_id, teacher_name, place, date, weekday, start_hm, end_hm, status, ended_at)
SELECT '算法设计与分析', u.id, '林知远', '东区教学楼 A201', '2026-09-15', 2, '14:00', '16:40', 'closed', '2026-09-15 17:00:00'
FROM sys_user u WHERE u.login_name = 'T8001'
AND NOT EXISTS (SELECT 1 FROM live_lesson ll WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析');

-- 沈书瑶《高级软件工程》周二 09:45
INSERT INTO live_lesson (course_name, teacher_user_id, teacher_name, place, date, weekday, start_hm, end_hm, status, ended_at)
SELECT '高级软件工程', u.id, '沈书瑶', '东区教学楼 A305', '2026-09-15', 2, '09:45', '12:10', 'closed', '2026-09-15 12:30:00'
FROM sys_user u WHERE u.login_name = 'T8002'
AND NOT EXISTS (SELECT 1 FROM live_lesson ll WHERE ll.date = '2026-09-15' AND ll.start_hm = '09:45' AND ll.course_name = '高级软件工程');

-- ---------- 课后反馈（1–6 分） ----------
INSERT INTO lesson_feedback (lesson_id, student_user_id, score)
SELECT ll.id, u.id, x.score
FROM live_lesson ll
JOIN (SELECT '2023001' login_name, 2 score UNION ALL SELECT '2023002', 5 UNION ALL SELECT '2023003', 4) x
JOIN sys_user u ON u.login_name = x.login_name
WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
AND NOT EXISTS (SELECT 1 FROM lesson_feedback f WHERE f.lesson_id = ll.id AND f.student_user_id = u.id);

UPDATE lesson_feedback f
JOIN live_lesson ll ON ll.id = f.lesson_id
JOIN sys_user u ON u.id = f.student_user_id
SET f.reasons = '["cant_follow","too_fast"]'
WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
  AND u.login_name = '2023001' AND (f.reasons = '' OR f.reasons IS NULL);

INSERT INTO lesson_feedback (lesson_id, student_user_id, score)
SELECT ll.id, u.id, x.score
FROM live_lesson ll
JOIN (SELECT '2023001' login_name, 5 score UNION ALL SELECT '2023002', 6 UNION ALL SELECT '2023003', 3) x
JOIN sys_user u ON u.login_name = x.login_name
WHERE ll.date = '2026-09-15' AND ll.start_hm = '09:45' AND ll.course_name = '高级软件工程'
AND NOT EXISTS (SELECT 1 FROM lesson_feedback f WHERE f.lesson_id = ll.id AND f.student_user_id = u.id);

UPDATE lesson_feedback f
JOIN live_lesson ll ON ll.id = f.lesson_id
JOIN sys_user u ON u.id = f.student_user_id
SET f.reasons = '["unclear_focus"]'
WHERE ll.date = '2026-09-15' AND ll.start_hm = '09:45' AND ll.course_name = '高级软件工程'
  AND u.login_name = '2023003' AND (f.reasons = '' OR f.reasons IS NULL);

-- ---------- 签到考勤 ----------
INSERT INTO attendance_slot (lesson_id, teacher_user_id, code, duration_sec, started_at, ended_at, status)
SELECT ll.id, ll.teacher_user_id, '246810', 120, '2026-09-15 14:05:00', '2026-09-15 14:09:00', 'closed'
FROM live_lesson ll
WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
AND NOT EXISTS (SELECT 1 FROM attendance_slot s WHERE s.lesson_id = ll.id);

-- 2023001 到、2023002 迟到、2023003 缺勤
INSERT INTO attendance_record (slot_id, lesson_id, student_user_id, status, signed_at)
SELECT s.id, s.lesson_id, u.id, x.status, IF(x.status = 'absent', NULL, IF(x.status = 'late', '2026-09-15 14:07:30', '2026-09-15 14:05:20'))
FROM attendance_slot s
JOIN (SELECT '2023001' login_name, 'present' status UNION ALL SELECT '2023002', 'late' UNION ALL SELECT '2023003', 'absent') x
JOIN sys_user u ON u.login_name = x.login_name
WHERE s.code = '246810'
AND NOT EXISTS (SELECT 1 FROM attendance_record r WHERE r.slot_id = s.id AND r.student_user_id = u.id);

-- ---------- 随堂测验（已收卷） ----------
INSERT INTO quiz (lesson_id, teacher_user_id, title, status, duration_sec, full_score, question_count, published_at)
SELECT ll.id, ll.teacher_user_id, '第一周小测：复杂度与递归', 'ended', 300, 4, 2, '2026-09-15 15:30:00'
FROM live_lesson ll
WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
AND NOT EXISTS (SELECT 1 FROM quiz q WHERE q.lesson_id = ll.id AND q.title = '第一周小测：复杂度与递归');

INSERT INTO quiz_question (quiz_id, seq, type, stem, options, answer, score)
SELECT q.id, t.seq, t.type, t.stem, t.options, t.answer, t.score
FROM quiz q
JOIN (
  SELECT 1 seq, 'single' type, '归并排序的平均时间复杂度是？' stem,
         '["O(n log n)","O(n)","O(n²)","O(log n)"]' options, '0' answer, 2.0 score
  UNION ALL SELECT 2, 'judge', '任何递归算法都可以改写为迭代实现。',
         '[]', '1', 2.0
) t
WHERE q.title = '第一周小测：复杂度与递归'
AND NOT EXISTS (SELECT 1 FROM quiz_question qq WHERE qq.quiz_id = q.id AND qq.seq = t.seq);

-- 交卷：2023001 对一道（2/4），2023002 全对（4/4）
INSERT INTO quiz_submission (quiz_id, student_user_id, score, submitted_at)
SELECT q.id, u.id, x.score, '2026-09-15 15:34:00'
FROM quiz q
JOIN (SELECT '2023001' login_name, 2.0 score UNION ALL SELECT '2023002', 4.0) x
JOIN sys_user u ON u.login_name = x.login_name
WHERE q.title = '第一周小测：复杂度与递归'
AND NOT EXISTS (SELECT 1 FROM quiz_submission qs WHERE qs.quiz_id = q.id AND qs.student_user_id = u.id);

INSERT INTO quiz_answer (submission_id, question_id, answer, correct, score)
SELECT qs.id, qq.id, IF(qq.seq = 1, IF(qs.score = 4, '0', '1'), '1'),
       IF(qq.seq = 1, IF(qs.score = 4, 1, 0), 1),
       IF(qq.seq = 1, IF(qs.score = 4, 2.0, 0), 2.0)
FROM quiz_submission qs
JOIN quiz q ON q.id = qs.quiz_id AND q.title = '第一周小测：复杂度与递归'
JOIN quiz_question qq ON qq.quiz_id = q.id
WHERE NOT EXISTS (SELECT 1 FROM quiz_answer qa WHERE qa.submission_id = qs.id AND qa.question_id = qq.id);

-- ---------- 共享笔记 ----------
INSERT INTO note (lesson_id, course_name, author_user_id, title, content, visibility, pinned, like_count)
SELECT ll.id, '算法设计与分析', u.id, '分治三步法模板',
'分治三步：
1. 分：把问题拆成同构子问题（通常对半）；
2. 治：递归求解，触底直接算；
3. 合：合并子解，合并代价决定复杂度（归并 O(n) 合并 → O(n log n)）。

课堂例题：最大子段和的线性分治，重点看合并时「横跨中线」的枚举。', 'class', 1, 2
FROM live_lesson ll
JOIN sys_user u ON u.login_name = '2023002'
WHERE ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
AND NOT EXISTS (SELECT 1 FROM note n WHERE n.title = '分治三步法模板');

INSERT INTO note (lesson_id, course_name, author_user_id, title, content, visibility, pinned, like_count)
SELECT ll.id, '高级软件工程', u.id, '敏捷复盘清单',
'迭代复盘五问：
1. 这个迭代做对了什么？
2. 哪些返工本可避免？
3. 需求澄清卡在哪一环？
4. 下个迭代最想改进的一件事？
5. 谁来跟进？', 'class', 0, 1
FROM live_lesson ll
JOIN sys_user u ON u.login_name = '2023003'
WHERE ll.date = '2026-09-15' AND ll.start_hm = '09:45' AND ll.course_name = '高级软件工程'
AND NOT EXISTS (SELECT 1 FROM note n WHERE n.title = '敏捷复盘清单');

INSERT INTO note_like (note_id, user_id)
SELECT n.id, u.id
FROM note n
JOIN sys_user u ON u.login_name IN ('2023001', '2023003')
WHERE n.title = '分治三步法模板'
AND NOT EXISTS (SELECT 1 FROM note_like l WHERE l.note_id = n.id AND l.user_id = u.id);

-- ---------- 课程名关联 + 名册 ----------
INSERT INTO course_match (teacher_user_id, course_name, course_id)
SELECT u.id, '算法设计与分析', c.id
FROM sys_user u JOIN course c ON c.name = '算法设计与分析'
WHERE u.login_name = 'T8001'
AND NOT EXISTS (SELECT 1 FROM course_match cm WHERE cm.teacher_user_id = u.id AND cm.course_name = '算法设计与分析');

INSERT INTO course_match (teacher_user_id, course_name, course_id)
SELECT u.id, '高级软件工程', c.id
FROM sys_user u JOIN course c ON c.name = '高级软件工程'
WHERE u.login_name = 'T8002'
AND NOT EXISTS (SELECT 1 FROM course_match cm WHERE cm.teacher_user_id = u.id AND cm.course_name = '高级软件工程');

INSERT INTO enrollment (course_id, student_user_id, source)
SELECT c.id, u.id, 'timetable'
FROM course c
JOIN sys_user u ON u.login_name IN ('2023001', '2023002', '2023003')
WHERE c.name = '算法设计与分析'
AND NOT EXISTS (SELECT 1 FROM enrollment e WHERE e.course_id = c.id AND e.student_user_id = u.id);

-- ---------- 预警规则与课表课堂预警 ----------
INSERT INTO alert_rule (teacher_user_id, course_id, type, threshold_score, streak_n, cooldown_windows, enabled)
SELECT u.id, c.id, 'quiz_low', 60, 1, 2, 1
FROM sys_user u JOIN course c ON c.name = '算法设计与分析'
WHERE u.login_name = 'T8001'
AND NOT EXISTS (SELECT 1 FROM alert_rule r WHERE r.teacher_user_id = u.id AND r.course_id = c.id AND r.type = 'quiz_low');

INSERT INTO alert_rule (teacher_user_id, course_id, type, threshold_score, streak_n, cooldown_windows, enabled)
SELECT u.id, c.id, 'student_low_streak', 3, 1, 2, 1
FROM sys_user u JOIN course c ON c.name = '算法设计与分析'
WHERE u.login_name = 'T8001'
AND NOT EXISTS (SELECT 1 FROM alert_rule r WHERE r.teacher_user_id = u.id AND r.course_id = c.id AND r.type = 'student_low_streak');

-- 一条已触发的课表课堂预警（演示教师端「课表课堂」来源与处理流）
INSERT INTO lesson_alert_record (rule_id, lesson_id, student_user_id, reason, status)
SELECT r.id, ll.id, u.id, '算法设计与分析：随堂测验「第一周小测：复杂度与递归」得分率50%低于阈值60%', 'unread'
FROM alert_rule r
JOIN live_lesson ll ON ll.date = '2026-09-15' AND ll.start_hm = '14:00' AND ll.course_name = '算法设计与分析'
JOIN sys_user u ON u.login_name = '2023001'
WHERE r.type = 'quiz_low'
AND NOT EXISTS (
  SELECT 1 FROM lesson_alert_record lar
  WHERE lar.rule_id = r.id AND lar.lesson_id = ll.id AND lar.student_user_id = u.id
);
