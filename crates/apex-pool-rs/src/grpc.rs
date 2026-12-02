//! Dịch vụ gRPC của động cơ kho số.
//!
//! Hợp đồng nằm trong `proto/apex/pool/v1/pool.proto`. Mã sinh ra được đặt cạnh
//! crate dưới dạng module `pb`, tách riêng để phần nghiệp vụ không lẫn với mã sinh.

use std::sync::Arc;

use redis::aio::MultiplexedConnection;
use sqlx::PgPool;
use tonic::{Request, Response, Status};

use crate::claim::KhoaGiaiMa;
use crate::kho::{ConTroKho, TrangKhoSo};
use crate::{KetQuaNhan, NguoiGoi, claim, han_muc, kho, store, tra_kho};

/// Mã sinh từ `proto/apex/pool/v1/pool.proto`.
pub mod pb {
    #![allow(missing_docs)]
    tonic::include_proto!("apex.pool.v1");
}

use pb::pool_service_server::PoolService;
use pb::{
    ClaimPoolLeadRequest, ClaimPoolLeadResponse, GetPoolQuotaRequest, GetPoolQuotaResponse,
    ListPoolLeadsRequest, ListPoolLeadsResponse, ReturnPoolLeadRequest, ReturnPoolLeadResponse,
};

/// Số mục tối đa mỗi trang khi người gọi không chỉ định.
const SO_MUC_MAC_DINH: i64 = 20;
/// Số mục tối đa tuyệt đối mỗi trang, để chặn lời gọi quá lớn.
const SO_MUC_TOI_DA: i64 = 100;

/// Dịch vụ kho số, dùng chung cho mọi request gRPC.
pub struct DichVuKho {
    leads: PgPool,
    valkey: Arc<tokio::sync::Mutex<MultiplexedConnection>>,
    khoa: KhoaGiaiMa,
}

impl DichVuKho {
    /// Tạo dịch vụ kho số.
    pub fn new(leads: PgPool, valkey: MultiplexedConnection, khoa: KhoaGiaiMa) -> Self {
        Self {
            leads,
            valkey: Arc::new(tokio::sync::Mutex::new(valkey)),
            khoa,
        }
    }
}

/// Thông tin người gọi lấy từ metadata của request gRPC.
///
/// `x-apex-user-id`, `x-apex-tree-id`, `x-apex-org-node-id`, `x-apex-org-path` và
/// `x-apex-level` do tầng gateway (Go BFF) chèn vào sau khi đã xác thực JWT.
fn nguoi_goi<T>(req: &Request<T>) -> Result<NguoiGoi, Status> {
    let gia_tri = |ten: &str| -> Result<String, Status> {
        req.metadata()
            .get(ten)
            .and_then(|v| v.to_str().ok())
            .map(str::to_owned)
            .ok_or_else(|| Status::unauthenticated(format!("thiếu metadata {ten}")))
    };

    let user_id = gia_tri("x-apex-user-id")?;
    let tree_id = gia_tri("x-apex-tree-id")?
        .parse::<i64>()
        .map_err(|_| Status::invalid_argument("x-apex-tree-id phải là số nguyên"))?;
    let org_node_id = gia_tri("x-apex-org-node-id")?
        .parse::<i64>()
        .map_err(|_| Status::invalid_argument("x-apex-org-node-id phải là số nguyên"))?;
    let org_path = gia_tri("x-apex-org-path")?;
    let level = gia_tri("x-apex-level")?
        .parse::<i32>()
        .map_err(|_| Status::invalid_argument("x-apex-level phải là số nguyên"))?;

    Ok(NguoiGoi {
        user_id,
        tree_id,
        org_node_id,
        org_path,
        level,
    })
}

/// Đổi con trỏ phân trang của hợp đồng gRPC sang kiểu nội bộ.
fn con_tro_vao(req: &ListPoolLeadsRequest) -> Result<Option<ConTroKho>, Status> {
    let Some(c) = req.con_tro.as_ref() else {
        return Ok(None);
    };
    if c.entered_pool_at.is_empty() || c.id.is_empty() {
        return Err(Status::invalid_argument("con trỏ phân trang không đầy đủ"));
    }
    let thoi_diem = chrono::DateTime::parse_from_rfc3339(&c.entered_pool_at)
        .map_err(|_| Status::invalid_argument("entered_pool_at phải là thời điểm RFC3339"))?
        .with_timezone(&chrono::Utc);
    Ok(Some(ConTroKho {
        pool_priority_rank: i16::try_from(c.pool_priority_rank)
            .map_err(|_| Status::invalid_argument("pool_priority_rank vượt quá phạm vi"))?,
        entered_pool_at: thoi_diem,
        id: c.id.clone(),
    }))
}

/// Đổi con trỏ phân trang nội bộ sang kiểu của hợp đồng gRPC.
fn con_tro_ra(c: &ConTroKho) -> pb::ConTroKho {
    pb::ConTroKho {
        pool_priority_rank: i32::from(c.pool_priority_rank),
        entered_pool_at: c.entered_pool_at.to_rfc3339(),
        id: c.id.clone(),
    }
}

/// Đổi trang kho số nội bộ sang kiểu của hợp đồng gRPC.
fn trang_ra(trang: &TrangKhoSo) -> pb::TrangKhoSo {
    pb::TrangKhoSo {
        muc: trang
            .muc
            .iter()
            .map(|m| pb::TongQuanKhoSo {
                pool_item_id: m.pool_item_id.clone(),
                phone_masked: m.phone_masked.clone(),
                alias_name: m.alias_name.clone(),
                source_id: m.source_id.unwrap_or_default(),
                source_code: m.source_code.clone(),
                status: m.status.clone(),
                returned_count: m.returned_count,
                entered_pool_at: m
                    .entered_pool_at
                    .map(|t| t.to_rfc3339())
                    .unwrap_or_default(),
                tree_id: m.tree_id,
            })
            .collect(),
        con_tro_tiep: trang.con_tro_tiep.as_ref().map(con_tro_ra),
    }
}

#[tonic::async_trait]
impl PoolService for DichVuKho {
    async fn list_pool_leads(
        &self,
        req: Request<ListPoolLeadsRequest>,
    ) -> Result<Response<ListPoolLeadsResponse>, Status> {
        let nguoi = nguoi_goi(&req)?;
        let noi_dung = req.into_inner();

        let so_muc = if noi_dung.so_muc <= 0 {
            SO_MUC_MAC_DINH
        } else {
            i64::from(noi_dung.so_muc).min(SO_MUC_TOI_DA)
        };

        let con_tro = con_tro_vao(&noi_dung)?;

        // Phạm vi kho được tra từ bảng cấp quyền, không tin vào tham số của người gọi.
        let Some(pham_vi) = store::pham_vi_kho(&self.leads, &nguoi)
            .await
            .map_err(|e| Status::internal(format!("đọc phạm vi kho: {e}")))?
        else {
            return Err(Status::permission_denied(
                "chưa được cấp phạm vi truy cập kho số",
            ));
        };

        let trang = kho::liet_ke(&self.leads, &pham_vi, con_tro.as_ref(), so_muc)
            .await
            .map_err(|e| Status::internal(format!("liệt kê kho: {e}")))?;

        Ok(Response::new(ListPoolLeadsResponse {
            trang: Some(trang_ra(&trang)),
        }))
    }

    async fn claim_pool_lead(
        &self,
        req: Request<ClaimPoolLeadRequest>,
    ) -> Result<Response<ClaimPoolLeadResponse>, Status> {
        let nguoi = nguoi_goi(&req)?;
        let noi_dung = req.into_inner();
        if noi_dung.pool_item_id.trim().is_empty() {
            return Err(Status::invalid_argument("thiếu pool_item_id"));
        }

        // `MultiplexedConnection` không an toàn khi dùng chung cho nhiều tác vụ đồng
        // thời, nên phải khóa lại trong lúc chạy script Lua.
        let mut valkey = self.valkey.lock().await;

        let ket_qua = claim::nhan_lead(
            &self.leads,
            &mut valkey,
            &nguoi,
            &noi_dung.pool_item_id,
            &self.khoa,
        )
        .await
        .map_err(|e| Status::internal(format!("nhận lead: {e}")))?;

        let (
            lead_id,
            phone,
            alias_name,
            source_id,
            status,
            tree_id,
            owner_org_node_id,
            owner_org_path,
            entered_pool_at,
            returned_count,
        ) = match ket_qua {
            KetQuaNhan::ThanhCong { lead } => (
                lead.lead_id,
                lead.phone,
                lead.alias_name,
                lead.source_id,
                lead.status,
                lead.tree_id,
                lead.owner_org_node_id,
                lead.owner_org_path,
                lead.entered_pool_at,
                lead.returned_count,
            ),
            KetQuaNhan::VuotHanMuc { retry_after } => {
                return Err(Status::resource_exhausted(format!(
                    "đã vượt hạn mức nhận số, thử lại sau {retry_after} giây"
                )));
            }
            KetQuaNhan::TranhChap { retry_after } => {
                return Err(Status::aborted(format!(
                    "người khác đang giữ lead này, thử lại sau {retry_after} giây"
                )));
            }
            KetQuaNhan::TranChamSocDaDat => {
                return Err(Status::failed_precondition(
                    "đã đạt trần số lead đang chăm sóc, không thể nhận thêm",
                ));
            }
            KetQuaNhan::KhongConTrongKho => {
                return Err(Status::not_found("lead không còn nằm trong kho số"));
            }
            KetQuaNhan::NgoaiPhamVi => {
                // Trả về 403 chứ không phải 404: lead vẫn tồn tại, chỉ là người gọi
                // không có phạm vi bao phủ. Che luôn cả việc lead đó tồn tại.
                return Err(Status::permission_denied(
                    "lead nằm ngoài phạm vi kho số được cấp",
                ));
            }
            KetQuaNhan::KhongCoQuyen => {
                return Err(Status::permission_denied(
                    "chưa được cấp phạm vi truy cập kho số",
                ));
            }
        };

        Ok(Response::new(ClaimPoolLeadResponse {
            lead_id,
            phone,
            alias_name,
            source_id: source_id.unwrap_or_default(),
            status,
            tree_id,
            owner_user_id: nguoi.user_id,
            owner_org_node_id,
            owner_org_path,
            entered_pool_at: entered_pool_at.map(|t| t.to_rfc3339()).unwrap_or_default(),
            returned_count,
        }))
    }

    async fn return_pool_lead(
        &self,
        req: Request<ReturnPoolLeadRequest>,
    ) -> Result<Response<ReturnPoolLeadResponse>, Status> {
        let nguoi = nguoi_goi(&req)?;
        let noi_dung = req.into_inner();
        if noi_dung.lead_id.trim().is_empty() {
            return Err(Status::invalid_argument("thiếu lead_id"));
        }

        let uu_tien = if noi_dung.pool_priority_rank == 0 {
            None
        } else {
            Some(
                i16::try_from(noi_dung.pool_priority_rank)
                    .map_err(|_| Status::invalid_argument("pool_priority_rank vượt quá phạm vi"))?,
            )
        };

        let ket_qua = tra_kho::tra_lead_ve_kho(
            &self.leads,
            &nguoi,
            &noi_dung.lead_id,
            &noi_dung.pool_org_path,
            uu_tien,
        )
        .await;

        match ket_qua {
            Ok(_) => Ok(Response::new(ReturnPoolLeadResponse {
                thanh_cong: true,
                ly_do: String::new(),
            })),
            Err(crate::Error::LeadKhongThuocSoHu { lead }) => {
                Ok(Response::new(ReturnPoolLeadResponse {
                    thanh_cong: false,
                    ly_do: format!("lead {lead} không thuộc về người gọi"),
                }))
            }
            Err(crate::Error::KhongCoQuyenKho) => Ok(Response::new(ReturnPoolLeadResponse {
                thanh_cong: false,
                ly_do: "kho nhận lại nằm ngoài phạm vi của người gọi".to_owned(),
            })),
            Err(e) => Err(Status::internal(format!("trả lead về kho: {e}"))),
        }
    }

    /// Đọc trạng thái hạn mức nhận số của người gọi.
    ///
    /// Lời gọi này chỉ đọc, không tăng bộ đếm, nên màn hình kho số gọi được mỗi
    /// lần mở mà không ảnh hưởng lượt nhận của người dùng.
    async fn get_pool_quota(
        &self,
        req: Request<GetPoolQuotaRequest>,
    ) -> Result<Response<GetPoolQuotaResponse>, Status> {
        let nguoi = nguoi_goi(&req)?;

        let mut valkey = self.valkey.lock().await;
        let trang_thai = han_muc::trang_thai_han_muc(&self.leads, &mut valkey, &nguoi)
            .await
            .map_err(|e| Status::internal(format!("đọc hạn mức kho số: {e}")))?;

        Ok(Response::new(GetPoolQuotaResponse {
            used: trang_thai.used,
            limit: trang_thai.limit,
            cooldown_remaining_seconds: trang_thai.cooldown_remaining_seconds,
            max_active_leads_cap: trang_thai.max_active_leads_cap.unwrap_or(-1),
            active_leads: trang_thai.active_leads,
        }))
    }
}
