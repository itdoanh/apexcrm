//! Script Lua cho lần nhận số nguyên tử (`yeucau.md` §3.3.C, `docs/04` §3.3).
//!
//! Toàn bộ việc kiểm tra hạn mức diễn ra trong **một** lệnh Lua, nên nhiều người bấm
//! nhận cùng lúc không thể vượt hạn mức. Bộ đếm `burst` được tăng ngay trong script,
//! không tăng ở tầng Rust: nếu tăng ở tầng Rust thì hai lệnh riêng biệt sẽ để lọt qua
//! điều kiện hạn mức.
//!
//! Tham số hạn mức truyền vào qua `ARGV`, đọc từ bảng cấu hình của Admin. Script không
//! chứa sẵn giá trị 10 hay 3600.

use redis::Script;

/// Kết quả trả về của script kiểm tra nhận số.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum KetQuaLua {
    /// Được phép tiếp tục. Chứa số lượt đã nhận trong lần tích lũy hiện tại.
    ChoPhep { burst: i64 },
    /// Đang trong thời gian khóa. Chứa số giây còn lại.
    HanMuc { retry_after: i64 },
    /// Người khác đang giữ lead này.
    TranhChap { retry_after: i64 },
}

/// Script kiểm tra trước khi nhận số.
///
/// `KEYS[1]`: khóa khóa mát `pool:cooldown:{user_id}`.
/// `KEYS[2]`: khóa bộ đếm `pool:burst:{user_id}`.
/// `KEYS[3]`: khóa khóa phân tán `pool:lock:{lead_id}`.
///
/// `ARGV[1]`: số lead tối đa trong một lần tích lũy.
/// `ARGV[2]`: thời gian khóa sau khi chạm hạn mức, tính bằng giây.
/// `ARGV[3]`: thời gian sống của khóa phân tán, tính bằng giây.
///
/// Trả về một mảng gồm mã kết quả và số giây cần chờ:
/// mã `0` là được phép, mã `1` là vượt hạn mức, mã `2` là tranh chấp.
const SCRIPT_KIEM_TRA: &str = r#"
local cooldown_key = KEYS[1]
local burst_key    = KEYS[2]
local lock_key     = KEYS[3]

local max_burst    = tonumber(ARGV[1])
local cooldown_sec = tonumber(ARGV[2])
local lock_sec     = tonumber(ARGV[3])

if redis.call('EXISTS', cooldown_key) == 1 then
  return {1, redis.call('TTL', cooldown_key)}
end

-- `redis.call('SET', ...)` trả về bảng `{ok='OK'}` khi thành công và `false` khi
-- khóa đã tồn tại. Vì vậy phải kiểm tra theo kiểu "falsy", không so sánh với số 1.
if not redis.call('SET', lock_key, '1', 'NX', 'EX', lock_sec) then
  return {2, 1}
end

local burst = redis.call('INCR', burst_key)
if burst == 1 then
  redis.call('EXPIRE', burst_key, cooldown_sec * 2)
end

if burst > max_burst then
  redis.call('SET', cooldown_key, '1', 'EX', cooldown_sec)
  redis.call('DEL', burst_key)
  redis.call('DEL', lock_key)
  return {1, cooldown_sec}
end

return {0, burst}
"#;

/// Script hoàn tiền lượt nhận khi việc ghi vào cơ sở dữ liệu thất bại.
///
/// Khi lệnh `UPDATE` không được dòng nào, lead đã bị người khác nhận trước. Lượt đếm
/// đã tiêu trong bộ đếm `burst` phải được trả lại, nếu không người dùng mất lượt nhận
/// vì lý do không do mình. Khóa phân tán cũng được xóa để lượt nhận tiếp theo không bị chặn.
///
/// `KEYS[1]`: khóa bộ đếm `pool:burst:{user_id}`.
/// `KEYS[2]`: khóa khóa phân tán `pool:lock:{lead_id}`.
const SCRIPT_HOAN_TIEN: &str = r#"
local burst_key = KEYS[1]
local lock_key  = KEYS[2]

local current = tonumber(redis.call('GET', burst_key) or '0')
if current > 0 then
  redis.call('DECR', burst_key)
end
redis.call('DEL', lock_key)
return 1
"#;

/// Script đọc số lượt đã nhận hiện tại mà không làm thay đổi bộ đếm.
const SCRIPT_DOC_BURST: &str = r#"
return tonumber(redis.call('GET', KEYS[1]) or '0')
"#;

/// Khóa khóa mát của một người dùng.
pub fn khoa_cooldown(user_id: &str) -> String {
    format!("pool:cooldown:{user_id}")
}

/// Khóa bộ đếm lượt nhận của một người dùng.
pub fn khoa_burst(user_id: &str) -> String {
    format!("pool:burst:{user_id}")
}

/// Khóa khóa phân tán của một lead.
pub fn khoa_khoa_phan_tan(lead_id: &str) -> String {
    format!("pool:lock:{lead_id}")
}

/// Script kiểm tra nhận số, sẵn sàng chạy.
pub fn script_kiem_tra() -> Script {
    Script::new(SCRIPT_KIEM_TRA)
}

/// Script hoàn tiền lượt nhận, sẵn sàng chạy.
pub fn script_hoan_tien() -> Script {
    Script::new(SCRIPT_HOAN_TIEN)
}

/// Script đọc bộ đếm lượt nhận, sẵn sàng chạy.
pub fn script_doc_burst() -> Script {
    Script::new(SCRIPT_DOC_BURST)
}

/// Đổi mã kết quả của script thành trạng thái nghiệp vụ.
pub fn phan_tich_ket_qua(ma: i64, so_giay: i64) -> KetQuaLua {
    match ma {
        0 => KetQuaLua::ChoPhep { burst: so_giay },
        1 => KetQuaLua::HanMuc {
            retry_after: so_giay.max(0),
        },
        2 => KetQuaLua::TranhChap {
            retry_after: so_giay.max(0),
        },
        _ => KetQuaLua::HanMuc { retry_after: 0 },
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn khoa_co_the_biet_rieng_cho_moi_nguoi_dung() {
        assert_eq!(khoa_cooldown("a"), "pool:cooldown:a");
        assert_eq!(khoa_burst("a"), "pool:burst:a");
        assert_eq!(khoa_khoa_phan_tan("lead-1"), "pool:lock:lead-1");
    }

    #[test]
    fn phan_tich_ma_ket_qua_dung_nghiep_vu() {
        assert_eq!(phan_tich_ket_qua(0, 3), KetQuaLua::ChoPhep { burst: 3 });
        assert_eq!(
            phan_tich_ket_qua(1, 120),
            KetQuaLua::HanMuc { retry_after: 120 }
        );
        assert_eq!(
            phan_tich_ket_qua(2, 1),
            KetQuaLua::TranhChap { retry_after: 1 }
        );
    }

    #[test]
    fn so_giay_cho_luon_khong_am() {
        assert_eq!(
            phan_tich_ket_qua(1, -5),
            KetQuaLua::HanMuc { retry_after: 0 }
        );
    }

    #[test]
    fn script_khong_chua_phan_luong_mac_dinh() {
        // Tham số hạn mức phải do Admin cấu hình, không hard-code trong script.
        assert!(!SCRIPT_KIEM_TRA.contains("3600"));
        assert!(!SCRIPT_KIEM_TRA.contains("'10'"));
    }
}
