//! Trạng thái con trỏ SWRR lưu trên Valkey (`docs/03`, mục 3.2).
//!
//! Trạng thái là một chuỗi JSON. Mỗi lần cập nhật dùng so sánh-và-ghi (CAS) bằng
//! script Lua: chỉ ghi khi giá trị hiện tại vẫn đúng bằng giá trị đã đọc. Hai tiến
//! trình đồng thời không ghi đè nhau, và mỗi lượt chọn đều được tính đúng một lần.
//! Thuật toán SWRR vẫn nằm trong `apex-domain-rs`, không sao chép vào script.

use apex_domain_rs::{SwrrState, WeightedTarget};
use redis::aio::MultiplexedConnection;
use serde::{Deserialize, Serialize};

use crate::Error;

/// Số lần thử tối đa khi CAS thất bại do tranh chấp đồng thời.
const MAX_CAS_ATTEMPTS: usize = 10_000;

/// Đặt `ARGV[2]` vào khóa nếu giá trị hiện tại bằng `ARGV[1]`. Trả 1 nếu ghi được, 0 nếu không.
/// Khóa chưa tồn tại được coi như chuỗi rỗng.
const CAS_SCRIPT: &str = r#"
local hien_tai = redis.call('GET', KEYS[1])
if hien_tai == false then
  hien_tai = ''
end
if hien_tai == ARGV[1] then
  redis.call('SET', KEYS[1], ARGV[2])
  return 1
end
return 0
"#;

/// Dạng lưu trên Valkey. Kèm danh sách nút và trọng số để phát hiện cây đã đổi.
#[derive(Serialize, Deserialize)]
struct StoredState {
    nodes: Vec<i64>,
    weights: Vec<u32>,
    current: Vec<i64>,
}

/// Chạy `decide_with` trên trạng thái SWRR của khóa, rồi ghi trạng thái mới nguyên tử.
///
/// Nếu trạng thái đã lưu khớp đúng danh sách nút và trọng số hiện tại thì khôi phục từ đó.
/// Nếu cây hoặc trọng số đã đổi, trạng thái bắt đầu lại từ 0. Nếu `decide_with` trả lỗi,
/// không có gì được ghi.
pub async fn pick_with_state<T, F>(
    conn: &mut MultiplexedConnection,
    key: &str,
    targets: &[WeightedTarget],
    mut decide_with: F,
) -> Result<T, Error>
where
    F: FnMut(&mut SwrrState) -> Result<T, Error>,
{
    let node_ids: Vec<i64> = targets.iter().map(|t| t.node_id).collect();
    let weights: Vec<u32> = targets.iter().map(|t| t.weight).collect();
    let script = redis::Script::new(CAS_SCRIPT);

    for _ in 0..MAX_CAS_ATTEMPTS {
        let raw: Option<String> = redis::cmd("GET").arg(key).query_async(conn).await?;
        let mut state = restore(targets, &node_ids, &weights, raw.as_deref())?;
        let value = decide_with(&mut state)?;

        let next = StoredState {
            nodes: node_ids.clone(),
            weights: weights.clone(),
            current: state.current().to_vec(),
        };
        let next_raw = serde_json::to_string(&next)?;
        let expected = raw.unwrap_or_default();
        let applied: i64 = script
            .key(key)
            .arg(expected)
            .arg(next_raw)
            .invoke_async(conn)
            .await?;
        if applied == 1 {
            return Ok(value);
        }
    }
    Err(Error::XungDotCas(MAX_CAS_ATTEMPTS))
}

/// Khôi phục trạng thái SWRR từ chuỗi đã lưu, hoặc dựng trạng thái mới nếu không khớp.
fn restore(
    targets: &[WeightedTarget],
    node_ids: &[i64],
    weights: &[u32],
    raw: Option<&str>,
) -> Result<SwrrState, Error> {
    if let Some(raw) = raw {
        let stored: StoredState = serde_json::from_str(raw)?;
        if stored.nodes == node_ids && stored.weights == weights {
            return SwrrState::with_state(targets.to_vec(), stored.current).map_err(Error::from);
        }
    }
    SwrrState::new(targets.to_vec()).map_err(Error::from)
}
