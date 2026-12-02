# PHIÊN 23 — XÁC THỰC LẠI KIẾN TRÚC, SỬA LỖI CONSUMER KAFKA CHẾT VĨNH VIỄN

**Ngày:** 2026-12-01
**Mục tiêu:** đọc toàn bộ tài liệu liên quan, kiểm tra trạng thái hiện tại, xác định và
sửa các lỗi còn lại, kiểm chứng end-to-end.

---

## 1. Bối cảnh

Phiên 22 kết thúc với hệ thống chạy được, WebSocket realtime hoạt động. Phiên này
bắt đầu bằng việc **đọc lại toàn bộ tài liệu và kiểm tra xem những gì đã ghi trong
skill 12 còn đúng không** — vì skill 12 là nguồn sự thật cho mọi phiên sau.

Kết quả kiểm tra: skill 12 **mô tả sai** cơ chế xác thực WebSocket (vẫn ghi là
truyền token qua query string `?token=`), trong khi code đã chuyển sang header
`Sec-WebSocket-Protocol` ở phiên 22.

## 2. Xác minh lại cơ chế xác thực WebSocket

### 2.1 Bốn trường hợp kiểm chứng

Dựng raw TCP socket để xem **nguyên bản** response header, không qua thư viện:

| Trường hợp | Kết quả |
|---|---|
| Token qua header `Sec-WebSocket-Protocol` | `HTTP/1.1 101 Switching Protocols` |
| Không có token | `HTTP/1.1 401 Unauthorized` |
| Token sai | `HTTP/1.1 401 Unauthorized` |
| Token trong query string `?token=` | `HTTP/1.1 401 Unauthorized` |

Trường hợp thứ 4 xác nhận Gateway **không** còn chấp nhận token trong query string —
token chỉ lấy từ header subprotocol.

### 2.2 Kiểm tra rò rỉ token vào log Nginx

Đây là lý do chuyển đổi. Dựng Nginx thật trỏ vào upstream lỗi (để sinh 502), rồi:

- `access.log`: không có token (đã có `access_log off` từ phiên 21).
- `error.log`: **cũng không có token** — vì header `Sec-WebSocket-Protocol` không nằm
  trong dòng request mà Nginx ghi.

Với cách cũ (`?token=`), `error_log` ghi `$request` là **dòng request đầy đủ** gồm
query string ⇒ token rò rỉ ra file log mỗi lần upstream lỗi. `access_log off` không
chặn được `error_log`. Đây là lỗ hổng thực, không phải lo lắng hình thức.

Kiểm tra bằng regex trên toàn bộ `error.log`: không có chuỗi `token=`.

### 2.3 Kiểm chứng trên trình duyệt thật

Chrome thật, đăng nhập CEO:

```javascript
const socket = new WebSocket(url, [token]);
socket.onopen = () => console.log(socket.protocol);  // = token, server echo đúng
```

- `ws.protocol` trả về **đúng token** ⇒ server echo subprotocol đúng chuẩn RFC 6455.
- Token không xuất hiện trong URL.
- Tạo lead qua `POST /api/v1/leads` ⇒ nhận `notif:created` + `notif:unread_count`,
  badge trên chuông tăng **17 → 18 → 19 → 20** mà không reload trang.

## 3. Lỗi nghiêm trọng: consumer Kafka chết vĩnh viễn

### 3.1 Hiện tượng

Tạo lead mới nhưng badge không tăng. Kiểm tra lag của consumer group:

```
GROUP           TOPIC                  LAG
apex-notify     crm.leads.lifecycle     1
```

Lag = 1 đúng bằng số event vừa sinh. Nghĩa là event **đã nằm trong topic** nhưng
không ai đọc.

Log của Notify:

```
consumer thông báo dừng lỗi: đọc sự kiện Kafka: unable to join group session:
NOT_COORDINATOR: This is not the correct coordinator.
```

Cả 3 Rust engine (`apex-distribution`, `apex-sla`) cũng đã chết vì lý do tương tự.

### 3.2 Nguyên nhân gốc

`Consumer.Run` (Go) và `chay()` (Rust) coi **mọi** lỗi là lỗi chết được và `return`
ngay. Nhưng `NOT_COORDINATOR` (mã 16) là lỗi **tạm thời**: broker vừa restart hoặc
vừa chuyển coordinator. Client chỉ cần thử lại.

Hậu quả nặng hơn nhiều so với "một request lỗi":

- Consumer **chết vĩnh viễn** cho tới khi tổ chức khởi động lại tiến trình.
- Mọi event phát sinh trong lúc đó nằm im trong topic.
- **Không có lỗi nào hiện ra ngoài ngoài log** — hệ thống trông vẫn "sống" (mọi
  endpoint trả 200) nhưng nghiệp vụ realtime đã chết âm thầm.

### 3.3 Sửa — phía Go (Notify)

`services/notify/internal/platform/kafka/consumer.go`:

- Thêm `laiLoiTamThoi(err error) bool` phân loại lỗi tạm thời.
- `Run` thay vì `return` lỗi thì log, chờ 3 giây (`retryDelay`) rồi thử lại.
- Phạm vi phân loại:
  - `kerr.IsRetriable(err)` — lỗi broker yêu cầu thử lại ngay.
  - Mã `22` (`ILLEGAL_GENERATION`), `25` (`UNKNOWN_MEMBER_ID`), `27`
    (`REBALANCE_IN_PROGRESS`) — `franz-go` **không** đánh dấu retriable, nhưng đều
    nghĩa là "thành viên không còn thuộc thế hệ hiện tại, cần vào lại nhóm".
- Test: `consumer_test.go` thêm case cho từng mã lỗi.

### 3.4 Sửa — phía Rust (Distribution, SLA)

`crates/apex-routing-rs/src/consumer.rs` và `crates/apex-sla-rs/src/consumer.rs`:

- Tách `chay_mot_lan` (thân cũ) và `chay_vo_lap` (vòng lặp bọc ngoài).
- `chay_vo_lop` gọi lại `chay_mot_lan` khi gặp lỗi tạm thời, chờ `CHO_LAI_GIAY`
  giây rồi thử vào lại nhóm.
- `lai_loi_tam_thoi` phân loại theo `samsa::prelude::KafkaCode`.

### 3.5 Ranh giới quan trọng

`OFFSET_OUT_OF_RANGE` (mã 1) **không** được coi là tạm thời. Nếu coi cả lỗi là
tạm thời thì consumer quay vòng vô hạn với một lỗi cấu hình sai mà không bao giờ
tự hết — biến một lỗi "âm thầm" thành một lỗi "đốt CPU".

## 4. Kiểm thử Rust tích hợp và phát hiện thêm lỗi của `samsa`

### 4.1 Test fail

Chạy `cargo test` toàn bộ 5 crate với hạ tầng thật (PostgreSQL/Valkey/Kafka/ClickHouse
thật trong Compose) ⇒ **2 test fail** trong `apex-routing-rs`:

```
su_kien_lead_moi_tren_kafka_phan_bo_lead_thanh_cong ... FAILED
su_kien_giao_lai_khong_ghi_de_lead ... FAILED

consumer đã dừng trước khi xử lý xong:
  Err(Kafka(AssignmentStrategyNotSupported("")))
```

### 4.2 Nguyên nhân gốc — tìm được trong source của `samsa`

Đọc `samsa-0.1.8/src/consumer_group.rs`:

```rust
// if join.error_code != KafkaCode::None {
//     return Err(Error::KafkaError(join.error_code));
// }
```

`samsa` **bỏ qua `error_code`** của phản hồi `JoinGroup`. Khi broker trả lỗi tạm
thời, `samsa` vẫn đi vào phần phân bổ với `protocol_name` rỗng, và
`assignor::assign` trả `AssignmentStrategyNotSupported("")`.

Nói cách khác: **không phải** lỗi cấu hình, mà là **triệu chứng của một lỗi
JoinGroup tạm thời đã bị `samsa` nuốt mất**. Đây là lỗi đã ghi ở skill 12 mục #15
từ phiên 21, nhưng lúc đó chỉ chữa bằng cách xoá group trước khi khởi động —
chữa triệu chứng, không chữa bệnh.

### 4.3 Sửa

Bổ sung `AssignmentStrategyNotSupported` vào `lai_loi_tam_thoi` ở cả 2 crate, kèm
chú thích giải thích chuỗi nhân quả. Thêm test bảo vệ.

Sau đó: **3/3 test Kafka integration của `apex-routing-rs` xanh**, toàn bộ suite
Rust xanh (144 test, 0 fail).

### 4.4 Lỗi mới phát hiện khi restart broker thật

Sau khi sửa xong, restart container broker Kafka để kiểm chứng thực tế. Consumer
Rust chết tiếp với lỗi **khác**:

```
Động cơ phân bổ dừng lỗi: lỗi Kafka: MissingData("Connection closed")
```

Đây là biến thể khác của "mất kết nối giữa chừng" mà `samsa` báo ra. Bổ sung thêm:

- `MissingData` — broker đóng kết nối giữa chừng.
- `NoConnectionForBroker`, `MetadataNeedsSync` — trạng thái tạm thời của metadata.

Đồng thời kiểm tra phía Go: Notify chết với lỗi khác nữa:

```
broker closed the connection immediately during api versions negotiation
```

Đây là `*kgo.ErrFirstReadEOF` của `franz-go`. Đọc source `franz-go` cho thấy client
**mặc định KHÔNG thử lại** lỗi này, vì thường nó do cấu hình TLS/SASL sai mà thử
lại cũng vô ích. Nhưng hệ thống này broker dùng **PLAINTEXT** và không SASL ⇒
nguyên nhân duy nhất là broker restart ⇒ phải tự thử lại.

Bổ sung vào `laiLoiTamThoi` (Go): `*kgo.ErrFirstReadEOF`, `io.EOF`,
`io.ErrUnexpectedEOF`, `net.ErrClosed`. Thêm test cho từng loại.

### 4.5 Kiểm chứng thực tế

```
docker restart apexcrm-fintech-dev-kafka-1
```

Sau 60 giây:

- Cả 3 consumer group (`apex-notify`, `apex-distribution`, `apex-sla`) vẫn tồn tại.
- Không có dòng lỗi nào trong log của cả 3 tiến trình.
- Tạo lead mới ⇒ `unread-count` tăng **60 → 61** ⇒ consumer thực sự đọc được event,
  không chỉ "group còn tên".

## 4b. Kiểm chứng trên trình duyệt thật (sau khi restart broker)

Đăng nhập CEO ở `http://127.0.0.1:5173/admin/login`, rồi tạo lead ngay trong phiên
trình duyệt:

| Mốc | Giá trị |
|---|---|
| Badge trước khi tạo lead | `Chuông 61` |
| `POST /api/v1/leads` | `HTTP 201` |
| Badge sau 6 giây | `Chuông 62` |
| URL | không đổi, không reload trang |

Badge tăng **61 → 62** ngay trên trình duyệt ⇒ toàn bộ đường đi hoạt động: Kafka
→ Notify consumer → PostgreSQL → `Hub.PushUnreadCount` → WebSocket subprotocol →
React store → badge trên `Topbar`.

Một chi tiết nhỏ phát hiện khi thao tác: token trình duyệt lưu ở
`sessionStorage["apex.access_token"]` (440 ký tự), **không phải** `apex.token`.
`apex.token` cũng tồn tại nhưng là giá trị cũ đã hết hạn, nên gọi API bằng nó trả
`401 PHIEN_KHONG_HOP_LE` dù phiên vẫn đăng nhập. Đây là bẫy khi kiểm thử thủ công
bằng console trình duyệt.

## 5. Kiểm chứng tổng thể

| Hạng mục | Kết quả |
|---|---|
| `cargo test` (5 crate, hạ tầng thật) | 144 test, 0 fail |
| `cargo clippy --all-targets` | sạch, không cảnh báo |
| `cargo build --release` | thành công |
| `go test ./...` (notify) | xanh, có test mới |
| `gofmt -l .` / `go vet ./...` | sạch |
| `scripts/verify-e2e.ps1` | 6 tài khoản OK; 18 endpoint 200; tách cổng theo method đúng; logout ⇒ 401; **4 trường hợp WebSocket 101/401/401/401** |
| `gitleaks detect --source .` | không phát hiện rò rỉ |
| Hệ thống sau restart broker | 8 tiến trình sống, 4 endpoint `/healthz` trả 200, không lỗi log |
| Trình duyệt thật | đăng nhập CEO → tạo lead → badge `Chuông 61` → `Chuông 62`, không reload |

## 6. Sự cố gặp phải và cách xử lý

### 6.1 Mất file skill 12

Khi cập nhật skill 12, tôi viết một script PowerShell để thay dòng. Script dùng
`AddRange` với mảng `Object[]` ⇒ ném exception, nhưng `$ket_qua` vẫn rỗng và
`WriteAllLines` ghi đè file thành **0 byte**.

- **Nguyên nhân:** `List[string].AddRange()` không nhận `Object[]`; cần ép kiểu hoặc
  dùng `+=`.
- **Hậu quả:** bản 519 dòng (phiên 19–22) chưa commit nên không có trong git.
  `git show HEAD:...` chỉ có bản 219 dòng cũ.
- **Cách khôi phục:** khôi phục lại từ nội dung đã đọc trong phiên này, viết lại
  đầy đủ 442 dòng, bổ sung các mục mới (2.4.1, mục 7 dòng 18, lịch sử phiên 23).
- **Bài học:** trước khi ghi đè file tài liệu bằng script, phải **kiểm tra script trên
  bản sao** hoặc dùng công cụ sửa file có soát lỗi. Với file chưa commit thì mất
  là mất thật.

### 6.2 Test Rust fail do lỗi của `samsa`

Hai test fail là **lỗi thật trong hệ thống**, không phải test hỏng. Đáng chú ý:
hai test này **từng xanh** ở phiên 20, vì lúc đó group Kafka còn sạch. Chỉ khi broker
thực sự restart (tức là chạy đúng tình huống production) mới lộ ra. Đây là lý do
kiểm thử tích hợp với hạ tầng thật là bắt buộc, không phải tuỳ chọn.

## 7. Cập nhật trạng thái hệ thống

`.ai/skills/12-trang-thai-he-thong.md`:

- **Mục 2.4** — viết lại toàn bộ quy tắc xác thực WebSocket: header
  `Sec-WebSocket-Protocol`, giải thích vì sao query string rò rỉ token vào
  `error_log` của Nginx, yêu cầu echo subprotocol, lệnh kiểm chứng.
- **Mục 2.4.1 (mới)** — quy tắc consumer Kafka phải tự phục hồi: bảng triển khai 3
  tầng, ranh giới phân loại lỗi tạm thời cho Go và Rust, lỗi nào **không** được coi
  là tạm thời, và kết quả kiểm chứng.
- **Mục 2.5** — ghi chú rằng `Clear-KafkaConsumerGroups` không còn bắt buộc để tránh
  lỗi, nhưng vẫn nên giữ để lần chạy mới bắt đầu sạch.
- **Mục 7** — sửa dòng 13 (rò rỉ token: nêu rõ `access_log off` không đủ vì
  `error_log` ghi `$request`), sửa dòng 15 (đã sửa tận gốc), thêm dòng 18 (consumer
  chết vĩnh viễn).
- **Mục 9** — thêm dòng lịch sử phiên 23.

## 8. Việc còn lại

Ưu tiên theo skill 12 mục 8:

1. Grafana dashboard cho Gateway.
2. Test tự động cho nhánh deactivate/reactivate.
3. Đóng gói app thành Docker image.
4. Terraform / K8s manifests.
5. Refresh token xoay vòng theo `yeucau.md` §5.6.
