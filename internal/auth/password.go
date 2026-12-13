package auth

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MinPasswordLen là độ dài mật khẩu tối thiểu, tính theo ký tự (FR-032).
const MinPasswordLen = 10

// MaxPasswordBytes: bcrypt chỉ dùng 72 byte đầu.
const MaxPasswordBytes = 72

//go:embed common_passwords.txt
var commonPasswordsText string

var commonPasswords = func() map[string]bool {
	m := map[string]bool{}
	for _, line := range strings.Split(commonPasswordsText, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line != "" && !strings.HasPrefix(line, "#") {
			m[line] = true
		}
	}
	return m
}()

// CheckPassword kiểm mật khẩu theo FR-032: ít nhất 10 ký tự, không trùng tên đăng nhập, không nằm
// trong danh sách mật khẩu hay bị đoán (kể cả thêm số, dấu ở cuối). Lời báo nói lý do.
func CheckPassword(username, password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLen {
		return fmt.Errorf("mật khẩu phải có ít nhất %d ký tự", MinPasswordLen)
	}
	if len(password) > MaxPasswordBytes {
		return fmt.Errorf("mật khẩu dài quá %d byte", MaxPasswordBytes)
	}
	lower := strings.ToLower(password)
	if u := strings.ToLower(strings.TrimSpace(username)); u != "" && (lower == u || strings.TrimRightFunc(lower, notLetter) == u) {
		return errors.New("mật khẩu không được trùng tên đăng nhập")
	}
	if commonPasswords[lower] || commonPasswords[strings.TrimRightFunc(lower, notLetter)] {
		return errors.New("mật khẩu dễ đoán (nằm trong danh sách mật khẩu hay bị đoán), chọn mật khẩu khác")
	}
	return nil
}

func notLetter(r rune) bool { return !unicode.IsLetter(r) }
