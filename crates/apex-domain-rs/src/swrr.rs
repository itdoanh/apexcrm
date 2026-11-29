//! Smooth Weighted Round-Robin (thuật toán Nginx).
//!
//! Mỗi bước: tăng `current[i] += weight[i]` cho mọi nút, chọn nút có `current`
//! lớn nhất (hòa thì lấy chỉ số nhỏ hơn), rồi trừ `total` khỏi nút được chọn.
//! Ví dụ trọng số 1:2:3 cho thứ tự 3,2,1,3,2,3 (xem `docs/03`, mục 3.2).

use std::collections::HashSet;

use crate::error::DomainError;

/// Trọng số tối đa cho một nút đích.
pub const MAX_WEIGHT: u32 = 1000;

/// Một nút đích và trọng số của nó.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct WeightedTarget {
    pub node_id: i64,
    pub weight: u32,
}

/// Trạng thái SWRR. Có thể khôi phục từ trạng thái đã lưu (`with_state`).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SwrrState {
    targets: Vec<WeightedTarget>,
    current: Vec<i64>,
    total: i64,
}

impl SwrrState {
    /// Tạo trạng thái mới với mọi `current` bằng 0.
    pub fn new(targets: Vec<WeightedTarget>) -> Result<Self, DomainError> {
        let n = targets.len();
        Self::with_state(targets, vec![0; n])
    }

    /// Khôi phục trạng thái đã lưu. Số phần tử `current` phải bằng số nút đích.
    pub fn with_state(
        targets: Vec<WeightedTarget>,
        current: Vec<i64>,
    ) -> Result<Self, DomainError> {
        if targets.is_empty() {
            return Err(DomainError::KhongCoDichHopLe);
        }
        let mut seen = HashSet::with_capacity(targets.len());
        let mut total: i64 = 0;
        for t in &targets {
            if t.weight == 0 || t.weight > MAX_WEIGHT {
                return Err(DomainError::TrongSoKhongHopLe(t.weight, MAX_WEIGHT));
            }
            if !seen.insert(t.node_id) {
                return Err(DomainError::DichTrung(t.node_id));
            }
            total += i64::from(t.weight);
        }
        if current.len() != targets.len() {
            return Err(DomainError::KhongCoDichHopLe);
        }
        Ok(Self {
            targets,
            current,
            total,
        })
    }

    /// Chọn nút đích kế tiếp và cập nhật trạng thái.
    pub fn next_target(&mut self) -> i64 {
        for (cur, t) in self.current.iter_mut().zip(&self.targets) {
            *cur += i64::from(t.weight);
        }
        // Chọn chỉ số có giá trị lớn nhất. Hòa thì giữ chỉ số nhỏ hơn.
        let mut best = 0usize;
        for (i, cur) in self.current.iter().enumerate() {
            if *cur > self.current[best] {
                best = i;
            }
        }
        self.current[best] -= self.total;
        self.targets[best].node_id
    }

    /// Trạng thái hiện tại, dùng để lưu xuống Valkey hoặc DB.
    pub fn current(&self) -> &[i64] {
        &self.current
    }
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;

    fn t(node_id: i64, weight: u32) -> WeightedTarget {
        WeightedTarget { node_id, weight }
    }

    #[test]
    fn thu_tu_1_2_3_khop_dac_ta() {
        // docs/03 mục 3.2: thứ tự 3,2,1,3,2,3 với trọng số 1:2:3 (node 1,2,3).
        let mut s = SwrrState::new(vec![t(1, 1), t(2, 2), t(3, 3)]).unwrap();
        let seq: Vec<i64> = (0..6).map(|_| s.next_target()).collect();
        assert_eq!(seq, vec![3, 2, 1, 3, 2, 3]);
        assert_eq!(s.current(), &[0, 0, 0]);
    }

    #[test]
    fn ti_le_dung_sau_nhieu_vong() {
        let mut s = SwrrState::new(vec![t(1, 1), t(2, 2), t(3, 3)]).unwrap();
        let mut dem = [0u64; 3];
        for _ in 0..6_000 {
            let id = s.next_target();
            dem[(id - 1) as usize] += 1;
        }
        assert_eq!(dem, [1_000, 2_000, 3_000]);
    }

    #[test]
    fn khong_don_nut_lien_tiep() {
        // Trọng số 5:1 (tổng 6). Tính tay: [5,1]->1, [-1,1]; [4,2]->1, [-2,2];
        // [3,3] hòa, lấy chỉ số nhỏ -> 1, [-3,3]; [2,4]->2, [2,-2]; [7,-1]->1; [6,0]->1.
        // Node 2 xuất hiện đúng một lần, không dồn liên tiếp.
        let mut s = SwrrState::new(vec![t(1, 5), t(2, 1)]).unwrap();
        let seq: Vec<i64> = (0..6).map(|_| s.next_target()).collect();
        assert_eq!(seq, vec![1, 1, 1, 2, 1, 1]);
        assert_eq!(s.current(), &[0, 0]);
    }

    #[test]
    fn khoi_phuc_trang_thai_tiep_tuc_dung_thu_tu() {
        let targets = vec![t(1, 1), t(2, 2), t(3, 3)];
        let mut goc = SwrrState::new(targets.clone()).unwrap();
        let dau: Vec<i64> = (0..3).map(|_| goc.next_target()).collect();
        let luu = goc.current().to_vec();
        let mut khoi_phuc = SwrrState::with_state(targets, luu).unwrap();
        let tiep_goc: Vec<i64> = (0..3).map(|_| goc.next_target()).collect();
        let tiep_khoi_phuc: Vec<i64> = (0..3).map(|_| khoi_phuc.next_target()).collect();
        assert_eq!(dau, vec![3, 2, 1]);
        assert_eq!(tiep_goc, tiep_khoi_phuc);
    }

    #[test]
    fn tu_choi_danh_sach_rong() {
        assert_eq!(SwrrState::new(vec![]), Err(DomainError::KhongCoDichHopLe));
    }

    #[test]
    fn tu_choi_trong_so_khong_hop_le() {
        assert_eq!(
            SwrrState::new(vec![t(1, 0)]),
            Err(DomainError::TrongSoKhongHopLe(0, MAX_WEIGHT))
        );
        assert_eq!(
            SwrrState::new(vec![t(1, MAX_WEIGHT + 1)]),
            Err(DomainError::TrongSoKhongHopLe(MAX_WEIGHT + 1, MAX_WEIGHT))
        );
    }

    #[test]
    fn tu_choi_dich_trung() {
        assert_eq!(
            SwrrState::new(vec![t(7, 1), t(7, 2)]),
            Err(DomainError::DichTrung(7))
        );
    }
}
