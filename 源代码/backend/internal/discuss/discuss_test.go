package discuss_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var png1x1 = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func setupDiscuss(t *testing.T) (http.Handler, *gorm.DB, int64) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
		&model.Course{}, &model.TeacherCourse{}, &model.ClassSession{}, &model.StatWindow{},
		&model.Feedback{}, &model.Setting{}, &model.RefreshToken{}, &model.UploadFile{}, &model.DiscussMessage{}, &model.DiscussLike{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	teacher := model.User{Role: "teacher", LoginName: "T1001", PasswordHash: string(hash), Name: "王老师", Age: 35, Gender: "女", Phone: "13800000002", Status: 1}
	s1 := model.User{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1}
	outsider := model.User{Role: "student", LoginName: "2023999", PasswordHash: string(hash), Name: "外人", Age: 20, Gender: "男", Phone: "13800000999", Status: 1}
	admin := model.User{Role: "admin", LoginName: "A1001", PasswordHash: string(hash), Name: "管理员", Age: 40, Gender: "男", Phone: "13800000000", Status: 1}
	for _, u := range []*model.User{&teacher, &s1, &outsider, &admin} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	cls := model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}
	other := model.Class{Grade: "2023级", Name: "软件2302", Major: "软件工程"}
	if err := db.Create(&cls).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	course := model.Course{Name: "软件工程"}
	if err := db.Create(&course).Error; err != nil {
		t.Fatal(err)
	}
	_ = db.Create(&model.TeacherCourse{TeacherUserID: teacher.ID, CourseID: course.ID}).Error
	_ = db.Create(&model.StudentProfile{UserID: s1.ID, StudentNo: s1.LoginName, Grade: "2023级", ClassID: cls.ID, Major: "软件工程"}).Error
	_ = db.Create(&model.StudentProfile{UserID: outsider.ID, StudentNo: outsider.LoginName, Grade: "2023级", ClassID: other.ID, Major: "软件工程"}).Error
	sess := model.ClassSession{
		CourseID: course.ID, ClassID: cls.ID, TeacherUserID: teacher.ID,
		StartAt: time.Now(), Status: "pending", PeriodMinutesSnapshot: 5,
	}
	if err := db.Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	_ = db.Create(&model.Setting{Key: "stat_period_minutes", Value: "5"}).Error
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 2
	cfg.App.JWTRefreshDays = 7
	cfg.App.UploadDir = t.TempDir()
	return router.New(cfg, db), db, sess.ID
}

func login(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"login_name": name, "password": "Pass123456"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login/password", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Data.(map[string]any)["access_token"].(string)
}

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestTextMessageVisibleToTeacher(t *testing.T) {
	h, _, sid := setupDiscuss(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+strconv.FormatInt(sid, 10)+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	empty := doJSON(t, h, http.MethodPost, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", st, map[string]string{"type": "text", "content": ""})
	if empty.Code == http.StatusOK {
		t.Fatal("empty content should fail")
	}
	sent := doJSON(t, h, http.MethodPost, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", st, map[string]string{"type": "text", "content": "听不太懂"})
	if sent.Code != http.StatusOK {
		t.Fatalf("send=%s", sent.Body.String())
	}
	listed := doJSON(t, h, http.MethodGet, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", tt, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list=%s", listed.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(listed.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items=%v", items)
	}
	row := items[0].(map[string]any)
	if row["sender_name"] != "甲" || row["sender_role"] != "student" || row["content"] != "听不太懂" {
		t.Fatalf("row=%v", row)
	}
	outsider := login(t, h, "2023999")
	denied := doJSON(t, h, http.MethodGet, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", outsider, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("outsider status=%d body=%s", denied.Code, denied.Body.String())
	}
	adminTok := login(t, h, "A1001")
	adminDenied := doJSON(t, h, http.MethodGet, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", adminTok, nil)
	if adminDenied.Code != http.StatusForbidden {
		t.Fatalf("admin status=%d body=%s", adminDenied.Code, adminDenied.Body.String())
	}
}

func TestReplyAndLikeFlow(t *testing.T) {
	h, _, sid := setupDiscuss(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+strconv.FormatInt(sid, 10)+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	root := doJSON(t, h, http.MethodPost, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", st, map[string]string{"type": "text", "content": "这个知识点没听懂"})
	if root.Code != http.StatusOK {
		t.Fatalf("root=%s", root.Body.String())
	}
	var rootBody resp.Body
	_ = json.Unmarshal(root.Body.Bytes(), &rootBody)
	rootID := int64(rootBody.Data.(map[string]any)["id"].(float64))

	reply := doJSON(t, h, http.MethodPost, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", tt, map[string]any{"type": "text", "content": "我下课再讲一遍", "parent_id": rootID})
	if reply.Code != http.StatusOK {
		t.Fatalf("reply=%s", reply.Body.String())
	}
	var replyBody resp.Body
	_ = json.Unmarshal(reply.Body.Bytes(), &replyBody)
	replyData := replyBody.Data.(map[string]any)
	if replyData["parent_id"].(float64) != float64(rootID) || replyData["parent_name"] != "甲" {
		t.Fatalf("reply data=%v", replyData)
	}

	like := doJSON(t, h, http.MethodPost, "/api/v1/messages/"+strconv.FormatInt(rootID, 10)+"/like", tt, nil)
	if like.Code != http.StatusOK {
		t.Fatalf("like=%s", like.Body.String())
	}
	var likeBody resp.Body
	_ = json.Unmarshal(like.Body.Bytes(), &likeBody)
	likeData := likeBody.Data.(map[string]any)
	if likeData["like_count"].(float64) != 1 || likeData["liked"] != true {
		t.Fatalf("like data=%v", likeData)
	}

	// 重复点赞应取消
	unlike := doJSON(t, h, http.MethodPost, "/api/v1/messages/"+strconv.FormatInt(rootID, 10)+"/like", tt, nil)
	if unlike.Code != http.StatusOK {
		t.Fatalf("unlike=%s", unlike.Body.String())
	}
	var unlikeBody resp.Body
	_ = json.Unmarshal(unlike.Body.Bytes(), &unlikeBody)
	unlikeData := unlikeBody.Data.(map[string]any)
	if unlikeData["like_count"].(float64) != 0 || unlikeData["liked"] != false {
		t.Fatalf("unlike data=%v", unlikeData)
	}

	// 列表应带 parent_name 与 liked
	listed := doJSON(t, h, http.MethodGet, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", tt, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list=%s", listed.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(listed.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items=%v", items)
	}
	replyRow := items[1].(map[string]any)
	if replyRow["parent_name"] != "甲" {
		t.Fatalf("reply row=%v", replyRow)
	}

	// 越权点赞（别班学生）
	outsider := login(t, h, "2023999")
	denied := doJSON(t, h, http.MethodPost, "/api/v1/messages/"+strconv.FormatInt(rootID, 10)+"/like", outsider, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("outsider like status=%d body=%s", denied.Code, denied.Body.String())
	}
}

func TestUploadRejectsOversizeAndAcceptsPNG(t *testing.T) {
	h, _, sid := setupDiscuss(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+strconv.FormatInt(sid, 10)+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	big := httptest.NewRequest(http.MethodPost, "/api/v1/files", bytes.NewReader([]byte("x")))
	big.Header.Set("Authorization", "Bearer "+tt)
	big.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	big.ContentLength = 5<<20 + 1
	bw := httptest.NewRecorder()
	h.ServeHTTP(bw, big)
	var bad resp.Body
	_ = json.Unmarshal(bw.Body.Bytes(), &bad)
	if bad.Code != resp.BadFile {
		t.Fatalf("oversize code=%d body=%s", bad.Code, bw.Body.String())
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "dot.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(png1x1); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	up := httptest.NewRequest(http.MethodPost, "/api/v1/files", &body)
	up.Header.Set("Authorization", "Bearer "+tt)
	up.Header.Set("Content-Type", mw.FormDataContentType())
	uw := httptest.NewRecorder()
	h.ServeHTTP(uw, up)
	if uw.Code != http.StatusOK {
		t.Fatalf("upload=%s", uw.Body.String())
	}
	var upBody resp.Body
	_ = json.Unmarshal(uw.Body.Bytes(), &upBody)
	fid := int64(upBody.Data.(map[string]any)["id"].(float64))
	img := doJSON(t, h, http.MethodPost, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", tt, map[string]any{"type": "image", "file_id": fid})
	if img.Code != http.StatusOK {
		t.Fatalf("image msg=%s", img.Body.String())
	}
	listed := doJSON(t, h, http.MethodGet, "/api/v1/sessions/"+strconv.FormatInt(sid, 10)+"/messages", st, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("student list=%s", listed.Body.String())
	}
}
