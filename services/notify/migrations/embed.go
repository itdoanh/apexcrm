// Package migrations chứa các file migration SQL của service Thông báo.
//
// File được nhúng vào binary để lúc khởi động không phụ thuộc đường dẫn file
// trên đĩa, và áp dụng theo thứ tự tên file.
package migrations

import "embed"

// FS chứa toàn bộ file migration SQL.
//
//go:embed *.sql
var FS embed.FS
