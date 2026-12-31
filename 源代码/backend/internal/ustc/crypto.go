package ustc

import (
	"crypto/aes"
	"encoding/base64"
)

// encryptPassword 复现统一身份认证前端的密码加密：
// CryptoJS.AES.encrypt(password, Base64.parse(croypto), {mode: ECB, padding: Pkcs7})
// 密钥取自登录页 #login-croypto 的 Base64 文本，密文以 Base64 输出。
func encryptPassword(croypto, password string) (string, error) {
	key, err := base64.StdEncoding.DecodeString(croypto)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	plain := pkcs7Pad([]byte(password), block.BlockSize())
	cipher := make([]byte, len(plain))
	for off := 0; off < len(plain); off += block.BlockSize() {
		block.Encrypt(cipher[off:off+block.BlockSize()], plain[off:off+block.BlockSize()])
	}
	return base64.StdEncoding.EncodeToString(cipher), nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}
