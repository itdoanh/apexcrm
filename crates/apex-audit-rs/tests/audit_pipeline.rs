//! Kiểm thử tích hợp đường ống kiểm toán: Kafka → consumer Rust → ClickHouse.
//!
//! Chạy cần các biến môi trường:
//! - `AUDIT_TEST_KAFKA_BROKERS`: broker Kafka thật, cách nhau bằng dấu phẩy.
//! - `AUDIT_TEST_CLICKHOUSE_URL`: địa chỉ ClickHouse, ví dụ `http://127.0.0.1:58123`.
//! - `AUDIT_TEST_CLICKHOUSE_USER`: tài khoản quản trị, dùng để đọc lại và kiểm
//!   chứng kết quả.
//! - `AUDIT_TEST_CLICKHOUSE_PASSWORD`: mật khẩu của tài khoản quản trị.
//! - `AUDIT_TEST_CLICKHOUSE_WRITER_USER`: tài khoản chỉ có quyền `INSERT` và
//!   `SELECT`, đúng tài khoản mà consumer Rust dùng khi chạy thật.
//! - `AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD`: mật khẩu của tài khoản ghi.
//!
//! Test dùng topic và nhóm consumer riêng cho mỗi lần chạy để không lẫn với
//! dữ liệu khác, và đồng thời kiểm chứng ba tính chất bắt buộc của kiến trúc
//! nhật ký bất biến:
//!
//! 1. Sự kiện đi qua Kafka và được ghi vào ClickHouse.
//! 2. Tầng 2 giữ nguyên `before_state`, `after_state` và `changed_fields`.
//! 3. Tài khoản ghi không có quyền sửa dữ liệu đã ghi.

use std::collections::HashMap;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use apex_audit_rs::batch::{BatchWriter, ClickHouseWriter, DongAuditLog};
use apex_audit_rs::consumer::{CauHinh, chay};
use apex_audit_rs::event::SuKienKiemToan;
use clickhouse::{Client, Row};
use samsa::prelude::{BrokerAddress, ProduceMessage, ProducerBuilder, TcpConnection, bytes::Bytes};

static DEM: AtomicU64 = AtomicU64::new(0);

/// Danh sách broker Kafka cho kiểm thử.
fn brokers() -> Vec<String> {
    let raw =
        std::env::var("AUDIT_TEST_KAFKA_BROKERS").expect("thiếu biến AUDIT_TEST_KAFKA_BROKERS");
    raw.split(',')
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty())
        .collect()
}

/// Địa chỉ broker cho client `samsa`.
fn dia_chi() -> Vec<BrokerAddress> {
    brokers()
        .iter()
        .map(|b| {
            let (host, port) = b.rsplit_once(':').expect("broker dạng host:port");
            BrokerAddress {
                host: host.to_owned(),
                port: port.parse().expect("cổng broker là số"),
            }
        })
        .collect()
}

/// Tạo client ClickHouse dùng tài khoản quản trị để đọc lại và kiểm chứng kết quả.
fn client_doc() -> Client {
    let url =
        std::env::var("AUDIT_TEST_CLICKHOUSE_URL").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_URL");
    let user =
        std::env::var("AUDIT_TEST_CLICKHOUSE_USER").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_USER");
    let password = std::env::var("AUDIT_TEST_CLICKHOUSE_PASSWORD")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_PASSWORD");
    Client::default()
        .with_url(url)
        .with_database("audit")
        .with_user(user)
        .with_password(password)
}

/// Tạo client ClickHouse dùng tài khoản chỉ có quyền ghi (`INSERT` + `SELECT`).
///
/// Đây là tài khoản consumer Rust dùng khi chạy thật, theo `docs/06` phân hệ 8.
fn client_ghi() -> Client {
    let url =
        std::env::var("AUDIT_TEST_CLICKHOUSE_URL").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_URL");
    let user = std::env::var("AUDIT_TEST_CLICKHOUSE_WRITER_USER")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_WRITER_USER");
    let password = std::env::var("AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD");
    Client::default()
        .with_url(url)
        .with_database("audit")
        .with_user(user)
        .with_password(password)
}

/// Mã sự kiện duy nhất cho mỗi lần chạy, theo định dạng UUID hợp lệ.
///
/// Cột `event_id` của ClickHouse có kiểu `UUID`, nên mã phải đúng 8-4-4-4-12
/// ký tự thập lục phân.
fn event_id() -> String {
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let phan_1 = (nano as u64) & 0xFFFF_FFFF;
    let phan_2 = (nano as u64 >> 32) & 0xFFFF;
    format!("{phan_1:08x}-{phan_2:04x}-7000-8000-{stt:012x}")
}

/// Tạo topic kiểm thử rồi chờ topic có leader.
async fn tao_topic(topic: &str, so_phan_vung: i32) {
    let conn = TcpConnection::new_(dia_chi())
        .await
        .expect("kết nối broker Kafka");
    let mut yeu_cau = HashMap::new();
    yeu_cau.insert(topic, so_phan_vung);
    let ket_qua = samsa::prelude::create_topics(conn, 1, "apex-test", yeu_cau).await;
    match ket_qua {
        Ok(_) => {}
        Err(samsa::prelude::Error::KafkaError(samsa::prelude::KafkaCode::TopicAlreadyExists)) => {}
        Err(err) => panic!("tạo topic {topic} lỗi: {err:?}"),
    }
    for _ in 0..60 {
        let metadata = samsa::prelude::ClusterMetadata::<TcpConnection>::new(
            dia_chi(),
            1,
            "apex-test".to_owned(),
            vec![topic.to_owned()],
        )
        .await;
        if let Ok(metadata) = metadata {
            if metadata
                .get_topic_partition_by_id(topic, 0)
                .is_some_and(|p| p.leader_id >= 0)
            {
                return;
            }
        }
        tokio::time::sleep(Duration::from_millis(500)).await;
    }
    panic!("topic {topic} chưa có leader sau 30 giây");
}

/// Xoá topic kiểm thử sau khi test xong.
async fn xoa_topic(topic: &str) {
    let conn = match TcpConnection::new_(dia_chi()).await {
        Ok(conn) => conn,
        Err(err) => {
            eprintln!("không xoá được topic {topic}: {err:?}");
            return;
        }
    };
    if let Err(err) = samsa::prelude::delete_topics(conn, 1, "apex-test", vec![topic]).await {
        eprintln!("không xoá được topic {topic}: {err:?}");
    }
}

/// Gửi một sự kiện lên Kafka và chờ broker xác nhận.
async fn gui_su_kien(topic: &str, partition: i32, key: &str, value: Vec<u8>) {
    let mut builder = ProducerBuilder::<TcpConnection>::new(dia_chi(), vec![topic.to_owned()])
        .await
        .expect("khởi tạo producer Kafka");
    builder.required_acks(1);
    let mut producer = builder.build().await;
    producer
        .produce(ProduceMessage {
            topic: topic.to_owned(),
            partition_id: partition,
            key: Some(Bytes::from(key.to_owned())),
            value: Some(Bytes::from(value)),
            headers: Vec::new(),
        })
        .await;
    let _ = tokio::time::timeout(Duration::from_secs(20), producer.receiver.recv())
        .await
        .expect("broker không phản hồi khi gửi sự kiện");
}

/// Một dòng đọc lại từ ClickHouse để kiểm chứng.
#[derive(Debug, Clone, Row, serde::Deserialize)]
#[allow(dead_code)]
struct DongDoc {
    #[serde(with = "clickhouse::serde::uuid")]
    event_id: uuid::Uuid,
    event_type: String,
    actor_type: String,
    actor_email: String,
    action: String,
    resource_type: String,
    resource_id: String,
    http_method: String,
    http_path: String,
    http_status: u16,
    ip_address: String,
    device_id: String,
    before_json: String,
    after_json: String,
    changed_fields: Vec<String>,
    risk_flag: u8,
    latency_ms: u32,
}

/// Đếm số dòng có `event_id` cụ thể trong ClickHouse.
async fn dem_dong(client: &Client, event_id: &str) -> u64 {
    client
        .query("SELECT count() FROM audit_logs WHERE event_id = ?")
        .bind(event_id)
        .fetch_one::<u64>()
        .await
        .expect("đếm dòng nhật ký")
}

/// Đọc dòng nhật ký theo `event_id`.
async fn doc_dong(client: &Client, event_id: &str) -> Option<DongDoc> {
    client
        .query(
            "SELECT event_id, event_type, actor_type, actor_email, action, resource_type,
                    resource_id, http_method, http_path, http_status, ip_address, device_id,
                    before_json, after_json, changed_fields, risk_flag, latency_ms
             FROM audit_logs WHERE event_id = ?",
        )
        .bind(event_id)
        .fetch_optional::<DongDoc>()
        .await
        .expect("đọc dòng nhật ký")
}

/// Chờ tới khi sự kiện xuất hiện trong ClickHouse, hoặc hết thời gian chờ.
async fn cho_den_khi_co_dong(client: &Client, event_id: &str) -> bool {
    for _ in 0..120 {
        if dem_dong(client, event_id).await > 0 {
            return true;
        }
        tokio::time::sleep(Duration::from_millis(250)).await;
    }
    false
}

/// Kịch bản chính: sự kiện kiểm toán đi qua Kafka và được ghi vào ClickHouse.
///
/// Kiểm chứng đồng thời tầng 1 (telemetry truy cập) và tầng 2 (thay đổi trạng
/// thái nghiệp vụ có `before_state`/`after_state`/`changed_fields`).
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn su_kien_kiem_toan_duoc_ghi_vao_clickhouse() {
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let topic = format!("kt.kiem-toan.{stt}.{}", std::process::id());
    let nhom = format!("kt-kiem-toan-{stt}-{}", std::process::id());
    tao_topic(&topic, 1).await;

    // Consumer ghi bằng tài khoản chỉ có quyền `INSERT` + `SELECT`, đúng như
    // khi chạy thật. Đọc lại kết quả bằng tài khoản quản trị.
    let writer = ClickHouseWriter::tu_client(client_ghi());
    writer.kiem_tra().await.expect("kết nối ClickHouse");

    let cfg = CauHinh {
        brokers: brokers(),
        nhom: nhom.clone(),
        topic: topic.clone(),
        so_phan_vung: 1,
        kich_thuoc_lo: 10,
        thoi_gian_cho: Duration::from_millis(500),
    };
    let tac_vu = tokio::spawn(async move { chay(&cfg, &writer).await });

    // Chờ consumer vào nhóm rồi gửi sự kiện.
    tokio::time::sleep(Duration::from_secs(3)).await;

    let id_telemetry = event_id();
    let su_kien_telemetry = serde_json::json!({
        "event_id": id_telemetry,
        "event_type": "API_REQUEST",
        "occurred_at": "2026-11-30T01:00:00Z",
        "tree_id": 42,
        "actor_type": "BUSINESS_USER",
        "actor_id": "11111111-1111-4111-8111-111111111111",
        "actor_email": "sale@kiemthu.apexfintech.test",
        "actor_org_path": "t1.d2.b3.p4.g5",
        "action": "TRUY_CAP_API",
        "resource_type": "API",
        "http_method": "GET",
        "http_path": "/api/v1/leads",
        "http_status": 403,
        "ip_address": "10.0.0.9",
        "user_agent": "curl/8",
        "device_id": "thiet-bi-1",
        "risk_flag": 2,
        "latency_ms": 17
    })
    .to_string()
    .into_bytes();

    let id_mutbien = event_id();
    let su_kien_mutbien = serde_json::json!({
        "event_id": id_mutbien,
        "event_type": "crm.leads.status_changed",
        "occurred_at": "2026-11-30T01:05:00Z",
        "tree_id": 42,
        "actor_type": "BUSINESS_USER",
        "actor_id": "22222222-2222-4222-8222-222222222222",
        "actor_email": "quanly@kiemthu.apexfintech.test",
        "actor_org_path": "t1.d2.b3",
        "action": "DOI_TRANG_THAI",
        "resource_type": "LEAD",
        "resource_id": "33333333-3333-4333-8333-333333333333",
        "before_state": {"status_code": "MOI_TIEP_NHAN"},
        "after_state": {"status_code": "DANG_LIEN_HE"},
        "changed_fields": ["status_code"]
    })
    .to_string()
    .into_bytes();

    gui_su_kien(&topic, 0, "telemetry", su_kien_telemetry).await;
    gui_su_kien(&topic, 0, "mutbien", su_kien_mutbien).await;

    let client = client_doc();
    let co_telemetry = cho_den_khi_co_dong(&client, &id_telemetry).await;
    let co_mutbien = cho_den_khi_co_dong(&client, &id_mutbien).await;
    tac_vu.abort();

    assert!(co_telemetry, "sự kiện tầng 1 phải được ghi vào ClickHouse");
    assert!(co_mutbien, "sự kiện tầng 2 phải được ghi vào ClickHouse");

    // Tầng 1: giữ nguyên toàn bộ ngữ cảnh truy cập.
    let dong = doc_dong(&client, &id_telemetry)
        .await
        .expect("đọc dòng tầng 1");
    assert_eq!(dong.event_type, "API_REQUEST");
    assert_eq!(dong.actor_type, "BUSINESS_USER");
    assert_eq!(dong.actor_email, "sale@kiemthu.apexfintech.test");
    assert_eq!(dong.http_method, "GET");
    assert_eq!(dong.http_path, "/api/v1/leads");
    assert_eq!(dong.http_status, 403);
    assert_eq!(dong.ip_address, "10.0.0.9");
    assert_eq!(dong.device_id, "thiet-bi-1");
    assert_eq!(dong.risk_flag, 2, "lỗi 403 phải được đánh dấu cờ rủi ro");
    assert_eq!(dong.latency_ms, 17);

    // Tầng 2: giữ nguyên trạng thái trước/sau để dựng Visual JSON Diff.
    let dong = doc_dong(&client, &id_mutbien)
        .await
        .expect("đọc dòng tầng 2");
    assert_eq!(dong.event_type, "crm.leads.status_changed");
    assert_eq!(dong.resource_type, "LEAD");
    assert_eq!(dong.resource_id, "33333333-3333-4333-8333-333333333333");
    assert_eq!(dong.before_json, r#"{"status_code":"MOI_TIEP_NHAN"}"#);
    assert_eq!(dong.after_json, r#"{"status_code":"DANG_LIEN_HE"}"#);
    assert_eq!(dong.changed_fields, vec!["status_code".to_owned()]);

    xoa_topic(&topic).await;
}

/// Kịch bản: tài khoản ghi nhật ký không có quyền sửa dữ liệu đã ghi.
///
/// `docs/06` phân hệ 8 quy định tài khoản ClickHouse của consumer chỉ có
/// `INSERT` và `SELECT`. Nếu vô tình cấp thêm quyền sửa, dấu vết nhật ký có
/// thể bị xoá, nên tính chất bất biến phải được kiểm chứng bằng hành vi thật.
#[tokio::test(flavor = "multi_thread", worker_threads = 2)]
async fn tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky() {
    // Ghi bằng tài khoản chỉ có `INSERT` + `SELECT`.
    let writer = ClickHouseWriter::tu_client(client_ghi());
    writer.kiem_tra().await.expect("kết nối ClickHouse");

    let client = client_doc();
    let id = event_id();
    let su_kien = SuKienKiemToan::giai_ma(
        serde_json::json!({
            "event_id": id,
            "event_type": "API_REQUEST",
            "occurred_at": "2026-11-30T02:00:00Z",
            "actor_type": "SYSTEM",
            "action": "TRUY_CAP_API",
            "resource_type": "API",
            "http_method": "GET",
            "http_path": "/api/v1/leads",
            "http_status": 200
        })
        .to_string()
        .as_bytes(),
    )
    .expect("giải mã sự kiện");
    let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi dòng");
    writer
        .ghi(std::slice::from_ref(&dong))
        .await
        .expect("ghi dòng nhật ký");
    assert!(dem_dong(&client, &id).await > 0, "dòng phải được ghi");

    // Tài khoản ghi không được xoá dòng đã ghi.
    let ket_qua = client_ghi()
        .query("ALTER TABLE audit_logs DELETE WHERE event_id = ?")
        .bind(&id)
        .execute()
        .await;
    assert!(
        ket_qua.is_err(),
        "tài khoản ghi nhật ký không được có quyền xoá dữ liệu đã ghi"
    );

    // Tài khoản ghi cũng không được sửa dữ liệu đã ghi.
    let ket_qua = client_ghi()
        .query("ALTER TABLE audit_logs UPDATE risk_flag = 99 WHERE event_id = ?")
        .bind(&id)
        .execute()
        .await;
    assert!(
        ket_qua.is_err(),
        "tài khoản ghi nhật ký không được có quyền sửa dữ liệu đã ghi"
    );

    // Dòng vẫn còn nguyên sau khi lệnh xoá bị từ chối.
    assert!(
        dem_dong(&client, &id).await > 0,
        "dòng nhật ký phải còn nguyên"
    );
}
