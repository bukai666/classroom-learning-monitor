package auth

import (
	"bytes"
	"testing"
)

func TestLoginAuthChallenges(t *testing.T) {
	a := smtpLoginAuth{username: "u@qq.com", password: "secret"}
	mech, initial, err := a.Start(nil)
	if err != nil || mech != "LOGIN" || initial != nil {
		t.Fatalf("start mech=%s initial=%q err=%v", mech, initial, err)
	}
	user, err := a.Next([]byte("Username:"), true)
	if err != nil || !bytes.Equal(user, []byte("u@qq.com")) {
		t.Fatalf("username=%q err=%v", user, err)
	}
	pass, err := a.Next([]byte("Password:"), true)
	if err != nil || !bytes.Equal(pass, []byte("secret")) {
		t.Fatalf("password=%q err=%v", pass, err)
	}
	done, err := a.Next(nil, false)
	if err != nil || done != nil {
		t.Fatalf("done=%q err=%v", done, err)
	}
}
