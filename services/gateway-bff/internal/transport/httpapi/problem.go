package httpapi

import (
	"encoding/json"
	"net/http"
)

// problemContentType là kiểu nội dung của phản hồi lỗi theo RFC 9457.
const problemContentType = "application/problem+json; charset=utf-8"

// problem là cấu trúc phản hồi lỗi theo RFC 9457.
//
// Trường `code` là mã có cấu trúc để client xử lý, khớp với mã mà
// `web/src/shared/api/client.ts` hiểu.
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

// writeProblem trả về phản hồi lỗi theo chuẩn problem.
//
// Hàm ở mức package vì cả lớp bọc phục hồi panic và lớp xử lý request đều dùng
// đến nó, không phụ thuộc vào Handler.
func writeProblem(w http.ResponseWriter, status int, code, title, detail string) {
	w.Header().Set("Content-Type", problemContentType)
	w.WriteHeader(status)
	// Lỗi ghi phản hồi xảy ra khi client đã ngắt kết nối, không còn cách xử lý nào khác.
	_ = json.NewEncoder(w).Encode(problem{
		Type:   "about:blank",
		Title:  title,
		Status: status,
		Code:   code,
		Detail: detail,
	})
}
