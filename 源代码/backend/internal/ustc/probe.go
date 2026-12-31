package ustc

// DebugSave 诊断钩子：非 nil 时，各课表接口的原始响应体会原样回调给它。
// 仅供外部诊断工具按需接入；生产路径保持 nil，零开销。
var DebugSave func(name string, body []byte)

func debugSave(name string, body []byte) {
	if DebugSave != nil && len(body) > 0 {
		DebugSave(name, body)
	}
}
