package resp

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	OK             = 0
	Unauthorized   = 10001
	Forbidden      = 10003
	SMSInvalid     = 11001
	DuplicateLogin = 12001
	NoSession      = 13001
	BadScore       = 13002
	BadPeriod      = 14001
	BadFile        = 15001

	// 扩展模块错误码段：18xxx 签到、19xxx 测验、20xxx 笔记、
	// 21xxx 课堂互动（弹幕/提问）、22xxx USTC 学号登录。
	AttendanceClosed  = 18001
	AttendanceBadCode = 18002
	AttendanceDup     = 18003
	QuizNotLive       = 19001
	QuizSubmitted     = 19002
	QuizBadPaper      = 19003
	NoteNotFound      = 20001
	DanmakuTooFast    = 21001
	USTCLoginFailed   = 22001
)

type Body struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

func JSON(c *gin.Context, httpStatus int, code int, message string, data interface{}) {
	c.JSON(httpStatus, Body{Code: code, Message: message, Data: data})
}

func OKData(c *gin.Context, data interface{}) {
	JSON(c, http.StatusOK, OK, "ok", data)
}

func Fail(c *gin.Context, httpStatus int, code int, message string) {
	JSON(c, httpStatus, code, message, nil)
}
