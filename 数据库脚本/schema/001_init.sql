SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

CREATE DATABASE IF NOT EXISTS prose_class_monitor
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;
USE prose_class_monitor;

CREATE TABLE IF NOT EXISTS sys_user (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  role VARCHAR(16) NOT NULL,
  login_name VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  name VARCHAR(64) NOT NULL,
  age INT NOT NULL,
  gender VARCHAR(8) NOT NULL,
  phone VARCHAR(20) NOT NULL,
  email VARCHAR(128) NOT NULL DEFAULT '',
  status TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  UNIQUE KEY uk_user_login (login_name),
  UNIQUE KEY uk_user_phone (phone),
  KEY idx_user_email (email),
  KEY idx_user_role (role),
  KEY idx_user_deleted (deleted_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS class (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  grade VARCHAR(32) NOT NULL,
  name VARCHAR(64) NOT NULL,
  major VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  UNIQUE KEY uk_class_grade_name (grade, name),
  KEY idx_class_deleted (deleted_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS student_profile (
  user_id BIGINT PRIMARY KEY,
  student_no VARCHAR(64) NOT NULL,
  grade VARCHAR(32) NOT NULL,
  class_id BIGINT NOT NULL,
  major VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_student_no (student_no),
  KEY idx_student_class (class_id),
  CONSTRAINT fk_student_user FOREIGN KEY (user_id) REFERENCES sys_user (id),
  CONSTRAINT fk_student_class FOREIGN KEY (class_id) REFERENCES class (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS staff_profile (
  user_id BIGINT PRIMARY KEY,
  staff_no VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_staff_no (staff_no),
  CONSTRAINT fk_staff_user FOREIGN KEY (user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS course (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  name VARCHAR(128) NOT NULL,
  description VARCHAR(255) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  KEY idx_course_name (name),
  KEY idx_course_deleted (deleted_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS teacher_course (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  teacher_user_id BIGINT NOT NULL,
  course_id BIGINT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_teacher_course (teacher_user_id, course_id),
  CONSTRAINT fk_tc_teacher FOREIGN KEY (teacher_user_id) REFERENCES sys_user (id),
  CONSTRAINT fk_tc_course FOREIGN KEY (course_id) REFERENCES course (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS class_session (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  course_id BIGINT NOT NULL,
  class_id BIGINT NOT NULL,
  teacher_user_id BIGINT NOT NULL,
  start_at DATETIME NOT NULL,
  end_at DATETIME NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'pending',
  period_minutes_snapshot INT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_session_teacher_time (teacher_user_id, start_at),
  KEY idx_session_course_time (course_id, start_at),
  KEY idx_session_class_status (class_id, status),
  CONSTRAINT fk_session_course FOREIGN KEY (course_id) REFERENCES course (id),
  CONSTRAINT fk_session_class FOREIGN KEY (class_id) REFERENCES class (id),
  CONSTRAINT fk_session_teacher FOREIGN KEY (teacher_user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS stat_window (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  session_id BIGINT NOT NULL,
  seq INT NOT NULL,
  window_start DATETIME NOT NULL,
  window_end DATETIME NOT NULL,
  submit_count INT NULL,
  cnt_1 INT NULL,
  cnt_2 INT NULL,
  cnt_3 INT NULL,
  cnt_4 INT NULL,
  cnt_5 INT NULL,
  cnt_6 INT NULL,
  avg DECIMAL(6,2) NULL,
  variance DECIMAL(8,2) NULL,
  settled TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_window_session_seq (session_id, seq),
  KEY idx_window_session (session_id),
  CONSTRAINT fk_window_session FOREIGN KEY (session_id) REFERENCES class_session (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS feedback (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  session_id BIGINT NOT NULL,
  window_id BIGINT NOT NULL,
  student_user_id BIGINT NOT NULL,
  score TINYINT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_feedback_window_student (window_id, student_user_id),
  KEY idx_feedback_session_window (session_id, window_id),
  KEY idx_feedback_student_session (student_user_id, session_id),
  CONSTRAINT fk_feedback_session FOREIGN KEY (session_id) REFERENCES class_session (id),
  CONSTRAINT fk_feedback_window FOREIGN KEY (window_id) REFERENCES stat_window (id),
  CONSTRAINT fk_feedback_student FOREIGN KEY (student_user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS upload_file (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  uploader_id BIGINT NOT NULL,
  mime VARCHAR(64) NOT NULL,
  size INT NOT NULL,
  storage_path VARCHAR(255) NOT NULL,
  original_name VARCHAR(255) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_file_user FOREIGN KEY (uploader_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

-- 课堂互动消息：session_id 指向手动开课（class_session），lesson_id 指向课表课堂（live_lesson），二者取一
CREATE TABLE IF NOT EXISTS discuss_message (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  session_id BIGINT NULL,
  lesson_id BIGINT NULL,
  sender_user_id BIGINT NOT NULL,
  type VARCHAR(16) NOT NULL,
  content VARCHAR(1000) NULL,
  file_id BIGINT NULL,
  parent_id BIGINT NULL,
  like_count INT NOT NULL DEFAULT 0,
  is_question TINYINT NOT NULL DEFAULT 0,
  resolved TINYINT NOT NULL DEFAULT 0,
  anonymous TINYINT NOT NULL DEFAULT 0,
  pinned TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_msg_session_id (session_id, id),
  KEY idx_msg_lesson_id (lesson_id, id),
  KEY idx_msg_sender (sender_user_id),
  CONSTRAINT fk_msg_session FOREIGN KEY (session_id) REFERENCES class_session (id),
  CONSTRAINT fk_msg_sender FOREIGN KEY (sender_user_id) REFERENCES sys_user (id),
  CONSTRAINT fk_msg_file FOREIGN KEY (file_id) REFERENCES upload_file (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS sms_code (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  phone VARCHAR(20) NOT NULL,
  code_hash VARCHAR(255) NOT NULL,
  expire_at DATETIME NOT NULL,
  used TINYINT NOT NULL DEFAULT 0,
  fail_count INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_sms_phone_created (phone, created_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS email_code (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  email VARCHAR(128) NOT NULL,
  purpose VARCHAR(16) NOT NULL,
  code_hash VARCHAR(255) NOT NULL,
  expire_at DATETIME NOT NULL,
  used TINYINT NOT NULL DEFAULT 0,
  fail_count INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_email_purpose_created (email, purpose, created_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS oauth_binding (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  provider VARCHAR(16) NOT NULL,
  openid VARCHAR(128) NOT NULL,
  user_id BIGINT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_oauth_provider_openid (provider, openid),
  CONSTRAINT fk_oauth_user FOREIGN KEY (user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS refresh_token (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL,
  token_hash VARCHAR(255) NOT NULL,
  expire_at DATETIME NOT NULL,
  revoked TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_refresh_user (user_id),
  CONSTRAINT fk_refresh_user FOREIGN KEY (user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS sys_setting (
  `key` VARCHAR(64) PRIMARY KEY,
  `value` VARCHAR(255) NOT NULL,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS alert_rule (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  teacher_user_id BIGINT NOT NULL,
  course_id BIGINT NOT NULL,
  type VARCHAR(32) NOT NULL,
  threshold_score DECIMAL(6,2) NOT NULL,
  streak_n INT NOT NULL DEFAULT 0,
  cooldown_windows INT NOT NULL DEFAULT 2,
  enabled TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_rule_teacher_course (teacher_user_id, course_id),
  CONSTRAINT fk_rule_teacher FOREIGN KEY (teacher_user_id) REFERENCES sys_user (id),
  CONSTRAINT fk_rule_course FOREIGN KEY (course_id) REFERENCES course (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS alert_record (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  rule_id BIGINT NOT NULL,
  session_id BIGINT NOT NULL,
  window_id BIGINT NOT NULL,
  student_user_id BIGINT NULL,
  reason VARCHAR(255) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'unread',
  teacher_note VARCHAR(255) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_alert_rule_window_student (rule_id, window_id, student_user_id),
  KEY idx_alert_status_time (status, created_at),
  CONSTRAINT fk_alert_rule FOREIGN KEY (rule_id) REFERENCES alert_rule (id),
  CONSTRAINT fk_alert_session FOREIGN KEY (session_id) REFERENCES class_session (id),
  CONSTRAINT fk_alert_window FOREIGN KEY (window_id) REFERENCES stat_window (id)
) ENGINE=InnoDB;

-- 课表课堂（live_lesson）触发的预警记录：与 alert_record 并存，接口层合并展示
CREATE TABLE IF NOT EXISTS lesson_alert_record (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  rule_id BIGINT NOT NULL,
  lesson_id BIGINT NOT NULL,
  student_user_id BIGINT NULL,
  reason VARCHAR(255) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'unread',
  teacher_note VARCHAR(255) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_lar_rule_lesson_student (rule_id, lesson_id, student_user_id),
  KEY idx_lar_lesson (lesson_id),
  KEY idx_lar_student (student_user_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS timetable_entry (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL,
  semester VARCHAR(32) NOT NULL,
  source VARCHAR(16) NOT NULL DEFAULT 'ustc',
  course_name VARCHAR(128) NOT NULL,
  course_code VARCHAR(64) NULL,
  teacher_name VARCHAR(128) NULL,
  place VARCHAR(255) NULL,
  weekday INT NOT NULL,
  start_hm VARCHAR(5) NOT NULL,
  end_hm VARCHAR(5) NOT NULL,
  period_start INT NOT NULL DEFAULT 0,
  period_end INT NOT NULL DEFAULT 0,
  first_date VARCHAR(10) NULL,
  weeks VARCHAR(64) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_timetable_user_semester (user_id, semester),
  CONSTRAINT fk_timetable_user FOREIGN KEY (user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS live_lesson (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  course_name VARCHAR(128) NOT NULL,
  teacher_user_id BIGINT NULL,
  teacher_name VARCHAR(128) NULL,
  place VARCHAR(255) NULL,
  date VARCHAR(10) NOT NULL,
  weekday INT NOT NULL,
  start_hm VARCHAR(5) NOT NULL,
  end_hm VARCHAR(5) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ongoing',
  ended_at DATETIME NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_live_date_slot (date, weekday, start_hm)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS lesson_feedback (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  lesson_id BIGINT NOT NULL,
  student_user_id BIGINT NOT NULL,
  score INT NOT NULL,
  reasons VARCHAR(512) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_lf_lesson_student (lesson_id, student_user_id),
  CONSTRAINT fk_lf_lesson FOREIGN KEY (lesson_id) REFERENCES live_lesson (id),
  CONSTRAINT fk_lf_student FOREIGN KEY (student_user_id) REFERENCES sys_user (id)
) ENGINE=InnoDB;

-- ---------- 扩展模块：课堂签到/考勤 ----------

CREATE TABLE IF NOT EXISTS attendance_slot (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  lesson_id BIGINT NOT NULL,
  teacher_user_id BIGINT NOT NULL,
  code VARCHAR(8) NOT NULL,
  duration_sec INT NOT NULL,
  started_at DATETIME NOT NULL,
  ended_at DATETIME NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'open',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_slot_lesson (lesson_id),
  KEY idx_slot_teacher (teacher_user_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS attendance_record (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  slot_id BIGINT NOT NULL,
  lesson_id BIGINT NOT NULL,
  student_user_id BIGINT NOT NULL,
  status VARCHAR(16) NOT NULL,
  signed_at DATETIME NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_ar_slot_student (slot_id, student_user_id),
  KEY idx_ar_lesson (lesson_id),
  KEY idx_ar_student (student_user_id)
) ENGINE=InnoDB;

-- ---------- 扩展模块：随堂测验 ----------

CREATE TABLE IF NOT EXISTS quiz (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  lesson_id BIGINT NOT NULL,
  teacher_user_id BIGINT NOT NULL,
  title VARCHAR(128) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'draft',
  duration_sec INT NOT NULL,
  full_score DECIMAL(8,2) NOT NULL DEFAULT 0,
  question_count INT NOT NULL DEFAULT 0,
  published_at DATETIME NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_quiz_lesson (lesson_id),
  KEY idx_quiz_teacher (teacher_user_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS quiz_question (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  quiz_id BIGINT NOT NULL,
  seq INT NOT NULL,
  type VARCHAR(16) NOT NULL,
  stem VARCHAR(1000) NOT NULL,
  options TEXT NULL,
  answer VARCHAR(255) NULL,
  score DECIMAL(8,2) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_qq_quiz (quiz_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS quiz_submission (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  quiz_id BIGINT NOT NULL,
  student_user_id BIGINT NOT NULL,
  score DECIMAL(8,2) NULL,
  submitted_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_qs_quiz_student (quiz_id, student_user_id),
  KEY idx_qs_student (student_user_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS quiz_answer (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  submission_id BIGINT NOT NULL,
  question_id BIGINT NOT NULL,
  answer VARCHAR(1000) NULL,
  correct TINYINT NULL,
  score DECIMAL(8,2) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_qa_submission (submission_id),
  KEY idx_qa_question (question_id)
) ENGINE=InnoDB;

-- ---------- 扩展模块：课堂笔记 ----------

CREATE TABLE IF NOT EXISTS note (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  lesson_id BIGINT NULL,
  course_name VARCHAR(128) NOT NULL,
  author_user_id BIGINT NOT NULL,
  title VARCHAR(128) NOT NULL,
  content TEXT NULL,
  file_id BIGINT NULL,
  visibility VARCHAR(16) NOT NULL DEFAULT 'private',
  pinned TINYINT NOT NULL DEFAULT 0,
  like_count INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  KEY idx_note_course (course_name),
  KEY idx_note_author (author_user_id),
  KEY idx_note_deleted (deleted_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS note_like (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  note_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_nl_note_user (note_id, user_id)
) ENGINE=InnoDB;

-- ---------- 扩展模块：课程与班级管理 ----------

CREATE TABLE IF NOT EXISTS course_match (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  teacher_user_id BIGINT NOT NULL,
  course_name VARCHAR(128) NOT NULL,
  course_id BIGINT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_cm_teacher_name (teacher_user_id, course_name),
  KEY idx_cm_course (course_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS enrollment (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  course_id BIGINT NOT NULL,
  student_user_id BIGINT NOT NULL,
  source VARCHAR(16) NOT NULL DEFAULT 'manual',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_en_course_student (course_id, student_user_id),
  KEY idx_en_student (student_user_id)
) ENGINE=InnoDB;

SET FOREIGN_KEY_CHECKS = 1;
