Dưới đây là **Bản Quy chuẩn Hệ thống Thiết kế (Master UI/UX Design System Blueprint)** được xây dựng theo tiêu chuẩn của các nền tảng công nghệ hàng đầu thế giới hiện nay (như Apple, Linear, Stripe, Vercel, Airbnb). 

Tài liệu này không chứa mã nguồn (code), được thiết kế như một **"Kim chỉ nam" (Design Bible)** để đội ngũ thiết kế và lập trình viên của bạn áp dụng đồng bộ cho mọi dự án Web và Mobile trong tương lai.

---

# PHẦN 1: TRIẾT LÝ THIẾT KẾ & NỀN TẢNG CỐT LÕI (CORE FOUNDATIONS)

## 1.1. Triết lý Chủ đạo: "Invisible Interface & Zero Friction"

- **Thẩm mỹ tối giản nhưng giàu thông tin (High-craft Minimalism):** Loại bỏ các đường viền rườm rà, thay bằng khoảng trắng (Whitespace), độ sâu (Depth) và độ tương phản tinh tế.
- **Quy tắc 3 giây & 1 ngón cái:** Người dùng phải hiểu trang đó dùng để làm gì trong 3 giây đầu tiên và thao tác được 80% tính năng trên điện thoại chỉ bằng 1 ngón cái.
- **Phản hồi tức thì (Optimistic UI):** Giao diện phải phản hồi ngay lập tức khi người dùng chạm/click (bằng hiệu ứng chuyển động hoặc âm thanh/rung xúc giác) trước cả khi máy chủ xử lý xong dữ liệu.



## 1.2. Hệ thống Chế độ hiển thị & Kiến trúc Đa Giao diện (Theming Engine)

Để dễ dàng mở rộng các Theme trong tương lai mà không phải sửa lại từng trang, hệ thống màu sắc bắt buộc phải chia thành **3 tầng Design Tokens**:

1. *Primitive Tokens (Màu gốc):* Định nghĩa mã màu thô (VD: Xanh biển 500, Xám 900).
2. *Semantic Tokens (Màu ngữ nghĩa):* Gán chức năng cho màu (VD: `Bề-mặt-chính`, `Chữ-tiêu-đề`, `Viền-mờ`, `Trạng-thái-lỗi`).
3. *Component Tokens (Màu thành phần):* Gán vào nút bấm, thẻ (Card). **Khi đổi Theme, chỉ cần thay đổi bảng Semantic Tokens.**



### Các chế độ (Modes) tiêu chuẩn và định hướng phát triển:

- **Light Mode (Chế độ Sáng - Daylight):**
  - *Tuyệt đối không dùng màu trắng tinh (*`#FFFFFF`*) cho toàn bộ nền chính* vì gây mỏi mắt. Nền chính dùng màu trắng ngà/xám cực nhạt (Alabaster/Off-white), còn các thẻ (Card) nằm trên nền đó mới dùng màu trắng tinh để tạo độ nổi tự nhiên.
  - Chữ chính dùng màu xám đen đậm (Deep Charcoal) thay vì đen tuyệt đối (`#000000`) để giảm độ gắt tương phản.
- **Dark Mode (Chế độ Tối - Obsidian/Carbon):**
  - Không dùng bóng đổ (Drop Shadow) trong chế độ tối. Thay vào đó, **phân cấp độ sâu bằng độ sáng bề mặt (Elevation by Lightness)**: Thành phần nào càng gần mắt người dùng (như Pop-up, Card nổi), màu nền càng sáng hơn một chút và có viền sáng siêu mảnh (1px border với độ trong suốt 8% - 12%).
  - Nền chính dùng màu Đen Carbon/Xanh đen sâu để chống hiện tượng "bóng ma" (Black smearing) khi cuộn trên màn hình OLED.
- **Các Theme mở rộng (Kiến trúc chờ sẵn để phát triển sau):**
  - *True OLED Pitch Black:* Nền đen tuyệt đối 100% nhằm tiết kiệm pin tối đa cho thiết bị di động.
  - *Glassmorphism / Spatial Vision (Phong cách Apple VisionOS):* Các lớp giao diện trong suốt, làm mờ hậu cảnh (Backdrop blur) kết hợp hiệu ứng ánh sáng viền (Specular highlight).
  - *Warm / Sepia (Chế độ Đọc sách):* Giảm ánh sáng xanh tối đa cho các ứng dụng thiên về nội dung/tài liệu.
  - *High-Contrast (Tương phản cao):* Dành cho người khiếm thị hoặc sử dụng ngoài trời nắng gắt.
  - *Seasonal / Brand Themes:* Thay đổi màu chủ đạo (Accent Color) và họa tiết nền theo sự kiện hoặc theo cá nhân hóa của người dùng VIP.



## 1.3. Hệ thống Lưới, Khoảng cách & Bo góc (Spatial & Geometry)

- **Hệ quy chiếu 4px / 8px (8-Point Grid System):** Mọi kích thước, khoảng cách lề (Margin), đệm (Padding) đều phải là bội số của 4 hoặc 8 (4, 8, 12, 16, 24, 32, 48, 64px).
- **Quy tắc Bo góc Đồng tâm (Concentric Border Radius):** Khi một khung bo góc nằm bên trong một khung bo góc khác, độ bo góc của khung bên trong phải bằng: `Độ bo góc khung ngoài - Khoảng cách đệm (Padding)`. Điều này tạo ra sự hoàn hảo về mặt thị giác như giao diện của Apple.



## 1.4. Hệ sinh thái Thư viện UI/UX Đỉnh cao Khuyên dùng

Khi triển khai thực tế, đội ngũ kỹ thuật nên kết hợp các thư viện hàng đầu sau để đạt độ mượt và thẩm mỹ tối đa:


| Hạng mục                 | Nền tảng WEB                                                                                                         | Nền tảng MOBILE (Native & Cross-platform)                                                                            |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **Hệ thống UI Core**     | **Shadcn UI** + **Radix UI** / **React Aria** (Chuẩn mực về độ mượt và khả năng truy cập) + **Tailwind CSS**         | **SwiftUI** (iOS), **Jetpack Compose** (Android), hoặc **Tamagui / Gluestack** (React Native), **Flutter Impeller**  |
| **Chuyển động & Vật lý** | **Framer Motion** (Hiệu ứng chuyển trang, vật lý lò xo), **GSAP** (Cuộn trang nghệ thuật), **Lenis** (Smooth Scroll) | **React Native Reanimated** + **Skia** (Đồ họa 60-120fps), **Lottie** & **Rive** (Hoạt ảnh tương tác thời gian thực) |
| **Đồ họa 3D & Hiệu ứng** | **Three.js / React Three Fiber**, **Spline** (Nhúng vật thể 3D tương tác nhẹ nhàng)                                  | **Metal** (iOS) / **Vulkan** (Android) / **Rive State Machine**                                                      |
| **Biểu tượng (Icons)**   | **Lucide Icons**, **Phosphor Icons** (Nét mảnh, hiện đại, đồng bộ)                                                   | **SF Symbols** (iOS), **Material Symbols** (Android), **Phosphor**                                                   |
| **Biểu đồ & Dữ liệu**    | **Tremor**, **Recharts**, hoặc **Visx** (Dành cho Dashboard)                                                         | **Victory Native XL**, **Swift Charts**                                                                              |


---



# PHẦN 2: PHÂN TÍCH CHUYÊN SÂU GIAO DIỆN MOBILE & MÀN HÌNH GẬP (FOLDABLES / IPHONE DUO)



## 2.1. Kích cỡ Màn hình, Điểm gãy (Breakpoints) & Cơ chế Thích ứng

Giao diện Mobile không được thiết kế cứng (Fixed) mà phải co giãn linh hoạt (Adaptive & Responsive) theo **5 nhóm kích thước** sau:


| Phân loại Thiết bị                                                          | Chiều rộng chuẩn (Width)                                       | Tỷ lệ khung hình                                      | Đặc điểm Bố cục (Layout Behavior)                                                                                                                      |
| --------------------------------------------------------------------------- | -------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **1. Mobile Nhỏ & Màn hình phụ máy gập** (iPhone Mini/SE, Màn ngoài Z Fold) | `320px – 375px`                                                | `19.5:9` đến `21:9` (Rất hẹp và dài)                  | 1 cột duy nhất. Thu gọn chữ, ẩn các nhãn phụ, ưu tiên cuộn dọc. Các nút bấm xếp chồng lên nhau.                                                        |
| **2. Mobile Tiêu chuẩn & Lớn** (iPhone Pro/Pro Max, Galaxy S Ultra)         | `390px – 440px`                                                | `19.5:9` đến `20:9`                                   | 1 cột chính hoặc lưới 2 cột (cho thẻ sản phẩm). Thanh điều hướng dưới đáy (Bottom Bar) chứa tối đa 4-5 mục.                                            |
| **3. Màn hình Gập Mở rộng - Liền mạch** (Galaxy Z Fold, Pixel Fold mở ra)   | `670px – 840px`                                                | Gần vuông (`4:3` hoặc `6:5`)                          | Chuyển từ Bottom Bar sang **Navigation Rail** (Thanh điều hướng dọc bên trái). Bố cục chia 2 cột hoặc lưới Bento 2-3 cột.                              |
| **4. Màn hình Gập Đôi / Bản lề kép ("iPhone Duo" / Dual-Screen)**           | `2 x (375px - 412px)` ngăn cách bởi Vùng bản lề (Hinge/Crease) | Hai màn hình độc lập ghép lại (`~800px - 860px` tổng) | **Tuyệt đối không đặt chữ hoặc nút bấm đè lên đường gập giữa.** Tự động kích hoạt chế độ **Master-Detail** (Màn trái: Danh sách / Màn phải: Chi tiết). |
| **5. Chế độ Gập 90 độ (Flex / Tabletop Mode)**                              | Nửa trên `400px` + Nửa dưới `400px`                            | Chia đôi Ngang (Top / Bottom)                         | **Nửa màn trên:** Hiển thị nội dung (Video, Biểu đồ, Hình ảnh). **Nửa màn dưới:** Biến thành bàn điều khiển (Trackpad, Nút bấm, Bàn phím, Thanh tua).  |




### Quy chuẩn đặc biệt cho Điện thoại Gập & "iPhone Duo":

1. **Tính liên tục của trạng thái (App Continuity):** Khi người dùng đang xem dở một trang ở màn hình ngoài và mở máy ra (hoặc gập lại), ứng dụng **không được tải lại từ đầu**. Vị trí cuộn trang, nội dung đang nhập dở trong ô chữ phải được giữ nguyên và tự động dàn trang (Reflow) ra màn hình lớn trong thời gian dưới `100ms`.
2. **Kéo - Thả xuyên màn hình (Cross-Pane Drag & Drop):** Ở chế độ mở 2 màn hình của "iPhone Duo", cho phép người dùng chạm giữ một hình ảnh/tệp tin ở màn hình bên trái và kéo thả sang khu vực làm việc ở màn hình bên phải.



## 2.2. Công thái học Ngón cái (Thumb-Zone Ergonomics)

- **Vùng Xanh (Dễ chạm nhất - 1/3 dưới màn hình):** Đặt toàn bộ các nút hành động chính (CTA), Thanh điều hướng (Bottom Navigation), Thanh tìm kiếm nhanh.
- **Vùng Vàng (Giữa màn hình):** Khu vực hiển thị nội dung để đọc và vuốt (Feed, Danh sách thẻ).
- **Vùng Đỏ (Khó chạm nhất - 1/3 trên cùng):** Chỉ dùng để hiển thị Tiêu đề trang, Thông tin trạng thái. *Tránh đặt nút "Quay lại" hoặc "Menu" ở góc trên cùng bên trái mà không hỗ trợ cử chỉ vuốt cạnh màn hình để quay lại.*



## 2.3. Chi tiết các Thành phần Giao diện Mobile (Micro-Components)

- **Loại bỏ Pop-up giữa màn hình, thay bằng Bottom Sheet:** Mọi hộp thoại xác nhận, bộ lọc, menu phụ trên Mobile đều phải trượt từ dưới đáy màn hình lên (Bottom Sheet) với thanh gạch ngang nhỏ ở đỉnh (Drag Handle) để người dùng dễ dàng vuốt xuống đóng lại bằng 1 tay.
- **Dynamic Island / Live Activities Bar:** Tận dụng khu vực tai thỏ/viên thuốc hoặc thanh trạng thái nổi để hiển thị tiến trình thời gian thực (VD: Đang tải lên, Đếm ngược, Trạng thái đơn hàng).
- **Phản hồi Xúc giác (Haptic Feedback Architecture):**
  - *Rung nhẹ, sắc (Light Impact):* Khi bật/tắt công tắc (Toggle), cuộn qua các nấc chọn ngày giờ.
  - *Rung kép (Success Notification):* Khi hoàn thành thanh toán hoặc gửi biểu mẫu thành công.
  - *Rung giật cảnh báo (Error Pattern):* Khi nhập sai mật khẩu hoặc thao tác bị từ chối (kèm hiệu ứng lắc nhẹ ô nhập liệu sang hai bên).

---



# PHẦN 3: PHÂN TÍCH CHUYÊN SÂU GIAO DIỆN WEB (DESKTOP, LAPTOP & TABLET)



## 3.1. Kích cỡ Màn hình & Điểm gãy (Web Breakpoints)

- **Tablet / iPad (**`768px – 1024px`**):** Hệ thống lưới 8 cột. Thanh bên (Sidebar) tự động thu gọn thành dạng biểu tượng (Icon-only) hoặc ẩn vào nút bấm.
- **Laptop & Desktop Tiêu chuẩn (**`1280px – 1440px`**):** Hệ thống lưới 12 cột. Khoảng cách giữa các cột (Gutter) là `24px`. Đây là màn hình chuẩn phổ biến nhất.
- **Màn hình Lớn & Ultra-Wide (**`1920px – 2560px+`**):** **Không được kéo giãn chữ và nội dung tràn hết màn hình** (vì dòng chữ quá dài sẽ khiến mắt người dùng bị mỏi khi đọc từ trái qua phải).
  - *Giải pháp: Không* Giới hạn khung nội dung chính ở mức tối đa `1440px` hoặc `1600px mà màn hình càng rộng càng có thể thêm nhiều khung, bố cục khác nhau sao cho đẹp.` ; HOẶC mở khóa cột thứ 3 (Inspector Panel / Chi tiết phụ) ở bên phải nếu là ứng dụng quản trị dữ liệu.



## 3.2. Kiến trúc Bố cục Web Đỉnh cao

1. **Bố cục Lưới Bento (Bento Grid Architecture):** Chia giao diện thành các khối chữ nhật/vuông bo góc có kích thước khác nhau nhưng khớp hoàn hảo trong một khung lưới (giống Apple và Linear). Mỗi ô Bento chỉ giải quyết 1 nhiệm vụ hoặc hiển thị 1 nhóm thông số duy nhất.
2. **Trung tâm Điều khiển Bàn phím (**`Cmd + K` **hoặc** `Ctrl + K` **Command Palette):**
  - Tính năng bắt buộc phải có cho Web hiện đại. Khi người dùng nhấn tổ hợp phím này (hoặc bấm vào thanh tìm kiếm), một khung tìm kiếm thông minh hiện ra giữa màn hình.
  - Người dùng có thể gõ để tìm dữ liệu, chuyển trang nhanh, đổi chế độ Sáng/Tối, hoặc kích hoạt tính năng mà không cần dùng chuột.
3. **Thanh Điều hướng Bên (Collapsible Sidebar):**
  - Rộng `240px - 260px` khi mở rộng, và thu gọn về `64px` (chỉ hiện icon) khi người dùng cần không gian làm việc rộng.
  - Chia rõ 3 phần: *Đầu (Logo & Chuyển đổi Không gian làm việc/Workspace)* -> *Giữa (Các mục điều hướng chính có thể cuộn)* -> *Cuối (Thông báo, Cài đặt nhanh, Hồ sơ cá nhân)*.



## 3.3. Chi tiết Thành phần Giao diện Web (Web Micro-Components)

- **Bảng dữ liệu thông minh (Super Data Tables):** Có cột cố định khi cuộn ngang (Sticky columns), cho phép chỉnh sửa trực tiếp tại ô (Inline editing), bộ lọc đa điều kiện (Multi-tag filter) và thanh công cụ nổi xuất hiện ở đáy màn hình ngay khi người dùng tích chọn nhiều dòng (Bulk action bar).
- **Xem trước khi di chuột (Hover Peek / Popover Cards):** Khi di chuột vào một đường dẫn, tên người dùng hoặc mã đơn hàng, hiển thị ngay một thẻ nhỏ chứa thông tin tóm tắt mà không bắt người dùng phải click chuyển sang trang mới.
- **Thông báo Xếp chồng (Stacked Toast Notifications):** Xuất hiện ở góc dưới bên phải. Khi có nhiều thông báo, chúng xếp chồng lên nhau dạng 3D gọn gàng; khi di chuột vào mới xòe ra thành danh sách và có nút "Hoàn tác" (Undo) ngay trên thông báo.

---



# PHẦN 4: PHÂN TÍCH CHI TIẾT BỐ CỤC TỪNG TRANG CƠ BẢN (CORE PAGE BLUEPRINTS)

Dưới đây là quy chuẩn bố cục chi tiết cho **6 trang cốt lõi** mà bất kỳ ứng dụng hay website nào của bạn cũng sẽ sử dụng.

---



## TRANG 1: Trang Đăng nhập / Đăng ký & Khởi tạo (Auth & Onboarding)

- **Mục tiêu UX:** Giảm thiểu rào cản gia nhập. Đăng nhập trong dưới 5 giây, không bắt nhập mật khẩu phức tạp nếu không cần thiết.
- **Thành phần chi tiết:**
  - Ưu tiên số 1: Đăng nhập một chạm (Passkeys / FaceID / Google / Apple SSO) đặt ở vị trí nổi bật nhất.
  - Ưu tiên số 2: Nhập Email/Số điện thoại nhận mã OTP hoặc Magic Link.
  - Ô nhập mã OTP phải tự động nhảy sang ô tiếp theo khi gõ và tự động điền khi nhận tin nhắn/copy.
  - Nếu dùng mật khẩu: Có thanh đo độ mạnh mật khẩu theo thời gian thực và nút hiện/ẩn mật khẩu rõ ràng.


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                                                                                                               |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mobile**                | **1 màn hình duy nhất không cuộn.** Nửa trên (35%): Logo chuyển động nhẹ & Tiêu đề chào mừng ngắn gọn. Nửa dưới (65%): Khung nhập liệu gắn liền với bàn phím ảo bật lên. Nút "Tiếp tục" luôn nằm ngay trên đỉnh bàn phím ảo để không bị che khuất.                                                                     |
| **Foldable / iPhone Duo** | **Chia đôi 50/50:** Màn hình trái hiển thị đồ họa 3D tương tác, video giới thiệu tính năng nổi bật hoặc mã QR để đăng nhập nhanh từ thiết bị khác. Màn hình phải chứa khung đăng nhập căn giữa.                                                                                                                        |
| **Web**                   | **Bố cục Split-Screen (Chia đôi lệch 45/55):** Bên trái (45%) là khu vực Form đăng nhập tối giản trên nền sạch, góc trên có nút quay về trang chủ, góc dưới có điều khoản. Bên phải (55%) là khu vực Showcase (Bản xem trước giao diện sản phẩm sống động, đánh giá của khách hàng hoặc đồ họa nghệ thuật theo Theme). |


---



## TRANG 2: Trang Chủ / Bảng Điều khiển (Home / Dashboard)

- **Mục tiêu UX:** Cung cấp bức tranh toàn cảnh ngay lập tức ("At-a-glance clarity") và lối tắt đến các hành động thường dùng nhất.
- **Phân bổ Khu vực (Zones):**
  1. *Header Zone:* Lời chào cá nhân hóa theo thời gian thực + Thanh tìm kiếm toàn cục (`Cmd+K`) + Chuông thông báo + Nút Hành động nhanh (+ Tạo mới).
  2. *Hero / KPI Bento Zone:* 3 đến 4 thẻ chỉ số quan trọng nhất (Có con số lớn, % tăng/giảm so với kỳ trước kèm màu Xanh/Đỏ, và biểu đồ đường siêu nhỏ Sparkline nằm gọn trong thẻ).
  3. *Main Workspace Zone:* Biểu đồ phân tích chính hoặc Danh sách công việc/Nội dung cần xử lý ngay (Actionable Feed).
  4. *Contextual / Activity Zone:* Lịch sử hoạt động gần đây hoặc Gợi ý thông minh từ AI.


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                                                                        |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mobile**                | **Cuộn dọc theo thứ tự ưu tiên:** Header thu gọn khi cuộn xuống -> Thanh cuộn ngang cho các nút Hành động nhanh (Quick Actions Pills) -> Thẻ KPI xếp dạng lưới 2x2 -> Danh sách hoạt động chính. Thanh điều hướng cố định dưới đáy (Bottom Tab Bar).                            |
| **Foldable / iPhone Duo** | **Bố cục Bento 2 màn hình:** Màn hình trái hiển thị các thẻ KPI tổng quan và Biểu đồ chính. Màn hình phải hiển thị Danh sách thông báo cần xử lý và Lịch trình/Hoạt động theo thời gian thực.                                                                                   |
| **Web**                   | **Sidebar bên trái + Không gian Bento Grid 3-4 cột:** Không có thanh cuộn ngang. Các khối Bento được sắp xếp khoa học: Hàng 1 gồm 4 thẻ KPI; Hàng 2 gồm Biểu đồ lớn (chiếm 2/3 chiều ngang) và Khung Hoạt động gần đây (chiếm 1/3 chiều ngang); Hàng 3 là Bảng dữ liệu rút gọn. |


---



## TRANG 3: Trang Danh sách, Khám phá & Tìm kiếm (List / Catalog / Data Explorer)

- **Mục tiêu UX:** Giúp người dùng tìm thấy chính xác thứ họ cần trong hàng ngàn dữ liệu thông qua bộ lọc mượt mà, không tải lại trang.
- **Thành phần chi tiết:**
  - *Thanh công cụ (Toolbar):* Ô tìm kiếm tức thì (Instant Search - gõ đến đâu lọc đến đó) + Nút chuyển đổi chế độ xem (Dạng Lưới Thẻ / Dạng Bảng / Dạng Kanban) + Sắp xếp (Sort).
  - *Hệ thống Bộ lọc (Filtering):* Các bộ lọc đang được áp dụng phải hiển thị dưới dạng các thẻ nhỏ (Active Filter Chips) ngay đầu danh sách kèm nút `X` để xóa nhanh từng điều kiện.
  - *Thẻ dữ liệu (Item Card):* Tuân thủ quy tắc **tối đa 4 điểm dữ liệu trên 1 thẻ** (VD: Hình ảnh/Icon, Tiêu đề chính, Trạng thái/Tag màu, và 1 chỉ số phụ như Giá/Ngày tháng). Mọi thông tin khác đưa vào trang chi tiết.


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                                                                                                 |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mobile**                | Thanh tìm kiếm và các thẻ lọc nhanh cuộn ngang được ghim cố định (Sticky) ở đỉnh khi cuộn xuống. Bộ lọc nâng cao mở ra dưới dạng **Bottom Sheet** chiếm 80% màn hình. Danh sách hỗ trợ cử chỉ **Vuốt trái/phải trên từng dòng** (Swipe actions: Vuốt phải để Ghim/Hoàn thành, vuốt trái để Xóa/Lưu trữ). |
| **Foldable / iPhone Duo** | **Đỉnh cao của trải nghiệm Master-Detail:** Màn hình bên trái là Danh sách tìm kiếm và bộ lọc. Khi người dùng chạm vào bất kỳ mục nào ở màn hình trái, **không chuyển trang** mà nội dung chi tiết của mục đó hiện ra ngay lập tức ở màn hình bên phải.                                                  |
| **Web**                   | Bộ lọc nâng cao đặt ở cột dọc bên trái (Faceted Filter Sidebar) hoặc thanh ngang đa tầng. Hỗ trợ chọn nhiều mục bằng phím `Shift + Click`. Cuộn vô tận ảo hóa (Virtualized Infinite Scroll - tải 10.000 dòng vẫn mượt 120fps) hoặc Phân trang thông minh ở đáy.                                          |


---



## TRANG 4: Trang Chi tiết & Không gian Làm việc (Detail View / Workspace)

- **Mục tiêu UX:** Trình bày thông tin sâu sắc, trực quan và giữ cho các nút tương tác quan trọng luôn trong tầm tay dù người dùng cuộn trang đi đâu.
- **Thành phần chi tiết:**
  - *Media / Visual Header:* Hình ảnh chất lượng cao (hỗ trợ phóng to mượt mà), hoặc khu vực tóm tắt trạng thái chính.
  - *Cấu trúc phân tầng thông tin (Progressive Disclosure):* Không đổ hết mọi chữ ra một trang dài. Sử dụng các **Thanh chuyển tab (Segmented Tabs)** hoặc **Khối thu/mở (Accordions)** để chia nhỏ nội dung (VD: Tổng quan | Thông số chi tiết | Lịch sử / Bình luận).


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                                                                                             |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mobile**                | Ảnh/Header ở trên cùng có hiệu ứng thị sai (Parallax) thu nhỏ lại thành thanh tiêu đề khi cuộn xuống. **Thanh Hành động Cố định dưới đáy (Sticky Bottom Action Bar):** Nút quan trọng nhất (VD: "Mua ngay", "Lưu thay đổi", "Phê duyệt") luôn nổi cố định ở đáy màn hình trên một lớp nền mờ (Blur). |
| **Foldable / iPhone Duo** | Màn hình trái: Hiển thị toàn bộ Hình ảnh, Video, Tài liệu đính kèm hoặc Bản đồ ở kích thước lớn. Màn hình phải: Hiển thị thông số chi tiết, biểu mẫu tương tác và khung thảo luận/ghi chú. Người dùng có thể vừa đọc tài liệu bên trái vừa gõ ghi chú bên phải.                                      |
| **Web**                   | **Bố cục 2 cột bất đối xứng (70% / 30%):** Cột chính bên trái (70%) chứa toàn bộ nội dung sâu, hình ảnh, biểu đồ, bình luận. Cột phụ bên phải (30%) được **ghim cố định khi cuộn (Sticky Right Panel)** chứa thẻ tóm tắt trạng thái, thông tin người phụ trách và các nút hành động chính (CTA).     |


---



## TRANG 5: Trang Hồ sơ & Cài đặt Hệ thống (Profile & Settings)

- **Mục tiêu UX:** Rõ ràng, an toàn, dễ tìm kiếm cài đặt và cho phép cá nhân hóa giao diện trực quan.
- **Thành phần chi tiết:**
  - *Ô tìm kiếm cài đặt:* Đặt ở đầu trang cài đặt (gõ "mật khẩu" hoặc "giao diện" là lọc ra đúng mục đó ngay).
  - *Khu vực Giao diện & Theme (Appearance Card):* Hiển thị các hình thu nhỏ trực quan (Visual Thumbnails) của chế độ Sáng, Tối, Tự động theo hệ thống, và các ô màu Theme. **Khi bấm vào đâu, toàn bộ giao diện ứng dụng đổi màu ngay lập tức với hiệu ứng lan tỏa mượt mà (Circular Reveal Transition).**
  - *Tự động lưu (Auto-save):* Với các công tắc bật/tắt (Toggle switches), khi gạt là lưu ngay kèm thông báo nhỏ, không bắt người dùng kéo xuống đáy bấm nút "Lưu".
  - *Khu vực Nguy hiểm (Danger Zone):* Các nút như "Đăng xuất khỏi mọi thiết bị", "Xóa dữ liệu", "Xóa tài khoản" phải nằm ở cuối cùng, đóng khung viền đỏ nhạt và yêu cầu xác nhận 2 bước.


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                                      |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mobile**                | Bố cục dạng **Danh sách Nhóm lồng trong khung bo góc (Inset Grouped List - chuẩn iOS Settings)**. Mỗi nhóm có tiêu đề nhỏ phía trên và chú thích ngắn phía dưới.                                                                              |
| **Foldable / iPhone Duo** | Màn hình trái: Danh mục các nhóm cài đặt (Tài khoản, Bảo mật, Giao diện, Thông báo, Thanh toán). Màn hình phải: Chi tiết các tùy chỉnh của mục đang chọn.                                                                                     |
| **Web**                   | Tương tự Foldable hoặc hiển thị dưới dạng một **Hộp thoại Cài đặt lớn nổi giữa màn hình (Large Settings Modal - kích thước** `900px x 650px`**)** giống Notion/Linear để người dùng chỉnh sửa nhanh mà không bị rời khỏi trang đang làm việc. |


---



## TRANG 6: Trang Quy trình Đa bước / Thanh toán / Biểu mẫu Phức tạp (Multi-step Wizard / Checkout)

- **Mục tiêu UX:** Không làm người dùng choáng ngợp bởi hàng chục ô nhập liệu cùng lúc. Chia nhỏ quy trình để tối đa hóa tỷ lệ hoàn thành.
- **Thành phần chi tiết:**
  - *Thanh tiến trình (Progress Stepper):* Luôn cho người dùng biết họ đang ở Bước mấy trên tổng số mấy bước (VD: Bước 2/4) và cho phép bấm quay lại bước trước dễ dàng.
  - *Kiểm tra lỗi thông minh (Inline Real-time Validation):* Không đợi người dùng bấm "Gửi" mới báo lỗi đỏ cả trang. Kiểm tra ngay sau khi người dùng rời khỏi ô nhập liệu đó (On-blur). Nếu đúng, hiện dấu tích xanh tinh tế.
  - *Định dạng tự động (Input Masking):* Ô nhập số điện thoại, số thẻ ngân hàng, ngày tháng hoặc số tiền phải tự động thêm dấu cách hoặc dấu phẩy phân cách hàng nghìn khi người dùng đang gõ.


| Nền tảng                  | Cấu trúc Bố cục (Layout)                                                                                                                                                                                                             |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Mobile**                | Mỗi màn hình chỉ hỏi 1 đến 3 câu hỏi/ô nhập liệu. Bàn phím tự động chuyển đổi đúng loại (Bàn phím số cho SĐT/Tiền tệ, bàn phím có `@` cho Email). Tóm tắt đơn hàng/dữ liệu thu gọn thành một thanh nhỏ ở đỉnh, bấm vào mới xổ xuống. |
| **Foldable / iPhone Duo** | Màn hình trái: Các bước nhập liệu tuần tự. Màn hình phải: **Bản xem trước trực tiếp (Live Preview)** hoặc Hóa đơn tổng kết tự động cập nhật theo từng chữ người dùng gõ ở màn hình trái.                                             |
| **Web**                   | Chia 2 cột: Cột trái (60%) là các bước nhập liệu dạng Accordion (xong bước 1 thì bước 1 thu gọn lại, bước 2 mở ra). Cột phải (40%) là Khung Tóm tắt / Xem trước cố định.                                                             |


---



# PHẦN 5: TIÊU CHUẨN HOÀN THIỆN "ĐẲNG CẤP THẾ GIỚI" (THE SECRET SAUCE)

Để ứng dụng và web của bạn vượt trội hoàn toàn so với các sản phẩm thông thường, mọi trang đều phải tuân thủ **4 quy tắc trạng thái** sau:

1. **Không bao giờ dùng Vòng xoay tải trang (No Boring Spinners - Use Skeleton Shimmer):**
  - Khi đang tải dữ liệu, tuyệt đối không để màn hình trắng xóa với một vòng tròn xoay ở giữa.
  - Phải hiển thị **Khung xương giao diện (Skeleton Screens)** có hình dáng giống hệt bố cục sắp hiện ra, kèm hiệu ứng ánh sáng lướt nhẹ qua (Shimmer effect). Điều này giúp người dùng cảm thấy ứng dụng nhanh hơn thực tế 40%.
2. **Trạng thái Rỗng có Định hướng (Actionable Empty States):**
  - Khi một danh sách chưa có dữ liệu (chưa có đơn hàng, chưa có thông báo, tìm kiếm không ra kết quả), không được chỉ hiện dòng chữ *"Không có dữ liệu"*.
  - Phải có: 1 hình minh họa tinh tế đồng bộ màu Theme + 1 dòng giải thích thân thiện + **1 Nút hành động trực tiếp** (VD: *"Bạn chưa có dự án nào. [ + Tạo dự án đầu tiên ngay ]"* hoặc *"Không tìm thấy kết quả, [ Xóa bộ lọc ]"*).
3. **Xử lý Lỗi Nhân văn & Bảo toàn Dữ liệu (Graceful Error & Data Preservation):**
  - Khi mất mạng hoặc lỗi máy chủ lúc người dùng đang điền một biểu mẫu dài, **tuyệt đối không được làm mất dữ liệu họ đã gõ**. Tự động lưu tạm vào bộ nhớ máy (Local Storage/Draft), hiển thị thanh thông báo nhỏ *"Đang ngoại tuyến - Dữ liệu đã được lưu nháp và sẽ tự động gửi khi có mạng trở lại"*.
4. **Chuyển động Vật lý Tự nhiên (Spring Physics Motion):**
  - Mọi chuyển động đóng/mở menu, trượt trang không dùng tốc độ tuyến tính đều đặn (Linear) vì trông rất máy móc.
  - Sử dụng **Vật lý lò xo (Spring Physics - nhanh ở đầu, giảm tốc mượt mà ở cuối và có độ nảy cực nhẹ)**. Thời gian chuyển động trên Web và Mobile phải nằm trong khoảng vàng: `150ms – 300ms` (Đủ để mắt nhận ra sự mượt mà nhưng không bao giờ làm chậm thao tác của người dùng).

