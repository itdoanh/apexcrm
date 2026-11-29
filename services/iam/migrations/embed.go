// Package migrations nhúng các file SQL migration vào binary.
package migrations

import "embed"

// FS chứa toàn bộ file *.sql, được chạy theo thứ tự tên file.
//
//go:embed *.sql
var FS embed.FS
