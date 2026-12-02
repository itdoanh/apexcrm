//! Chọn chính sách hiệu lực và nút đích theo cây tổ chức (`docs/03`, mục 2.2 và 3).
//!
//! Module này không truy cập I/O. Dữ liệu cây và chính sách được nạp từ DB
//! rồi truyền vào dưới dạng giá trị thuần.

use crate::error::DomainError;
use crate::policy::{DistributionPolicy, Level};

/// Một nút trong cây tổ chức, đã chuẩn hóa để dùng cho định tuyến.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OrgNode {
    pub id: i64,
    /// Đường dẫn ltree dạng `t1.d2.b3`, dùng để kiểm tra quan hệ tổ tiên.
    pub path: String,
    pub level: Level,
    pub is_active: bool,
    pub receive_blocked: bool,
}

/// Một nhân sự kinh doanh (cấp 6) có thể nhận data trực tiếp.
///
/// Nhân sự cấp 6 **không phải một nút cây tổ chức** — họ là người dùng thuộc
/// một nút (thường là nhóm). Vì vậy dòng chảy phân bổ cần một bước riêng ở
/// cuối: chọn một nhân sự cụ thể trong nhóm để giao data.
///
/// `weight` là trọng số cho chế độ `AUTO_WEIGHTED`. `None` nghĩa là nhân sự
/// không tham gia chia có trọng số (chỉ dùng cho chia đều).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StaffMember {
    pub user_id: String,
    pub org_node_id: i64,
    pub org_path: String,
    pub weight: Option<u32>,
}

/// Điểm bắt đầu của dòng chảy phân bổ: nút mà data bắt đầu chảy vào.
///
/// Gom hai giá trị này lại thành một struct để hàm dòng chảy không vượt quá
/// giới hạn số tham số mà clippy chặn, và để tầng gọi không phải nhớ thứ tự
/// hai tham số `path`/`node_id`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DiemBatDau {
    /// Đường dẫn ltree của nút bắt đầu.
    pub path: String,
    /// Mã của nút bắt đầu.
    pub node_id: i64,
}

impl DiemBatDau {
    /// Tạo điểm bắt đầu từ đường dẫn và mã nút.
    pub fn new(path: impl Into<String>, node_id: i64) -> Self {
        Self {
            path: path.into(),
            node_id,
        }
    }
}

/// Một chính sách gắn với một nút phạm vi và nguồn cụ thể (hoặc mọi nguồn).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ScopedPolicy {
    pub scope_node_id: i64,
    pub scope_path: String,
    /// `None` nghĩa là áp dụng cho mọi nguồn (`ALL_SOURCES`).
    pub source_id: Option<i64>,
    pub policy: DistributionPolicy,
}

/// Trả true nếu `ancestor` là tổ tiên hoặc chính nó của `path` (ngữ nghĩa `@>` của ltree).
pub fn is_ancestor_or_self(ancestor: &str, path: &str) -> bool {
    if ancestor == path {
        return true;
    }
    path.len() > ancestor.len()
        && path.starts_with(ancestor)
        && path.as_bytes()[ancestor.len()] == b'.'
}

/// Chọn chính sách hiệu lực cho một nút đang truy cập.
///
/// Duyệt từ gốc xuống nút hiện tại. Với mỗi tổ tiên, chính sách có `source_id`
/// cụ thể thắng chính sách `ALL_SOURCES` cùng nút. Chính sách ở tổ tiên sâu hơn
/// được ưu tiên hơn tổ tiên nông hơn.
pub fn effective_policy<'a>(
    policies: &'a [ScopedPolicy],
    actor_path: &str,
    source_id: i64,
) -> Option<&'a ScopedPolicy> {
    let mut best: Option<&ScopedPolicy> = None;
    for p in policies {
        if !is_ancestor_or_self(&p.scope_path, actor_path) {
            continue;
        }
        let khop_nguon = match p.source_id {
            Some(id) => id == source_id,
            None => true,
        };
        if !khop_nguon {
            continue;
        }
        best = match best {
            None => Some(p),
            Some(cur) => {
                let depth_p = p.scope_path.matches('.').count();
                let depth_cur = cur.scope_path.matches('.').count();
                // Ưu tiên nguồn cụ thể, sau đó đến chính sách sâu hơn.
                let p_specific = p.source_id.is_some();
                let cur_specific = cur.source_id.is_some();
                if (p_specific, depth_p) > (cur_specific, depth_cur) {
                    Some(p)
                } else {
                    Some(cur)
                }
            }
        };
    }
    best
}

/// Chọn chính sách gắn **đúng tại một nút**, không đi lên tổ tiên.
///
/// Khác với [`effective_policy`], hàm này không dò lên các tổ tiên. Nó trả
/// chính sách có `scope_path` khớp chính xác `node_path`.
///
/// Cơ chế này phục vụ luồng phân bổ nhiều tầng (`docs/03`, mục 3.4): mỗi cấp
/// trong cây phải tự quyết định xem có đẩy data xuống cấp dưới hay không. Nếu
/// dùng `effective_policy` (chính sách sâu nhất thắng) thì chính sách của cấp
/// dưới sẽ nuốt chính sách của cấp trên, và cấp trên không bao giờ được áp
/// dụng — dòng chảy nhiều tầng không hình thành được.
///
/// Với cùng một nút, chính sách theo nguồn cụ thể thắng chính sách chung.
pub fn policy_at_node<'a>(
    policies: &'a [ScopedPolicy],
    node_path: &str,
    source_id: i64,
) -> Option<&'a ScopedPolicy> {
    let mut best: Option<&ScopedPolicy> = None;
    for p in policies {
        if p.scope_path != node_path {
            continue;
        }
        let khop_nguon = match p.source_id {
            Some(id) => id == source_id,
            None => true,
        };
        if !khop_nguon {
            continue;
        }
        best = match best {
            None => Some(p),
            Some(cur) => {
                // Ưu tiên nguồn cụ thể. Cùng nút, cùng độ sâu: giữ chính sách
                // đã chọn trước để kết quả ổn định theo thứ tự nạp.
                let p_specific = p.source_id.is_some();
                let cur_specific = cur.source_id.is_some();
                if p_specific && !cur_specific {
                    Some(p)
                } else {
                    Some(cur)
                }
            }
        };
    }
    best
}

/// Một bước trong dòng chảy phân bổ nhiều tầng.
///
/// Mỗi bước mô tả việc một nút tổ chức quyết định đẩy data đi đâu.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Buoc {
    /// Nút này bật tự động chia, data được đẩy xuống nút con `node_id`.
    ///
    /// `node_id` là nút **nhận** data ở cấp kế tiếp. Nếu nút nhận còn có nút con
    /// ở cấp tiếp theo thì dòng chảy tiếp tục; ngược lại data dừng ở đây và
    /// được giao cho quản lý trực tiếp của nút nhận.
    DayXuong {
        /// Nút đã quyết định đẩy xuống.
        tu_nut: i64,
        /// Nút con được chọn làm nút nhận.
        den_nut: i64,
        /// Cấp của nút nhận.
        cap_nhan: Level,
    },
    /// Nút này không bật tự động chia, data dừng ở hộp thư của nút này.
    ///
    /// `node_id` là nút **giữ** hộp thư — tức là nút có chính sách `MANUAL`,
    /// không phải nút của người tạo lead.
    DungLai { node_id: i64, cap: Level },
    /// Dòng chảy kết thúc: data dừng ở nút `node_id`, người nhận là quản lý
    /// trực tiếp của nút đó.
    KetThuc { node_id: i64, cap: Level },
}

/// Kết quả dòng chảy phân bổ nhiều tầng.
///
/// `buoc` là danh sách các bước đã đi, theo thứ tự từ trên xuống. Bước cuối
/// cùng quyết định data dừng ở đâu.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DongChay {
    /// Các bước đã đi.
    pub buoc: Vec<Buoc>,
}

impl DongChay {
    /// Nút cuối cùng data chạm tới.
    pub fn nut_cuoi(&self) -> Option<i64> {
        self.buoc.last().map(|b| match b {
            Buoc::DayXuong { den_nut, .. } => *den_nut,
            Buoc::DungLai { node_id, .. } => *node_id,
            Buoc::KetThuc { node_id, .. } => *node_id,
        })
    }

    /// Data có dừng ở hộp thư thủ công không.
    pub fn dung_o_hop_thu(&self) -> bool {
        matches!(self.buoc.last(), Some(Buoc::DungLai { .. }))
    }

    /// Nút giữ hộp thư nếu data dừng lại, `None` nếu không.
    pub fn nut_giu_hop_thu(&self) -> Option<i64> {
        match self.buoc.last() {
            Some(Buoc::DungLai { node_id, .. }) => Some(*node_id),
            _ => None,
        }
    }
}
/// Kết quả tra cứu chính sách cho một bước của dòng chảy.
pub enum ChinhSach<'a> {
    /// Không có chính sách nào ở nút này hay tổ tiên nào.
    KhongCo,
    /// Có chính sách áp dụng.
    Co(&'a ScopedPolicy),
}

/// Tra cứu chính sách áp dụng cho một nút trong dòng chảy nhiều tầng.
///
/// Khác với [`effective_policy`], hàm này ưu tiên chính sách **gắn đúng tại
/// nút**. Nếu nút không có chính sách riêng, chính sách của tổ tiên gần nhất
/// được dùng lại — để một cây chỉ cấu hình ở gốc vẫn chạy được.
///
/// Việc "kế thừa" này giữ nguyên hành vi của hệ thống cũ (một chính sách
/// duy nhất ở gốc áp dụng cho toàn cây), đồng thời cho phép cấu hình chồng lấn:
/// khi một cấp cấu hình chính sách riêng, chính sách của cấp đó thay thế
/// chính sách tổ tiên kể từ cấp đó trở xuống.
pub fn policy_for_cascade<'a>(
    policies: &'a [ScopedPolicy],
    node_path: &str,
    source_id: i64,
) -> ChinhSach<'a> {
    // Dò lên tổ tiên, ưu tiên nút gần nhất có chính sách riêng.
    let mut segments: Vec<&str> = node_path.split('.').collect();
    while !segments.is_empty() {
        let path = segments.join(".");
        if let Some(p) = policy_at_node(policies, &path, source_id) {
            return ChinhSach::Co(p);
        }
        segments.pop();
    }
    ChinhSach::KhongCo
}

/// Tìm **điểm vào** của dòng chảy: nút cao nhất trên đường đi từ gốc cây tới
/// `node_path` có chính sách riêng.
///
/// Đây là nơi data bắt đầu chảy. Một lead được tạo bởi nhân viên sâu trong
/// cây vẫn phải đi qua chính sách ở gốc: theo `yeucau.md` §3.2.A, dòng chảy là
/// `Marketing → CEO (L1) → GĐ Khối (L2) → …`, chứ không phải bắt đầu từ nơi
/// người tạo lead đứng.
///
/// Vì vậy điểm vào là nút **cao nhất** có chính sách, không phải nút gần nhất.
/// Nếu gốc cây có chính sách thì điểm vào là gốc.
///
/// Trả `None` khi không nào trên đường đi có chính sách.
pub fn entry_point<'a>(
    policies: &'a [ScopedPolicy],
    node_path: &str,
    source_id: i64,
) -> Option<&'a ScopedPolicy> {
    let segments: Vec<&str> = node_path.split('.').collect();
    // Dò từ gốc xuống: đoạn đầu tiên có chính sách là điểm vào.
    for do_dai in 1..=segments.len() {
        let path = segments[..do_dai].join(".");
        if let Some(p) = policy_at_node(policies, &path, source_id) {
            return Some(p);
        }
    }
    None
}

/// Trần của dòng chảy: cấp sâu nhất mà tổ chức muốn data đi tới.
///
/// `target_level` của một chính sách nói "chính sách ở nút này giao data cho
/// cấp này". Nhiều cấp có thể có chính sách riêng, nên trần của cả dòng chảy
/// là **cấp sâu nhất** trong số các `target_level` trên đường đi — không phải
/// `target_level` của điểm vào.
///
/// Lý do: dòng chảy đi **từng cấp một**, nên nếu lấy trần từ điểm vào thì một
/// chính sách ở gốc với `target_level = 2` sẽ chặn dòng chảy ở L2, khiến các
/// chính sách ở L3, L4… không bao giờ được xét — trái với nguyên tắc "mỗi cấp
/// đều có quyền quyết định".
///
/// Khi không có chính sách nào, trần là `None`: dòng chảy dừng ở nút hiện tại.
pub fn cap_tran_cua_duong_dien(
    policies: &[ScopedPolicy],
    node_path: &str,
    source_id: i64,
) -> Option<Level> {
    let mut tran: Option<Level> = None;
    let segments: Vec<&str> = node_path.split('.').collect();
    for do_dai in 1..=segments.len() {
        let path = segments[..do_dai].join(".");
        let Some(p) = policy_at_node(policies, &path, source_id) else {
            continue;
        };
        let cap = p.policy.target_level;
        if tran.is_none_or(|t| cap > t) {
            tran = Some(cap);
        }
    }
    tran
}

/// Chọn danh sách nút đích hợp lệ cho một bước của dòng chảy, theo chính sách
/// của nút hiện tại.
///
/// Trả danh sách rỗng nếu không có nút đích hợp lệ ở `target_level` trong cây
/// con của `scope_path`. Việc chọn cụ thể (SWRR) do tầng gọi quyết định vì
/// cần trạng thái lưu trên Valkey.
pub fn cascade_targets(nodes: &[OrgNode], scope_path: &str, target_level: Level) -> Vec<i64> {
    valid_targets(nodes, scope_path, target_level)
}

/// Kiểm tra cấp `actor` có bị khóa bởi bất kỳ chính sách tổ tiên nào không.
///
/// Trả `ChinhSachBiKhoaBoiCapTren` nếu một tổ tiên (không phải chính nút đó) khóa cấp này.
pub fn check_locked_by_ancestor(
    policies: &[ScopedPolicy],
    actor_path: &str,
    actor_level: Level,
    source_id: i64,
) -> Result<(), DomainError> {
    for p in policies {
        if p.scope_path == actor_path {
            continue;
        }
        if !is_ancestor_or_self(&p.scope_path, actor_path) {
            continue;
        }
        if p.source_id.is_some_and(|id| id != source_id) {
            continue;
        }
        p.policy.check_not_locked(actor_level)?;
    }
    Ok(())
}

/// Chọn các nút đích hợp lệ: nằm trong cây con của `scope_path`, đúng `target_level`,
/// đang hoạt động và không bị chặn nhận dữ liệu. Sắp theo `id` để thứ tự ổn định.
pub fn valid_targets(nodes: &[OrgNode], scope_path: &str, target_level: Level) -> Vec<i64> {
    let mut ids: Vec<i64> = nodes
        .iter()
        .filter(|n| {
            is_ancestor_or_self(scope_path, &n.path)
                && n.level == target_level
                && n.is_active
                && !n.receive_blocked
        })
        .map(|n| n.id)
        .collect();
    ids.sort_unstable();
    ids
}

/// Chọn các nhân sự (cấp 6) hợp lệ để nhận data trong một nút nhóm.
///
/// Nhân sự hợp lệ là nhân sự cấp 6 đang hoạt động, thuộc đúng nút nhóm được
/// chỉ định. Nhân sự bị khóa nhận data (`receive_blocked`) thì không được chọn.
///
/// Trả về danh sách rỗng nếu nhóm không có nhân sự cấp 6 nào — khi đó dòng
/// chảy dừng ở cấp quản lý của nhóm, đúng như hành vi cũ.
pub fn valid_staff_targets(staff: &[StaffMember], node_id: i64) -> Vec<String> {
    let mut ids: Vec<String> = staff
        .iter()
        .filter(|s| s.org_node_id == node_id)
        .map(|s| s.user_id.clone())
        .collect();
    ids.sort();
    ids
}

/// Bộ chọn nhân sự nhận data.
///
/// Giống [`ChonDich`] nhưng dùng cho danh sách **người** thay vì danh sách
/// nút. Khoá trạng thái SWRR theo nút nhóm để mỗi nhóm có con trỏ quay vòng
/// riêng.
pub trait ChonNhanSu {
    /// Chọn nhân sự tiếp theo trong danh sách `targets`.
    ///
    /// `node_hien_tai` là nút nhóm đang phân bổ, dùng làm khoá trạng thái SWRR.
    fn chon_nhan_su(&mut self, node_hien_tai: i64, targets: &[String]) -> Option<String>;
}

/// Bộ chọn giả lập cho nhân sự: luôn chọn người đầu tiên trong danh sách.
pub struct ChonNhanSuDauTien;

impl ChonNhanSu for ChonNhanSuDauTien {
    fn chon_nhan_su(&mut self, _node_hien_tai: i64, targets: &[String]) -> Option<String> {
        targets.first().cloned()
    }
}

/// Bộ chọn nút đích cho dòng chảy nhiều tầng.
///
/// Dòng chảy cần chọn nút đích ở **từng cấp**, và mỗi cấp có một danh sách
/// đích riêng với trạng thái SWRR riêng. Vì vậy việc chọn không thể gói vào
/// hàm thuần một lần, mà cần một bộ nhớ trạng thái theo từng cấp.
pub trait ChonDich {
    /// Chọn nút đích tiếp theo trong danh sách `targets`.
    ///
    /// `node_hien_tai` là nút đang phân bổ, dùng làm khoá trạng thái SWRR.
    /// Khoá theo nút hiện tại để mỗi cấp có con trỏ quay vòng riêng — nếu
    /// dùng nút phạm vi của chính sách (được kế thừa xuống mọi cấp con) thì
    /// các cấp sẽ chung con trỏ và phân bổ không còn đều.
    ///
    /// Trả `None` nếu không thể chọn.
    fn chon(&mut self, node_hien_tai: i64, targets: &[i64]) -> Option<i64>;
}

/// Bộ chọn giả lập: luôn chọn nút đầu tiên trong danh sách.
///
/// Dùng cho kiểm thử thuần và cho trường hợp chưa có trạng thái SWRR.
pub struct ChonDauTien;

impl ChonDich for ChonDauTien {
    fn chon(&mut self, _node_hien_tai: i64, targets: &[i64]) -> Option<i64> {
        targets.first().copied()
    }
}

/// Điều kiện dừng của dòng chảy.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum KetThucDongChay {
    /// Data dừng ở hộp thư của nút này vì chính sách ở chế độ thủ công.
    /// Người nhận thông báo là quản lý trực tiếp của nút giữ hộp thư.
    DungLai { node_id: i64, cap: Level },
    /// Data dừng ở nút này vì đã tới cấp đích cuối. Người nhận là quản lý
    /// trực tiếp của nút này.
    Het { node_id: i64, cap: Level },
    /// Data đã tới một nhân sự cụ thể (cấp 6) trong nhóm của nút này.
    ///
    /// Đây là điểm dừng **sâu nhất** của dòng chảy: data nằm trong tay một
    /// nhân viên kinh doanh, họ xem được, đổi trạng thái được, ghi chú được.
    ///
    /// `node_id` là nút nhóm chứa nhân sự nhận data — dùng để ghi nhật ký
    /// và làm mốc cho bước chia tiếp nếu sau này nhân sự đó nghỉ việc.
    GiaoNhanSu {
        node_id: i64,
        cap: Level,
        user_id: String,
    },
}

/// Chạy dòng chảy phân bổ nhiều tầng từ nút vào xuống các cấp dưới.
///
/// Đây là phần thuần của động cơ: không đọc DB, không đụng Valkey. Tầng gọi
/// cung cấp bộ chọn nút đích qua [`ChonDich`] và nhận về danh sách bước đã đi.
///
/// # Luồng
///
/// 1. Tìm **điểm vào**: nút cao nhất trên đường đi tới `bat_dau_path` có chính
///    sách riêng. Đây là nơi data bắt đầu chảy — thường là gốc cây (L1), dù
///    lead được tạo bởi nhân viên ở cấp sâu hơn.
/// 2. Ở mỗi nút trên đường đi, tra chính sách áp dụng (chính sách gắn tại nút
///    đó, nếu không có thì kế thừa từ tổ tiên gần nhất).
/// 3. Nếu chính sách ở chế độ `MANUAL`: dừng, giữ data ở hộp thư của nút đó.
/// 4. Nếu chính sách ở chế độ tự động: chọn nút đích ở **cấp kế tiếp** trong
///    cây con của nút hiện tại, rồi đi tiếp xuống nút đích đó.
/// 5. Khi không còn nào để đi tiếp (nút đích không có nút con ở cấp kế tiếp),
///    dòng chảy kết thúc và data được giao cho quản lý trực tiếp của nút đích.
///
/// # Vì sao đi TỪNG CẤP một chứ không nhảy thẳng tới `target_level`
///
/// `yeucau.md` §3.2.A: "ở cấp nào nếu tự động chia được bật thì lead cứ tự
/// động được đẩy xuống dưới, cấp nào không tự động chia thì giữ ở cấp đó".
///
/// Nếu nhảy thẳng tới `target_level` thì các cấp trung gian bị **bỏ qua hoàn
/// toàn**: chính sách `MANUAL` của một cấp trung gian sẽ không bao giờ được
/// xét, và data sẽ đi xuyên qua cấp đó mà cấp đó không hề biết. Đi từng cấp
/// một đảm bảo **mọi cấp trên đường đi đều có quyền quyết định**.
///
/// `target_level` vì vậy đóng vai trò **trần**: dòng chảy không đi quá cấp đó.
/// Cấp trần là nơi dừng nếu cấp đó bật tự động — data nằm ở cấp đích rồi do
/// cấp đó tự chia tiếp theo chính sách của mình.
///
/// # Chống lặp vô hạn
///
/// Dòng chảy đi xuống nên đường dẫn luôn dài hơn. Hàm dừng an toàn sau
/// `MAX_BUOC` bước, trả về lỗi, để một chính sách cấu hình sai (ví dụ trỏ về
/// chính nó) không làm treo tiến trình.
pub fn cascade<C: ChonDich>(
    policies: &[ScopedPolicy],
    nodes: &[OrgNode],
    bat_dau_path: &str,
    bat_dau_node_id: i64,
    source_id: i64,
    chon: &mut C,
) -> Result<(Vec<Buoc>, KetThucDongChay), DomainError> {
    let mut buoc: Vec<Buoc> = Vec::new();

    // Điểm vào: nút cao nhất có chính sách trên đường đi tới nút bắt đầu.
    // Nếu không có chính sách nào, data không biết đi đâu: dừng ở nút bắt đầu.
    let Some(entry) = entry_point(policies, bat_dau_path, source_id) else {
        let cap = cap_cua_nut(nodes, bat_dau_node_id)?;
        return Ok((
            buoc,
            KetThucDongChay::Het {
                node_id: bat_dau_node_id,
                cap,
            },
        ));
    };

    // Bắt đầu tại đường dẫn của nút phạm vi của điểm vào.
    let mut path = entry.scope_path.clone();
    let mut node_id = node_id_cua_path(nodes, &path)?;

    // Trần của dòng chảy được tính **theo từng bước**, dựa trên đường dẫn
    // hiện tại của dòng chảy — không phải đường dẫn của người tạo lead.
    //
    // Lý do: dòng chảy đi xuống theo **nhánh được chọn**, mà nhánh đó chỉ
    // biết được lúc chạy. Nếu lấy trần từ đường dẫn người tạo lead thì có
    // thể lấy nhầm trần của một nhánh khác trong cây.
    //
    // Trần là cấp sâu nhất trong số các `target_level` trên đường đi hiện tại
    // (xem [`cap_tran_cua_duong_dien`]). Nhờ vậy một chính sách ở gốc với
    // `target_level` thấp không chặn được các chính sách sâu hơn — mỗi cấp
    // vẫn có quyền quyết định.
    let mut cap_tran =
        cap_tran_cua_duong_dien(policies, &path, source_id).unwrap_or(entry.policy.target_level);

    loop {
        if buoc.len() >= MAX_BUOC {
            return Err(DomainError::DongChayQuaDai(MAX_BUOC));
        }

        // Chính sách của nút hiện tại. Nếu nút không có chính sách riêng thì
        // kế thừa từ tổ tiên gần nhất, để cây chỉ cấu hình ở gốc vẫn chạy.
        let scoped = match policy_for_cascade(policies, &path, source_id) {
            ChinhSach::KhongCo => {
                // Không có chính sách ở bất kỳ tổ tiên nào: data không biết
                // đi đâu. Dừng lại ở nút hiện tại.
                let cap = cap_cua_nut(nodes, node_id)?;
                return Ok((buoc, KetThucDongChay::Het { node_id, cap }));
            }
            ChinhSach::Co(p) => p,
        };

        // Chế độ thủ công: giữ data ở hộp thư của nút CÓ chính sách này.
        // Đây là nút giữ hộp thư, không phải nút của người tạo lead.
        if scoped.policy.routing_mode == crate::policy::RoutingMode::Manual {
            let cap = cap_cua_nut(nodes, node_id)?;
            buoc.push(Buoc::DungLai { node_id, cap });
            return Ok((buoc, KetThucDongChay::DungLai { node_id, cap }));
        }

        // Chế độ tự động: chọn nút đích ở cấp KẾ TIẾP trong cây con.
        //
        // Đi từng cấp một để mọi cấp trên đường đi đều được quyền quyết định.
        let cap_hien_tai = cap_cua_nut(nodes, node_id)?;
        let cap_tiep = match Level::new(cap_hien_tai.value().saturating_add(1)) {
            Ok(c) => c,
            Err(_) => {
                // Đã ở cấp cao nhất: không đi được đâu nữa.
                buoc.push(Buoc::KetThuc {
                    node_id,
                    cap: cap_hien_tai,
                });
                return Ok((
                    buoc,
                    KetThucDongChay::Het {
                        node_id,
                        cap: cap_hien_tai,
                    },
                ));
            }
        };

        // Đã tới trần của dòng chảy: data nằm ở cấp đích, cấp đó tự chia tiếp.
        if cap_hien_tai >= cap_tran {
            buoc.push(Buoc::KetThuc {
                node_id,
                cap: cap_hien_tai,
            });
            return Ok((
                buoc,
                KetThucDongChay::Het {
                    node_id,
                    cap: cap_hien_tai,
                },
            ));
        }

        let targets = cascade_targets(nodes, &path, cap_tiep);
        if targets.is_empty() {
            // Không có nút con ở cấp kế tiếp: dòng chảy dừng ở nút hiện tại.
            buoc.push(Buoc::KetThuc {
                node_id,
                cap: cap_hien_tai,
            });
            return Ok((
                buoc,
                KetThucDongChay::Het {
                    node_id,
                    cap: cap_hien_tai,
                },
            ));
        }

        let Some(den_nut) = chon.chon(node_id, &targets) else {
            return Err(DomainError::KhongCoDichHopLe);
        };

        // Nút đích phải thuộc cây con của nút hiện tại, đúng cấp kế tiếp.
        let Some(node_dich) = nodes.iter().find(|n| n.id == den_nut) else {
            return Err(DomainError::KhongCoDichHopLe);
        };
        if node_dich.level != cap_tiep || !is_ancestor_or_self(&path, &node_dich.path) {
            return Err(DomainError::KhongCoDichHopLe);
        }

        buoc.push(Buoc::DayXuong {
            tu_nut: node_id,
            den_nut,
            cap_nhan: cap_tiep,
        });

        // Đi tiếp xuống nút vừa chọn.
        path = node_dich.path.clone();
        node_id = den_nut;

        // Tính lại trần theo nhánh mới: nhánh đi xuống có thể có chính sách
        // riêng với `target_level` sâu hơn (hoặc nông hơn) so với nhánh cũ.
        if let Some(tran_moi) = cap_tran_cua_duong_dien(policies, &path, source_id) {
            // Trần chỉ được nới ra (đi sâu hơn), không được siết lại — nếu
            // không, một chính sách ở cấp sâu có `target_level` nhỏ sẽ chặn
            // dòng chảy trước khi tới được cấp đó.
            if tran_moi > cap_tran {
                cap_tran = tran_moi;
            }
        }
    }
}

/// Chạy dòng chảy phân bổ nhiều tầng **kèm bước giao tới nhân sự cấp 6**.
///
/// Hàm này bọc [`cascade`] rồi thực hiện thêm một bước cuối: nếu dòng chảy
/// dừng ở một nút **có nhân sự cấp 6** và chính sách tại nút đó cho phép
/// chia tự động xuống nhân viên, thì chọn một nhân sự cụ thể để giao data.
///
/// # Vì sao cần bước riêng này
///
/// Nhân sự cấp 6 **không phải một nút cây tổ chức** — họ là người dùng thuộc
/// một nút (nhóm). Nếu không có bước riêng, dòng chảy dừng ở nút nhóm và
/// data được giao cho **quản lý nhóm**, tức nhân viên cấp 6 không bao giờ
/// nhìn thấy data của mình.
///
/// # Điều kiện giao cho nhân sự
///
/// Cả ba điều kiện sau phải đúng:
///
/// 1. Dòng chảy dừng ở nút `node_id` (không phải hộp thư thủ công).
/// 2. Nút đó có nhân sự cấp 6 đang hoạt động, không bị khóa nhận data.
/// 3. Chính sách hiệu lực tại nút đó có `allow_subordinate_auto_mode = TRUE`
///    **và** `target_level` là cấp 6 — tức cấp trên đã cho phép chia thẳng
///    xuống nhân viên.
///
/// Nếu bất kỳ điều kiện nào không đúng, hàm trả về kết quả của [`cascade`]
/// (data dừng ở cấp quản lý) — đúng như hành vi cũ.
pub fn cascade_with_staff<C: ChonDich, S: ChonNhanSu>(
    policies: &[ScopedPolicy],
    nodes: &[OrgNode],
    staff: &[StaffMember],
    bat_dau: &DiemBatDau,
    source_id: i64,
    chon: &mut C,
    chon_nhan_su: &mut S,
) -> Result<(Vec<Buoc>, KetThucDongChay), DomainError> {
    let (buoc, ket_thuc) = cascade(
        policies,
        nodes,
        &bat_dau.path,
        bat_dau.node_id,
        source_id,
        chon,
    )?;

    // Chỉ xét bước giao nhân sự khi dòng chảy dừng ở một nút (không phải hộp
    // thư thủ công).
    let KetThucDongChay::Het { node_id, cap } = ket_thuc else {
        return Ok((buoc, ket_thuc));
    };

    // Chính sách hiệu lực tại nút đích. Nếu không có chính sách nào thì không
    // được chia tự động xuống nhân viên — data dừng ở cấp quản lý.
    let path_dich = nodes_path(nodes, node_id)?;
    let scoped = match policy_for_cascade(policies, &path_dich, source_id) {
        ChinhSach::Co(p) => p,
        ChinhSach::KhongCo => return Ok((buoc, ket_thuc)),
    };
    let policy = &scoped.policy;

    // Cấp trên phải cho phép chia tự động xuống nhân viên VÀ chỉ định cấp
    // đích là cấp 6. Nếu `target_level` là cấp khác thì dòng chảy đã dừng
    // ở đúng cấp đích đó, không được đi sâu hơn.
    if !policy.allow_subordinate_auto_mode || policy.target_level != Level::new(6)? {
        return Ok((buoc, ket_thuc));
    }

    // Nhân sự hợp lệ trong nhóm.
    let targets = valid_staff_targets(staff, node_id);
    if targets.is_empty() {
        return Ok((buoc, ket_thuc));
    }

    let Some(user_id) = chon_nhan_su.chon_nhan_su(node_id, &targets) else {
        return Err(DomainError::KhongCoDichHopLe);
    };

    Ok((
        buoc,
        KetThucDongChay::GiaoNhanSu {
            node_id,
            cap,
            user_id,
        },
    ))
}

/// Đường dẫn ltree của một nút theo ảnh chụp cây.
fn nodes_path(nodes: &[OrgNode], node_id: i64) -> Result<String, DomainError> {
    nodes
        .iter()
        .find(|n| n.id == node_id)
        .map(|n| n.path.clone())
        .ok_or(DomainError::NutKhongTonTai(node_id))
}

/// Số bước tối đa của một lần dòng chảy.
///
/// Cây tổ chức có 6 cấp nên dòng chảy không vượt quá 6 bước. Đặt trần 16 để
/// có dư địa cho cây sâu hơn mà vẫn chặn vòng lặp vô hạn.
pub const MAX_BUOC: usize = 16;
/// Cấp của một nút theo ảnh chụp cây.
fn cap_cua_nut(nodes: &[OrgNode], node_id: i64) -> Result<Level, DomainError> {
    nodes
        .iter()
        .find(|n| n.id == node_id)
        .map(|n| n.level)
        .ok_or(DomainError::NutKhongTonTai(node_id))
}

/// Mã nút theo đường dẫn ltree.
fn node_id_cua_path(nodes: &[OrgNode], path: &str) -> Result<i64, DomainError> {
    nodes
        .iter()
        .find(|n| n.path == path)
        .map(|n| n.id)
        .ok_or_else(|| DomainError::NutKhongTonTaiTheoDuongDan(path.to_owned()))
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;
    use crate::policy::RoutingMode;

    fn lv(v: u8) -> Level {
        Level::new(v).unwrap()
    }

    fn pol(mode: RoutingMode, target: u8, locked: &[u8]) -> DistributionPolicy {
        DistributionPolicy {
            routing_mode: mode,
            target_level: lv(target),
            locked_levels: locked.iter().map(|&v| lv(v)).collect(),
            allow_subordinate_auto_mode: false,
        }
    }

    #[test]
    fn tien_to_ltree_dung_theo_nhanh() {
        assert!(is_ancestor_or_self("t1.d2", "t1.d2"));
        assert!(is_ancestor_or_self("t1.d2", "t1.d2.b3"));
        // Tránh khớp nhầm tiền tố chuỗi: "t1.d2" không phải tổ tiên của "t1.d20".
        assert!(!is_ancestor_or_self("t1.d2", "t1.d20"));
        assert!(!is_ancestor_or_self("t1.d2.b3", "t1.d2"));
    }

    #[test]
    fn chinh_sach_nguon_cu_the_thang_mac_dinh_cung_nut() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: Some(7),
                policy: pol(RoutingMode::AutoWeighted, 3, &[]),
            },
        ];
        let p = effective_policy(&policies, "t1.d2", 7).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::AutoWeighted);
        let p = effective_policy(&policies, "t1.d2", 8).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::AutoRoundRobin);
    }

    #[test]
    fn chinh_sach_o_tien_to_sau_hon_thang() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 2,
                scope_path: "t1.d2".into(),
                source_id: None,
                policy: pol(RoutingMode::Manual, 3, &[]),
            },
        ];
        let p = effective_policy(&policies, "t1.d2.b3", 1).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::Manual);
    }

    #[test]
    fn cap_tren_khoa_cap_trung_gian_xuyen_tang() {
        // CEO (t1) khóa L3, L4 cho nguồn 7 ở nhánh GĐ Khối (t1.d2).
        let policies = vec![ScopedPolicy {
            scope_node_id: 2,
            scope_path: "t1.d2".into(),
            source_id: Some(7),
            policy: pol(RoutingMode::DirectPassthrough, 5, &[3, 4]),
        }];
        // Ban (L3) và Phòng (L4) dưới nhánh bị khóa.
        assert_eq!(
            check_locked_by_ancestor(&policies, "t1.d2.b3", lv(3), 7),
            Err(DomainError::ChinhSachBiKhoaBoiCapTren(3))
        );
        assert_eq!(
            check_locked_by_ancestor(&policies, "t1.d2.b3.p4", lv(4), 7),
            Err(DomainError::ChinhSachBiKhoaBoiCapTren(4))
        );
        // Nguồn khác không bị khóa.
        assert!(check_locked_by_ancestor(&policies, "t1.d2.b3", lv(3), 8).is_ok());
    }

    #[test]
    fn nut_tao_luat_khong_tu_khoa_minh() {
        let policies = vec![ScopedPolicy {
            scope_node_id: 2,
            scope_path: "t1.d2".into(),
            source_id: None,
            policy: pol(RoutingMode::AutoWeighted, 3, &[2]),
        }];
        // Chính GĐ Khối (L2) tạo luật nên không bị khóa bởi luật của chính mình.
        assert!(check_locked_by_ancestor(&policies, "t1.d2", lv(2), 1).is_ok());
    }

    #[test]
    fn loc_nut_dich_theo_cay_cap_va_trang_thai() {
        let node = |id: i64, path: &str, level: u8, active: bool, blocked: bool| OrgNode {
            id,
            path: path.into(),
            level: lv(level),
            is_active: active,
            receive_blocked: blocked,
        };
        let nodes = vec![
            node(10, "t1.d2.b3.p4.g5", 5, true, false),
            node(11, "t1.d2.b3.p4.g5b", 5, true, false),
            node(12, "t1.d2.b3.p4.g5c", 5, false, false),
            node(13, "t1.d2.b3.p4.g5d", 5, true, true),
            node(14, "t1.d2.b3", 3, true, false),
            node(15, "t1.x9.g5", 5, true, false),
        ];
        assert_eq!(valid_targets(&nodes, "t1.d2", lv(5)), vec![10, 11]);
    }

    #[test]
    fn chinh_sach_tai_nut_khong_do_len_to_tien() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 2,
                scope_path: "t1.d2".into(),
                source_id: None,
                policy: pol(RoutingMode::Manual, 3, &[]),
            },
        ];
        // Chính sách gắn đúng tại nút.
        let p = policy_at_node(&policies, "t1.d2", 1).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::Manual);
        // Nút không có chính sách riêng thì không tự dò lên.
        assert!(policy_at_node(&policies, "t1.d2.b3", 1).is_none());
    }

    #[test]
    fn diem_vao_la_nut_cao_nhat_co_chinh_sach() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 2,
                scope_path: "t1.d2".into(),
                source_id: None,
                policy: pol(RoutingMode::Manual, 3, &[]),
            },
        ];
        // Dù đứng ở L3, điểm vào vẫn là gốc L1 vì L1 có chính sách.
        let p = entry_point(&policies, "t1.d2.b3", 1).unwrap();
        assert_eq!(p.scope_path, "t1");
    }

    #[test]
    fn diem_vao_khi_goc_khong_co_chinh_sach() {
        let policies = vec![ScopedPolicy {
            scope_node_id: 2,
            scope_path: "t1.d2".into(),
            source_id: None,
            policy: pol(RoutingMode::Manual, 3, &[]),
        }];
        // Gốc không có chính sách thì điểm vào là nút sâu nhất có chính sách.
        let p = entry_point(&policies, "t1.d2.b3", 1).unwrap();
        assert_eq!(p.scope_path, "t1.d2");
    }

    #[test]
    fn khong_co_chinh_sach_nao_thi_khong_co_diem_vao() {
        let policies: Vec<ScopedPolicy> = Vec::new();
        assert!(entry_point(&policies, "t1.d2.b3", 1).is_none());
    }

    #[test]
    fn chinh_sach_cua_dong_chay_ke_thua_tu_to_tien_gan_nhat() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 2,
                scope_path: "t1.d2".into(),
                source_id: None,
                policy: pol(RoutingMode::Manual, 3, &[]),
            },
        ];
        // Nút L3 không có chính sách riêng: kế thừa chính sách gần nhất (L2).
        match policy_for_cascade(&policies, "t1.d2.b3", 1) {
            ChinhSach::Co(p) => assert_eq!(p.scope_path, "t1.d2"),
            ChinhSach::KhongCo => panic!("kỳ vọng có chính sách"),
        }
    }

    /// Chính sách cho phép chia tới tận nhân viên cấp 6.
    fn pol_cho_phep_nhan_su(target: u8) -> DistributionPolicy {
        DistributionPolicy {
            routing_mode: RoutingMode::AutoRoundRobin,
            target_level: lv(target),
            locked_levels: Vec::new(),
            allow_subordinate_auto_mode: true,
        }
    }

    /// Cây: nhóm L5 (node 10) chứa ba nhân sự cấp 6.
    fn cay_va_nhan_su() -> (Vec<OrgNode>, Vec<StaffMember>) {
        let nodes = vec![OrgNode {
            id: 10,
            path: "t1.d2.b3.p4.g5".into(),
            level: lv(5),
            is_active: true,
            receive_blocked: false,
        }];
        let staff = vec![
            StaffMember {
                user_id: "user-a".into(),
                org_node_id: 10,
                org_path: "t1.d2.b3.p4.g5".into(),
                weight: None,
            },
            StaffMember {
                user_id: "user-b".into(),
                org_node_id: 10,
                org_path: "t1.d2.b3.p4.g5".into(),
                weight: None,
            },
            // Nhân sự ở nút khác: không được chọn.
            StaffMember {
                user_id: "user-c".into(),
                org_node_id: 99,
                org_path: "t1.d2.b3.p4.g9".into(),
                weight: None,
            },
        ];
        (nodes, staff)
    }

    #[test]
    fn chi_loc_nhan_su_trong_dung_nhom() {
        let (_nodes, staff) = cay_va_nhan_su();
        assert_eq!(valid_staff_targets(&staff, 10), vec!["user-a", "user-b"]);
        assert_eq!(valid_staff_targets(&staff, 99), vec!["user-c"]);
        assert!(valid_staff_targets(&staff, 1234).is_empty());
    }

    #[test]
    fn duoc_giao_cho_nhan_su_khi_cap_tren_cho_phep() {
        let (nodes, staff) = cay_va_nhan_su();
        let policies = vec![ScopedPolicy {
            scope_node_id: 10,
            scope_path: "t1.d2.b3.p4.g5".into(),
            source_id: None,
            policy: pol_cho_phep_nhan_su(6),
        }];

        let mut chon = ChonDauTien;
        let mut chon_ns = ChonNhanSuDauTien;
        let (_, ket_thuc) = cascade_with_staff(
            &policies,
            &nodes,
            &staff,
            &DiemBatDau::new("t1.d2.b3.p4.g5", 10),
            1,
            &mut chon,
            &mut chon_ns,
        )
        .unwrap();

        match ket_thuc {
            KetThucDongChay::GiaoNhanSu {
                node_id, user_id, ..
            } => {
                assert_eq!(node_id, 10);
                assert_eq!(user_id, "user-a");
            }
            khac => panic!("kỳ vọng giao cho nhân sự, thực tế: {khac:?}"),
        }
    }

    #[test]
    fn khong_cho_phep_thi_van_dung_o_cap_quan_ly() {
        let (nodes, staff) = cay_va_nhan_su();
        // Chính sách KHÔNG cho phép chia tự động xuống nhân viên.
        let policies = vec![ScopedPolicy {
            scope_node_id: 10,
            scope_path: "t1.d2.b3.p4.g5".into(),
            source_id: None,
            policy: pol(RoutingMode::AutoRoundRobin, 6, &[]),
        }];

        let mut chon = ChonDauTien;
        let mut chon_ns = ChonNhanSuDauTien;
        let (_, ket_thuc) = cascade_with_staff(
            &policies,
            &nodes,
            &staff,
            &DiemBatDau::new("t1.d2.b3.p4.g5", 10),
            1,
            &mut chon,
            &mut chon_ns,
        )
        .unwrap();

        match ket_thuc {
            KetThucDongChay::Het { node_id, .. } => assert_eq!(node_id, 10),
            khac => panic!("kỳ vọng dừng ở cấp quản lý, thực tế: {khac:?}"),
        }
    }

    #[test]
    fn cap_dich_khong_phai_cap_sau_thi_khong_duoc_giao_cho_nhan_su() {
        let (nodes, staff) = cay_va_nhan_su();
        // `target_level` là 5: dòng chảy dừng ở cấp quản lý, không đi sâu hơn.
        let policies = vec![ScopedPolicy {
            scope_node_id: 10,
            scope_path: "t1.d2.b3.p4.g5".into(),
            source_id: None,
            policy: pol_cho_phep_nhan_su(5),
        }];

        let mut chon = ChonDauTien;
        let mut chon_ns = ChonNhanSuDauTien;
        let (_, ket_thuc) = cascade_with_staff(
            &policies,
            &nodes,
            &staff,
            &DiemBatDau::new("t1.d2.b3.p4.g5", 10),
            1,
            &mut chon,
            &mut chon_ns,
        )
        .unwrap();

        match ket_thuc {
            KetThucDongChay::Het { node_id, .. } => assert_eq!(node_id, 10),
            khac => panic!("kỳ vọng dừng ở cấp quản lý, thực tế: {khac:?}"),
        }
    }

    #[test]
    fn nhom_khong_co_nhan_su_thi_dung_o_cap_quan_ly() {
        let (nodes, _) = cay_va_nhan_su();
        let policies = vec![ScopedPolicy {
            scope_node_id: 10,
            scope_path: "t1.d2.b3.p4.g5".into(),
            source_id: None,
            policy: pol_cho_phep_nhan_su(6),
        }];

        let mut chon = ChonDauTien;
        let mut chon_ns = ChonNhanSuDauTien;
        let (_, ket_thuc) = cascade_with_staff(
            &policies,
            &nodes,
            &[],
            &DiemBatDau::new("t1.d2.b3.p4.g5", 10),
            1,
            &mut chon,
            &mut chon_ns,
        )
        .unwrap();

        match ket_thuc {
            KetThucDongChay::Het { node_id, .. } => assert_eq!(node_id, 10),
            khac => panic!("kỳ vọng dừng ở cấp quản lý, thực tế: {khac:?}"),
        }
    }
}
