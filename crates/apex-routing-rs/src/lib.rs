//! Động cơ phân bổ lead theo cây tổ chức.
//!
//! Ghép các quy tắc thuần trong `apex-domain-rs` với dữ liệu thật: nạp cây và
//! chính sách từ PostgreSQL, chọn đích bằng SWRR với trạng thái lưu trên Valkey.
//! Phát sự kiện Kafka và ghi chủ sở hữu lead nằm ngoài crate này.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod consumer;
pub mod phan_bo;
pub mod state;
pub mod store;

use apex_domain_rs::{
    Buoc, DomainError, KetThucDongChay, Level, OrgNode, RoutingMode, ScopedPolicy, SwrrState,
    WeightedTarget, routing,
};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

/// Lỗi của động cơ phân bổ. Thông báo tiếng Việt có dấu.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error(transparent)]
    Nghiep(#[from] DomainError),

    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi Valkey: {0}")]
    Valkey(#[from] redis::RedisError),

    #[error("lỗi mã hóa trạng thái SWRR: {0}")]
    MaHoa(#[from] serde_json::Error),

    #[error("cập nhật trạng thái SWRR tranh chấp quá {0} lần, từ chối để tránh chọn sai nút")]
    XungDotCas(usize),

    #[error("không tìm thấy lead {0}")]
    LeadKhongTonTai(String),

    #[error("lead {lead} đã đổi phiên bản so với {mong_doi}, từ chối ghi đè")]
    LeadDoiPhienBan { lead: String, mong_doi: i32 },

    #[error("lead {lead} đã đổi chủ sở hữu, từ chối ghi đè")]
    ChuSoHuuDaDoi { lead: String },

    #[error("không tìm thấy nút {0} trong cây tổ chức")]
    NutKhongTonTai(i64),
}

/// Người đang giữ lead và cần chuyển xuống cấp dưới.
#[derive(Debug, Clone, Copy)]
pub struct Actor<'a> {
    pub tree_id: i64,
    pub node_id: i64,
    pub path: &'a str,
    pub level: Level,
}

/// Kết quả một lần điều phối dòng chảy phân bổ nhiều tầng.
///
/// Dòng chảy bắt đầu từ nút của người tạo lead và đi xuống các cấp dưới.
/// Ở mỗi cấp, chính sách của chính nút đó quyết định: bật tự động thì đẩy
/// xuống tiếp, không bật thì giữ data ở hộp thư của cấp đó.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DongChay {
    /// Các bước đã đi, từ trên xuống.
    pub buoc: Vec<Buoc>,
    /// Kết thúc dòng chảy.
    pub ket_thuc: KetThucDongChay,
}

impl DongChay {
    /// Nút cuối cùng data chạm tới.
    pub fn nut_cuoi(&self) -> i64 {
        match self.ket_thuc {
            KetThucDongChay::DungLai { node_id, .. }
            | KetThucDongChay::Het { node_id, .. }
            | KetThucDongChay::GiaoNhanSu { node_id, .. } => node_id,
        }
    }

    /// Data có dừng ở hộp thư thủ công không.
    pub fn dung_o_hop_thu(&self) -> bool {
        matches!(self.ket_thuc, KetThucDongChay::DungLai { .. })
    }

    /// Nút giữ hộp thư nếu data dừng lại, `None` nếu không.
    pub fn nut_giu_hop_thu(&self) -> Option<i64> {
        match self.ket_thuc {
            KetThucDongChay::DungLai { node_id, .. } => Some(node_id),
            KetThucDongChay::Het { .. } | KetThucDongChay::GiaoNhanSu { .. } => None,
        }
    }

    /// Nhân sự nhận data nếu dòng chảy kết thúc ở tay một nhân viên.
    pub fn nhan_su_nhan_duoc(&self) -> Option<&str> {
        match &self.ket_thuc {
            KetThucDongChay::GiaoNhanSu { user_id, .. } => Some(user_id.as_str()),
            _ => None,
        }
    }

    /// Số bước tự động đã đi (không tính bước dừng).
    pub fn so_buoc_tu_dong(&self) -> usize {
        self.buoc
            .iter()
            .filter(|b| matches!(b, Buoc::DayXuong { .. }))
            .count()
    }
}

/// Chọn nút đích cho một lead qua toàn bộ quy trình: nạp dữ liệu, kiểm khóa,
/// rồi đi dòng chảy nhiều tầng từ nút hiện tại xuống các cấp dưới.
///
/// Hàm này thay thế hành vi một bước của hệ thống cũ. Trước đây lead được
/// chọn tới **một** nút rồi dừng; nay dòng chảy đi từng cấp: cấp nào bật
/// tự động chia thì lead tiếp tục được đẩy xuống, cấp nào không bật thì lead
/// dừng lại ở đó và được giữ trong hộp thư của cấp đó.
///
/// Trạng thái SWRR được lưu **riêng cho từng cấp**, nên mỗi cấp quay vòng
/// độc lập trong phạm vi nhánh của mình.
pub async fn route(
    pool: &PgPool,
    valkey: &mut MultiplexedConnection,
    actor: Actor<'_>,
    source_id: i64,
) -> Result<DongChay, Error> {
    let snap = store::load_tree(pool, actor.tree_id).await?;
    route_tren_snap(&snap, valkey, actor, source_id).await
}

/// Chạy dòng chảy trên ảnh chụp cây đã nạp. Tách riêng để kiểm thử được
/// mà không cần cơ sở dữ liệu.
///
/// Dòng chảy đi **từng cấp một**: mỗi bước chỉ xuống đúng một cấp, nên mọi
/// cấp trên đường đi đều được quyền quyết định — cấp nào bật tự động thì lead
/// tiếp tục đi xuống, cấp nào `MANUAL` thì lead dừng lại ở đó và được giữ trong
/// hộp thư của cấp đó (`yeucau.md` §3.2.A).
pub async fn route_tren_snap(
    snap: &store::TreeSnapshot,
    valkey: &mut MultiplexedConnection,
    actor: Actor<'_>,
    source_id: i64,
) -> Result<DongChay, Error> {
    routing::check_locked_by_ancestor(&snap.policies, actor.path, actor.level, source_id)?;

    let mut buoc: Vec<Buoc> = Vec::new();

    // Điểm vào của dòng chảy: nút cao nhất trên đường đi tới nút của người tạo
    // lead có chính sách riêng. Thường là gốc cây (L1).
    //
    // Điểm này quan trọng cho nghiệp vụ: lead do nhân viên sâu trong cây tạo vẫn
    // phải đi qua chính sách ở gốc, đúng dòng chảy `yeucau.md` §3.2.A.
    let Some(entry) = routing::entry_point(&snap.policies, actor.path, source_id) else {
        let cap = cap_cua_nut(&snap.nodes, actor.node_id)?;
        return Ok(DongChay {
            buoc,
            ket_thuc: KetThucDongChay::Het {
                node_id: actor.node_id,
                cap,
            },
        });
    };

    let mut path = entry.scope_path.clone();
    let mut node_id = snap
        .nodes
        .iter()
        .find(|n| n.path == path)
        .map(|n| n.id)
        .ok_or(Error::NutKhongTonTai(actor.node_id))?;

    // Trần của dòng chảy được tính **theo từng bước**, dựa trên đường dẫn
    // hiện tại của dòng chảy — không phải đường dẫn của người tạo lead.
    //
    // Lý do: dòng chảy đi xuống theo **nhánh được chọn**, mà nhánh đó chỉ
    // biết được lúc chạy. Nếu lấy trần từ đường dẫn người tạo lead thì có
    // thể lấy nhầm trần của một nhánh khác trong cây.
    //
    // Trần là cấp sâu nhất trong số các `target_level` trên đường đi hiện tại.
    // Nhờ vậy một chính sách ở gốc với `target_level` thấp không chặn được các
    // chính sách sâu hơn — mỗi cấp trên đường đi đều có quyền quyết định.
    let mut cap_tran = routing::cap_tran_cua_duong_dien(&snap.policies, &path, source_id)
        .unwrap_or(entry.policy.target_level);

    loop {
        if buoc.len() >= routing::MAX_BUOC {
            return Err(DomainError::DongChayQuaDai(routing::MAX_BUOC).into());
        }

        // Chính sách của nút hiện tại. Nếu nút không có chính sách riêng thì
        // kế thừa từ tổ tiên gần nhất, để cây chỉ cấu hình ở gốc vẫn chạy.
        let scoped = match routing::policy_for_cascade(&snap.policies, &path, source_id) {
            routing::ChinhSach::KhongCo => {
                // Không có chính sách nào: data không biết đi đâu, dừng lại.
                let cap = cap_cua_nut(&snap.nodes, node_id)?;
                return Ok(DongChay {
                    buoc,
                    ket_thuc: KetThucDongChay::Het { node_id, cap },
                });
            }
            routing::ChinhSach::Co(p) => p,
        };

        // Chế độ thủ công: giữ data ở hộp thư của nút CÓ chính sách này.
        // Đây là nút giữ hộp thư, không phải nút của người tạo lead.
        if scoped.policy.routing_mode == RoutingMode::Manual {
            let cap = cap_cua_nut(&snap.nodes, node_id)?;
            buoc.push(Buoc::DungLai { node_id, cap });
            return Ok(DongChay {
                buoc,
                ket_thuc: KetThucDongChay::DungLai { node_id, cap },
            });
        }

        let cap_hien_tai = cap_cua_nut(&snap.nodes, node_id)?;

        // Đã tới trần của dòng chảy: data nằm ở cấp đích, cấp đó tự chia tiếp
        // theo chính sách của mình.
        if cap_hien_tai >= cap_tran {
            buoc.push(Buoc::KetThuc {
                node_id,
                cap: cap_hien_tai,
            });
            return Ok(DongChay {
                buoc,
                ket_thuc: ket_thuc_cuoi(
                    snap,
                    valkey,
                    actor.tree_id,
                    node_id,
                    &path,
                    source_id,
                    KetThucDongChay::Het {
                        node_id,
                        cap: cap_hien_tai,
                    },
                )
                .await?,
            });
        }

        // Chế độ có trọng số: người dùng đã chỉ đích rõ ràng, nên đi thẳng tới
        // đích đó.
        //
        // `AUTO_WEIGHTED` khác `AUTO_ROUND_ROBIN`: danh sách đích được cấu
        // hình tường minh trong `distribution_policy_targets`, thường nằm ở
        // cấp sâu hơn cấp kế tiếp. Việc đi từng cấp một ở đây sẽ không có
        // đích ở cấp kế tiếp và dòng chảy dừng sai — nên đi thẳng tới đích
        // đã cấu hình.
        if scoped.policy.routing_mode == RoutingMode::AutoWeighted {
            let dich_da_cau_hinh = swrr_targets_cho_phep_rong(snap, scoped);
            if !dich_da_cau_hinh.is_empty() {
                let den_nut = state::pick_with_state(
                    valkey,
                    &key_swrr(actor.tree_id, node_id, source_id),
                    &dich_da_cau_hinh,
                    |st| Ok::<i64, Error>(st.next_target()),
                )
                .await?;
                let Some(node_dich) = snap.nodes.iter().find(|n| n.id == den_nut) else {
                    return Err(DomainError::KhongCoDichHopLe.into());
                };
                // Đích phải nằm trong cây con của nút hiện tại và phải đi xuống
                // (không được đi ngược lên tổ tiên).
                if node_dich.level <= cap_hien_tai
                    || !routing::is_ancestor_or_self(&path, &node_dich.path)
                {
                    return Err(DomainError::KhongCoDichHopLe.into());
                }
                buoc.push(Buoc::DayXuong {
                    tu_nut: node_id,
                    den_nut,
                    cap_nhan: node_dich.level,
                });
                path = node_dich.path.clone();
                node_id = den_nut;
                if let Some(tran_moi) =
                    routing::cap_tran_cua_duong_dien(&snap.policies, &path, source_id)
                {
                    if tran_moi > cap_tran {
                        cap_tran = tran_moi;
                    }
                }
                continue;
            }
        }

        // Chế độ tự động: chọn nút đích ở cấp KẾ TIẾP trong cây con.
        let cap_tiep = match Level::new(cap_hien_tai.value().saturating_add(1)) {
            Ok(c) => c,
            Err(_) => {
                // Đã ở cấp cao nhất: không đi được đâu nữa.
                buoc.push(Buoc::KetThuc {
                    node_id,
                    cap: cap_hien_tai,
                });
                return Ok(DongChay {
                    buoc,
                    ket_thuc: KetThucDongChay::Het {
                        node_id,
                        cap: cap_hien_tai,
                    },
                });
            }
        };

        let valid = routing::cascade_targets(&snap.nodes, &path, cap_tiep);
        if valid.is_empty() {
            buoc.push(Buoc::KetThuc {
                node_id,
                cap: cap_hien_tai,
            });
            return Ok(DongChay {
                buoc,
                ket_thuc: ket_thuc_cuoi(
                    snap,
                    valkey,
                    actor.tree_id,
                    node_id,
                    &path,
                    source_id,
                    KetThucDongChay::Het {
                        node_id,
                        cap: cap_hien_tai,
                    },
                )
                .await?,
            });
        }

        let targets = swrr_targets(snap, scoped, &valid)?;
        // Khoá trạng thái theo nút **hiện tại**, để mỗi cấp có con trỏ quay
        // vòng riêng. Nếu dùng nút phạm vi của chính sách (kế thừa xuống mọi
        // cấp con) thì các cấp sẽ chung con trỏ và phân bổ không còn đều.
        let key = key_swrr(actor.tree_id, node_id, source_id);
        let den_nut = state::pick_with_state(valkey, &key, &targets, |st| {
            Ok::<i64, Error>(st.next_target())
        })
        .await?;

        // Nút đích phải thuộc cây con của nút hiện tại và đúng cấp kế tiếp.
        let Some(node_dich) = snap.nodes.iter().find(|n| n.id == den_nut) else {
            return Err(DomainError::KhongCoDichHopLe.into());
        };
        if node_dich.level != cap_tiep || !routing::is_ancestor_or_self(&path, &node_dich.path) {
            return Err(DomainError::KhongCoDichHopLe.into());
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
        if let Some(tran_moi) = routing::cap_tran_cua_duong_dien(&snap.policies, &path, source_id) {
            // Trần chỉ được nới ra (đi sâu hơn), không được siết lại — nếu
            // không, một chính sách ở cấp sâu có `target_level` nhỏ sẽ chặn
            // dòng chảy trước khi tới được cấp đó.
            if tran_moi > cap_tran {
                cap_tran = tran_moi;
            }
        }
    }
}

/// Cấp của một nút theo ảnh chụp cây.
fn cap_cua_nut(nodes: &[OrgNode], node_id: i64) -> Result<Level, Error> {
    nodes
        .iter()
        .find(|n| n.id == node_id)
        .map(|n| n.level)
        .ok_or(Error::NutKhongTonTai(node_id))
}

/// Chốt kết thúc dòng chảy: nếu được phép thì giao data cho một nhân sự cấp 6.
///
/// Đây là bước cuối của dòng chảy. Kết thúc dạng `Het` nghĩa là data dừng ở
/// một nút của cây tổ chức — người nhận mặc định là **quản lý trực tiếp** của
/// nút đó. Nhưng nếu cấp trên cho phép chia tự động xuống nhân viên và nhóm
/// đó có nhân sự cấp 6, thì data phải nằm trong tay **nhân viên** — đó mới
/// là nơi data kết thúc thật sự (`yeucau.md` §3.2.A).
///
/// Hàm này không đổi kết quả khi không đủ điều kiện: trả về nguyên `het`.
async fn ket_thuc_cuoi(
    snap: &store::TreeSnapshot,
    valkey: &mut MultiplexedConnection,
    tree_id: i64,
    node_id: i64,
    path: &str,
    source_id: i64,
    het: KetThucDongChay,
) -> Result<KetThucDongChay, Error> {
    let KetThucDongChay::Het { cap, .. } = het else {
        return Ok(het);
    };

    match chon_nhan_su_nhan_duoc(snap, valkey, tree_id, node_id, path, source_id).await? {
        Some(user_id) => Ok(KetThucDongChay::GiaoNhanSu {
            node_id,
            cap,
            user_id,
        }),
        None => Ok(het),
    }
}

/// Dựng danh sách đích có trọng số cho SWRR, cho phép trả về rỗng.
///
/// Dùng cho chế độ `AUTO_WEIGHTED` ở bước kiểm tra trước: cần biết chính
/// sách có cấu hình đích hay không mà chưa muốn báo lỗi khi danh sách rỗng.
fn swrr_targets_cho_phep_rong(
    snap: &store::TreeSnapshot,
    scoped: &ScopedPolicy,
) -> Vec<WeightedTarget> {
    let configured = snap
        .weights
        .get(&(scoped.scope_node_id, scoped.source_id))
        .map(Vec::as_slice)
        .unwrap_or(&[]);
    configured
        .iter()
        .filter(|(_, weight)| *weight > 0)
        .map(|&(node_id, weight)| WeightedTarget { node_id, weight })
        .collect()
}

/// Dựng danh sách đích có trọng số cho SWRR.
///
/// `AUTO_WEIGHTED` lấy trọng số đã cấu hình. `valid` rỗng nghĩa là lấy **toàn
/// bộ** đích đã cấu hình (dùng khi chính sách chỉ định rõ đích, không cần lọc
/// theo cấp kế tiếp). `valid` khác rỗng thì lọc theo danh sách đích hợp lệ.
///
/// Các chế độ còn lại chia đều với trọng số 1.
fn swrr_targets(
    snap: &store::TreeSnapshot,
    scoped: &ScopedPolicy,
    valid: &[i64],
) -> Result<Vec<WeightedTarget>, Error> {
    let targets: Vec<WeightedTarget> = match scoped.policy.routing_mode {
        RoutingMode::AutoWeighted => {
            let configured = snap
                .weights
                .get(&(scoped.scope_node_id, scoped.source_id))
                .map(Vec::as_slice)
                .unwrap_or(&[]);
            configured
                .iter()
                .filter(|(node_id, weight)| {
                    *weight > 0 && (valid.is_empty() || valid.contains(node_id))
                })
                .map(|&(node_id, weight)| WeightedTarget { node_id, weight })
                .collect()
        }
        _ => valid
            .iter()
            .map(|&node_id| WeightedTarget { node_id, weight: 1 })
            .collect(),
    };
    if targets.is_empty() {
        return Err(DomainError::KhongCoDichHopLe.into());
    }
    Ok(targets)
}

/// Khóa Valkey của trạng thái SWRR, theo cây, **nút đang phân bổ**, và nguồn.
///
/// Mỗi cấp trong dòng chảy có một danh sách đích riêng, nên trạng thái quay
/// vòng của mỗi cấp phải độc lập. Vì vậy khoá theo **nút hiện tại** (nơi
/// đang chọn đích), không theo nút phạm vi của chính sách — một chính sách ở
/// gốc được kế thừa xuống mọi cấp con, nếu dùng nút phạm vi thì các cấp sẽ
/// dùng chung một con trỏ và mỗi lần đẩy xuống lại làm con trỏ nhảy thêm
/// một vòng, khiến phân bổ không còn đều.
///
/// Khóa dùng nguồn **hiệu lực** (nguồn thật của lead), không phải nguồn
/// gắn với chính sách, để hai chính sách cùng nút — một theo nguồn cụ thể và
/// một theo mọi nguồn — không đụng trạng thái của nhau.
fn swrr_state_key(tree_id: i64, node_id_hien_tai: i64, source_id: i64) -> String {
    format!("apex:dist:swrr:{tree_id}:{node_id_hien_tai}:{source_id}",)
}

/// Tên gọi ngắn cho khoá trạng thái SWRR, dùng tại chỗ.
fn key_swrr(tree_id: i64, node_id_hien_tai: i64, source_id: i64) -> String {
    swrr_state_key(tree_id, node_id_hien_tai, source_id)
}

/// Kết quả một quyết định phân bổ.
///
/// Kiểu này là **tóm tắt** của dòng chảy nhiều tầng, dùng bởi tầng trên và
/// các bài kiểm thử cũ. Luồng đầy đủ nằm ở [`DongChay`].
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Decision {
    /// Gán cho một nút đích. Nút này là nút nhận cuối cùng, người nhận là
    /// quản lý trực tiếp của nút đó.
    Assign { node_id: i64 },
    /// Giữ lại tại hộp thư của cấp đang xử lý (chế độ thủ công).
    ///
    /// `holder_node_id` là nút **có chính sách thủ công** — tức là nút giữ
    /// hộp thư — chứ không phải nút của người tạo lead.
    HoldForManual { holder_node_id: i64 },
}

impl From<&DongChay> for Decision {
    fn from(dong: &DongChay) -> Self {
        match dong.ket_thuc {
            KetThucDongChay::DungLai { node_id, .. } => Decision::HoldForManual {
                holder_node_id: node_id,
            },
            KetThucDongChay::Het { node_id, .. } => Decision::Assign { node_id },
            // Data đã tới tay nhân sự cụ thể: nút nhận là nút nhóm chứa họ.
            KetThucDongChay::GiaoNhanSu { node_id, .. } => Decision::Assign { node_id },
        }
    }
}

/// Chọn nhân sự cấp 6 nhận data trong nhóm, nếu chính sách cho phép.
///
/// Hàm này là **bước cuối** của dòng chảy. Nhân sự cấp 6 không phải nút cây
/// tổ chức, nên nếu không có bước này thì data dừng ở quản lý nhóm và nhân
/// viên cấp 6 không bao giờ nhìn thấy data của mình.
///
/// Trả `None` khi không được chia tự động xuống nhân viên — khi đó data giữ
/// ở cấp quản lý, đúng như hành vi cũ.
///
/// # Điều kiện
///
/// 1. Chính sách hiệu lực tại nút đích có `allow_subordinate_auto_mode = TRUE`.
/// 2. Chính sách đó có `target_level` là cấp 6 — cấp trên đã cho phép đi tới
///    tận nhân viên.
/// 3. Nhóm có ít nhất một nhân sự cấp 6 đang hoạt động.
async fn chon_nhan_su_nhan_duoc(
    snap: &store::TreeSnapshot,
    valkey: &mut MultiplexedConnection,
    tree_id: i64,
    node_id: i64,
    path: &str,
    source_id: i64,
) -> Result<Option<String>, Error> {
    // Chính sách hiệu lực tại nút đích.
    let scoped = match routing::policy_for_cascade(&snap.policies, path, source_id) {
        routing::ChinhSach::KhongCo => return Ok(None),
        routing::ChinhSach::Co(p) => p,
    };

    // Cấp trên phải cho phép chia tự động xuống nhân viên, và cấp đích phải
    // là cấp 6. Nếu `target_level` là cấp khác thì dòng chảy đã dừng ở đúng
    // cấp đích đó — không được đi sâu hơn.
    if !scoped.policy.allow_subordinate_auto_mode {
        return Ok(None);
    }
    if scoped.policy.target_level != Level::new(6)? {
        return Ok(None);
    }

    // Nhân sự hợp lệ trong nhóm.
    let targets = routing::valid_staff_targets(&snap.staff, node_id);
    if targets.is_empty() {
        return Ok(None);
    }

    // Chia đều theo SWRR. Khoá trạng thái theo **nút nhóm** để mỗi nhóm có
    // con trỏ quay vòng riêng — nếu dùng chung một khoá thì các nhóm sẽ
    // tranh nhau data và một nhóm có thể không bao giờ nhận được.
    //
    // SWRR làm việc với `i64`, còn nhân sự có mã UUID. Vì vậy ánh xạ mỗi
    // nhân sự sang một chỉ số vị trí (0, 1, 2...) rồi ánh xạ ngược khi chọn.
    let weighted: Vec<WeightedTarget> = targets
        .iter()
        .enumerate()
        .map(|(i, _)| WeightedTarget {
            node_id: i as i64,
            weight: 1,
        })
        .collect();

    let key = swrr_state_key_nhan_su(tree_id, node_id, source_id);
    let chi_so = state::pick_with_state(valkey, &key, &weighted, |st| {
        Ok::<i64, Error>(st.next_target())
    })
    .await?;

    let idx = usize::try_from(chi_so).map_err(|_| DomainError::KhongCoDichHopLe)?;
    Ok(targets.get(idx).cloned())
}

/// Khoá trạng thái SWRR cho bước chọn nhân sự.
///
/// Tách khoá riêng với khoá chọn nút để hai vòng quay không lẫn vào nhau.
fn swrr_state_key_nhan_su(tree_id: i64, node_id: i64, source_id: i64) -> String {
    format!("apex:dist:swrr:staff:{tree_id}:{node_id}:{source_id}",)
}

/// Đầu vào của một quyết định phân bổ.
pub struct Request<'a> {
    pub actor_path: &'a str,
    pub actor_level: Level,
    pub actor_node_id: i64,
    pub source_id: i64,
    pub policies: &'a [ScopedPolicy],
    pub nodes: &'a [OrgNode],
}

/// Danh sách đích hợp lệ cho chính sách áp dụng tại nút hiện tại, sắp theo `id`.
///
/// Dùng chính sách **gắn tại nút** (`policy_for_cascade`) thay vì chính sách
/// sâu nhất trên đường đi, để khớp với dòng chảy nhiều tầng.
pub fn plan_targets(req: &Request<'_>) -> Result<Vec<i64>, DomainError> {
    let scoped = match routing::policy_for_cascade(req.policies, req.actor_path, req.source_id) {
        routing::ChinhSach::KhongCo => return Err(DomainError::KhongCoDichHopLe),
        routing::ChinhSach::Co(p) => p,
    };
    let targets = routing::valid_targets(req.nodes, &scoped.scope_path, scoped.policy.target_level);
    if targets.is_empty() {
        return Err(DomainError::KhongCoDichHopLe);
    }
    Ok(targets)
}

/// Dựng con trỏ SWRR chia đều (trọng số 1) cho các đích.
pub fn uniform_state(targets: &[i64]) -> Result<SwrrState, DomainError> {
    SwrrState::new(
        targets
            .iter()
            .map(|&node_id| WeightedTarget { node_id, weight: 1 })
            .collect(),
    )
}

/// Dựng con trỏ SWRR theo trọng số. `pairs` là `(node_id, weight)`.
pub fn weighted_state(pairs: &[(i64, u32)]) -> Result<SwrrState, DomainError> {
    SwrrState::new(
        pairs
            .iter()
            .map(|&(node_id, weight)| WeightedTarget { node_id, weight })
            .collect(),
    )
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;
    use apex_domain_rs::{DistributionPolicy, RoutingMode};

    fn lv(v: u8) -> Level {
        Level::new(v).unwrap()
    }

    fn policy(mode: RoutingMode, target: u8, locked: &[u8]) -> DistributionPolicy {
        DistributionPolicy {
            routing_mode: mode,
            target_level: lv(target),
            locked_levels: locked.iter().map(|&v| lv(v)).collect(),
            allow_subordinate_auto_mode: false,
        }
    }

    fn node(id: i64, path: &str, level: u8) -> OrgNode {
        OrgNode {
            id,
            path: path.into(),
            level: lv(level),
            is_active: true,
            receive_blocked: false,
        }
    }

    /// Cây: t1 (CEO) -> d2 (GĐ Khối) -> b3 (Ban) -> nhóm 5 (Sale) 10, 11, 12.
    fn cay() -> Vec<OrgNode> {
        vec![
            node(3, "t1.d2.b3", 3),
            node(10, "t1.d2.b3.g5a", 5),
            node(11, "t1.d2.b3.g5b", 5),
            node(12, "t1.d2.b3.g5c", 5),
        ]
    }

    fn scoped(path: &str, id: i64, p: DistributionPolicy) -> ScopedPolicy {
        ScopedPolicy {
            scope_node_id: id,
            scope_path: path.into(),
            source_id: None,
            policy: p,
        }
    }

    /// Cây đầy đủ 5 cấp: t1 -> d2 -> b3 -> p4 -> g5.
    fn cay_da_cap() -> Vec<OrgNode> {
        vec![
            node(1, "t1", 1),
            node(2, "t1.d2", 2),
            node(3, "t1.d2.b3", 3),
            node(4, "t1.d2.b3.p4", 4),
            node(5, "t1.d2.b3.p4.g5", 5),
        ]
    }

    /// Chạy dòng chảy trên cây cho trước với bộ chọn giả lập (luôn chọn đầu tiên).
    fn chay(
        nodes: &[OrgNode],
        policies: &[ScopedPolicy],
        path: &str,
        node_id: i64,
    ) -> Result<(Vec<Buoc>, KetThucDongChay), DomainError> {
        let mut chon = apex_domain_rs::routing::ChonDauTien;
        apex_domain_rs::routing::cascade(policies, nodes, path, node_id, 1, &mut chon)
    }

    #[test]
    fn round_robin_xoay_deu_qua_moi_nut() {
        let nodes = cay();
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoRoundRobin, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        let ids = plan_targets(&req).unwrap();
        let mut st = uniform_state(&ids).unwrap();
        let mut dem = std::collections::HashMap::new();
        for _ in 0..30 {
            let node_id = st.next_target();
            *dem.entry(node_id).or_insert(0u32) += 1;
        }
        assert_eq!(dem.get(&10), Some(&10));
        assert_eq!(dem.get(&11), Some(&10));
        assert_eq!(dem.get(&12), Some(&10));
    }

    #[test]
    fn che_do_thu_cong_giu_lai_o_hop_cho() {
        let nodes = cay();
        let policies = vec![scoped("t1.d2.b3", 3, policy(RoutingMode::Manual, 5, &[]))];
        let (buoc, ket_thuc) = chay(&nodes, &policies, "t1.d2.b3", 3).unwrap();
        assert_eq!(
            ket_thuc,
            KetThucDongChay::DungLai {
                node_id: 3,
                cap: lv(3)
            }
        );
        assert_eq!(
            buoc,
            vec![Buoc::DungLai {
                node_id: 3,
                cap: lv(3)
            }]
        );
    }

    /// Chế độ thủ công ở một cấp giữ data ở đúng cấp đó, không phải nút người tạo.
    ///
    /// Đây là điểm khác biệt căn bản so với hệ thống cũ: trước đây data luôn
    /// dừng ở nút của người tạo lead.
    #[test]
    fn che_do_thu_cong_o_cap_giua_giu_data_dung_cap_do() {
        let nodes = cay_da_cap();
        // CEO đẩy xuống L2, GĐ Khối (L2) bật thủ công.
        let policies = vec![
            scoped("t1", 1, policy(RoutingMode::AutoRoundRobin, 2, &[])),
            scoped("t1.d2", 2, policy(RoutingMode::Manual, 3, &[])),
        ];
        // Lead do nhân viên L5 tạo, nhưng dòng chảy bắt đầu từ nút của người tạo.
        let (buoc, ket_thuc) = chay(&nodes, &policies, "t1.d2.b3.p4.g5", 5).unwrap();
        assert_eq!(
            ket_thuc,
            KetThucDongChay::DungLai {
                node_id: 2,
                cap: lv(2)
            }
        );
        // Data dừng ở L2, không phải ở nút của người tạo.
        assert!(matches!(
            buoc.last(),
            Some(Buoc::DungLai { node_id: 2, .. })
        ));
    }

    /// Cấp bật tự động thì data được đẩy xuống tiếp, dừng ở cấp không bật.
    #[test]
    fn duong_chay_xuong_duoc_nhieu_cap() {
        let nodes = cay_da_cap();
        let policies = vec![
            scoped("t1", 1, policy(RoutingMode::AutoRoundRobin, 2, &[])),
            scoped("t1.d2", 2, policy(RoutingMode::AutoRoundRobin, 3, &[])),
            scoped("t1.d2.b3", 3, policy(RoutingMode::Manual, 4, &[])),
        ];
        let (buoc, ket_thuc) = chay(&nodes, &policies, "t1", 1).unwrap();
        assert_eq!(
            ket_thuc,
            KetThucDongChay::DungLai {
                node_id: 3,
                cap: lv(3)
            }
        );
        // Hai bước đẩy xuống (t1 -> t1.d2 -> t1.d2.b3) rồi dừng.
        let buoc_day = buoc
            .iter()
            .filter(|b| matches!(b, Buoc::DayXuong { .. }))
            .count();
        assert_eq!(buoc_day, 2);
    }

    /// Dòng chảy đi hết cây thì giao cho quản lý trực tiếp của nút cuối.
    #[test]
    fn diem_cuoi_cay_keo_duoc_chu_so_huu() {
        let nodes = cay_da_cap();
        let policies = vec![
            scoped("t1", 1, policy(RoutingMode::AutoRoundRobin, 2, &[])),
            scoped("t1.d2", 2, policy(RoutingMode::AutoRoundRobin, 3, &[])),
            scoped("t1.d2.b3", 3, policy(RoutingMode::AutoRoundRobin, 4, &[])),
            scoped(
                "t1.d2.b3.p4",
                4,
                policy(RoutingMode::AutoRoundRobin, 5, &[]),
            ),
        ];
        let (buoc, ket_thuc) = chay(&nodes, &policies, "t1", 1).unwrap();
        // Nút cuối là nhóm L5, không còn nút con cấp 6 nên dòng chảy dừng.
        assert_eq!(
            ket_thuc,
            KetThucDongChay::Het {
                node_id: 5,
                cap: lv(5)
            }
        );
        assert!(matches!(
            buoc.last(),
            Some(Buoc::KetThuc { node_id: 5, .. })
        ));
    }

    /// Chính sách ở tổ tiên được kế thừa khi nút hiện tại không có chính sách riêng.
    ///
    /// Đồng thời kiểm tra điểm vào: dòng chảy bắt đầu từ nút CÓ chính sách
    /// (gốc cây, node 1) chứ không phải từ nút người tạo lead đứng.
    ///
    /// Dòng chảy đi **từng cấp một**, nên một chính sách duy nhất ở gốc vẫn dẫn
    /// lead qua L2 → L3 → L4 → L5, mỗi cấp một bước. Nhờ vậy mọi cấp trên
    /// đường đi đều có cơ hội giữ data lại (`MANUAL`) nếu có chính sách riêng.
    #[test]
    fn chinh_sach_to_tien_duoc_ke_thua() {
        let nodes = cay_da_cap();
        let policies = vec![scoped("t1", 1, policy(RoutingMode::AutoRoundRobin, 5, &[]))];
        // Người tạo lead đứng ở L3, nhưng dòng chảy bắt đầu ở gốc L1.
        let (buoc, ket_thuc) = chay(&nodes, &policies, "t1.d2.b3", 3).unwrap();
        assert_eq!(
            ket_thuc,
            KetThucDongChay::Het {
                node_id: 5,
                cap: lv(5)
            }
        );
        assert_eq!(
            buoc,
            vec![
                Buoc::DayXuong {
                    tu_nut: 1,
                    den_nut: 2,
                    cap_nhan: lv(2)
                },
                Buoc::DayXuong {
                    tu_nut: 2,
                    den_nut: 3,
                    cap_nhan: lv(3)
                },
                Buoc::DayXuong {
                    tu_nut: 3,
                    den_nut: 4,
                    cap_nhan: lv(4)
                },
                Buoc::DayXuong {
                    tu_nut: 4,
                    den_nut: 5,
                    cap_nhan: lv(5)
                },
                Buoc::KetThuc {
                    node_id: 5,
                    cap: lv(5)
                },
            ]
        );
    }

    #[test]
    fn khoa_cap_tren_chan_quyet_dinh() {
        let policies = vec![
            scoped("t1.d2", 2, policy(RoutingMode::AutoRoundRobin, 5, &[3])),
            scoped("t1.d2.b3", 3, policy(RoutingMode::AutoRoundRobin, 5, &[])),
        ];
        let err = routing::check_locked_by_ancestor(&policies, "t1.d2.b3", lv(3), 1);
        assert_eq!(err, Err(DomainError::ChinhSachBiKhoaBoiCapTren(3)));
    }

    #[test]
    fn khong_co_dich_hop_le_bao_loi() {
        let nodes = vec![node(10, "t9.x.g5", 5)];
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoRoundRobin, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        assert_eq!(plan_targets(&req), Err(DomainError::KhongCoDichHopLe));
    }

    #[test]
    fn trong_so_1_2_3_dung_ti_le() {
        let mut st = weighted_state(&[(10, 1), (11, 2), (12, 3)]).unwrap();
        let mut dem = std::collections::HashMap::new();
        for _ in 0..600 {
            let node_id = st.next_target();
            *dem.entry(node_id).or_insert(0u32) += 1;
        }
        assert_eq!(dem.get(&10), Some(&100));
        assert_eq!(dem.get(&11), Some(&200));
        assert_eq!(dem.get(&12), Some(&300));
    }
}
