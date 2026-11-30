# BẢN PHÂN TÍCH & THIẾT KẾ HỆ THỐNG CRM DOANH NGHIỆP (SAD)
## DỰ ÁN: APEX FINTECH ENTERPRISE CRM PLATFORM
**Phiên bản:** 1.0 (Bản thiết kế kiến trúc tổng thể – Pre-Development Blueprint)  
**Phạm vi:** Quản trị Nhân sự Đa cây Tổ chức • Quản lý Data & Kho số Zero-Leakage • Phễu chuyển đổi Khách hàng Giao dịch MXV/CQG • Nền tảng mở rộng Web & Mobile (Android/iOS)

---
**Yêu cầu của tôi:** 
Đây là hệ thống CRM của Apex Fintech nó sẽ quản lý nhân viên, quản lý data và quản lý khách giao dịch với quy mô toàn công ty.
Chi tiết: Có 2 loại tài khoản (riêng biệt) là tài khoản admin và tài khoản người dùng (Giám đốc, quản lý, phòng (tương ứng với chức năng ví dụ marketing, ...) và tài khoản này sẽ có phân cấp : Tổng Giám đốc, Giám đốc (điều hành, khối,...), quản lý (phòng ban), trưởng nhóm, cấp nhân viên (Chuyên viên, nhân viên, thực tập sinh). Các cấp trên sẽ có thể điều chỉnh cấp dưới. có các trạng thái tài khoản: Tài khoản mới (Chưa xác định được cấp nào, vào đâu. có 2 trường hợp 1 là đk theo link riêng thì thông báo quyền đến cấp đó để kích hoạt tài khoản (chỉ có cấp trưởng phòng trở lên mới có thể chia sẻ link tạo tài khoản) (Tài khoản đã tạo thì chuyển đến trưởng phòng (hoặc theo cấp link) duyệt thì mới đẩy lên cho trưởng phòng tuyển dụng duyệt (Các cấp bên trên cx có thể xem và điều chỉnh) nếu không có link riêng thì chỉ thông báo cho admin để kích hoạt. Đối với mỗi tài khoản đã kích hoạt thì có các trạng thái là Đang hoạt động, Đã nghỉ việc. Nhân viên cũ đã nghỉ việc thì có thể cấp cao liên quan hay phòng nhân sự có thể kích hoạt lại hoặc quyết định nghỉ việc. 1 giám đốc các bên dưới ngoài nhân sự thường phải có giám đốc/ trưởng phòng nhân sự (hr,...), hành chính, điều hành/giám sát thiết kế riêng từng chức năng ứng với công việc mỗi cấp. Ngoài ra nhất là phòng marketing, các nhân sự của phòng này có thể nhận được hoa hồng từ tuyển nhân sự, doanh số, số khách đạt điều kiện. Nhất là có thể thêm, điều chỉnh, xem được các phần, báo cáo liên quan đến công việc này (Các lĩnh vực khác như giám sát/điều hành, hành chính cx có sẽ). Các cấp sẽ hoạt động trên 1 cây gốc là tổng giám đốc. Admin có thể tạo nhiều tổng giám đốc, giám đốc bước đầu có thể tạo thêm các cấp con (vì lúc này chưa có bộ phận liên quan nên tạo, duyệt do giám đốc (có thể share link tạo tk trong cây của giám đốc) khi nào tạo đến cấp ql, giám đốc nhân sự thì bắt đầu giao nv cho cấp đó. 
Đây là ví dụ:
1. Kiến trúc Phân tách Tài khoản & Cây Tổ chức (Multi-Tree Hierarchy)
Hệ thống tách biệt hoàn toàn giữa lớp quản trị kỹ thuật và lớp vận hành kinh doanh để đảm bảo an toàn dữ liệu:
A. Tài khoản Quản trị Hệ thống (System Admin)
- Bản chất: Nằm ngoài cây tổ chức kinh doanh, không trực tiếp ôm data khách hay nhận hoa hồng giao dịch.
- Quyền hạn:
  - Khởi tạo cấu trúc gốc: Tạo nhiều tài khoản Tổng Giám đốc (CEO) tương ứng với các chi nhánh độc lập, khối kinh doanh tự chủ hoặc công ty thành viên.
  - Cấu hình tham số toàn hệ thống (công thức tính hoa hồng, điều kiện khách đạt chuẩn, phân quyền chức năng mặc định).
  - Xử lý các tài khoản đăng ký tự do (không qua link giới thiệu).
  - Xem nhật ký hệ thống (Audit Log) toàn cục.
B. Tài khoản Người dùng Nghiệp vụ (Business User)
Hoạt động theo mô hình Cây phân cấp (Tree Structure) lấy Tổng Giám đốc làm nút gốc (Root Node). Mọi nhân sự đều thuộc về một nhánh cây cụ thể và tuân theo nguyên tắc: Cấp trên có toàn quyền xem, điều chỉnh, điều chuyển hoặc khóa dữ liệu/tài khoản của toàn bộ nhánh con bên dưới.
Cấp độ (Level)Chức danh chuẩnVai trò & Phạm vi kiểm soát trên CRMLevel 1 (Root)Tổng Giám đốc (CEO)Quản lý toàn bộ cây tổ chức trực thuộc. Xem báo cáo tổng hợp P&L, tổng data, tổng volume giao dịch và quỹ hoa hồng toàn hệ thống.Level 2Giám đốc (Director) (Điều hành, Khối KD, Nhân sự...)Quản lý một khối chức năng hoặc một vùng kinh doanh lớn gồm nhiều phòng ban. Phê duyệt định biên và chính sách cấp khối.Level 3Quản lý / Trưởng phòng (Manager)Quản lý trực tiếp một phòng ban (VD: Trưởng phòng Kinh doanh, Trưởng phòng Marketing, Trưởng phòng Tuyển dụng). Có quyền tạo link mời nhân sự và duyệt nhân sự bước 1.Level 4Trưởng nhóm (Team Leader)Quản lý trực tiếp một nhóm từ 5–15 nhân sự. Chia data/lead cho nhân viên, giám sát KPI ngày và hỗ trợ chốt khách giao dịch.Level 5.1Chuyên viên (Senior / Specialist)Nhân sự chính thức có thâm niên/năng lực cao; được nhận data chất lượng cao hơn hoặc hưởng bậc hoa hồng cao hơn.Level 5.2Nhân viên (Executive / Staff)Nhân sự chính thức; trực tiếp khai thác data, chăm sóc khách mở tài khoản MXV/nộp tiền/giao dịch hoặc chạy chiến dịch Marketing.Level 5.3Thực tập sinh (Intern / Probation)Nhân sự thử việc/học việc; bị giới hạn số lượng data nhận mỗi ngày, giới hạn quyền xuất dữ liệu và áp dụng cơ chế hoa hồng thử việc.
2. Phân tách Chức năng Chuyên biệt (Functional Modules)
Dưới quyền Tổng Giám đốc và các Giám đốc khối, hệ thống chia các phòng ban theo Chức năng nghiệp vụ (Department Role) thay vì dùng chung một giao diện:
1. Khối Kinh doanh (Sales)
- Nghiệp vụ CRM: Nhận lead được phân bổ, cập nhật trạng thái chăm sóc (Call/Zalo/Zoom), gắn mã tài khoản giao dịch MXV của khách, theo dõi ký quỹ (Margin) và số lot giao dịch.
- Báo cáo & Quyền: Chỉ xem được data và khách hàng do mình phụ trách (cấp Quản lý xem được toàn bộ team/phòng). Không được xóa cứng data khách hàng.
2. Khối Marketing (Cơ chế Đa nguồn Hoa hồng)
Khác với Sales chỉ ăn hoa hồng giao dịch, hệ thống phải thiết kế cho nhân sự Marketing bộ sổ cái hoa hồng 3 nguồn (3-Stream Commission Ledger) và quyền thao tác báo cáo riêng:
- Nguồn 1 – Hoa hồng Tuyển dụng nội bộ: Ghi nhận khi nhân sự mới đăng ký qua link giới thiệu của nhân viên Marketing đó và đạt điều kiện thâm niên/KPI.
- Nguồn 2 – Hoa hồng Khách đạt điều kiện (Qualified Lead / CPA): Tự động tính thưởng khi khách hàng từ nguồn của nhân sự đó hoàn tất mở tài khoản, nộp ký quỹ tối thiểu hoặc phát sinh lệnh đầu tiên.
- Nguồn 3 – Hoa hồng Doanh số (Revenue Share / Rebate): Tính tỷ lệ phần trăm dựa trên tổng phí giao dịch / tổng số lot của tệp khách hàng gắn với mã nguồn (UTM/Ref) của nhân sự Marketing đó.
- Quyền hạn đặc thù:
  - Thêm/điều chỉnh các chiến dịch, mã nguồn (Tracking Source/Link), nhập chi phí quảng cáo (Ad Spend) để hệ thống tự tính ROI/CPL.
  - Xem báo cáo phễu chuyển đổi (Lead -> Mở TK -> Nộp tiền -> Giao dịch) và đối soát chi tiết từng khoản hoa hồng của cá nhân/phòng.
3. Khối Nhân sự (HR – Giám đốc Nhân sự / Trưởng phòng Tuyển dụng / C&B)
- Nghiệp vụ CRM: Quản lý hồ sơ nhân sự, cơ cấu cây tổ chức, duyệt kích hoạt tài khoản mới, điều chuyển phòng ban, thăng/giáng cấp và xử lý nghỉ việc/tái tuyển dụng.
- Quyền hạn đặc thù: Được xem cây nhân sự toàn khối/công ty để chấm công, tính lương cứng và chốt bảng hoa hồng tổng hợp cuối tháng, nhưng bị ẩn thông tin liên hệ chi tiết (SĐT/Email) của khách hàng giao dịch để chống rò rỉ data.
4. Khối Điều hành & Giám sát (Operations / Compliance / Risk)
- Nghiệp vụ CRM: Kiểm soát chất lượng cuộc gọi/tư vấn, giám sát rủi ro giao dịch, xử lý tranh chấp khách hàng giữa các Sales (trùng data, cướp khách) và duyệt các ngoại lệ (chuyển chủ sở hữu khách hàng, điều chỉnh trạng thái khách đạt điều kiện).
- Quyền hạn đặc thù: Có quyền truy xuất toàn bộ lịch sử thao tác (Audit Log), nghe ghi âm/xem lịch sử chăm sóc và khóa tạm thời quyền nhận data của nhân sự vi phạm quy chế.
5. Khối Hành chính (Admin Văn phòng)
- Nghiệp vụ CRM: Quản lý tài sản cấp phát (SIM số, thiết bị, chỗ ngồi), văn phòng phẩm, thủ tục giấy tờ hợp đồng bản cứng.
- Quyền hạn đặc thù: Chỉ xem thông tin cơ bản của nhân sự (Họ tên, Phòng ban, Trạng thái làm việc, Ngày nhận việc/Nghỉ việc) để thu hồi/cấp phát tài sản; không truy cập dữ liệu khách hàng hay báo cáo tài chính.
3. Vòng đời Tài khoản & Luồng Phê duyệt (State Machine)
Hệ thống quản lý tài khoản người dùng qua 4 trạng thái chính và 2 luồng kích hoạt chặt chẽ:
A. Sơ đồ chuyển đổi trạng thái
Plaintext

[Đăng ký mới] ──► (1) TÀI KHOẢN MỚI (Pending)
                        │
        ┌───────────────┴───────────────┐
        ▼ (Có Link mời từ >= Trưởng phòng)      ▼ (Không có Link mời)
(2a) CHỜ DUYỆT CHUYÊN MÔN               (2b) CHỜ ADMIN XỬ LÝ
(Trưởng phòng / Chủ link duyệt)         (Admin gán cây & kích hoạt)
        │                                       │
        ▼                                       │
(2c) CHỜ DUYỆT NHÂN SỰ                          │
(Trưởng phòng Tuyển dụng duyệt)                 │
        │                                       │
        └───────────────┬───────────────────────┘
                        ▼
               (3) ĐANG HOẠT ĐỘNG (Active)
                        │
                        ▼ (Nghỉ việc / Sa thải)
               (4) ĐÃ NGHỈ VIỆC (Inactive)
                        │
                        ▼ (HR hoặc Cấp cao duyệt lại)
               (3) ĐANG HOẠT ĐỘNG (Tái kích hoạt)
B. Chi tiết quy tắc xử lý từng luồng
1. Luồng đăng ký qua Link định danh (Invite Link):
- Điều kiện tạo link: Chỉ tài khoản từ cấp Trưởng phòng (Level 3) trở lên (hoặc Giám đốc/CEO) mới có nút tạo link mời. Link này mã hóa sẵn: ID người mời + ID Phòng ban/Nhánh cây.
  - Bước duyệt 1 (Duyệt chuyên môn): Khi ứng viên đăng ký qua link, hệ thống thông báo ngay cho Chủ sở hữu link (VD: Trưởng phòng KD/Marketing). Người này xác nhận "Đúng người của team tôi" và gán cấp bậc ban đầu (VD: Thực tập sinh hoặc Chuyên viên).
  - Bước duyệt 2 (Duyệt nhân sự): Sau khi Trưởng phòng bấm duyệt, hồ sơ tự động đẩy sang hàng đợi của Trưởng phòng Tuyển dụng (HR). HR kiểm tra hồ sơ, gán mã nhân viên chính thức và bấm Kích hoạt.
  - Quyền can thiệp: Trong suốt quá trình chờ duyệt, các cấp trên trực tiếp trong cùng nhánh cây (Giám đốc khối, CEO) đều có thể xem và duyệt thay nếu Trưởng phòng vắng mặt.
1. Luồng đăng ký tự do (Không có Link):
- Tài khoản nằm ở trạng thái Tài khoản mới (chưa thuộc cây nào) và bắn thông báo riêng cho System Admin. Admin xác minh, gắn tài khoản vào đúng nhánh của một CEO/Giám đốc rồi mới kích hoạt.
1. Quy tắc Giai đoạn Khởi tạo Cây (Bootstrapping Rule):
- Khi System Admin vừa tạo một Tổng Giám đốc hoặc Giám đốc mới (lúc này nhánh cây bên dưới đang trống, chưa có Trưởng phòng Tuyển dụng hay Quản lý cấp dưới):
  - Hệ thống tự động bật chế độ Khởi tạo (Bootstrap Mode) cho vị Giám đốc đó: cho phép tạo trực tiếp các tài khoản cấp dưới hoặc chia sẻ link mời và tự duyệt thẳng lên trạng thái Đang hoạt động mà không bị kẹt ở bước chờ HR duyệt.
    - Ngay khi Giám đốc tạo và kích hoạt tài khoản đầu tiên mang chức năng Giám đốc Nhân sự / Trưởng phòng Tuyển dụng, hệ thống tự động chuyển sang Chế độ Vận hành chuẩn (Standard Mode) — bàn giao quyền duyệt bước 2 lại cho bộ phận Nhân sự.
1. Xử lý Nhân sự Nghỉ việc & Tái kích hoạt (Inactive -> Active):
- Khi chuyển sang Đã nghỉ việc: Hệ thống lập tức thu hồi token đăng nhập, khóa quyền truy cập data, nhưng giữ nguyên toàn bộ lịch sử giao dịch và báo cáo hoa hồng cũ (không xóa bản ghi để bảo toàn sổ cái tài chính). Data khách hàng đang chăm sóc sẽ được giữ nguyên và do cấp trên quyết định chuyển từng cái cho ai hay chọn chuyển hết về kho chung của Trưởng nhóm/Trưởng phòng.
  - Tái kích hoạt (Re-hire): Khi nhân sự cũ quay lại làm việc, HR hoặc Quản lý cấp cao của nhánh đó có thể bấm Kích hoạt lại trên chính hồ sơ cũ (giữ nguyên mã nhân viên cũ hoặc cập nhật phòng ban/cấp bậc mới) thay vì tạo tài khoản trùng lặp.
Bổ sung thêm là 1 tổng giám đốc có thể có nhiều giám đốc khối kinh doanh, trong giám đốc khối kinh doanh có cấp dưới là quản lý ban, cấp dưới nữa là phòng -> nhóm -> nhân sự.
Bổ sung thêm về tài khoản là khi đăng ký chỉ có thể có lựa chọn đăng ký bằng tài khoản google hoặc admin tự tạo thủ công)
Tương dương bổ sung vào phân cấp là cấp ban nữa. Dưới giám đốc khối,... là Ban rồi mới đến phòng.
Phần quan trọng: Mọi hoạt động, sự kiện của mọi tài khoản phải được log hết lại không bỏ sót phần nào. Admin có thể xem hết log của mọi tài khoản.
Phần 2 là quản lý Data:
Mọi cấp (nhân sự kinh doanh) đều có thể tự thêm data khách hàng riêng (ngoại trừ các cấp,  phòng, giám đốc có tính riêng như hành chính hay điều hành). cá nhân thì tự thêm cho cá nhân, các cấp trên thì có thể thêm vào từng nguồn riêng, mỗi nguồn có thể phân chia điều chỉnh cho các cấp dưới như nào,). (mọi cấp đều có phần tải lên danh sách khách hàng thủ công qua excel hoặc nhập trang tính (có tùy chọn nhập các data hiện tại ) hoặc tạo webhoook riêng.
Và phần quan trọng nhất là từ phòng/ban/giám đốc  marketing đổ về cây của tổng giám đốc. Tổng giám đốc sẽ quyết định data khách hàng đổ về cho những giám đốc khối nào (Đổ về theo cấu hình chia đều hoặc vòng lặp ví dụ gd này 1 data, gd kia 2 data chia theo từng nguồn (do phòng maketting tạo). giám đốc khối sẽ uqyets định cho các cấp dưới và ... đến nhân viên. LƯU Ý: Các cấp trên có thể tắt và điều chỉnh tính năng phân bổ của các cấp dưới và các cấp trên sẽ quyết định các cấp dưới có thể chia đều hay theo phân bổ tự cấu hình k. Ví dụ trường hợp tổng giám đốc cấu hình cho 1 giám đốc khối kd 1 như sau: Tự động chia từ giám đốc khối xuống trưởng nhóm để trưởng nhóm tự phân bổ thủ công cho nhân viên (thì trong cây giám đốc khối đó sẽ mặc định bị mất đi (ẩn k xem được) các phần phân bổ và đến trưởng nhóm sẽ tự phân bổ cho nhân sự cấp dưới) vì tổng giám đốc set cây đó như vậy.
Tiếp theo là kho khách hàng (là những khách hàng được nhân sự chuyển về kho): Mỗi cấp sẽ có 1 kho chứa các kho của cấp dưới. Và các cấp trên có thể điều chỉnh những cấp nào, nhân sự được truy cập kho. ví dụ 1 nhân sự chỉ có thể xem được kho của nhóm hoặc có thể xem được kho của của cong ty tùy theo setup của các cấp trên. LƯU Ý: Kho số mặc định sẽ không có số của data đó tránh nhân sự khai thác kho số mà không nhận về (Api kho số tuyệt đối không được lấy cả số về vì nếu lấy cả số về dù ẩn ở front end sẽ vẫn bị nhân sự check qua api). (Bổ sung cho logic phần code là các nhân sự chỉ gọi được api data đã được cấp cho nhân sự hoặc cấp đó nếu khác cây hoặc không có quyền sẽ không được xem dù cho có id data)
Đó là toàn bộ phần quản lý data và sale.
Bây giờ là phần data chi tiết: 1 data sẽ có các trường như id, số điện thoại,nguồn, thông tin (Chứa mọi dữ liệu khác như email, tracking trong này), log hệ thống (log các lịch sử thời gian, sự kiện (gán nhân sự, cấp), ghi chú của từng sale, lịch sử trạng thái với từng nhân sự, ngày cập nhật data, tên gợi nhớ, lịch sử nhân sự), trạng thái hiện tại, điểm đánh giá (ẩn sẽ chi tiết ở phần sau)
Tiếp phần quản lý data khách hàng và nhân sự:
mỗi data có các trạng thái sau: Đang chăm sóc, Đang liên hệ, Không quan tâm, Không nghe máy (Lần 1,2,3 hệ thống tự động đánh dấu theo mỗi lần chọn), Số sai, Đã học BMDTHH,... Admin có thể tùy chỉnh trạng thái toàn hệ thống, chỉnh sửa các trạng thái. Đặc biệt khi quản lý trạng thái ở admin có phần sự kiện thời gian tự động kích hoạt  với mỗi trạng thái với data đang được gán cho nhân sự, ví dụ trạng thái Đang chăm sóc nếu quá 7 ngày sẽ thông báo, Không nghe máy lần 1 sau 1 tiếng hoặc 1 ngày nếu nhân sự không cập nhật trạng thái sẽ thông báo hoặc tự động đẩy về kho,...
Với các trạng thái mua hàng như Đã cọc khóa học chuyên Sâu, Đã mua khóa học chuyên sâu, Đã nạp tiền hoặc Đang giao dịch sẽ có phần nhập số tiền do nhân sự nhập thủ công khi đó data đó trong danh sách liên hệ sẽ tự động nhảy về danh sách khách hàng và có thêm thông tin về giao dịch, doanh thu của khách (Sẽ ứng với các phần sau này phát triển là quản lý khách hàng.Ở kho số bạn sẽ phải chọn từ ngôn ngữ, database, thuật toán tìm kiếm, sắp xếp làm sao cho tối ưu nhất trên server, khi nhân sự vào kho số có thể nhận data về nhưng không được nhận liên tục đến 10 data bị giới hạn 1h sau mới nhận lại được hay thời gian tùy chỉnh do admin setup)
Kế hoạch sau này là phát triển thêm phần quản lý khách hàng, số tiền khách, doanh số 
Yêu cầu hệ thống: Chia ra rõ 2 phần là front end và back end.
Hiện tại làm chi tiết back end với những ngôn ngữ và database tối ưu nhất (Có thể dùng nhiều ngôn ngữ database cho từng phần). Ưu tiên Go + Rust kết hợp với kafka,... back end sẽ tối ưu cho cả 3 nền tảng front sau này phát hành đó là web, mobile gồm android và ios. 
Phần front hiện tại chỉ làm bản web (lên kế hoạch làm bản mobile cho android và ios sau (ưu tiên rust). Bản web hiện tại bạn cũng được sử dụng mọi ngôn ngữ, thư viện. Yêu cầu giao diện logic, chi tiết từng phần. Phải tạo phân tích chi tiết từng phần cần gì, style toàn hệ thống, thiết kế giao diện toàn hệ thống, bố cục toàn hệ thống.
phân tích chi tiết từng phần sử dụng db gì, ngôn ngữ gifd. Tích hợp những công nghệ tiên tiến nhất: http3, webgpu, gRPC,...
Thêm phần thông báo: Có nhiều loại thông báo toàn hệ thống, thông báo trong công ty, thông báo cập nhật bảo trì, thông báo khi được nhận data (các cấp trên khi nhận được data cấp trên nữa có thể cấu hình (gồm cấp trên cấu hình và admin cấu hình) bật hoặc tắt thông báo khi có data mới để vào chia (Nếu chia thủ công) và đã đã tự động chia data...
Thông báo lương, thông báo từng phần,...
Làm 1 phần thông báo riêng để đọc các thông báo, đánh dấu đã đọc.
Khi code để sẵn các phần để sau này phát triển hệ thống nhắn tin nội bộ (Phần này là kế hoạch sau này thôi):
Các tài khoản trong công ty có thể search theo mã nhân viên (Mỗi tài khoản có mã nhân viên riêng) để nhắn tin với nhau).
Nhắn tin trong từng nhóm, cấp (nếu từng cấp và admin bật cho cấp đó)
Tạo nhóm chung gồm nhiều nhân viên trong công ty.
về phòng marketing: Các nhân sự trong phòng sẽ tạo nguồn để đẩy data về có thể gán nguồn đó cho nhân sự cụ thể nào để tính tiền hoa hồng, thống kê chi tiết

## PHẦN 1: TỔNG QUAN HỆ THỐNG & NGHIÊN CỨU NGHIỆP VỤ CỐT LÕI

### 1.1. Bối cảnh nghiệp vụ đặc thù của Apex Fintech
Apex Fintech hoạt động trong lĩnh vực công nghệ tài chính và đầu tư hàng hóa phái sinh (Thành viên Kinh doanh của Sở Giao dịch Hàng hóa Việt Nam – MXV, vận hành trên hạ tầng giao dịch CQG) kết hợp hệ sinh thái đào tạo thực chiến (Khóa cơ bản *Bí Mật Đầu Tư Hàng Hóa – BMDTHH*, *Khóa học Giao dịch Hàng hóa Chuyên sâu*, *Master Trading*). 

Khác với các CRM bán lẻ thông thường, hệ thống CRM của Apex Fintech phải giải quyết đồng thời **5 bài toán nghiệp vụ phức tạp cấp doanh nghiệp**:
1. **Cấu trúc tổ chức đa cây (Multi-Tree Organization):** Nhiều Tổng Giám đốc (CEO) vận hành độc lập hoặc bán độc lập dưới một hệ thống thống nhất, với phân cấp sâu **6 tầng** (CEO $\rightarrow$ Giám đốc $\rightarrow$ Ban $\rightarrow$ Phòng $\rightarrow$ Nhóm $\rightarrow$ Nhân sự).
2. **Đa phòng ban chuyên biệt nhưng tách quyền dữ liệu tuyệt đối:** Sales, Marketing, HR, Điều hành/Giám sát (Operations/Compliance) và Hành chính dùng chung một lõi dữ liệu nhưng nhìn thấy **các lát cắt dữ liệu (Data Views) và quyền thao tác hoàn toàn khác nhau**.
3. **Chuỗi phân bổ Data phân tầng có quyền "Ghi đè & Xuyên tầng":** Dòng data từ Marketing đổ về nút gốc CEO và phân rã theo trọng số qua từng cấp, nhưng cấp trên có toàn quyền khóa, tắt hoặc ép cơ chế chia xuyên qua các cấp trung gian.
4. **Kho số (Data Pool) an toàn tuyệt đối (Zero-Leakage) ở tầng API:** Chống hoàn toàn hành vi soi DevTools/Network lấy SĐT chưa nhận, chống IDOR/BOLA, chống tranh chấp đồng thời (Race Condition) và chống gom số (Anti-Hoarding).
5. **Phễu chuyển đổi Tài chính & Sổ cái Hoa hồng đa nguồn:** Kết nối liền mạch từ Data lạnh $\rightarrow$ Học BMDTHH $\rightarrow$ Cọc/Mua khóa Chuyên sâu $\rightarrow$ Mở tài khoản MXV/Nạp ký quỹ/Giao dịch Lot, đồng thời tính hoa hồng 3 nguồn cho Marketing và ghi nhận 100% Audit Log không bỏ sót.

### 1.2. Năm nguyên tắc thiết kế tối thượng (Architectural Pillars)
| Nguyên tắc | Mô tả triển khai bắt buộc |
| :--- | :--- |
| **1. Strict Identity Separation** | Tách biệt hoàn toàn bảng dữ liệu, cổng đăng nhập, JWT Issuer và giao diện giữa **System Admin** và **Business User**. |
| **2. Zero-Trust PII & BOLA Guard** | Mọi truy vấn API đều kiểm tra quyền sở hữu/nhánh cây ở tầng Backend & Database. API Kho số **tuyệt đối không trả SĐT thô** trong JSON response. |
| **3. Policy-Driven Hierarchy** | Quyền xem, quyền chia data, quyền vào kho số được tính toán động từ cây phân cấp (`ltree`) và chính sách ghi đè từ cấp trên (Backend quyết định, Frontend chỉ hiển thị theo manifest). |
| **4. Zero-Omission Auditability** | 100% thao tác (kể cả hành động xem, bấm nút thất bại 403, tự động thu hồi SLA) được đẩy bất đồng bộ qua Kafka vào kho lưu trữ bất biến ClickHouse. |
| **5. Polyglot Performance & Multi-Platform** | Kết hợp **Go** (linh hoạt nghiệp vụ) + **Rust** (tốc độ cực đại, an toàn bộ nhớ cho Kho số/Phân bổ/SLA/Tài chính) + **Kafka**, chuẩn hóa API cho Web hiện tại và Mobile (ưu tiên Rust Core) sau này. |

---

## PHẦN 2: KIẾN TRÚC TÀI KHOẢN, CÂY TỔ CHỨC 6 CẤP & VÒNG ĐỜI NGƯỜI DÙNG

### 2.1. Phân tách 2 loại tài khoản riêng biệt
1. **Tài khoản Quản trị Hệ thống (`System Admin`):**
   - Nằm hoàn toàn ngoài cây tổ chức kinh doanh; không được gán data, không nhận hoa hồng.
   - Truy cập qua subdomain/cổng riêng (VD: `admin-crm.apexfintech.vn`).
   - Xác thực: Do Admin cấp cao khởi tạo thủ công (Email/Password hoặc Google Workspace SSO nội bộ) + **bắt buộc 2FA (TOTP/Passkey)** và khuyến nghị giới hạn IP (IP Allowlist).
   - Quyền hạn: Tạo nhiều nút gốc Tổng Giám đốc (CEO); cấu hình tham số toàn cục (trạng thái data, luật SLA tự động, giới hạn nhận kho số, công thức hoa hồng mặc định); xử lý tài khoản đăng ký tự do; xem toàn bộ Audit Log toàn hệ thống.
2. **Tài khoản Người dùng Nghiệp vụ (`Business User`):**
   - Truy cập qua cổng chính (`crm.apexfintech.vn`).
   - **Cơ chế Đăng ký & Tạo tài khoản (Theo đúng yêu cầu):**
     - *Cách 1 – Tự đăng ký:* **Chỉ duy nhất qua Google OAuth 2.0** (tự do hoặc đi kèm Link mời định danh). Không cho đăng ký mật khẩu tự tạo nhằm giảm rủi ro tài khoản rác và định danh thật qua Google Account.
     - *Cách 2 – Tạo thủ công bởi Admin (hoặc Giám đốc ở chế độ Bootstrap):* Nhập trước `google_email` chính thức của nhân sự để khởi tạo hồ sơ ở trạng thái `PRE_PROVISIONED` hoặc `ACTIVE`. Lần đầu nhân sự đăng nhập bằng "Sign in with Google", hệ thống tự động liên kết (bind) `google_sub` (ID bất biến của Google) vào tài khoản đó.

### 2.2. Cấu trúc Cây Tổ chức 6 Cấp (Multi-Tree Hierarchy – Bổ sung cấp Ban)
Admin có thể tạo nhiều **Tổng Giám đốc (CEO)** làm các nút gốc (`Root Node`) độc lập. Một CEO có thể có **nhiều Giám đốc Khối Kinh doanh** cùng các Giám đốc chức năng (Nhân sự, Marketing, Điều hành/Giám sát, Hành chính).

| Cấp độ | Chức danh chuẩn | Vị trí trên Cây (`ltree` depth) | Phạm vi kiểm soát & Đặc quyền chính |
| :--- | :--- | :--- | :--- |
| **Level 1 (Root)** | **Tổng Giám đốc (CEO)** | Depth 1 (`t1`) | Quản lý toàn bộ 1 cây công ty/chi nhánh. Xem P&L tổng, quyết định luật chia data nguồn Marketing xuống các Giám đốc Khối, tắt/bật/xuyên tầng quyền phân bổ của toàn cây bên dưới. |
| **Level 2** | **Giám đốc (Director)** | Depth 2 (`t1.d2`) | Chia theo Khối: **Giám đốc Khối KD** (có thể có nhiều GĐ Khối dưới 1 CEO), **GĐ Nhân sự**, **GĐ Marketing**, **GĐ Điều hành/Giám sát**, **GĐ Hành chính**. |
| **Level 3** | **Quản lý Ban (Division Mgr)** | Depth 3 (`t1.d2.b3`) | *(Cấp bổ sung)* Quản lý một **Ban** gồm nhiều Phòng ban trực thuộc (VD: Ban Kinh doanh Miền Bắc, Ban Marketing Performance). Điều phối data & nhân sự giữa các Phòng trong Ban. |
| **Level 4** | **Trưởng phòng (Dept Mgr)** | Depth 4 (`t1.d2.b3.p4`) | Quản lý trực tiếp 1 **Phòng** (Phòng KD, Phòng Marketing, Phòng Tuyển dụng...). **Đây là cấp bậc tối thiểu được phép tạo Link mời đăng ký tài khoản** và duyệt nhân sự Bước 1. |
| **Level 5** | **Trưởng nhóm (Team Leader)** | Depth 5 (`t1.d2.b3.p4.g5`) | Quản lý nhóm 5–15 nhân sự. Chia data cho nhân viên (nếu không bị cấp trên khóa), quản lý Kho số cấp Nhóm, hỗ trợ chốt khách, giám sát KPI ngày. |
| **Level 6.1** | **Chuyên viên (Senior)** | Depth 6 (`...g5.u6`) | Nhân sự chính thức bậc cao; nhận data điểm cao hơn/hạn mức kho cao hơn/bậc hoa hồng cao hơn. |
| **Level 6.2** | **Nhân viên (Staff)** | Depth 6 (`...g5.u6`) | Nhân sự chính thức trực tiếp khai thác data, tư vấn khóa BMDTHH/Chuyên sâu, mở TK MXV hoặc vận hành chiến dịch Marketing. |
| **Level 6.3** | **Thực tập sinh (Intern)** | Depth 6 (`...g5.u6`) | Nhân sự thử việc; giới hạn quota nhận data ngày & kho số, cấm xuất dữ liệu, áp dụng bậc hoa hồng thử việc. |

> **Nguyên tắc bất biến của Cây:** Mọi nút cấp trên (`ancestor`) có quyền xem, điều chỉnh cấp bậc, điều chuyển nhánh, khóa/mở khóa dữ liệu và can thiệp phê duyệt đối với toàn bộ nhánh con (`descendants`) trực thuộc, **trừ khi bị giới hạn bởi Quyền Chức năng (VD: HR bị che SĐT khách hàng) hoặc Chính sách Khóa từ cấp cao hơn**.

### 2.3. Phân tách Chức năng Chuyên biệt theo Khối (Functional Modules Matrix)
Mỗi nhánh/phòng ban ngoài cấp bậc (Level 1–6) đều được gắn một **Mã Chức năng (`department_function`)** quyết định giao diện, menu và bộ quyền dữ liệu riêng:

| Khối chức năng | Nghiệp vụ trọng tâm trên CRM | Quyền dữ liệu & Giới hạn bảo mật đặc thù |
| :--- | :--- | :--- |
| **1. Kinh doanh (Sales)** | Nhận/thêm data, chăm sóc phễu (Call/Zalo/Zoom), ghi nhận BMDTHH, nhập tiền cọc/mua khóa Chuyên sâu, nạp ký quỹ MXV, lấy data từ Kho số. | Chỉ xem data của mình (cấp quản lý xem nhánh con). **Cấm xóa cứng data**. Chỉ tương tác Kho số trong phạm vi cấp trên mở. |
| **2. Marketing** | Tạo/quản lý Nguồn (Sources), Chiến dịch, Link UTM/Webhook, nhập chi phí quảng cáo (Ad Spend), theo dõi phễu chuyển đổi & **Sổ cái Hoa hồng 3 nguồn**. | **3 nguồn hoa hồng:** (1) Tuyển dụng nội bộ qua ref link đạt thâm niên/KPI; (2) Khách đạt chuẩn (CPA: học/cọc/mở TK/nạp tiền); (3) Doanh số/Rebate (tỷ lệ % phí/số lot của tệp khách gắn mã nguồn MKT). Được thêm/sửa/xem báo cáo MKT & đối soát hoa hồng. Không can thiệp danh sách chăm sóc trực tiếp của Sales (trừ chỉ số phễu & trạng thái ẩn PII tùy cấu hình). |
| **3. Nhân sự (HR)** | Duyệt kích hoạt Bước 2 (Trưởng phòng Tuyển dụng), quản lý cây tổ chức, cấp mã nhân viên, thăng/giáng cấp, điều chuyển, nghỉ việc/tái kích hoạt, chấm công/chốt bảng lương & tổng hợp hoa hồng. | Xem toàn bộ cây nhân sự trong nhánh CEO/Khối. **Bắt buộc ẩn tuyệt đối SĐT/Email chi tiết của Khách hàng/Lead** để chống rò rỉ tài sản data. |
| **4. Điều hành & Giám sát (Operations / Compliance / Risk)** | QA chất lượng tư vấn, xử lý tranh chấp data/cướp khách giữa các Sales, duyệt ngoại lệ (chuyển chủ sở hữu, điều chỉnh trạng thái khách đạt chuẩn), giám sát bất thường. | Quyền truy xuất **Audit Log trong phạm vi cây CEO**, nghe ghi âm/xem toàn bộ lịch sử chăm sóc, **khóa tạm thời quyền nhận data mới & quyền vào Kho số** của nhân sự vi phạm quy chế. |
| **5. Hành chính (Office Admin)** | Quản lý tài sản cấp phát (SIM số công ty, laptop, chỗ ngồi), lưu trữ hợp đồng bản cứng, thủ tục nhận việc/bàn giao khi nghỉ việc. | Chỉ xem hồ sơ nhân sự cơ bản (Họ tên, Phòng ban, Cấp bậc, Trạng thái, Ngày vào/nghỉ việc). **Cấm tuyệt đối** truy cập dữ liệu khách hàng và báo cáo tài chính/hoa hồng. |

### 2.4. Vòng đời Tài khoản, Luồng Phê duyệt & Chế độ Khởi tạo (State Machine)

```text
                       [Đăng ký bằng Google OAuth]
                                    │
                                    ▼
                        (1) TÀI KHOẢN MỚI (NEW)
                                    │
            ┌───────────────────────┴───────────────────────┐
            ▼ (Qua Link mời hợp lệ từ Level <= 4)           ▼ (Không có Link mời)
   [Kiểm tra Chế độ Cây]                                (2b) CHỜ ADMIN XỬ LÝ
    ├── Standard Mode ──► (2a) CHỜ DUYỆT CHUYÊN MÔN          (PENDING_ADMIN)
    │                     (Chủ link / Trưởng phòng           Chỉ thông báo cho
    │                      gán cấp bậc & duyệt B1)           System Admin gắn
    │                               │                        cây & kích hoạt
    │                               ▼                               │
    │                     (2c) CHỜ DUYỆT NHÂN SỰ                    │
    │                     (Trưởng phòng Tuyển dụng                  │
    │                      cấp Mã NV & duyệt B2)                    │
    │                               │                               │
    └── Bootstrap Mode ─────────────┼───────────────────────────────┤
        (Cây mới chưa có HR:        │                               │
         Giám đốc/CEO tự duyệt)     │                               │
                                    ▼                               ▼
                         (3) ĐANG HOẠT ĐỘNG (ACTIVE) ◄──────────────┘
                                    │
                         (Nghỉ việc / Sa thải)
                                    ▼
                         (4) ĐÃ NGHỈ VIỆC (INACTIVE)
                                    │
                     (HR hoặc Cấp cao duyệt Re-hire)
                                    ▼
                         (3) ĐANG HOẠT ĐỘNG (ACTIVE)
```

**Các quy tắc nghiệp vụ chặt chẽ của State Machine:**
1. **Link mời định danh (Signed Invite Token):**
   - Chỉ tài khoản từ **Level 4 (Trưởng phòng)** trở lên (Level 1, 2, 3, 4) mới có nút tạo Link mời.
   - Link chứa mã định danh ngắn (opaque token lưu DB, hạn sử dụng tùy chỉnh hoặc số lượt dùng tối đa), ánh xạ sẵn: `inviter_user_id`, `target_org_node_id`, `default_department_function`, `marketing_recruiter_id` (nếu link do Marketing chia sẻ tuyển dụng để tự động ghi nhận Nguồn Hoa hồng 1!).
2. **Quyền vượt cấp trong quá trình duyệt:** Khi hồ sơ đang ở `PENDING_DEPT_APPROVAL` hoặc `PENDING_HR_APPROVAL`, mọi cấp trên trực tiếp trong cùng nhánh cây (Quản lý Ban, Giám đốc Khối, CEO) đều xem được danh sách chờ, có thể chỉnh sửa vị trí/cấp bậc hoặc bấm **Duyệt thay (Override Approve)** (mọi hành động duyệt thay đều ghi rõ vào Audit Log).
3. **Chế độ Khởi tạo (Bootstrap Mode $\rightarrow$ Standard Mode):**
   - Khi System Admin vừa tạo 1 Tổng Giám đốc (hoặc Giám đốc nhánh gốc) mới, cờ `tree_bootstrap_mode = TRUE` được bật tự động trên nút gốc đó.
   - Ở chế độ này, CEO/Giám đốc được phép tạo thủ công hoặc share link và **duyệt thẳng** nhân sự xuống `ACTIVE` mà không bị treo ở bước chờ HR.
   - **Điểm chuyển pha tự động:** Ngay khoảnh khắc tài khoản đầu tiên có `department_function = 'HR'` và `level <= 4` (Giám đốc Nhân sự / Quản lý Ban Nhân sự / Trưởng phòng Tuyển dụng) được kích hoạt (`ACTIVE`) trong cây đó, hệ thống tự động bật `tree_bootstrap_mode = FALSE` và gửi thông báo bàn giao quy trình duyệt Bước 2 sang bộ phận Nhân sự.
4. **Quy trình Nghỉ việc (`ACTIVE` $\rightarrow$ `INACTIVE`) & Xử lý Data tồn đọng:**
   - Ngay lập tức thu hồi toàn bộ JWT/Refresh Token (đẩy `user_id` + `token_version` vào Redis Blacklist $\rightarrow$ đá văng phiên làm việc trong vòng `< 1 giây`).
   - Toàn bộ lịch sử chăm sóc, giao dịch khách hàng và sổ cái hoa hồng cũ được **giữ nguyên bất biến**.
   - **Data đang ôm của nhân sự nghỉ việc:** Chuyển vào trạng thái treo có kiểm soát (`ORPHAN_HOLD` gắn nhãn *“Thuộc NV đã nghỉ việc”*), vẫn neo tại nhánh của nhân sự đó. Cấp trên trực tiếp (Trưởng nhóm / Trưởng phòng / Quản lý Ban...) nhận thông báo để chọn: **(a) Chuyển thủ công từng data cho từng sale cụ thể**, hoặc **(b) Chuyển hàng loạt (Batch Transfer) về Kho số của Nhóm/Phòng**.
5. **Tái kích hoạt (`INACTIVE` $\rightarrow$ `ACTIVE` – Re-hire):**
   - HR hoặc Quản lý cấp cao tìm hồ sơ cũ (theo Google Email / Mã NV), bấm **Tái kích hoạt**, chọn giữ nguyên hoặc cập nhật vị trí cây mới/cấp bậc mới. Toàn bộ lịch sử công tác trước đó nối tiếp trên 1 `user_id` duy nhất (tránh trùng lặp tài khoản và sai lệch báo cáo nhân sự).

---

## PHẦN 3: THIẾT KẾ NGHIỆP VỤ QUẢN LÝ DATA, PHÂN BỔ ĐA TẦNG & KHO SỐ

### 3.1. Cơ chế Nạp Data Đa Kênh (Multi-Channel Data Ingestion)
Mọi nhân sự thuộc Khối Kinh doanh & Marketing (trừ các khối đặc thù như Hành chính, Điều hành/Giám sát, HR) đều có quyền nạp data theo phạm vi cấp bậc:
- **Thêm thủ công:** Nhân sự Level 6 thêm trực tiếp vào tệp cá nhân (`owner_id = self`, `source_type = PERSONAL`). Các cấp quản lý (Level 1–5) có thể thêm vào **Nguồn riêng (Custom Source)** của cấp mình và kích hoạt chia cho tuyến dưới.
- **Import Excel / CSV & Đồng bộ Google Sheets:**
  - Giao diện mapping cột thông minh (Auto-detect cột SĐT, Tên, Email, Ghi chú, Nguồn).
  - **Tùy chọn xử lý trùng lặp khi Import (Theo đúng yêu cầu):**
    - `SKIP_EXISTING`: Bỏ qua SĐT đã tồn tại trong cùng cây CEO.
    - `MERGE_EXISTING`: Cập nhật/bổ sung thông tin vào trường `info` (JSONB), ghi thêm 1 dòng sự kiện tái nhập (Re-import Log) và tùy chọn cập nhật trạng thái/điểm đánh giá mà không làm mất lịch sử cũ.
  - Chuẩn hóa SĐT tự động về chuẩn E.164 (`+84...`) và so khớp bằng **HMAC-SHA256 Blind Index** trên SĐT đã mã hóa.
- **Custom Webhooks (Theo từng Nguồn / Chiến dịch / Cấp):**
  - Cho phép Marketing và các cấp quản lý tạo Endpoint Webhook riêng (VD: `POST /api/v1/webhooks/leads/{source_token}`) tích hợp Landing Page, Facebook Lead Ads, TikTok Instant Forms, Zalo OA, Google Forms.
  - Bảo mật bằng chữ ký `X-Apex-Signature` (HMAC-SHA256) + `Idempotency-Key` chống đẩy trùng khi mạng lag.
  - Mọi lead từ Webhook đi thẳng vào Kafka topic `crm.leads.ingested` để xử lý bất đồng bộ với tốc độ hàng chục nghìn lead/phút mà không gây nghẽn API.

### 3.2. Động cơ Phân bổ Data Phân cấp & Cơ chế "Khóa / Xuyên tầng" (Hierarchical Routing & Policy Override Engine)

Đây là một trong những điểm kỹ thuật đắt giá nhất của hệ thống. Dòng chảy chuẩn:
`Marketing Source` $\longrightarrow$ `CEO (L1)` $\longrightarrow$ `GĐ Khối (L2)` $\longrightarrow$ `Quản lý Ban (L3)` $\longrightarrow$ `Trưởng phòng (L4)` $\longrightarrow$ `Trưởng nhóm (L5)` $\longrightarrow$ `Nhân sự (L6)`.

#### A. Thuật toán phân bổ trên mỗi nút (Node Routing Algorithms)
Cấu hình **độc lập cho từng Nguồn Marketing (`source_id`)** (hoặc dùng cấu hình mặc định `DEFAULT`):
1. **Chia đều (Round-Robin):** Lần lượt xoay vòng các nhánh con đủ điều kiện (đang `ACTIVE`, không bị Operations khóa nhận data, chưa chạm trần quota ngày).
2. **Chia theo Tỷ lệ Vòng lặp (Smooth Weighted Round-Robin – Thuật toán Nginx SWRR):**
   - Ví dụ: CEO cấu hình Nguồn *Facebook BMDTHH*: GĐ Khối 1 (trọng số `1`), GĐ Khối 2 (trọng số `2`).
   - Sử dụng **Smooth Weighted Round-Robin** thay vì chia cục bộ, đảm bảo thứ tự phân bổ mượt mà (`GĐ2, GĐ1, GĐ2, GĐ2, GĐ1, GĐ2...`) thay vì dồn 2 số liên tiếp cục bộ, lưu trạng thái con trỏ trọng số nguyên tử trong Redis/Rust.
3. **Phân bổ Thủ công (Manual Holding Queue):** Data dừng lại tại hộp thư đến của cấp đó để quản lý tự tích chọn chia tay cho cấp dưới.

#### B. Cơ chế Ghi đè, Khóa quyền & Xuyên tầng (Hierarchical Policy Override & Passthrough)
Giải quyết triệt để kịch bản yêu cầu: *CEO thiết lập nhánh GĐ Khối KD 1 tự động chạy thẳng từ GĐ Khối xuống Trưởng nhóm (bỏ qua can thiệp của GĐ Khối, Quản lý Ban, Trưởng phòng) để Trưởng nhóm tự phân bổ thủ công cho nhân viên $\rightarrow$ Toàn bộ màn hình/tính năng phân bổ ở GĐ Khối, Ban, Phòng thuộc nhánh này tự động bị ẩn và khóa tuyệt đối.*

**Thiết kế kỹ thuật Policy Engine:**
Mỗi quy tắc phân bổ lưu bản ghi `distribution_policies`:
- `scope_org_node_id`: Nút áp dụng (VD: Nhánh GĐ Khối KD 1).
- `source_id`: Nguồn cụ thể hoặc `ALL_SOURCES`.
- `defined_by_node_id` & `defined_by_level`: Cấp tạo luật (VD: Level 1 – CEO).
- `routing_mode`: `AUTO_ROUND_ROBIN` | `AUTO_WEIGHTED` | `MANUAL` | `DIRECT_PASSTHROUGH`.
- `target_level`: Cấp đích nhận data (VD: `LEVEL_5_TEAM_LEADER` – hệ thống tự động tìm toàn bộ Trưởng nhóm hợp lệ nằm trong cây con của GĐ Khối 1 theo `ltree` và áp dụng thuật toán chia trực tiếp tới họ).
- `locked_levels`: Mảng các cấp bị khóa quyền cấu hình cho nguồn này (VD: `[2, 3, 4]`).
- `allow_subordinate_auto_mode`: `BOOLEAN` (quyết định cấp đích như Trưởng nhóm chỉ được chia thủ công hay được phép bật chia tự động cho nhân viên).

**Cơ chế thực thi kép (Backend Enforcement + Frontend Capability Manifest):**
1. **Tại Backend (API Security):** Khi bất kỳ user nào (VD: Trưởng phòng thuộc GĐ Khối 1) gọi API đọc hoặc sửa cấu hình chia data cho `source_id`, Policy Engine truy ngược từ Root (`CEO`) xuống nút hiện tại. Thấy `LEVEL_4` nằm trong `locked_levels` của luật cấp cao hơn $\rightarrow$ trả về `403 Forbidden (POLICY_LOCKED_BY_ANCESTOR)`.
2. **Tại Frontend (Dynamic UI):** Khi user đăng nhập hoặc mở module Phân bổ, Backend trả kèm `effective_distribution_manifest`. Nếu toàn bộ nguồn của user đó đều bị cấp trên khóa, **Menu/Tab "Cấu hình Phân bổ" tự động ẩn hoàn toàn**; nếu chỉ bị khóa một số nguồn, các nguồn đó biến mất khỏi màn hình cấu hình của họ (hoặc chỉ hiện trạng thái chỉ đọc nếu CEO cho phép xem).

### 3.3. Kiến trúc Kho số (Hierarchical Data Pool) & Bảo mật Chống Rò rỉ API

#### A. Mô hình Kho lồng ghép đa tầng & Ma trận phân quyền động
- Mỗi nút tổ chức có một Kho số logic gắn với `pool_org_path` (`ltree`):
  - Data được nhân sự trả về kho (hoặc bị hệ thống SLA tự động thu hồi) mặc định gắn `pool_org_path` tại cấp Nhóm (hoặc cấp do quy định cấu hình).
  - Do cấu trúc cây `ltree`: **Kho cấp Phòng = hợp của Kho Phòng + toàn bộ Kho các Nhóm con** (`pool_org_path <@ 't1.d2.b3.p4'`). Tương tự lên Ban, Khối và **Kho Công ty (CEO)**.
- **Phân quyền truy cập Kho động:** Cấp trên thiết lập `pool_access_scope` cho từng nhánh hoặc từng cá nhân cụ thể:
  - *Ví dụ:* Thực tập sinh chỉ được set `pool_access_scope = OWN_TEAM` (chỉ thấy kho Nhóm mình); Chuyên viên xuất sắc được Giám đốc mở `pool_access_scope = OWN_BLOCK` hoặc `COMPANY_ROOT` (thấy toàn bộ kho công ty thuộc cây CEO).

#### B. Bảo mật API Kho số Zero-Leakage & Chống IDOR/BOLA (Tuyệt đối)
1. **Tuyệt đối không trả SĐT thô ở API Kho số (`GET /api/v1/pool/leads`):**
   - Tầng Backend sử dụng **Strict Output DTO riêng biệt (`PoolLeadSummaryDTO`)** và câu truy vấn SQL **không hề `SELECT` cột `phone_encrypted`**.
   - Payload JSON trả về chỉ gồm: `pool_item_id`, `phone_masked` (sinh sẵn dạng `098****412` hoặc chỉ hiện 3 số đầu/cuối – hoặc ẩn hoàn toàn `**********` theo cấu hình Admin), `source_name`, `alias_hint`, `last_status`, `returned_count`, `entered_pool_at`, `tags` (tuyệt đối không có SĐT thật, không có Email thật, không có `hidden_score`).
   - Nhờ đó, dù nhân sự mở Chrome DevTools / Burp Suite / Postman soi raw HTTP response cũng **không bao giờ thấy được SĐT thật** khi chưa bấm nhận số.
2. **Phòng thủ tuyệt đối IDOR / BOLA (`GET /api/v1/leads/{lead_id}`):**
   - Mọi API truy cập chi tiết data hoặc cập nhật data bắt buộc đi qua **Data Scope Guard Middleware + SQL Predicate**:
     - Nhân sự Level 6: `WHERE id = $lead_id AND owner_user_id = $current_user_id AND is_in_pool = FALSE`.
     - Cấp Quản lý (Level 1–5): `WHERE id = $lead_id AND owner_org_path <@ $current_user_org_path` (thuộc nhánh con của mình trong cùng cây CEO).
     - Khối HR / Hành chính: Chặn hoàn toàn ở RBAC Guard (trả `403`).
   - Nếu bất kỳ ai cố tình truyền `lead_id` của cây CEO khác, của sale khác cùng nhóm, hoặc của data đang nằm trong Kho số $\rightarrow$ Trả về `403 Forbidden`, đồng thời bắn ngay sự kiện `SECURITY_BOLA_ATTEMPT` vào Audit Log & cảnh báo Khối Điều hành/Admin!

#### C. Tối ưu Thuật toán Tìm kiếm, Sắp xếp & Cơ chế Giới hạn Nhận số (Anti-Hoarding & Race-Condition Free)
Vì Kho số có thể chứa hàng trăm nghìn đến hàng triệu bản ghi và hàng trăm sale truy cập, lọc, tranh nhau nhận số cùng lúc, phân hệ này được tách riêng viết bằng **Rust (`apex-pool-engine`)** kết hợp **PostgreSQL Partial Index + Valkey/Redis Lua**:

1. **Tối ưu Tìm kiếm & Sắp xếp (Server-side Optimization):**
   - **PostgreSQL Partial Composite Index:** Tạo chỉ mục riêng chỉ dành cho các bản ghi đang ở trong kho (`WHERE is_in_pool = TRUE AND deleted_at IS NULL`) kết hợp `GiST(pool_org_path)` + `BTREE(source_id, current_status_id, pool_priority_rank DESC, entered_pool_at DESC)`. Chỉ mục cực nhỏ gọn, nằm gọn trong RAM (Shared Buffers).
   - **Keyset Pagination (Cursor-based Pagination):** Thay thế `OFFSET/LIMIT` chậm chạp bằng Cursor `(pool_priority_rank, entered_pool_at, id)` giúp tốc độ tải trang 1 hay trang 500 đều ổn định ở mức `< 5ms`.
   - **Smart Pool Ranking (Ẩn):** Mặc định sắp xếp ưu tiên theo thuật toán kết hợp `hidden_score` và thời gian chờ trong kho (để data chất lượng tốt không bị chôn vùi), đồng thời hỗ trợ lọc nhanh theo Nguồn, Trạng thái trước khi vào kho, Thời gian vào kho, Số lần quay vòng.
2. **Thuật toán Nhận số Nguyên tử & Chống Spam/Gom số (Atomic Claim + Configurable Rate Limit):**
   - **Tham số Admin tùy chỉnh toàn cục (hoặc theo cấp bậc Level 6.1/6.2/6.3):**
     - `max_claims_per_burst`: Mặc định `10` data.
     - `cooldown_duration_seconds`: Mặc định `3600` giây (1 giờ) kể từ khi chạm mốc 10 data (hoặc Sliding Window tùy chọn).
     - `max_active_leads_cap`: Giới hạn trần số data đang chăm sóc cùng lúc (tùy chọn chống ôm số không gọi).
   - **Luồng thực thi nguyên tử (Zero Race Condition):**
     - *Bước 1 (Redis Lua Script – `< 1ms`):* Kiểm tra 3 điều kiện nguyên tử trong 1 lệnh Lua:
       1. User có đang trong thời gian khóa Cooldown (`pool:cooldown:{user_id}`) hay không? Nếu có $\rightarrow$ trả về `429 Too Many Requests` kèm số giây còn lại chính xác (`retry_after_sec`).
       2. User có vượt quá hạn mức `max_claims_per_burst`?
       3. Khóa phân tán ngắn hạn lên `pool:lock:{lead_id}` (`SET NX EX 5`) để đảm bảo chỉ duy nhất 1 người trong số 50 người bấm cùng mili-giây được đi tiếp.
     - *Bước 2 (PostgreSQL Atomic Update):*
       `UPDATE leads SET is_in_pool = FALSE, owner_user_id = $user, owner_org_path = $user_path, claimed_at = NOW(), status_version = status_version + 1 WHERE id = $lead_id AND is_in_pool = TRUE AND pool_org_path <@ $allowed_scope RETURNING *;`
     - *Bước 3 (Commit Counter & Real-time Eviction):* Nếu SQL update thành công 1 dòng $\rightarrow$ tăng biến đếm burst trong Redis (nếu đạt `10` thì set khóa `pool:cooldown:{user_id}` TTL = `3600s` và reset burst), giải mã SĐT trả riêng cho người nhận thành công, đẩy sự kiện `LeadClaimed` lên Kafka $\rightarrow$ WebSocket lập tức xóa dòng data đó khỏi màn hình Kho số của tất cả các sale khác theo thời gian thực!

### 3.4. Cấu trúc Bản ghi Data, Trạng thái Động, SLA Tự động & Chuyển đổi Khách hàng

#### A. Chi tiết Trường dữ liệu của 1 Data (`leads`)
| Nhóm trường | Tên trường | Kiểu & Giải thích chi tiết |
| :--- | :--- | :--- |
| **Định danh** | `id` | `UUIDv7` (sắp xếp theo thời gian sinh, tối ưu B-Tree Index). |
| **Liên hệ (Bảo mật)** | `phone_encrypted`, `phone_hash`, `phone_masked` | Mã hóa AES-256-GCM tại DB; `phone_hash` (HMAC-SHA256) dùng check trùng siêu tốc; `phone_masked` cho Kho số. |
| **Nguồn & Gán** | `source_id`, `marketing_owner_id`, `tree_root_id`, `owner_user_id`, `owner_org_path` | Tách biệt rạch ròi **`marketing_owner_id`** (người MKT mang data về để tính hoa hồng 3 nguồn vĩnh viễn) và **`owner_user_id`** (Sales hiện tại đang chăm sóc). |
| **Thông tin mở rộng** | `alias_name`, `info` (`JSONB`) | Tên gợi nhớ do sale/hệ thống đặt; `info` chứa toàn bộ dữ liệu động: Email, địa chỉ, UTM (`utm_source`, `utm_campaign`, `ad_id`), form answers, tracking ID, mã khóa học quan tâm. |
| **Trạng thái & SLA** | `current_status_id`, `status_version`, `no_answer_count`, `sla_next_trigger_at`, `updated_at` | `status_version` tăng mỗi lần đổi trạng thái giúp SLA Worker không bắn nhầm cảnh báo cho trạng thái cũ. |
| **Chấm điểm ẩn** | `hidden_score` (`SMALLINT 0-1000`), `score_factors` (`JSONB`) | **Điểm đánh giá ẩn** tính tự động dựa trên chất lượng nguồn, mức độ đầy đủ hồ sơ, số lần khách tự đăng ký lại, độ trễ phản hồi và hệ số suy giảm khi bị trả kho. **Tuyệt đối che khỏi API của Sales.** |
| **Lịch sử toàn phần** | Bảng con `lead_activities` & `lead_ownership_history` | Lưu trọn vẹn không mất dấu: Mọi mốc thời gian, sự kiện gán/chuyển nhân sự & cấp bậc, ghi chú chi tiết của *từng sale*, lịch sử đổi trạng thái gắn với *từng sale*, lịch sử trả kho/nhận kho. |

#### B. Trạng thái Động (Admin CRUD) & Tự động đếm "Không nghe máy"
- System Admin có giao diện toàn quyền thêm/sửa/sắp xếp/ẩn các trạng thái toàn hệ thống (VD: `Mới tiếp nhận`, `Đang liên hệ`, `Đang chăm sóc`, `Không nghe máy`, `Không quan tâm`, `Số sai`, `Đã đăng ký BMDTHH`, `Đã học BMDTHH`, `Đã cọc khóa học chuyên sâu`, `Đã mua khóa học chuyên sâu`, `Đã nạp tiền`, `Đang giao dịch`...).
- **Cơ chế tự động tăng bậc (`auto_increment_counter`):**
  - Trạng thái `Không nghe máy` được cấu hình cờ `is_counter_status = TRUE`, `max_counter = 3` (Admin tùy chỉnh được).
  - Khi Sales bấm chọn `Không nghe máy`: hệ thống tự động đánh dấu **Không nghe máy – Lần 1**, lần tiếp theo tự nhảy **Lần 2**, lần tiếp theo tự nhảy **Lần 3** (hiển thị nhãn động rõ ràng).
  - *Chống gian lận (Anti-Abuse):* Admin có thể cấu hình `min_interval_between_increments` (VD: ít nhất 30 phút giữa 2 lần bấm "Không nghe máy") để tránh việc sale bấm liên tiếp 3 lần trong 10 giây nhằm đẩy data xấu về kho lấy lượt khác. Bộ đếm `no_answer_count` được theo dõi theo từng chu kỳ sở hữu của từng sale.

#### C. Động cơ Sự kiện Thời gian Tự động (SLA Automation Engine)
Mỗi trạng thái trong màn hình cấu hình Admin có thể gắn **một hoặc nhiều Luật SLA (`status_sla_rules`)**:
- **Cấu trúc 1 Luật SLA:**
  - *Điều kiện kích hoạt:* Trạng thái `X` (có thể chỉ định riêng từng bậc như `Không nghe máy - Lần 1` hay `Lần 3`) + Thời gian không có cập nhật mới (`duration`: phút / giờ / ngày, hỗ trợ tùy chọn *chỉ tính trong giờ hành chính* hoặc *24/7*).
  - *Hành động tự động (Actions):*
    1. `NOTIFY_OWNER`: Gửi cảnh báo In-App / Web Push / (sau này Mobile Push) cho Sales phụ trách.
    2. `NOTIFY_MANAGER`: Cảnh báo vượt cấp lên Trưởng nhóm / Trưởng phòng.
    3. `AUTO_RETURN_TO_POOL`: Tự động thu hồi data về Kho số (chọn đích: Kho Nhóm / Kho Phòng / Kho Công ty), ghi log hệ thống `SYSTEM_SLA_RECLAIM`, xóa quyền truy cập của sale đó tức thì.
    4. `ADJUST_HIDDEN_SCORE`: Tự động cộng/trừ điểm đánh giá ẩn của data.
- *Ví dụ thực tế đúng yêu cầu:*
  - Luật 1: `Đang chăm sóc` > **7 ngày** không cập nhật $\rightarrow$ Gửi cảnh báo cho Sales & Trưởng nhóm.
  - Luật 2: `Không nghe máy (Lần 1)` > **1 giờ** không cập nhật $\rightarrow$ Nhắc nhở Sales gọi lại; > **24 giờ** không cập nhật $\rightarrow$ Tự động thu hồi đẩy về Kho Nhóm.

#### D. Luồng Chuyển đổi Data $\rightarrow$ Khách hàng (Lead-to-Customer Promotion)
- Các trạng thái thuộc nhóm tài chính (`is_conversion_status = TRUE`): `Đã cọc khóa học chuyên sâu`, `Đã mua khóa học chuyên sâu`, `Đã nạp tiền`, `Đang giao dịch`.
- **Cơ chế kích hoạt:**
  1. Khi Sales chọn một trong các trạng thái này, giao diện bật ngay **Modal Xác nhận Giao dịch (Financial Capture Modal)** bắt buộc nhập:
     - Loại giao dịch (Cọc Khóa Chuyên sâu / Mua trọn gói Khóa Chuyên sâu / Nạp ký quỹ MXV / Giao dịch phát sinh).
     - **Số tiền (`amount` – kiểu `NUMERIC(18,2)` chính xác tuyệt đối, không dùng float)** & Đơn vị tiền tệ (`VND` / `USD`).
     - Mã tài khoản MXV / CQG (nếu có), ngày giao dịch, ghi chú & đính kèm ảnh biên lai chuyển khoản (tải lên S3/MinIO).
  2. Trong **1 Transaction ACID duy nhất trên PostgreSQL**:
     - Tạo (hoặc liên kết nếu khách đã mua trước đó) bản ghi trong bảng **`customers`** (Phân hệ Khách hàng chính thức).
     - Chuyển trạng thái bản ghi trong danh sách Liên hệ (Lead) thành `CONVERTED_TO_CUSTOMER` (tự động rời khỏi Danh sách Data/Lead thô và xuất hiện tại **Danh sách Khách hàng**).
     - Khởi tạo bản ghi giao dịch trong bảng **`customer_transactions`** (trạng thái `PENDING_VERIFY` chờ Kế toán/Điều hành duyệt đối soát hoặc `CONFIRMED` theo cấu hình).
     - Bắn sự kiện `CustomerRevenueRecorded` qua Kafka $\rightarrow$ Tự động tính toán ghi nhận **Hoa hồng Nguồn 2 (Khách đạt chuẩn – CPA)** và chuẩn bị dữ liệu cho **Hoa hồng Nguồn 3 (Doanh số)** cho nhân sự Marketing (`marketing_owner_id`) và Sales!

---

## PHẦN 4: HỆ THỐNG AUDIT LOG TOÀN DIỆN (ZERO-OMISSION AUDIT ARCHITECTURE)

Để đáp ứng yêu cầu: *"Mọi hoạt động, sự kiện của mọi tài khoản phải được log hết lại không bỏ sót phần nào. Admin có thể xem hết log của mọi tài khoản"*, hệ thống áp dụng kiến trúc **Ghi nhật ký 2 tầng bất biến (Dual-Layer Immutable Audit)**:

1. **Tầng 1 – Access & API Telemetry (Middleware tại Go API Gateway):**
   - Ghi nhận mọi yêu cầu HTTP/WebSocket: Đăng nhập Google, đăng xuất, xem chi tiết 1 Lead (ai vừa nhìn thấy SĐT nào lúc mấy giờ!), tìm kiếm Kho số, xuất báo cáo, và đặc biệt là mọi lỗi `401 / 403 / 429` (phát hiện kẻ dò ID hoặc spam kho số).
   - Kèm thông tin ngữ cảnh: `actor_id`, `actor_type` (`ADMIN` | `BUSINESS_USER` | `SYSTEM`), `actor_org_path`, `ip_address`, `user_agent`, `device_id`, `request_id`, `latency_ms`.
2. **Tầng 2 – Domain State Mutation (Transactional Outbox Pattern):**
   - Mọi thao tác làm thay đổi dữ liệu trong PostgreSQL (duyệt tài khoản, đổi cấp bậc, sửa luật chia data, đổi trạng thái lead, sửa ghi chú, nhập tiền khách hàng, chuyển data nghỉ việc...) đều ghi 1 dòng vào bảng `outbox_audit_events` **trong cùng Transaction với nghiệp vụ** $\rightarrow$ Đảm bảo nghiệp vụ thành công là chắc chắn có Log (Zero-Omission).
   - Lưu đầy đủ `before_state` (JSON), `after_state` (JSON) và `changed_fields` để System Admin và Điều hành có thể xem **So sánh Trước/Sau (Visual JSON Diff)** trực quan.
3. **Đường ống Lưu trữ Bất biến (PostgreSQL Outbox $\rightarrow$ ClickHouse):**
   - Rust Audit Worker đọc **trực tiếp** bảng `outbox_audit_events` (cơ chế `FOR UPDATE SKIP LOCKED`), gom lô (batch insert) rồi ghi thẳng vào **ClickHouse** (Engine `MergeTree`, phân vùng theo tháng `PARTITION BY toYYYYMM(occurred_at)`). Dòng chỉ được đánh dấu `published_at` **sau khi** lô đã ghi thành công, nên không mất dòng nào.
   - **Ưu điểm vượt trội:** Nén dữ liệu gấp 8–10 lần so với PostgreSQL, không làm chậm hệ thống CRM chính, cho phép Admin lọc tìm hàng trăm triệu dòng log theo `actor_id`, `lead_id`, `action_type`, `ip_address` trong vòng dưới `200ms`, và có thể cấu hình quyền chỉ ghi (`INSERT ONLY`, cấm `UPDATE/DELETE`) để chống chỉnh sửa dấu vết.
   - Chi tiết kỹ thuật và lý do bỏ chặng trung gian qua Kafka: `docs/11-audit-pipeline.md`.

---

## PHẦN 5: KIẾN TRÚC KỸ THUẬT BACKEND (GO + RUST + KAFKA + POLYGLOT DB)

### 5.1. Sơ đồ Kiến trúc Tổng thể (High-Level System Architecture)

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│                        CLIENTS (MULTI-PLATFORM READY)                        │
│   [Web App: React 19 + TS]   │   [Future Android/iOS: Rust Core + UI]        │
│   (Admin Portal & CRM Portal)│   (Shared REST OpenAPI 3.1 + WebSocket)       │
└──────────────┬───────────────┴──────────────────────┬────────────────────────┘
               │ HTTPS (REST/JSON)                    │ WSS (Real-time Events)
               ▼                                      ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                 EDGE & API GATEWAY / BFF (Go + Envoy/Traefik)                │
│  • TLS Termination • Google OAuth2 / JWT + Redis Blacklist • Rate Limiter    │
│  • Dual-Portal Isolation • BOLA Guard • Tầng 1 Audit Telemetry               │
└──────┬─────────────────────────┬──────────────────────────────┬──────────────┘
       │ gRPC (Protobuf)         │ gRPC (Protobuf)              │ WSS Push
       ▼                         ▼                              ▼
┌──────────────────────┐ ┌───────────────────────────┐ ┌───────────────────────┐
│   GO MICROSERVICES   │ │     RUST CORE ENGINES     │ │ REALTIME & NOTIFY (Go)│
│  (Business & CRUD)   │ │ (Ultra-Fast & Zero-Bug)   │ │                       │
│                      │ │                           │ │ • WebSocket Hub       │
│ 1. IAM & Org Tree    │ │ 1. Distribution & Pool    │ │ • SLA/Approval Alerts │
│    (6 Levels, ltree, │ │    Engine (SWRR Routing,  │ │ • Pool Live Eviction  │
│    Bootstrap, Invite)│ │    Policy Override Lock,  │ │ • Future FCM / APNs   │
│ 2. CRM Core & Ingest │ │    Atomic Claim Lua/SQL)  │ └───────────▲───────────┘
│    (Leads, Excel,    │ │ 2. SLA Timer & Automation │             │
│    Sheets, Webhooks, │ │    Worker (Epoch Timers)  │             │
│    Customer Promote) │ │ 3. Finance, 3-Stream MKT  │             │
│ 3. HR / Ops / Admin  │ │    Commission & Hidden    │             │
│    Modules           │ │    Lead Scoring Engine    │             │
└──────────┬───────────┘ └────────────┬──────────────┘             │
           │                          │                            │
           └──────────────┬───────────┘                            │
                          ▼                                        │
┌──────────────────────────────────────────────────────────────────┴───────────┐
│                   APACHE KAFKA (KRaft Mode – Event Backbone)                 │
│  Topics: crm.leads.ingested │ crm.leads.lifecycle │ crm.pool.events          │
│          crm.sla.triggers   │ crm.finance.ledger  │ crm.notifications.*      │
└──────────┬──────────────────────────┬──────────────────────────┬─────────────┘
           │                          │                          │
           ▼                          ▼                          ▼
┌────────────────────┐     ┌────────────────────┐     ┌────────────────────────┐
│   POSTGRESQL 17    │     │ VALKEY / REDIS 8   │     │      CLICKHOUSE        │
│   (Master OLTP)    │     │ (In-Memory State)  │     │  (Audit Log & OLAP)    │
│ • ltree Org Trees  │     │ • Pool Cooldown &  │     │ • 100% Immutable Audit │
│ • Leads & Partial  │     │   Atomic Locks     │     │   Logs (Billions rows) │
│   Pool Indexes     │     │ • SWRR Pointers    │     │ • Marketing ROI/Funnel │
│ • Customers & ACID │     │ • JWT Blacklist    │     │ • Sales KPI Analytics  │
│   Ledger + Outbox  │     │ • SLA Delayed ZSET │     │                        │
│   (Audit Outbox →  │     │                    │     │                        │
│    Rust Worker)     │     │                    │     │                        │
└────────────────────┘     └────────────────────┘     └────────────────────────┘
           │
           ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│              S3-COMPATIBLE STORAGE (MinIO / AWS S3 – Encrypted)              │
│   • Import Excel/CSV • Biên lai cọc/nạp tiền • Ghi âm QA • Hồ sơ nhân sự     │
└──────────────────────────────────────────────────────────────────────────────┘
```

### 5.2. Phân công Ngôn ngữ thông minh: Tại sao chọn Go + Rust + Kafka?

| Thành phần | Công nghệ chính | Lý do chuyên sâu (Technical Justification) |
| :--- | :--- | :--- |
| **API Gateway, IAM, Org Tree, CRM CRUD, Ingestion, WebSocket Hub** | **Go (Golang 1.24+)**<br>*(Fiber/Chi/Echo, pgx, gRPC/Connect)* | Tốc độ phát triển nhanh cho nghiệp vụ doanh nghiệp phức tạp nhiều màn hình/CRUD; Goroutine xử lý hàng chục nghìn kết nối WebSocket & đồng bộ Excel/Google Sheets cực nhẹ; biên dịch nhanh, dễ bảo trì cho đội ngũ Backend. |
| **Lead Distribution, Kho số (Pool Engine), SLA Automation, Sổ cái Hoa hồng & Hidden Scoring, Audit Consumer** | **Rust (Tokio + Axum + Tonic + SQLx + `rust_decimal`)** | **Không có Garbage Collector (Zero GC pauses)** $\rightarrow$ độ trễ P99 ổn định ở mức mili-giây khi hàng trăm sale tranh nhau nhận số; kiểu `Decimal` chính xác tuyệt đối cho tiền nạp/hoa hồng 3 nguồn; an toàn bộ nhớ khi xử lý luồng sự kiện Kafka throughput cao; **tái sử dụng chung crate logic (`apex-domain-rs`) cho App Mobile Android/iOS sau này!** |
| **Message Broker & Event Streaming** | **Apache Kafka (KRaft Mode)** | Không cần ZooKeeper; bảo đảm thứ tự sự kiện theo khóa phân vùng (`partition_key = lead_id` hoặc `tree_root_id`); chịu tải đột biến khi Marketing chạy chiến dịch đổ về hàng chục nghìn lead cùng lúc; tách rời hoàn toàn luồng ghi Audit Log & SLA khỏi API chính. |
| **Cơ sở dữ liệu Giao dịch (OLTP)** | **PostgreSQL 17** | Hỗ trợ extension **`ltree`** đẳng cấp thế giới cho Cây tổ chức 6 cấp & Kho số lồng ghép; `JSONB` + `GIN Index` cho trường `info` động; **Partial Indexes** tối ưu Kho số; ACID tuyệt đối cho tài chính & Transactional Outbox. |
| **Cơ sở dữ liệu Audit & Phân tích (OLAP)** | **ClickHouse** | Giải quyết triệt để bài toán *“log hết mọi hành động không bỏ sót”* mà không làm phình hay treo PostgreSQL; truy vấn báo cáo phễu Marketing/Sales theo thời gian thực cực nhanh. |
| **Bộ nhớ đệm & Điều phối đồng thời** | **Valkey / Redis Cluster** | Lua Script nguyên tử cho giới hạn nhận Kho số (10 số / 1h), khóa chống Race Condition, thu hồi phiên đăng nhập tức thì khi nhân sự nghỉ việc, và bộ đếm thời gian trễ SLA. |

### 5.3. Thiết kế Lược đồ Cơ sở Dữ liệu Cốt lõi (Core Schema Blueprint)

Dưới đây là cấu trúc logic các bảng nền tảng trên **PostgreSQL 17** (sử dụng `UUIDv7` cho toàn bộ khóa chính):

1. **Nhóm Danh tính & Cây Tổ chức (IAM & Multi-Tree):**
   - `system_admins`: `id`, `email`, `password_hash`, `google_sub`, `totp_secret_enc`, `is_active`, `allowed_ips`, `created_at`. *(Tách hoàn toàn khỏi business users)*.
   - `org_trees`: `id`, `code`, `name`, `ceo_user_id`, `is_bootstrap_mode` (`BOOLEAN DEFAULT TRUE`), `dedup_policy`, `created_at`.
   - `org_nodes`: `id`, `tree_id`, `parent_id`, `node_type` (`CEO`|`DIRECTOR`|`DIVISION`|`DEPARTMENT`|`TEAM`), `department_function` (`SALES`|`MARKETING`|`HR`|`OPS_COMPLIANCE`|`ADMIN_OFFICE`|`EXECUTIVE`), `name`, **`org_path` (`LTREE`, GiST Index)**, `manager_user_id`.
   - `users`: `id`, `employee_code`, `google_email` (`UNIQUE`), `google_sub` (`UNIQUE`), `full_name`, `avatar_url`, `tree_id`, `org_node_id`, **`user_org_path` (`LTREE`, GiST Index)**, `level` (`1..6`), `sub_level` (`SENIOR`|`STAFF`|`INTERN`), `department_function`, `account_status` (`NEW`|`PENDING_DEPT`|`PENDING_HR`|`PENDING_ADMIN`|`ACTIVE`|`INACTIVE`), `is_data_intake_frozen` (`BOOLEAN` – do Operations bật khi vi phạm), `pool_access_path` (`LTREE` – phạm vi kho số được cấp), `recruited_by_marketing_id`, `token_version`, `hired_at`, `resigned_at`.
   - `invite_links`: `id`, `token_hash`, `tree_id`, `target_org_node_id`, `created_by_user_id`, `marketing_ref_user_id`, `max_uses`, `used_count`, `expires_at`, `is_revoked`.
   - `approval_requests`: `id`, `user_id`, `invite_link_id`, `current_step` (`DEPT_STEP_1`|`HR_STEP_2`|`ADMIN_ASSIGN`), `step1_approver_id`, `step1_approved_at`, `step2_approver_id`, `step2_approved_at`, `assigned_level`, `notes`.

2. **Nhóm Data, Nguồn, Phân bổ & Kho số (Data & Routing Core):**
   - `lead_sources`: `id`, `tree_id`, `name`, `source_category` (`MARKETING_AD`|`MANUAL_MANAGER`|`PERSONAL`|`WEBHOOK`|`SHEET_IMPORT`), `created_by_user_id`, `marketing_campaign_id`, `webhook_secret_enc`, `is_active`.
   - `distribution_policies`: `id`, `tree_id`, `source_id` (`NULL = default`), `scope_org_node_id`, `scope_org_path` (`LTREE`), `defined_by_node_id`, `defined_by_level`, `routing_mode` (`ROUND_ROBIN`|`WEIGHTED`|`MANUAL`|`PASSTHROUGH`), `target_level`, `locked_levels` (`SMALLINT[]`), `allow_subordinate_auto` (`BOOLEAN`), `weights_config` (`JSONB`: `[{node_id, weight}]`), `is_active`.
   - `lead_statuses`: `id`, `code`, `name`, `color_hex`, `sort_order`, `is_counter_status` (`BOOLEAN`), `max_counter`, `min_counter_interval_sec`, `is_conversion_status` (`BOOLEAN`), `requires_amount_input` (`BOOLEAN`), `is_system_default`, `is_active`.
   - `status_sla_rules`: `id`, `status_id`, `counter_value` (`NULL` hoặc `1, 2, 3`), `trigger_after_seconds`, `working_hours_only`, `action_type` (`NOTIFY_OWNER`|`NOTIFY_MANAGER`|`AUTO_RETURN_TO_POOL`|`ADJUST_SCORE`), `target_pool_level`, `score_delta`, `is_active`.
   - `leads`: `id` (`UUIDv7`), `tree_id`, `source_id`, `marketing_owner_id`, `phone_encrypted`, `phone_hash` (`UNIQUE(tree_id, phone_hash)` tùy cấu hình), `phone_masked`, `alias_name`, `info` (`JSONB` + `GIN`), `current_status_id`, `no_answer_count`, `status_version` (`INT`), `hidden_score` (`SMALLINT`), `owner_user_id`, `owner_org_path` (`LTREE`), `is_in_pool` (`BOOLEAN`), `pool_org_path` (`LTREE`), `entered_pool_at`, `pool_return_count`, `is_converted_customer` (`BOOLEAN`), `customer_id`, `last_contacted_at`, `created_at`, `updated_at`.
     - *Chỉ mục sống còn:*
       - `idx_leads_pool_fast` trên `(pool_org_path, source_id, current_status_id, hidden_score DESC, entered_pool_at DESC)` **`WHERE is_in_pool = TRUE AND is_converted_customer = FALSE`** (Giúp Kho số query siêu tốc).
       - `idx_leads_owner_active` trên `(owner_user_id, current_status_id, updated_at DESC)` **`WHERE is_in_pool = FALSE AND is_converted_customer = FALSE`**.
       - `idx_leads_org_subtree` (`GiST` trên `owner_org_path`).
   - `lead_activities` *(Partition theo tháng)*: `id`, `lead_id`, `actor_user_id`, `actor_org_path`, `activity_type` (`NOTE`|`STATUS_CHANGE`|`ASSIGN`|`CLAIM_POOL`|`RETURN_POOL`|`SLA_RECLAIM`|`REIMPORT`), `from_status_id`, `to_status_id`, `counter_step`, `note_content`, `metadata` (`JSONB`), `created_at`.

3. **Nhóm Khách hàng, Doanh thu & Hoa hồng 3 Nguồn Marketing (Finance & Phase 2 Foundation):**
   - `customers`: `id`, `tree_id`, `origin_lead_id`, `full_name`, `phone_encrypted`, `phone_hash`, `mxv_account_code`, `cqg_account_code`, `primary_sales_user_id`, `marketing_owner_id`, `total_course_revenue` (`NUMERIC(18,2)`), `total_margin_deposited` (`NUMERIC(18,2)`), `total_lots_traded` (`NUMERIC(14,4)`), `customer_tier`, `converted_at`.
   - `customer_transactions`: `id`, `customer_id`, `lead_id`, `tx_type` (`COURSE_DEPOSIT`|`COURSE_FULL`|`MARGIN_DEPOSIT`|`MARGIN_WITHDRAW`|`TRADING_LOT_FEE`), `amount` (`NUMERIC(18,2)`), `currency`, `lot_volume` (`NUMERIC(14,4)`), `evidence_s3_key`, `recorded_by_user_id`, `verified_by_user_id`, `verify_status` (`PENDING`|`VERIFIED`|`REJECTED`), `occurred_at`.
   - `marketing_campaigns` & `marketing_ad_spends`: Quản lý chiến dịch, UTM/Ref link và nhập chi phí quảng cáo ngày để ClickHouse tính tự động `CPL`, `CAC`, `ROI`.
   - `commission_ledger` *(Append-Only – Không bao giờ sửa/xóa, chỉ ghi bút toán điều chỉnh)*: `id`, `beneficiary_user_id`, `department_function`, `commission_stream` (`MKT_RECRUITMENT`|`MKT_QUALIFIED_CPA`|`MKT_REVENUE_REBATE`|`SALES_COURSE`|`SALES_TRADING`), `ref_entity_type`, `ref_entity_id`, `base_amount`, `rate_percent`, `commission_amount` (`NUMERIC(18,2)`), `settlement_period` (`YYYY-MM`), `status` (`ACCRUED`|`APPROVED`|`PAID`|`CLAWBACK`), `created_at`.

4. **Nhóm Hành chính & Điều hành (HR / Ops / Office Admin):**
   - `office_assets`: Quản lý SIM số công ty, laptop, chỗ ngồi gắn với `assigned_user_id`, tự động hiện danh sách cần thu hồi khi HR bấm `INACTIVE` nhân sự.
   - `compliance_disputes`: Phiếu khiếu nại trùng data, tranh chấp chủ sở hữu khách hàng, nhật ký khóa nhận data của Operations.

5. **Bảng ClickHouse (`audit_logs`):**
   - `event_id`, `occurred_at` (`DateTime64(3)`), `tree_id`, `actor_type`, `actor_id`, `actor_email`, `actor_org_path`, `action` (`LowCardinality(String)`), `resource_type`, `resource_id`, `http_method`, `http_path`, `http_status`, `ip_address`, `user_agent`, `device_id`, `before_json` (`String`), `after_json` (`String`), `risk_flag` (`UInt8` – đánh dấu truy cập 403/BOLA bất thường).

### 5.4. Chiến lược API Tối ưu cho Đa nền tảng (Web + Android + iOS)
- **Contract-First OpenAPI 3.1 (REST JSON) + WebSocket:**
  - Mọi endpoint chuẩn hóa đường dẫn `/api/v1/...`, định dạng lỗi nhất quán (RFC 9457 Problem Details), hỗ trợ Cursor Pagination (nhẹ băng thông 4G/5G cho Mobile) và ETag caching.
  - Từ 1 file OpenAPI 3.1 duy nhất, tự động sinh client SDK chuẩn type cho TypeScript (Web) và Rust/Dart/Swift/Kotlin (Mobile).
- **Bảo mật Phiên đa thiết bị:**
  - Access Token JWT (hạn `15 phút`, chứa `user_id`, `portal_type`, `token_version`, `level`, `dept_fn`) + Refresh Token xoay vòng (Rotation) gắn `device_id` (lưu `HttpOnly Secure SameSite` Cookie trên Web; lưu Keychain/Keystore mã hóa trên Mobile).
  - Quản lý danh sách thiết bị đang đăng nhập; khi HR chuyển nhân sự sang `INACTIVE`, tăng `token_version` trong Redis $\rightarrow$ lập tức đăng xuất đồng thời cả Web lẫn Mobile.

---

## PHẦN 6: KIẾN TRÚC FRONTEND WEB & LỘ TRÌNH MOBILE (ƯU TIÊN RUST)

### 6.1. Kiến trúc Frontend Web (Triển khai Giai đoạn 1)
Vì đây là hệ thống CRM nội bộ doanh nghiệp giàu tương tác thời gian thực (bảng dữ liệu chục nghìn dòng, cây tổ chức kéo thả, sơ đồ chia data, slide-over drawer cập nhật tức thì), kiến trúc **SPA hiệu năng cao (React 19 + TypeScript)** vượt trội hơn SSR truyền thống về độ mượt thao tác:

| Hạng mục | Thư viện / Công nghệ đề xuất | Mục đích sử dụng trong Apex CRM |
| :--- | :--- | :--- |
| **Core Framework** | **React 19 + TypeScript 5.x + Vite** | Tốc độ build tức thì, kiểm soát chặt kiểu dữ liệu (Strict Type Safety). |
| **Kiến trúc thư mục** | **Feature-Sliced Design (FSD)** | Tách rạch ròi: `app/`, `pages/`, `widgets/`, `features/`, `entities/`, `shared/` và tách 2 entry bundle riêng biệt cho **Admin Portal** vs **Business CRM Portal**. |
| **Routing & Server State** | **TanStack Router + TanStack Query v5** | Quản lý cache thông minh, tự động đồng bộ lại dữ liệu khi có WebSocket event, Optimistic UI khi nhận Kho số hoặc đổi trạng thái. |
| **High-Velocity Tables** | **TanStack Table v8 + TanStack Virtual** | Render mượt mà 60fps bảng 10.000+ dòng Data/Kho số/Audit Log mà không giật lag trình duyệt. |
| **UI System & Styling** | **Tailwind CSS v4 + shadcn/ui (Radix Primitives)** | Truy cập phím tắt toàn diện (Accessibility), tùy biến tuyệt đối Design Tokens theo thương hiệu Apex Fintech, không phụ thuộc UI kit cồng kềnh. |
| **Sơ đồ Cây & Phân bổ** | **React Flow (`@xyflow/react`)** | Vẽ trực quan **Cây Tổ chức 6 cấp** (zoom/pan/kéo thả điều chuyển) và **Studio Phân bổ Data** (nhìn rõ đường đi của từng nguồn & nhánh đang bị khóa xuyên tầng). |
| **Biểu đồ & Phân tích** | **Apache ECharts** | Biểu đồ Phễu chuyển đổi (Marketing Funnel), ROI/Ad Spend, Doanh số/Lot giao dịch, Biểu đồ hiệu suất Sales theo thời gian thực. |
| **Form & Validation** | **React Hook Form + Zod** | Xác thực chặt chẽ form nhập tiền cọc/nạp, cấu hình trọng số chia data, cấu hình SLA. |
| **Real-time Client** | **Native WebSocket + Auto-Reconnect State (Zustand)** | Nhận tin báo duyệt tài khoản, cảnh báo SLA quá hạn, tự động xóa dòng data trong Kho số ngay khi đồng nghiệp vừa bấm nhận. |

### 6.2. Lộ trình Kiến trúc Mobile Android & iOS (

*(Tiếp nối liền mạch và nâng cấp hoàn thiện Bản Phân tích & Thiết kế Hệ thống **Apex Fintech Enterprise CRM Platform – Phiên bản 1.1**, bắt đầu từ mục **6.2** và bổ sung đầy đủ các phân hệ chuyên sâu: Ma trận Công nghệ & DB theo từng Module, Tích hợp HTTP/3 – gRPC – WebGPU, Hệ thống Thông báo Đa tầng, Kiến trúc Chờ sẵn cho Nhắn tin Nội bộ, và Bản thiết kế Toàn diện Style – Bố cục – Giao diện Hệ thống).*

---

### 6.2. Lộ trình Kiến trúc Mobile Android & iOS (Ưu tiên Lõi Rust – Shared Rust Core)

Đối với hệ sinh thái di động (triển khai ở Giai đoạn 3), đặc thù của nhân sự kinh doanh Apex Fintech là **gọi điện liên tục, di chuyển giữa Wi-Fi văn phòng và mạng 4G/5G, nhận cảnh báo SLA tức thì và xử lý nhanh dữ liệu khách hàng có độ bảo mật cao**. Để đạt hiệu năng tiệm cận phần cứng, tiết kiệm pin và không phải viết trùng lặp nghiệp vụ hai lần cho Android/iOS, kiến trúc tối ưu nhất năm 2026 là **Headless Shared Rust Core + Native UI**:

```text
┌─────────────────────────────────────────────────────────────────────────┐
│                       THIN NATIVE UI SHELL LAYER                        │
│     [ iOS App: SwiftUI ]                [ Android App: Jetpack Compose ]│
│   (Mượt 120Hz, Dark Mode chuẩn OS, CallKit / TelecomManager, Biometrics)│
└───────────────────┬─────────────────────────────────┬───────────────────┘
                    │ Swift FFI (Auto-gen)            │ Kotlin FFI (Auto-gen)
                    └───────────────┬─────────────────┘
                                    ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                  MOZILLA UniFFI / CRUX BRIDGE LAYER                     │
│        (Sinh mã binding tự động an toàn kiểu dữ liệu cho Swift/Kotlin)  │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                SHARED RUST CORE CRATE (`apex-mobile-core`)              │
│ • Networking: `quinn` / `reqwest` (HTTP/3 QUIC Connection Migration)    │
│ • API Protocol: `tonic` / `prost` (Protobuf gRPC – gọn hơn JSON 5–8 lần)│
│ • Local Encrypted DB: SQLite + SQLCipher (mã hóa AES-256 trên máy)      │
│ • State & Business Rules: `rust_decimal`, SLA countdown, Offline Queue  │
│ • Real-time Stream: WebTransport / WSS Multiplexer (Pool, Notify, Chat) │
│ • Shared Crates: Dùng chung 100% logic domain (`apex-domain-rs`) với BE │
└─────────────────────────────────────────────────────────────────────────┘
```

**Tại sao kiến trúc `Shared Rust Core (UniFFI) + SwiftUI/Jetpack Compose` vượt trội cho Apex Fintech:**
1. **Viết lõi 1 lần – Dùng chung từ Backend tới Mobile:** Toàn bộ logic tính hoa hồng (`rust_decimal`), kiểm tra hợp lệ SĐT, giải mã trạng thái SLA, xử lý hàng đợi đồng bộ offline và tầng mạng đều viết trong crate `apex-mobile-core`. Tầng SwiftUI/Jetpack Compose chỉ làm nhiệm vụ render giao diện chuẩn bản địa và gọi API phần cứng (FaceID/Vân tay, gọi điện nhanh, Push Notification FCM/APNs).
2. **An toàn dữ liệu tuyệt đối trên thiết bị Sales:** Dữ liệu cache trên máy Sales được lưu trong SQLite mã hóa bằng **SQLCipher** quản lý trực tiếp từ Rust (khóa lưu trong iOS Keychain / Android StrongBox Keystore). Ngay khi HR chuyển trạng thái nhân sự sang `INACTIVE`, Rust Core nhận lệnh `REMOTE_WIPE` qua push/socket và lập tức xóa sạch toàn bộ dữ liệu khách hàng lưu đệm trên điện thoại.
3. **Phương án thay thế rút ngắn thời gian (Fast-Track Option):** Nếu cần phát hành Mobile cực nhanh với đội ngũ Web sẵn có, có thể sử dụng **Tauri 2 Mobile** (giữ nguyên **Rust Core** bên dưới nhưng tái sử dụng tầng UI React Web tối ưu responsive). Tuy nhiên về dài hạn cho trải nghiệm gọi điện, thông báo nền và chat nội bộ, **UniFFI + Native UI** vẫn là chuẩn vàng khuyến nghị.

---

## PHẦN 7: MA TRẬN CÔNG NGHỆ CHI TIẾT TỪNG PHÂN HỆ & TÍCH HỢP CÔNG NGHỆ TIÊN TIẾN

### 7.1. Ma trận Phân công Ngôn ngữ, Cơ sở Dữ liệu & Giao thức theo từng Phân hệ

Hệ thống áp dụng nguyên tắc **Polyglot Persistence có kỷ luật** (chỉ dùng thêm loại DB khi nó giải quyết bài toán cốt lõi vượt trội gấp 10 lần, không cài thừa gây nặng vận hành):

| STT | Phân hệ / Microservice | Ngôn ngữ chính | Cơ sở Dữ liệu (Primary / Cache / Search) | Giao thức & Vai trò cốt lõi |
| :---: | :--- | :--- | :--- | :--- |
| **1** | **Edge Gateway & BFF**<br>*(API Gateway, OAuth2, Rate Limit, Dual-Portal Router)* | **Envoy Proxy** (Edge)<br>+ **Go** (Custom BFF) | **Valkey (Redis 8)**<br>*(JWT Blacklist, `token_version`, Rate limit buckets, Session metadata)* | **HTTP/3 (QUIC)** ngoài $\rightarrow$ **gRPC (mTLS)** trong. Cô lập tuyệt đối cổng Admin và Business; ghi Tầng 1 Audit Telemetry. |
| **2** | **IAM & Multi-Tree Org Service**<br>*(Tài khoản, 6 cấp `ltree`, Invite Link, Bootstrap/HR Approval)* | **Go 1.24+** | **PostgreSQL 17** (`ltree` + GiST Index)<br>+ **Valkey** *(Cache cây quyền & Org path)* | **gRPC / Connect-RPC** + phát sự kiện `crm.iam.*` lên **Kafka**. Tốc độ phát triển nhanh cho nghiệp vụ luồng duyệt phức tạp. |
| **3** | **Data Ingestion & Lead Core Service**<br>*(CRUD Lead, Excel/CSV, Google Sheets Sync, Webhooks)* | **Go 1.24+** | **PostgreSQL 17** *(Leads, JSONB `info`, Activities)*<br>+ **MinIO / S3** *(File Excel thô)*<br>+ **Kafka** *(Buffer đột biến)* | **HTTP/3 REST** (cho Webhook ngoài) + **gRPC**. Goroutine xử lý đồng thời nhiều luồng đọc file Excel chục nghìn dòng và gọi Google Sheets API cực mượt. |
| **4** | **Hierarchical Distribution Engine**<br>*(Chia đều, SWRR vòng lặp, Khóa cấp & Xuyên tầng)* | **Rust** (`apex-routing-rs`) | **PostgreSQL 17** *(Bảng `distribution_policies`)*<br>+ **Valkey** *(Con trỏ trọng số SWRR nguyên tử & Policy cache)* | **Kafka Consumer** (`crm.leads.ingested`) + **gRPC (`tonic`)**. Zero-GC, giải quyết cây chính sách ghi đè; phần tính SWRR `< 0.1ms`/lead, tổng thời gian ghi lead end-to-end `< 10ms` (bao gồm `UPDATE leads` + WAL fsync). |
| **5** | **Zero-Leakage Data Pool Engine**<br>*(Kho số đa tầng, Tìm kiếm/Sắp xếp, Chống gom 10/1h)* | **Rust** (`apex-pool-rs`) | **PostgreSQL 17** *(Partial Composite Index + Keyset Pagination)*<br>+ **Valkey** *(Lua Script Atomic Lock & Cooldown 1h)* | **gRPC (`tonic`)** + **Kafka** (`crm.pool.events`). Đảm bảo tuyệt đối không trả SĐT thô ở DTO và chống Race Condition khi 100 người bấm cùng lúc. |
| **6** | **Dynamic Status & SLA Automation Worker**<br>*(Đếm Không nghe máy 1-2-3, Đếm giờ nhắc/thu hồi)* | **Rust** (`apex-sla-rs`) | **Valkey** *(Sorted Set ZSET Delay Queue theo epoch timestamp)*<br>+ **PostgreSQL 17** *(Kiểm tra `status_version` chống bắn nhầm)* | **Kafka** (`crm.leads.lifecycle` $\rightarrow$ `crm.sla.triggers`). Quét hàng trăm nghìn hẹn giờ SLA mỗi giây với lượng RAM cực nhỏ (`< 100MB`). |
| **7** | **Customer, MXV Finance & 3-Stream Commission Engine**<br>*(Chuyển đổi khách, Tiền cọc/nạp, Hoa hồng MKT 3 nguồn, Điểm ẩn)* | **Rust** (`apex-finance-rs`, dùng `rust_decimal`) | **PostgreSQL 17** *(ACID Append-Only Ledger)*<br>+ **ClickHouse** *(OLAP tính ROI, CPL, P&L, Lot volume)*<br>+ **MinIO / S3** *(Ảnh biên lai)* | **gRPC** + **Kafka** (`crm.finance.ledger`). An toàn tuyệt đối về số thập phân tài chính; không bao giờ sai số làm tròn float. |
| **8** | **Zero-Omission Audit Log Pipeline**<br>*(100% thao tác hệ thống & Visual JSON Diff)* | **Rust** (`apex-audit-rs`) | **PostgreSQL Outbox** $\rightarrow$ **ClickHouse** (`MergeTree`, quyền `INSERT-ONLY`) | **ClickHouse Native Binary Protocol** (đọc thẳng outbox bằng `FOR UPDATE SKIP LOCKED`, không qua Kafka). Nén dữ liệu 8–10x, truy vấn 1 tỷ dòng log dưới `200ms`. |
| **9** | **Notification Center & Realtime Hub**<br>*(Thông báo đa tầng, Gom tin chống spam, Đọc/Chưa đọc)* | **Go** (`services/notify`) | **PostgreSQL 17** *(Partitioned `user_notifications` + `notification_broadcasts` + Policies)*<br>+ **Valkey** *(Unread badges, Pub/Sub cluster)* | **WebTransport (HTTP/3)** + **WebSocket fallback** + Future **FCM / APNs**. |
| **10** | **HR, Operations/Compliance & Office Admin**<br>*(Chấm công, Tranh chấp, Ghi âm, Tài sản SIM/Thiết bị)* | **Go 1.24+** | **PostgreSQL 17** + **MinIO / S3** *(File ghi âm QA, Hợp đồng)* + **ClickHouse** *(Ops đọc log)* | **gRPC / Connect-RPC**. Áp dụng RBAC che tuyệt đối PII khách hàng cho HR & Hành chính. |
| **11** | ***(Dự trữ Giai đoạn 3)* Internal Messaging System**<br>*(Chat 1-1 theo Mã NV, Kênh Cây tổ chức, Nhóm chung)* | **Rust** (`apex-chat-rs`) | **ScyllaDB** *(Lưu tỷ tin nhắn `< 2ms`)*<br>+ **Meilisearch** *(Tìm cực nhanh theo `employee_code` & nội dung)*<br>+ **Valkey** *(Presence/Typing)* | **WebTransport / WebSocket** (dùng chung kết nối đa kênh với Hub) + **Kafka Consumer** đồng bộ từ IAM. |

---

### 7.2. Chiến lược Tích hợp Công nghệ Tiên tiến (Thực chiến, Hiệu năng cao, Không chạy theo hình thức)

#### 1. HTTP/3 (QUIC) tại tầng Edge & Client-Server
- **Triển khai:** Cấu hình **HTTP/3 (RFC 9114 trên giao thức UDP/QUIC)** tại Edge Load Balancer (**Envoy Proxy** hoặc **Cloudflare/Caddy**) cho toàn bộ cổng Web và Mobile, tự động fallback về HTTP/2 nếu tường lửa mạng nội bộ chặn UDP 443.
- **Giá trị thực chiến cho Apex Fintech:**
  - **Loại bỏ Head-of-Line (HoL) Blocking:** Khi Sales mở đồng thời Bảng Data + Tải ảnh biên lai + Nhận thông báo + Xem Kho số, gói tin mạng bị rớt ở 1 luồng không làm đóng băng các luồng còn lại.
  - **0-RTT Reconnection & Connection Migration (Quá đắt giá cho Mobile):** Khi nhân sự cầm điện thoại từ Wi-Fi công ty bước vào thang máy chuyển sang 4G/5G, kết nối QUIC tự động chuyển đổi IP mượt mà không đứt phiên, không bị lỗi giữa chừng khi đang bấm "Nhận số" hay lưu ghi chú cuộc gọi.

#### 2. gRPC (Protobuf) & Connect-RPC (Chuẩn hóa Giao tiếp Nội bộ & Đa nền tảng)
- **Giao tiếp nội bộ (East-West: Go $\leftrightarrow$ Rust):** Sử dụng **gRPC thuần trên HTTP/2 + mTLS** (`tonic` phía Rust, `google.golang.org/grpc` phía Go). Quản lý toàn bộ hợp đồng API bằng **Buf (Protobuf v3)** giúp phát hiện lỗi phá vỡ tương thích ngay lúc biên dịch (Compile-time Safety).
- **Giao tiếp ngoài (North-South: Web/Mobile $\leftrightarrow$ Gateway):** Sử dụng **Connect-RPC (chạy trực tiếp trên HTTP/3)** song song với OpenAPI REST (dành riêng cho Webhook bên thứ 3 như Facebook/Landing Page).
  - *Lợi ích:* Ứng dụng Web TypeScript và Mobile Rust Core nhận dữ liệu định dạng nhị phân Protobuf siêu nhẹ (giảm 60–75% dung lượng băng thông khi tải bảng 1.000 dòng data/log) và hỗ trợ sẵn Server-Streaming.

#### 3. WebTransport (trên HTTP/3) kết hợp WebSocket Fallback
- Thay thế dần WebSocket truyền thống (vốn chạy trên TCP dễ bị nghẽn) bằng **WebTransport** cho các luồng thời gian thực:
  - *Unreliable Datagrams:* Dùng cho tín hiệu không cần đảm bảo thứ tự như trạng thái "đang nhập" (chat tương lai), đồng hồ nhịp tim (heartbeat), cập nhật bộ đếm online.
  - *Reliable Bidirectional Streams:* Dùng cho **Xóa dòng Kho số tức thời (Live Pool Eviction)**, **Bắn thông báo khẩn cấp SLA/Data mới**, và kênh **Nhắn tin nội bộ** sau này. Tự động lùi về WebSocket (WSS) trên các trình duyệt/mạng cũ.

#### 4. WebGPU (Chuẩn Baseline 2026 trên Chrome, Edge, Safari 26, Firefox) + Fallback WebGL2/Canvas2D
Tính đến năm 2026, WebGPU đã đạt chuẩn hoạt động ổn định trên cả 4 nhân trình duyệt lớn (~89% người dùng, luôn kèm kiểm tra `navigator.gpu` + `requestAdapter()` để fallback mượt sang WebGL2/Canvas2D trên máy cấu hình cũ). Trong Apex Fintech CRM, WebGPU **không dùng để làm hiệu ứng 3D màu mè**, mà giải quyết 3 bài toán hiệu năng nặng thực thụ:
1. **Đồ thị Tài chính & Phân tích Mật độ siêu cao (GPU Data Visualization):** Ở màn hình CEO / Marketing / Khách hàng giao dịch MXV (Giai đoạn 2), hiển thị đồng thời hàng trăm nghìn điểm dữ liệu (biểu đồ nhiệt tỷ lệ nghe máy theo khung giờ, lịch sử lệnh giao dịch CQG/Lot, bản đồ phễu đa nguồn) ở tốc độ **120fps mượt tuyệt đối** bằng WebGPU Compute & Render Pipelines mà không làm giật CPU trình duyệt.
2. **Sơ đồ Cây Tổ chức & Ma trận Luồng Data Quy mô lớn:** Khi công ty phình to lên 1.000–3.000 nhân sự trên nhiều nhánh CEO và hàng chục nguồn Marketing chia chéo, bộ render đồ thị tăng tốc phần cứng WebGPU giúp kéo/phóng to/thu nhỏ toàn cây tổ chức mượt như bản đồ vệ tinh.
3. **Edge AI ngay trên trình duyệt bằng WebGPU (`ONNX Runtime Web`):**
   - **Tự động OCR đọc Biên lai Chuyển khoản tại máy Sales:** Khi Sales chọn trạng thái *"Đã cọc / Đã mua khóa học chuyên sâu / Đã nạp tiền"* và tải lên ảnh chụp màn hình chuyển khoản, mô hình OCR siêu nhẹ chạy trực tiếp bằng WebGPU trên máy Sales sẽ tự động đọc **Số tiền, Mã giao dịch, Ngày giờ** điền sẵn vào form trong `< 400ms` (giảm 90% sai sót nhập tay, không tốn chi phí GPU server).

#### 5. Rust $\rightarrow$ WebAssembly (WASM) trên Trình duyệt Web
- Biên dịch module lõi `apex-domain-rs` sang **WASM** (`< 150KB` gzipped) nhúng thẳng vào Web App React 19:
  - Chạy **Bộ mô phỏng thuật toán chia data SWRR** ngay trên trình duyệt (CEO chỉnh tỷ lệ 1:2:3, kéo thanh trượt là thấy ngay 20 data tiếp theo sẽ phân về nhánh nào theo thời gian thực mà không cần gọi server).
  - Xử lý **đọc & kiểm tra định dạng trước (Pre-validate)** file Excel 50.000 dòng SĐT ngay trên máy người dùng trước khi đẩy lên server, phát hiện ngay dòng lỗi SĐT/trùng nội bộ trong file chỉ sau 1 giây.

---

## PHẦN 8: THIẾT KẾ HỆ THỐNG THÔNG BÁO ĐA TẦNG & TRUNG TÂM THÔNG BÁO (NOTIFICATION CENTER)

### 8.1. Phân loại Toàn diện các Nhóm Thông báo (Notification Taxonomy)

Hệ thống chia thông báo thành **7 nhóm nghiệp vụ rõ ràng** với mức độ ưu tiên (`CRITICAL` | `HIGH` | `NORMAL` | `LOW`) và chính sách kiểm soát riêng:

| Nhóm thông báo | Mã danh mục (`category`) | Đối tượng phát & Nhận | Kịch bản điển hình | Quyền Tắt/Bật |
| :--- | :--- | :--- | :--- | :--- |
| **1. Toàn hệ thống** | `SYSTEM_GLOBAL` | **System Admin** $\rightarrow$ Toàn bộ mọi cây CEO | Quy định bảo mật mới, thông báo chung toàn tập đoàn, cập nhật tính năng CRM. | Admin quyết định bắt buộc hay tùy chọn. |
| **2. Cập nhật & Bảo trì** | `SYSTEM_MAINTENANCE` | **System Admin** $\rightarrow$ Tất cả tài khoản đang hoạt động | Hẹn lịch bảo trì hệ thống (kèm thanh Banner đếm ngược toàn trang), thông báo nâng cấp phiên bản, hoàn tất bảo trì. | **Bắt buộc (`MANDATORY`)** – Không ai được phép tắt. |
| **3. Nội bộ Công ty / Cây** | `COMPANY_ANNOUNCEMENT` | **CEO / Giám đốc / HR / Hành chính** $\rightarrow$ Toàn cây CEO hoặc chọn lọc theo Khối/Ban/Phòng/Nhóm | Chính sách thưởng nóng tháng, thông báo nghỉ lễ, lịch đào tạo nội bộ, vinh danh Top Sales/Marketing. | Bắt buộc hoặc tùy chọn theo người gửi cấp cao. |
| **4. Data & Phân bổ (Đặc thù đa tầng)** | `DATA_DISTRIBUTION` | **Hệ thống Routing** $\rightarrow$ Quản lý các cấp & Sales | • **Loại 4A (`MANUAL_DATA_ARRIVED`):** Có data mới đổ về hàng đợi **chia thủ công** của cấp mình.<br>• **Loại 4B (`AUTO_DATA_DISTRIBUTED`):** Thông báo **đã tự động chia data** xuống nhánh dưới (hỗ trợ báo tức thời hoặc gom báo cáo mỗi 5/15/30 phút).<br>• **Loại 4C (`LEAD_ASSIGNED_TO_ME`):** Sales vừa được giao data mới (báo tức thời kèm chuông để gọi ngay trong 5 phút vàng). | **Cấu hình Kép 3 tầng:** Admin + Cấp trên nữa + Cá nhân *(chi tiết mục 8.2)*. |
| **5. Lương & Hoa hồng** | `PAYROLL_COMMISSION` | **Hệ thống Finance / HR** $\rightarrow$ Cá nhân Sales & Marketing | Ghi nhận hoa hồng mới (MKT Nguồn 1/2/3, Sales khóa học/MXV), bảng đối soát hoa hồng tháng, thông báo chốt lương & giải ngân, điều chỉnh/Clawback. | **Mặc định Bật** (cá nhân có thể chọn tắt báo từng bút toán nhỏ, nhưng luôn bắt buộc nhận thông báo chốt lương tháng). |
| **6. Nhân sự & Phê duyệt** | `HR_APPROVAL` | **IAM Engine** $\rightarrow$ Admin, Chủ link, Trưởng phòng, HR, Quản lý cấp trên | Tài khoản mới đăng ký chờ duyệt Bước 1 / Bước 2 / Admin; Tài khoản được kích hoạt; Nhân sự nghỉ việc cần bàn giao Data tồn & Thu hồi tài sản Hành chính. | **Bắt buộc** với các cấp có quyền duyệt. |
| **7. SLA, Kho số & Giám sát** | `SLA_COMPLIANCE` | **SLA Worker / Operations** $\rightarrow$ Sales, Trưởng nhóm, Quản lý | Cảnh báo data sắp quá hạn SLA (7 ngày, 1 giờ); Data vừa bị hệ thống tự động thu hồi về Kho số; Hết thời gian Cooldown 1 giờ tại Kho số; Thông báo tranh chấp/khóa quyền nhận data từ Điều hành. | SLA thu hồi & Điều hành là **Bắt buộc**; thông báo hết Cooldown Kho số được tùy chọn. |

### 8.2. Cơ chế Cấu hình Bật/Tắt Thông báo Đa tầng (Đặc biệt cho Nhóm Data & Phân bổ)

Đáp ứng chính xác yêu cầu: *"thông báo khi được nhận data (các cấp trên khi nhận được data cấp trên nữa có thể cấu hình (gồm cấp trên cấu hình và admin cấu hình) bật hoặc tắt thông báo khi có data mới để vào chia (Nếu chia thủ công) và đã tự động chia data)"*, hệ thống xây dựng **Bộ phân giải Chính sách Thông báo 3 Tầng (3-Tier Notification Policy Resolver)**:

```text
   [TẦNG 1: SYSTEM ADMIN POLICY] (Cấu hình gốc toàn hệ thống + Cờ Khóa Admin)
                  │
                  ▼ (Nếu Admin không khóa cứng)
   [TẦNG 2: ANCESTOR POLICY]     (Cấp trên nữa cấu hình cho các cấp con trong cây `ltree`)
     • VD: CEO bật thông báo `MANUAL_DATA_ARRIVED` cho Trưởng nhóm, nhưng TẮT thông báo
       `AUTO_DATA_DISTRIBUTED` cho Giám đốc Khối/Ban/Phòng vì nhánh đó đang chia xuyên tầng!
     • Hỗ trợ cờ `lock_subordinate_override`: Cấm cấp dưới tự bật/tắt lại.
                  │
                  ▼ (Nếu không bị Cấp trên khóa)
   [TẦNG 3: PERSONAL PREFERENCE] (Nhân sự tự tùy chỉnh: Tức thời / Gom mỗi 15p / Tắt âm thanh)
```

**Cơ chế Chống bão Thông báo Thông minh (Smart Digest Aggregator viết bằng Rust):**
- Khi chiến dịch Marketing chạy mạnh đổ về **300 data trong 2 phút**, nếu hệ thống bắn 300 thông báo rời rạc cho Giám đốc/Trưởng phòng sẽ gây treo giao diện và làm phiền nghiêm trọng.
- **Rust Aggregator** tự động áp dụng cửa sổ trượt (Sliding Window Aggregation) có thể cấu hình (`REALTIME` | `DIGEST_5M` | `DIGEST_15M` | `DIGEST_HOURLY`):
  - Với **Sales nhận data lẻ** (`LEAD_ASSIGNED_TO_ME`): Luôn bắn `REALTIME` tức thời.
  - Với **Cấp quản lý (`AUTO_DATA_DISTRIBUTED` / `MANUAL_DATA_ARRIVED`)**: Nếu trong 10 giây có `> 3` data cùng nguồn đổ về, tự động gộp thành **1 thẻ thông báo tổng hợp** (*"Nguồn Facebook BMDTHH: 28 data mới đang chờ bạn phân bổ thủ công"* hoặc *"Hệ thống vừa tự động chia 145 data xuống 4 Phòng thuộc Ban KD 1"*), bấm vào nhảy thẳng tới danh sách lô data đó.

### 8.3. Kiến trúc Cơ sở Dữ liệu Thông báo (Hybrid Fan-out – Tối ưu Hiệu năng)

Để tránh việc Admin phát 1 thông báo bảo trì toàn công ty phải ghi 5.000 dòng trùng lặp vào DB, hệ thống dùng mô hình **Lai (Hybrid Fan-out)**:
1. **`notification_broadcasts`** *(Fan-out on Read – cho Thông báo Toàn hệ thống / Bảo trì / Công ty / Khối)*:
   - Chỉ lưu **1 bản ghi duy nhất**: `id`, `category`, `target_scope` (`GLOBAL` | `TREE` | `ORG_SUBTREE` | `DEPT_FUNCTION`), `target_org_path` (`LTREE`), `title`, `body_markdown`, `attachments_json`, `priority`, `starts_at`, `expires_at`, `created_by`.
   - **`notification_broadcast_reads`**: Chỉ ghi 1 dòng `(broadcast_id, user_id, read_at)` khi user đó thực sự bấm đọc.
2. **`user_notifications`** *(Fan-out on Write – cho Thông báo cá nhân: Data mới, Lương, SLA, Duyệt TK — Partition theo tháng trên PostgreSQL 17)*:
   - `id` (`UUIDv7`), `recipient_user_id`, `category`, `event_code`, `priority`, `title`, `summary`, `payload_json` (chứa `action_url` deep-link, `lead_id`, `batch_count`), `is_read` (`BOOLEAN`), `read_at`, `is_pinned` (`BOOLEAN`), `created_at`.
3. **`notification_policies`**:
   - `id`, `scope_type` (`GLOBAL_ADMIN` | `ORG_NODE_ANCESTOR` | `USER_PERSONAL`), `defined_by_actor_id`, `defined_by_level`, `target_org_path` (`LTREE`), `target_level`, `event_code` (VD: `MANUAL_DATA_ARRIVED`, `AUTO_DATA_DISTRIBUTED`), `is_enabled` (`BOOLEAN`), `delivery_mode` (`REALTIME` | `DIGEST_5M` | `DIGEST_15M` | `OFF`), `lock_override` (`BOOLEAN`), `channels` (`{in_app, sound, web_push, mobile_push}`).
4. **Bộ đếm Unread siêu tốc trên Valkey:** Key `notif:unread:{user_id}` lưu Hash đếm số chưa đọc theo từng danh mục (`total`, `data`, `payroll`, `system`, `company`, `hr_sla`) $\rightarrow$ mở trang tải badge trong `< 1ms` không cần `COUNT(*)` trên PostgreSQL.

### 8.4. Trải nghiệm Trung tâm Thông báo Riêng biệt (Dedicated Notification Center)
- **Hai chế độ xem đồng bộ:**
  1. **Quick Bell Popover (Chuông trên Topbar):** Xem nhanh 15 thông báo gần nhất, hiện chấm đỏ theo danh mục, nút *"Đánh dấu đã đọc tất cả"* và nút *"Mở Trung tâm Thông báo"*.
  2. **Trang Chuyên biệt (`/notifications` – Notification Center Workspace):** Bố cục 2 cột (Master-Detail Inbox) như ứng dụng Email chuyên nghiệp:
     - **Cột trái (Danh sách & Bộ lọc):** Tabs phân loại (*Tất cả • Chưa đọc • Data & Phân bổ • Lương & Hoa hồng • Công ty • Hệ thống & Bảo trì • Nhân sự & SLA*), ô tìm kiếm theo từ khóa, chọn nhiều dòng để **Đánh dấu đã đọc / Chưa đọc / Ghim**.
     - **Cột phải (Chi tiết Thông báo):** Đọc trọn vẹn nội dung thông báo dài (thông báo chính sách công ty, chi tiết bảng lương/hoa hồng, lịch bảo trì, ảnh đính kèm), kèm nút hành động trực tiếp (**[Đi tới màn hình Chia Data]**, **[Xem hồ sơ chờ duyệt]**, **[Xem chi tiết Lead]**).
     - **Tab "Cài đặt Thông báo":** Hiển thị trực quan những mục nào đang bị khóa bởi *System Admin* hoặc *Cấp trên* (kèm nhãn *"Đã được cố định bởi Tổng Giám đốc"*), và khu vực riêng cho cấp Quản lý/Admin bật tắt luật thông báo Data cho tuyến dưới.

---

## PHẦN 9: KIẾN TRÚC CHỜ SẴN CHO HỆ THỐNG NHẮN TIN NỘI BỘ (INTERNAL MESSAGING READINESS – PHASE 3)

*(Lưu ý triển khai: Tính năng Nhắn tin Nội bộ thuộc **Giai đoạn 3 – Chưa code UI/Logic chat ở Giai đoạn 1**, nhưng toàn bộ các khớp nối dữ liệu, sự kiện Kafka, quyền tính năng và vị trí giao diện được thiết kế **chờ sẵn ngay từ Giai đoạn 1** để sau này tích hợp dạng Plug-and-Play không phải sửa cấu trúc lõi).*

### 9.1. Quy hoạch 3 Kênh Nhắn tin Tương lai
1. **Nhắn tin 1-1 theo Mã nhân viên (`employee_code`):**
   - Mỗi tài khoản khi kích hoạt đều sở hữu **Mã nhân viên duy nhất** chuẩn định dạng toàn công ty (VD: `APX-000182`).
   - Nhân sự trong cùng công ty (hoặc phạm vi cây CEO theo chính sách bảo mật) có thể gõ chính xác `employee_code` vào thanh tìm kiếm để nhắn tin trực tiếp 1-1 mà không cần lộ SĐT cá nhân.
2. **Nhắn tin theo Nhóm / Phòng / Ban / Khối trên Cây Tổ chức (Hierarchical Org Channels):**
   - Tự động ánh xạ 1–1 với nút `org_nodes`: Kênh Nhóm, Kênh Phòng, Kênh Ban, Kênh Khối.
   - **Cơ chế Bật/Tắt Kép (Admin + Quản lý cấp tương ứng):**
     - Chỉ khi **System Admin bật quyền cho cấp/nhánh đó** VÀ **Cấp quản lý tương ứng (hoặc cấp trên trực tiếp) kích hoạt** thì kênh chat của cấp đó mới mở hoạt động.
     - Tự động thêm thành viên khi HR duyệt kích hoạt (`ACTIVE`), tự động chuyển kênh khi điều chuyển phòng ban, và **tự động thu hồi quyền truy cập & đá khỏi toàn bộ kênh chat ngay lập tức** khi nhân sự chuyển sang `INACTIVE` (nghỉ việc).
3. **Tạo Nhóm Chat Chung đa nhân sự (Custom Cross-Department Groups):**
   - Cho phép tạo nhóm chat linh hoạt gồm nhiều nhân sự từ các phòng ban khác nhau trong công ty (VD: Nhóm dự án *Khóa học Chuyên sâu K15* gồm Sales + Marketing + Điều hành + Hành chính), mời thành viên bằng `employee_code`.

### 9.2. Bảng Các "Khớp nối Chờ sẵn" (Phase 1 Readiness Hooks – Bắt buộc chuẩn bị ngay khi code Phase 1)

| Lớp Kiến trúc | Thành phần cần tạo sẵn ngay từ Giai đoạn 1 | Giá trị khi lên Giai đoạn 3 (Zero Refactoring) |
| :--- | :--- | :--- |
| **Database (PostgreSQL)** | 1. Cột `employee_code VARCHAR(32) UNIQUE NOT NULL` trên bảng `users` + Sequence sinh mã chuẩn + Index tìm kiếm tiền tố (`varchar_pattern_ops`).<br>2. Bảng **`org_node_feature_flags`**: `(org_node_id, feature_key, enabled_by_admin BOOLEAN, enabled_by_manager BOOLEAN, config_json JSONB)` – đăng ký sẵn các key `ORG_CHAT_CHANNEL`, `DIRECT_CHAT_BY_CODE`, `CREATE_CUSTOM_GROUP`. | Không phải migration sửa bảng `users` hay `org_nodes` đang có dữ liệu live. Admin & Giám đốc có thể quản lý tập trung mọi cờ tính năng ở 1 chỗ. |
| **Event Bus (Kafka)** | Đảm bảo IAM Service phát đủ payload chuẩn cho 5 sự kiện:<br>• `crm.iam.user_activated` (kèm `employee_code`, `org_node_id`, `org_path`)<br>• `crm.iam.user_transferred` (`old_org_node_id`, `new_org_node_id`)<br>• `crm.iam.user_deactivated`<br>• `crm.org.node_created` / `crm.org.node_feature_flag_updated` | Khi xây dựng `apex-chat-rs` ở Giai đoạn 3, chỉ cần đăng ký 1 Kafka Consumer Group mới đọc lại các topic này để tự động dựng & đồng bộ 100% phòng chat tổ chức. |
| **API Gateway & Transport** | 1. Endpoint tra cứu danh bạ nội bộ tối giản: `GET /api/v1/directory/lookup?employee_code=...` (chỉ trả: `user_id`, `employee_code`, `full_name`, `avatar`, `title`, `org_node_name` — tuyệt đối không lộ thông tin nhạy cảm).<br>2. Giao thức gói tin WebTransport/WS có trường `namespace`: `"pool" | "notify" | "chat" (reserved)`. | Không phải mở thêm kết nối socket thứ 2 cho mỗi trình duyệt/điện thoại khi bật Chat. |
| **Frontend Shell (Web)** | 1. Khai báo sẵn biến `FEATURE_FLAGS.INTERNAL_MESSAGING = false` từ Backend Manifest.<br>2. Dự trữ sẵn 1 **Icon Slot** cạnh Chuông Thông báo trên Topbar và cấu trúc **Right Collapsible Drawer** trong Layout Shell. | Bật tính năng Chat mượt mà không phá vỡ bố cục CSS hay luồng điều hướng toàn trang. |
| **Hạ tầng dự kiến Phase 3** | Quy hoạch sẵn kết nối mạng nội bộ Docker/Kubernetes cho **ScyllaDB** (lưu lịch sử tin nhắn tốc độ cao, phân vùng theo `(channel_id, bucket_month)`) + **Meilisearch** (tìm kiếm tức thì theo `employee_code` và nội dung tin nhắn). | Dễ dàng mở rộng cụm container khi bước vào Giai đoạn 3. |

---

## PHẦN 10: THIẾT KẾ GIAO DIỆN TOÀN HỆ THỐNG (DESIGN SYSTEM, STYLE & BỐ CỤC CHI TIẾT)

### 10.1. Ngôn ngữ Thiết kế & Style Toàn Hệ thống (*"Apex Institutional Precision"*)

Giao diện Apex Fintech CRM được thiết kế theo triết lý **Tài chính Doanh nghiệp Hiện đại (Modern Institutional Fintech)** — kế thừa độ sắc nét, tốc độ thao tác của *Linear*, độ tin cậy tài chính của *Stripe* và khả năng hiển thị mật độ cao chuyên nghiệp của *Bloomberg Terminal*.

#### A. Hệ thống Màu sắc (Design Tokens – Hỗ trợ Light Mode & Dark Mode)
Để **chống tuyệt đối nguy cơ Admin thao tác nhầm môi trường**, 2 Cổng đăng nhập dùng 2 bản sắc màu nhấn (Accent Identity) phân biệt tức thì bằng mắt thường:

| Token Nhóm | Business CRM Portal (Light / Dark) | System Admin Portal (Dark-first Security) | Mục đích sử dụng |
| :--- | :--- | :--- | :--- |
| **Surface Background** | Light: `#F8FAFC` / Card `#FFFFFF`<br>Dark: `#0B1120` / Card `#111827` | Deep Obsidian `#090D16` / Card `#111625` | Nền dịu mắt giúp Sales làm việc 8–10 tiếng/ngày không mỏi mắt. |
| **Primary Brand** | **Apex Cobalt** `#1E40AF` (Light) / `#3B82F6` (Dark) | **Admin Violet** `#7C3AED` / `#8B5CF6` | Nút hành động chính (CTA), mục menu đang chọn, liên kết. |
| **Fintech Accent** | **Commodity Gold** `#D97706` / `#F59E0B` | **Security Crimson** `#DC2626` | Nhấn mạnh doanh thu MXV, khách VIP, hoa hồng (CRM) hoặc cảnh báo bảo mật BOLA (Admin). |
| **Border & Divider** | Light: `#E2E8F0` • Dark: `#1F2937` | `#1E2436` (1px hairline sắc nét) | Phân tách bảng mật độ cao gọn gàng, không dùng đổ bóng nặng nề. |
| **Semantic Status** | • Thành công / Active / Nạp tiền: **Emerald `#10B981`**<br>• Chờ duyệt / Cảnh báo SLA: **Amber `#F59E0B`**<br>• Quá hạn / Nghỉ việc / Khóa: **Rose `#EF4444`**<br>• Đang chăm sóc / Đang liên hệ: **Sky `#0EA5E9`**<br>• Kho số (Masked) / Trung tính: **Slate `#64748B`** | Đồng bộ chuẩn Semantic, bổ sung màu **Cyan `#06B6D4`** cho JSON Diff (Added) và **Rose** cho (Removed). | Nhận diện trạng thái Lead, trạng thái tài khoản và mức độ SLA chỉ trong `0.2 giây`. |

#### B. Hệ thống Chữ viết (Typography & Financial Number Precision)
- **Font Giao diện (UI & Tiếng Việt):** `Inter` (hoặc `Plus Jakarta Sans`) — tối ưu hoàn hảo các dấu thanh tiếng Việt ở cỡ chữ nhỏ (`12px–14px`).
- **Font Số liệu & Định danh (Data Monospace):** `JetBrains Mono` kết hợp bắt buộc thuộc tính CSS **`font-variant-numeric: tabular-nums`** cho toàn bộ:
  - Số điện thoại (`0987 654 321` / `098****321`)
  - Mã nhân viên (`APX-00142`), Mã tài khoản MXV/CQG
  - Số tiền cọc/mua khóa học/ký quỹ (`150,000,000 ₫`), Số Lot (`12.50 lots`)
  - Đồng hồ đếm ngược SLA (`00:42:18`) & Cooldown Kho số.
- **Thang kích thước chữ chuẩn (Scale):**
  - Page Title: `20px / SemiBold (600)` (giữ gọn để nhường tối đa không gian dọc cho bảng dữ liệu).
  - Section Header: `15px / SemiBold (600)`.
  - Table Header: `11px / SemiBold / Uppercase / Tracking +0.05em`.
  - Body / Table Cell: `13px` (chế độ *Compact* cho Sales) hoặc `14px` (chế độ *Comfortable* cho Quản lý).

#### C. Quy chuẩn Khoảng cách, Bo góc & Tương tác Tốc độ cao
- **Grid & Spacing:** Đơn vị gốc `4px` (`8px, 12px, 16px, 20px, 24px`). Bo góc tinh tế: Card `10px`, Button/Input `6px`, Status Badge `9999px` (pill nhỏ gọn).
- **Chế độ Mật độ (Density Switcher):** Cho phép từng user chuyển giữa `Compact` (chiều cao dòng bảng `36px`, xem ~20 data/màn hình) và `Comfortable` (`46px`).
- **Command Palette Toàn cục (`Ctrl + K` / `Cmd + K`):** Mở hộp tìm kiếm nhanh từ bất kỳ màn hình nào để nhảy tức thì tới: SĐT/Tên gợi nhớ Lead (trong phạm vi quyền), Mã nhân viên, Màn hình chức năng, hoặc Thao tác nhanh (*"Thêm data mới"*, *"Mở Kho số"*).

---

### 10.2. Bố cục Khung Hệ thống Tổng thể (Global Application Shell)

```text
┌────────────────────────────────────────────────────────────────────────────────────────┐
│ [CONDITIONAL BANNER] ⚠️ Bảo trì hệ thống lúc 23:00 hôm nay (Còn 04:12:30) [Xem chi tiết]│
├──────────────────┬─────────────────────────────────────────────────────────────────────┤
│                  │ TOP HEADER BAR (56px – Sticky)                                      │
│  APEX FINTECH    │ [☰] CEO Miền Bắc ▸ Khối KD 1 ▸ Phòng KD 2                           │
│  [CRM / ADMIN]   │                    [ 🔍 Tìm nhanh SĐT / Mã NV / Lệnh (Ctrl+K) ]     │
│                  │        [Kho: 7/10 🟢]  [🔔 12]  [💬*(Phase 3)*]  [🌓]  [AVT APX-042]│
├──────────────────┼─────────────────────────────────────────────────────────────────────┤
│ LEFT SIDEBAR     │ MAIN WORKSPACE CANVAS (Dynamic theo 3 Layout Pattern)               │
│ (240px / 64px)   │                                                                     │
│                  │ ┌─────────────────────────────────────────────────────────────────┐ │
│ • Tổng quan      │ │ PAGE HEADER + ACTION TOOLBAR (Bộ lọc nhanh, Density, Nút CTA)   │ │
│                  │ ├───────────────────────────────────────┬─────────────────────────┤ │
│ [KINH DOANH]     │ │                                       │ SLIDE-OVER DRAWER       │ │
│ • Data của tôi   │ │  PRIMARY CONTENT AREA                 │ (480px – 600px, mở khi  │ │
│ • Kho số (Pool)  │ │  • Bảng Virtualized (TanStack)        │  click dòng Lead/Log)   │ │
│ • Khách hàng MXV │ │  • Hoặc Canvas React Flow / WebGPU    │                         │ │
│ • Phân bổ Data * │ │  • Hoặc Grid KPI Dashboard            │ • Đổi trạng thái 1 chạm │ │
│                  │ │                                       │ • Modal nhập tiền       │ │
│ [TỔ CHỨC & MKT]  │ │                                       │ • Timeline lịch sử      │ │
│ • Cây tổ chức    │ │                                       │ • Ghi chú của từng Sale │ │
│ • Duyệt nhân sự  │ │                                       │                         │ │
│ • Marketing & HH │ │                                       │                         │ │
│                  │ │                                       │                         │ │
│ [HỆ THỐNG]       │ │                                       │                         │ │
│ • Thông báo (12) │ └───────────────────────────────────────┴─────────────────────────┘ │
│ • Nhật ký (Ops)  │                                                                     │
│ • Cài đặt        │ * Lưu ý: Mục "Phân bổ Data" tự động ẨN HOÀN TOÀN nếu cấp trên khóa! │
└──────────────────┴─────────────────────────────────────────────────────────────────────┘
```

**Quy tắc Ẩn/Hiện Menu Động theo Phân quyền (Capability-Driven Navigation):**
- Sidebar không dùng logic `if/else` cứng ở Frontend. Khi đăng nhập, Backend trả về **`ui_capability_manifest`**.
- **Sales Level 6:** Chỉ thấy *Tổng quan cá nhân, Data của tôi, Kho số, Khách hàng của tôi, Hoa hồng cá nhân, Thông báo*.
- **Marketing:** Thấy *Tổng quan MKT, Quản lý Nguồn & Webhook, Import Data, Chiến dịch & Chi phí Ad Spend, Phễu chuyển đổi, Sổ cái Hoa hồng 3 Nguồn, Thông báo* (không thấy danh sách chăm sóc thô của Sales).
- **HR:** Thấy *Cây Tổ chức, Hàng đợi Duyệt Nhân sự (Bước 2), Hồ sơ & Vòng đời Nhân sự (Active/Inactive/Re-hire), Bảng lương & Tổng hợp Hoa hồng, Thông báo* (**tuyệt đối không có** menu Data/Kho số/Khách hàng).
- **Điều hành & Giám sát (Ops):** Thấy *Giám sát Nhật ký (Audit Log nhánh CEO), Hàng đợi Tranh chấp & Ngoại lệ, Kiểm soát Chất lượng (QA), Quản lý Đóng băng nhận data, Thông báo*.
- **Hành chính:** Thấy *Danh bạ Nhân sự cơ bản, Quản lý Tài sản (SIM/Thiết bị/Chỗ ngồi), Danh sách Thu hồi tài sản (Nhân sự nghỉ việc), Thông báo*.
- **Cấp quản lý bị khóa phân bổ (VD: GĐ Khối 1 bị CEO set xuyên tầng):** Mục *Cấu hình Phân bổ Data* biến mất hoàn toàn khỏi Sidebar cho các nguồn bị khóa.

---

### 10.3. Thiết kế Giao diện Chi tiết Từng Màn hình Trọng yếu (Screen-by-Screen UI Blueprint)

#### Màn hình 1: Cổng Đăng nhập Phân tách (Dual Auth Entry)
- **Cổng Business (`crm.apexfintech.vn`):** Giao diện tối giản sang trọng, chỉ có **1 nút duy nhất: `[G] Đăng nhập / Đăng ký bằng Google`**.
  - Nếu truy cập qua **Link mời định danh** (`/join/{invite_token}`): Hiển thị thẻ xác nhận rõ ràng trước khi bấm Google: *"Bạn đang đăng ký gia nhập: **Phòng Kinh doanh 02 – Khối KD Miền Bắc** (Người mời: Nguyễn Văn A – Trưởng phòng)"*.
  - Sau khi đăng nhập lần đầu mà tài khoản đang ở trạng thái chờ (`PENDING_DEPT`, `PENDING_HR`, `PENDING_ADMIN`): Hiển thị màn hình **Trạng thái Hồ sơ Trực quan (Stepper 3 bước)** cho biết hồ sơ đang dừng ở ai duyệt, tự động chuyển vào Dashboard ngay khi được duyệt qua WebSocket/WebTransport mà không cần F5.
- **Cổng System Admin (`admin-crm.apexfintech.vn`):** Giao diện nền tối Obsidian, biểu tượng khiên bảo mật tím, yêu cầu đăng nhập tài khoản Admin + bước nhập mã **2FA (Authenticator/Passkey)**.

#### Màn hình 2: Studio Cây Tổ chức 6 Cấp (`Org Tree Canvas`)
- **Bố cục:** Canvas vô tận (`React Flow` + tăng tốc WebGPU khi > 500 nút) ở giữa + Thanh công cụ trên đầu (Tìm theo Mã NV/Tên, Lọc theo Khối chức năng, Chế độ xem *Sơ đồ Cây* / *Dạng Bảng phân cấp*) + **Panel Cấu hình Nhánh** trượt bên phải khi click 1 nút.
- **Hiển thị trực quan trên từng Thẻ Nút (Org Node Card):**
  - Thanh màu trên cùng phân biệt Khối chức năng (Sales: Xanh dương, Marketing: Tím, HR: Xanh ngọc, Ops: Cam, Hành chính: Xám).
  - Huy hiệu cấp bậc (`L1 CEO` $\rightarrow$ `L5 Nhóm`), Avatar + Tên người đứng đầu + Mã NV, số lượng nhân sự `Active` trực thuộc, và huy hiệu trạng thái **`BOOTSTRAP MODE`** (nếu cây mới chưa có HR).
- **Thao tác nhanh tại Panel phải khi chọn 1 nút:**
  - Nút **`+ Tạo Link mời cho nhánh này`** (chỉ hiện với Level $\le 4$, tự sinh link + mã QR + hạn dùng + chọn gắn mã Marketing tuyển dụng nếu có).
  - **Cấu hình Phạm vi Kho số (`Pool Access Scope`):** Chọn nhanh *Chỉ kho Nhóm / Kho Phòng / Kho Ban / Kho Khối / Toàn Công ty*.
  - **Cấu hình Bật/Tắt Thông báo Data & Cờ tính năng chờ Chat (Phase 3)** cho nhánh con đó.
  - Điều chuyển nhân sự / Thăng giáng cấp / Xử lý bàn giao Data khi có nhân sự chuyển `INACTIVE`.

#### Màn hình 3: Studio Phân bổ Data & Khóa Xuyên tầng (`Data Distribution Studio`)
- **Bố cục 3 phần trực quan:**
  1. **Cột trái (Danh sách Nguồn Data – `280px`):** Liệt kê mọi nguồn Marketing đổ về cây + nguồn tự tạo. Nguồn nào đang có quy tắc **Xuyên tầng / Khóa bởi cấp trên** hiển thị biểu tượng 🔒 rõ ràng.
  2. **Khu vực chính (Trình cấu hình Quy tắc cho Nguồn đang chọn):**
     - Chọn chế độ: `[Chia đều (Round-Robin)]` • `[Tỷ lệ vòng lặp (Weighted SWRR)]` • `[Chia thủ công]` • **`[Xuyên tầng tới cấp đích (Passthrough)]`**.
     - Khi bật **Xuyên tầng**: Chọn *Cấp đích* (VD: `Level 5 – Trưởng nhóm`), hệ thống tự động tô sáng các cấp trung gian (`L2, L3, L4`) thành trạng thái **Bị khóa & Ẩn quyền phân bổ**, kèm công tắc *"Cho phép cấp đích tự bật chia tự động cho nhân viên hay ép chia thủ công"*.
     - Bảng danh sách các nhánh con nhận data kèm thanh nhập trọng số (`1`, `2`, `3`...), công tắc Tạm dừng nhận data cho từng nhánh.
  3. **Cột phải (Bộ Mô phỏng Thời gian thực – chạy bằng Rust WASM):** Nhập thử "10 data tiếp theo" $\rightarrow$ Hiển thị ngay thứ tự từng data số 1 đến số 10 sẽ rơi chính xác vào nhánh nào theo thuật toán Smooth Weighted Round-Robin, giúp CEO/Giám đốc kiểm chứng không bao giờ cấu hình nhầm!

#### Màn hình 4: Không gian Làm việc Sales (`My Leads Workspace`) & Slide-over Chi tiết
- **Thanh lọc thông minh (Filter Bar):**
  - Chip lọc trạng thái 1 chạm kèm số lượng (*Tất cả • Mới tiếp nhận • Sắp quá hạn SLA 🔴 • Không nghe máy • Đang chăm sóc • Đã học BMDTHH*).
  - Nút hành động: **`+ Thêm Data cá nhân`**, **`↑ Import Excel / Google Sheets`** (kèm Wizard mapping cột & tùy chọn *Bỏ qua trùng* / *Gộp thông tin vào data hiện tại*), **`⚡ Quản lý Webhook`** (với cấp quản lý/MKT).
- **Bảng Data Tốc độ cao (TanStack Table + Virtual Scroll):**
  - Các cột chuẩn: `[Tên gợi nhớ & Nguồn]` | `[SĐT (Nút Copy 1 chạm)]` | `[Trạng thái hiện tại (Badge)]` | `[Đếm ngược SLA]` *(VD: `Còn 42p` màu cam hoặc `Còn 2 ngày`)* | `[Ghi chú gần nhất]` | `[Cập nhật lúc]`.
- **Ngăn trượt Chi tiết Lead (Slide-over Drawer `560px` – Mở bên phải không che mất bối cảnh):**
  - **Header cố định:** Tên gợi nhớ (sửa inline), SĐT cỡ lớn `JetBrains Mono`, Nguồn Marketing, nút **[Trả về Kho số]**.
  - **Khu vực Cập nhật Trạng thái Siêu tốc (Quick Status Grid):**
    - Bấm **`Không nghe máy`**: Tự động nhảy nhãn **`Không nghe máy – Lần 1`** $\rightarrow$ lần sau **`Lần 2`** $\rightarrow$ **`Lần 3`**. Nếu bấm quá nhanh trong khoảng chống spam (VD chưa đủ 30 phút), nút hiện tooltip đếm ngược rõ ràng.
    - Bấm trạng thái **Chuyển đổi tài chính** (*Đã cọc khóa Chuyên sâu / Đã mua khóa Chuyên sâu / Đã nạp tiền / Đang giao dịch*): Mở ngay **Modal Ghi nhận Giao dịch**:
      - Khu vực kéo thả ảnh biên lai chuyển khoản $\rightarrow$ **WebGPU OCR** tự động đọc và đề xuất điền sẵn *Số tiền* (có dấu tick xác nhận).
      - Nhập/chỉnh số tiền (`tabular-nums`), Mã TK MXV/CQG (nếu có), Ghi chú $\rightarrow$ Bấm Lưu $\rightarrow$ Hiệu ứng xác nhận đẹp mắt: *"Đã chuyển khách hàng sang Danh sách Khách hàng Giao dịch!"*.
  - **Hệ thống 3 Tab bên dưới:**
    - *Tab 1 – Ghi chú & Nhật ký Chăm sóc (Timeline):* Ô nhập ghi chú mới gắn ở trên cùng (`Ctrl+Enter` để lưu), bên dưới là dòng thời gian bất biến hiển thị rõ từng mốc: Ai giữ data lúc nào, cấp bậc nào chia xuống, ghi chú của từng Sale trước đó, lịch sử đổi trạng thái, lịch sử SLA/Kho số.
    - *Tab 2 – Thông tin Mở rộng (`info` JSONB):* Hiển thị sạch đẹp thành cặp *Nhãn – Giá trị* (Email, Link form, UTM Campaign, Khóa học quan tâm, Dữ liệu từ Excel/Webhook).
    - *Tab 3 – Thông tin Giao dịch* (hiện khi đã phát sinh cọc/mua/nạp).

#### Màn hình 5: Kho số Zero-Leakage (`Data Pool Arena`)
- **Banner Kiểm soát Hạn mức (Sticky Top Bar của Kho số):**
  - Hiển thị thanh tiến trình (Progress Bar) rõ ràng: **`Lượt nhận trong phiên: 7 / 10 data`**.
  - Khi chạm `10/10`: Thanh chuyển sang màu hổ phách hiển thị đồng hồ đếm ngược chuẩn thời gian server **`Đã chạm hạn mức — Mở khóa nhận số sau: 54:18`**, toàn bộ nút **[Nhận số]** chuyển sang trạng thái khóa tạm thời (và Backend Redis Lua vẫn chặn tuyệt đối 429 nếu có ai gọi API trực tiếp).
- **Bộ lọc Phạm vi Kho:** Dropdown chọn kho trong phạm vi cấp trên mở khóa (*Kho Nhóm tôi • Kho Phòng • Kho Ban • Kho Khối • Kho Toàn Công ty*), lọc theo Nguồn, Trạng thái trước khi vào kho, Số lần quay vòng.
- **Bảng Kho số An toàn tuyệt đối:**
  - Cột SĐT luôn hiển thị dạng che từ Backend (`098****412` hoặc `**********`).
  - Nút **`[Nhận số ngay]`** trên từng dòng: Khi bấm thành công, dòng chuyển mượt sang màu xanh trong `0.5s`, hiển thị toast *"Đã nhận số `0987 654 412` — Mở ngay để gọi!"* kèm nút mở Slide-over tức thì.
  - Nếu đồng nghiệp nhận trước đúng 1 mili-giây: Nhận sự kiện real-time qua WebTransport/WS, dòng đó lập tức mờ đi và trượt khỏi bảng với nhãn nhỏ *"Vừa có người nhận"*.

#### Màn hình 6: Phân hệ Marketing & Sổ cái Hoa hồng 3 Nguồn (`Marketing Growth & 3-Stream Ledger`)
- **Tab 1 – Quản lý Nguồn, Chiến dịch & Ad Spend:** Bảng tạo Nguồn mới, sinh **Webhook URL + Secret Key** (có nút *Test Webhook* ngay trên UI), đồng bộ Google Sheets tự động, nhập chi phí quảng cáo ngày (`Ad Spend`) $\rightarrow$ hệ thống tự động tính `CPL`, `Chi phí/Khách học BMDTHH`, `CAC Chuyên sâu`, `ROI`.
- **Tab 2 – Phễu Chuyển đổi (Funnel Analytics – ECharts/WebGPU):** Biểu đồ phễu trực quan từ *Tổng Lead $\rightarrow$ Nghe máy $\rightarrow$ Học BMDTHH $\rightarrow$ Cọc/Mua Chuyên sâu $\rightarrow$ Mở TK MXV $\rightarrow$ Nạp tiền & Giao dịch Lot*.
- **Tab 3 – Sổ cái Hoa hồng 3 Nguồn (`3-Stream Commission Ledger`):**
  - 3 Thẻ Tổng hợp lớn trên cùng tách bạch 3 dòng tiền:
    1. **Hoa hồng Tuyển dụng nội bộ** *(kèm danh sách nhân sự đăng ký qua Link tuyển dụng của nhân sự MKT đó & tiến độ đạt KPI/thâm niên)*.
    2. **Hoa hồng Khách đạt chuẩn (CPA)** *(đếm tự động các khách từ nguồn MKT đạt điều kiện học/cọc/mở TK/nạp tiền)*.
    3. **Hoa hồng Doanh số (Revenue Share / Rebate)** *(tính % phí/số lot giao dịch của tệp khách gắn mã nguồn MKT)*.
  - Bảng sao kê chi tiết từng bút toán ở dưới (mã tham chiếu, công thức áp dụng, trạng thái `Tạm tính / Đã duyệt / Đã chi trả`), cho phép lọc theo tháng & xuất đối soát.

#### Màn hình 7: Cổng Quản trị Hệ thống (`System Admin Portal` – Các màn hình đặc thù)
1. **Trình Xây dựng Trạng thái & Luật SLA (`Status & SLA Rule Builder`):**
   - Kéo thả sắp xếp thứ tự trạng thái, chọn màu sắc, bật cờ *"Tự động tăng bậc (Lần 1, 2, 3)"* + thời gian tối thiểu chống spam, bật cờ *"Trạng thái Chuyển đổi Khách hàng (Yêu cầu nhập tiền)"*.
   - Khối **Luật Tự động theo Thời gian (Visual Rule Cards)** kiểu câu điều kiện dễ hiểu:
     - `NẾU` trạng thái là **`Không nghe máy (Lần 1)`** `VÀ` không cập nhật quá **`1 Giờ`** (chỉ giờ hành chính / 24/7) $\longrightarrow$ `THỰC HIỆN`: **[Gửi thông báo nhắc Sales]**.
     - `NẾU` trạng thái là **`Không nghe máy (Lần 1)`** `VÀ` không cập nhật quá **`24 Giờ`** $\longrightarrow$ `THỰC HIỆN`: **[Tự động đẩy về Kho Nhóm]** + **[Trừ 50 điểm ẩn]**.
2. **Trình Khám phá Nhật ký Audit Toàn cục (`Immutable Audit Inspector` – ClickHouse):**
   - Thanh tìm kiếm siêu tốc theo: *Khoảng thời gian, Tài khoản (Admin/Business), Mã NV, Cây CEO, Hành động, ID Bản ghi, Địa chỉ IP, Bộ lọc nhanh **"Cảnh báo Bảo mật (403 / BOLA / 429)"***.
   - Bấm vào bất kỳ dòng log nào mở Drawer **Visual JSON Diff** chia 2 cột song song (*Trước khi thay đổi* màu đỏ nhạt vs *Sau khi thay đổi* màu xanh nhạt), nhìn rõ từng trường bị sửa lúc mấy giờ từ thiết bị nào.
3. **Trung tâm Phát Thông báo & Bảo trì (`Global Broadcast & Maintenance Console`):**
   - Soạn thông báo toàn hệ thống (Rich Text / Markdown), hẹn lịch bảo trì tự động bật Banner đếm ngược trên toàn bộ màn hình người dùng, và cấu hình Ma trận Bật/Tắt Thông báo mặc định toàn cục.

#### Màn hình 8: Trung tâm Thông báo Chuyên biệt (`/notifications`)
- Thiết kế dạng **Inbox 2 cột toàn màn hình** như đã đặc tả ở mục 8.4:
  - Dải bộ lọc danh mục có bộ đếm chưa đọc sắc nét; nút **`[✓ Đánh dấu đã đọc tab này]`** và **`[✓✓ Đọc tất cả]`**.
  - Các thông báo bảo trì/bắt buộc có viền nhấn màu cam/đỏ ở mép trái.
  - Tab phụ **`Cấu hình Thông báo`**: Phân chia rõ 2 khu vực: *(a) Cài đặt cá nhân của tôi* và *(b) Chính sách Thông báo cho tuyến dưới* (dành riêng cho Admin và Cấp quản lý để bật/tắt việc cấp dưới nhận thông báo *"Có data mới chờ chia thủ công"* và *"Đã tự động chia data"*).

---

## PHẦN 11: LỘ TRÌNH TRIỂN KHAI THEO GIAI ĐOẠN & TIÊU CHUẨN PHI CHỨC NĂNG

### 11.1. Lộ trình Triển khai 4 Giai đoạn (Phased Delivery Roadmap)

| Giai đoạn | Thời gian dự kiến | Trọng tâm Triển khai (Deliverables) | Trạng thái Hoàn thiện |
| :--- | :---: | :--- | :--- |
| **Giai đoạn 1:**<br>**Nền tảng Lõi & Vận hành Data Toàn công ty** | **10 – 12 tuần** | • Hạ tầng Docker/K8s: PostgreSQL 17 (`ltree`), Valkey, Kafka (KRaft), ClickHouse, MinIO, Envoy (HTTP/3).<br>• Dual Portal Auth (Google OAuth + Admin 2FA), Multi-Tree 6 cấp (có cấp Ban), Invite Link, Bootstrap $\rightarrow$ Standard HR Approval, Active/Inactive/Re-hire.<br>• Nạp Data (Thủ công, Excel/Sheets, Webhook), Động cơ Phân bổ SWRR + **Khóa/Xuyên tầng** (Rust).<br>• **Kho số Zero-Leakage** (Rust + Redis Lua 10/1h + Live Eviction).<br>• Trạng thái động, đếm Không nghe máy 1-2-3, **SLA Engine** (Rust), Chuyển đổi Khách hàng cơ bản (nhập tiền + WebGPU OCR biên lai).<br>• **Trung tâm Thông báo Đa tầng** (cấu hình kép Admin/Cấp trên) & **Audit Log 100%** (ClickHouse).<br>• Web App hoàn chỉnh (Admin Portal + Business Portal theo chức năng từng khối) + **Cài sẵn toàn bộ Hooks cho Messaging Phase 3**. | **Go-Live Toàn công ty** (Thay thế hoàn toàn file Excel & quy trình chia số thủ công). |
| **Giai đoạn 2:**<br>**Quản trị Khách hàng MXV, Tài chính & Hoa hồng 3 Nguồn** | **6 – 8 tuần** | • Hoàn thiện phân hệ **Quản lý Khách hàng Chuyên sâu** (Doanh thu khóa học, Tổng ký quỹ MXV, Tích hợp đồng bộ báo cáo Lot/Phí giao dịch từ CQG/MXV).<br>• Tự động hóa hoàn chỉnh **Sổ cái Hoa hồng 3 Nguồn Marketing** + Hoa hồng Sales + Chốt đối soát HR/Kế toán.<br>• Kích hoạt **Động cơ Chấm điểm Ẩn (Hidden Lead Scoring)** & Dashboard Phân tích P&L/ROI tăng tốc **WebGPU**. | **Hoàn thiện Chuỗi Tài chính & Minh bạch Hoa hồng.** |
| **Giai đoạn 3:**<br>**Ứng dụng Mobile (Rust Core) & Hệ thống Nhắn tin Nội bộ** | **8 – 10 tuần** | • Phát hành App **Android (Jetpack Compose)** & **iOS (SwiftUI)** dùng chung **`apex-mobile-core` (Rust + UniFFI + HTTP/3 + SQLCipher)**.<br>• Kích hoạt **Hệ thống Nhắn tin Nội bộ (`apex-chat-rs` + ScyllaDB + Meilisearch)** cắm thẳng vào các Hooks đã chuẩn bị từ Phase 1: tìm chat 1-1 theo `employee_code`, kênh chat theo cây tổ chức (bật/tắt kép Admin + Cấp), tạo nhóm chung đa nhân sự. | **Hoàn thiện Hệ sinh thái Đa nền tảng & Giao tiếp Khép kín.** |
| **Giai đoạn 4:**<br>**Tự động hóa AI & Tổng đài VoIP** | **Liên tục** | • Tích hợp tổng đài VoIP/SIP nội bộ (Click-to-Call từ CRM/Mobile, tự động lưu ghi âm về MinIO gắn vào Timeline Lead & chấm điểm QA cuộc gọi cho Khối Điều hành).<br>• Gợi ý tối ưu tỷ lệ phân bổ data tự động dựa trên năng lực chốt thực tế của từng Sales. | **Tối ưu Tỷ lệ Chuyển đổi bằng AI.** |

### 11.2. Cam kết Tiêu chuẩn Phi chức năng & Kiểm soát Bảo mật (NFR & Security Checklist)
- **Hiệu năng mục tiêu (SLA Benchmarks):**
  - API tra cứu/lọc Kho số (Keyset + Partial Index): P95 `< 30ms` trên tập 1.000.000 bản ghi.
  - API nhận số Kho số (Rust + Redis Lua + PG Atomic): P99 `< 60ms`, 0% lỗi trùng chủ sở hữu dưới tải 500 concurrent claims/giây.
  - Độ trễ đồng bộ thu hồi phiên đăng nhập khi HR chuyển nhân sự sang `INACTIVE`: `< 1 giây` trên cả Web lẫn Mobile.
  - Truy vấn Audit Log trên ClickHouse (khoảng thời gian 30 ngày): `< 300ms`.
- **An toàn dữ liệu Tài chính & PII:**
  - Mã hóa cột SĐT tại database bằng **AES-256-GCM** (quản lý khóa xoay vòng qua KMS/Vault); so khớp trùng bằng **HMAC-SHA256 Blind Index**.
  - Kiểm thử tự động (Automated Security Tests) trong CI/CD cho 100% API Endpoint: kiểm tra chéo IDOR/BOLA giữa 2 cây CEO khác nhau, giữa 2 nhân sự cùng nhóm, kiểm tra HR không bao giờ nhận được trường `phone`, và kiểm tra Response JSON của API Kho số tuyệt đối không chứa chuỗi khớp định dạng SĐT thô.
  - Sao lưu liên tục PostgreSQL (PITR – Point-in-Time Recovery từng giây) + Replication đa vùng đảm bảo không bao giờ mất dữ liệu khách hàng hay sổ cái tài chính.

---

### BƯỚC TIẾP THEO ĐỀ XUẤT TRƯỚC KHI BẮT ĐẦU CODE
Bản Thiết kế Kiến trúc Tổng thể (**Master SAD v1.1**) đã hoàn thiện đầy đủ từ nghiệp vụ, thuật toán, công nghệ lõi, cơ sở dữ liệu đến thiết kế giao diện chi tiết. Trước khi khởi tạo mã nguồn, bạn muốn tôi đào sâu chi tiết thêm vào tài liệu kỹ thuật nào trước để làm chuẩn cho đội ngũ dev:
1. **Đặc tả SQL DDL & Protobuf Contract chi tiết** (file `.sql` khởi tạo toàn bộ bảng PostgreSQL 17 + ClickHouse + file `.proto` giao tiếp Go $\leftrightarrow$ Rust).
2. **Đặc tả Thiết kế API chi tiết (OpenAPI 3.1 Endpoint Map)** cho toàn bộ Giai đoạn 1 kèm ví dụ Request/Response JSON của từng luồng (đặc biệt luồng Kho số, Phân bổ xuyên tầng & Thông báo 3 tầng).
3. **Wireframe chi tiết / Prototype Giao diện Web tương tác** cho các màn hình cốt lõi để chốt trực quan UI/UX trước khi lập trình Backend.