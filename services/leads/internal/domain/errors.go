// Package domain chứa thực thể và quy tắc nghiệp vụ của Lead, không phụ thuộc hạ tầng.
package domain

import "errors"

// Lỗi nghiệp vụ. Tầng trên dùng errors.Is để ánh xạ sang mã HTTP.
var (
	ErrInvalidInput   = errors.New("dữ liệu không hợp lệ")
	ErrForbidden      = errors.New("không đủ quyền")
	ErrNotFound       = errors.New("không tìm thấy")
	ErrConflict       = errors.New("dữ liệu xung đột")
	ErrDuplicatePhone = errors.New("số điện thoại đã tồn tại trong cây tổ chức")
	ErrStaleVersion   = errors.New("dữ liệu đã được cập nhật bởi người khác, vui lòng tải lại")
	ErrSignature      = errors.New("chữ ký webhook không hợp lệ")
)
