//! Kiểm thử tích hợp consumer Kafka của động cơ phân bổ.
//!
//! Chạy cần các biến môi trường:
//! - `ROUTING_TEST_DATABASE_URL`: DB kiểm thử routing (IAM + phân bổ).
//! - `LEADS_TEST_DATABASE_URL`: DB kiểm thử leads.
//! - `ROUTING_TEST_VALKEY_URL`: Valkey thật.
//! - `ROUTING_TEST_KAFKA_BROKERS`: broker Kafka thật, cách nhau bằng dấu phẩy.
//!
//! Test dùng topic riêng cho mỗi lần chạy để không lẫn với dữ liệu khác, và dùng
//! nhóm consumer riêng nên offset không ảnh hưởng tới nhóm chính.

use std::collections::HashMap;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use apex_routing_rs::consumer::{CauHinh, SU_KIEN_LEAD_MOI};
use redis::aio::MultiplexedConnection;
use samsa::prelude::{BrokerAddress, ProduceMessage, ProducerBuilder, TcpConnection};
use sqlx::PgPool;

const IAM_SCHEMA: &str = include_str!("../../../services/iam/migrations/0001_init_schema.sql");
const IAM_SCHEMA_0002: &str =
    include_str!("../../../services/iam/migrations/0002_vong_doi_nhan_su.sql");
const IAM_SCHEMA_0004: &str =
    include_str!("../../../services/iam/migrations/0004_org_node_manager.sql");
const LEADS_SCHEMA: &str = include_str!("../../../services/leads/migrations/0001_init_leads.sql");
const LEADS_SCHEMA_0002: &str =
    include_str!("../../../services/leads/migrations/0002_import_webhook.sql");
const LEADS_SCHEMA_0003: &str =
    include_str!("../../../services/leads/migrations/0003_lead_source.sql");
const ROUTING_SCHEMA: &str = include_str!("../migrations/0001_distribution_policies.sql");
const ROUTING_BLOCKS: &str = include_str!("../migrations/0002_distribution_node_blocks.sql");

static DEM: AtomicU64 = AtomicU64::new(0);

/// Danh sách broker Kafka cho kiểm thử.
fn brokers() -> Vec<String> {
    let raw =
        std::env::var("ROUTING_TEST_KAFKA_BROKERS").expect("thiếu biến ROUTING_TEST_KAFKA_BROKERS");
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

/// Danh sách (tên, dấu hiệu, SQL) của các migration áp dụng cho DB routing.
const ROUTING_DAU_HIEU: [&str; 5] = [
    "org_trees",
    "users.deactivated_at",
    "org_nodes.manager_user_id",
    "distribution_policies",
    "distribution_node_blocks",
];

/// SQL tương ứng với `ROUTING_DAU_HIEU`.
const ROUTING_SQL: [&str; 5] = [
    IAM_SCHEMA,
    IAM_SCHEMA_0002,
    IAM_SCHEMA_0004,
    ROUTING_SCHEMA,
    ROUTING_BLOCKS,
];

/// Danh sách (tên, dấu hiệu, SQL) của các migration áp dụng cho DB leads.
const LEADS_DAU_HIEU: [&str; 3] = ["leads", "lead_sources", "leads.source_id"];

/// SQL tương ứng với `LEADS_DAU_HIEU`.
const LEADS_SQL: [&str; 3] = [LEADS_SCHEMA, LEADS_SCHEMA_0002, LEADS_SCHEMA_0003];

/// Áp danh sách migration một lần duy nhất, dùng khóa tư vấn để các test chạy song song không xung đột.
async fn ap_dung_schema(pool: &PgPool, khoa: &str, dau_hieu: &[&str], sql: &[&str]) {
    let mut tx = pool.begin().await.expect("mở transaction schema");
    sqlx::query("SELECT pg_advisory_xact_lock($1)")
        .bind(khoa.parse::<i64>().expect("khóa là số"))
        .execute(&mut *tx)
        .await
        .expect("khóa schema");
    for (dau, cau) in dau_hieu.iter().zip(sql.iter()) {
        let ten = *dau;
        let da_co: bool = sqlx::query_scalar(
            "SELECT CASE WHEN $1 LIKE '%.%'
                THEN EXISTS (SELECT 1 FROM information_schema.columns
                             WHERE table_name = split_part($1, '.', 1)
                               AND column_name = split_part($1, '.', 2))
                ELSE to_regclass($1) IS NOT NULL END",
        )
        .bind(dau)
        .fetch_one(&mut *tx)
        .await
        .expect("kiểm tra schema");
        if !da_co {
            // Schema lấy từ file migration qua `include_str!` nên là hằng số tĩnh
            // đã được kiểm soát, không chứa dữ liệu người dùng.
            sqlx::raw_sql(sqlx::AssertSqlSafe(*cau))
                .execute(&mut *tx)
                .await
                .unwrap_or_else(|e| panic!("áp dụng schema {ten}: {e}"));
        }
    }
    tx.commit().await.expect("hoàn tất schema");
}

async fn ket_noi_valkey() -> MultiplexedConnection {
    let url = std::env::var("ROUTING_TEST_VALKEY_URL").expect("thiếu biến ROUTING_TEST_VALKEY_URL");
    let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
    client
        .get_multiplexed_async_connection()
        .await
        .expect("kết nối Valkey thật")
}

/// Cây kiểm thử: CEO (t1) -> GĐ Khối (t1.d2) -> Ban (t1.d2.b3) -> Phòng (t1.d2.b3.p4) -> ba nhóm L5.
struct Cay {
    tree_id: i64,
    gd_node: i64,
    nhom: Vec<i64>,
}

async fn dung_cay(pool: &PgPool) -> Cay {
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let ma = format!("KTK{nano}{stt}");
    let tree_id: i64 =
        sqlx::query_scalar("INSERT INTO org_trees (code, name) VALUES ($1, $1) RETURNING id")
            .bind(&ma)
            .fetch_one(pool)
            .await
            .expect("tạo cây");

    let tao = |path: &'static str, ten: &'static str| async move {
        sqlx::query_scalar::<_, i64>(
            "INSERT INTO org_nodes (tree_id, org_path, node_name, department_function)
             VALUES ($1, $2::text::ltree, $3, 'SALES') RETURNING id",
        )
        .bind(tree_id)
        .bind(path)
        .bind(ten)
        .fetch_one(pool)
        .await
        .expect("tạo nút")
    };
    tao("t1", "Tổng Giám đốc").await;
    let gd_node = tao("t1.d2", "Giám đốc Khối").await;
    tao("t1.d2.b3", "Quản lý Ban").await;
    tao("t1.d2.b3.p4", "Trưởng phòng").await;
    let mut nhom = Vec::new();
    for ma_nhom in ["t1.d2.b3.p4.g5a", "t1.d2.b3.p4.g5b", "t1.d2.b3.p4.g5c"] {
        nhom.push(tao(ma_nhom, "Trưởng nhóm").await);
    }
    Cay {
        tree_id,
        gd_node,
        nhom,
    }
}

async fn tao_nguoi_dung(iam: &PgPool) -> String {
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let email = format!("ktk{stt}-{}@kiemthu.apexfintech.test", std::process::id());
    sqlx::query_scalar(
        "INSERT INTO users (email, full_name, status, is_active)
         VALUES ($1, 'Kiểm thử', 'ACTIVE', TRUE) RETURNING id::text",
    )
    .bind(&email)
    .fetch_one(iam)
    .await
    .expect("tạo người dùng IAM")
}

/// Chính sách AUTO_WEIGHTED chỉ có một đích là nhóm đầu tiên, nên kết quả phân bổ là xác định.
async fn tao_chinh_sach_mot_dich(pool: &PgPool, cay: &Cay, nguon: i64) {
    let chinh_sach: i64 = sqlx::query_scalar(
        "INSERT INTO distribution_policies
         (tree_id, scope_org_node_id, scope_org_path, source_id, defined_by_user_id,
          defined_by_level, routing_mode, target_level, locked_levels)
         VALUES ($1, $2, 't1.d2'::text::ltree, $3, gen_random_uuid(), 1, 'AUTO_WEIGHTED', 5, '{}')
         RETURNING id",
    )
    .bind(cay.tree_id)
    .bind(cay.gd_node)
    .bind(nguon)
    .fetch_one(pool)
    .await
    .expect("tạo chính sách");
    sqlx::query(
        "INSERT INTO distribution_policy_targets (policy_id, target_node_id, weight)
         VALUES ($1, $2, 1)",
    )
    .bind(chinh_sach)
    .bind(cay.nhom[0])
    .execute(pool)
    .await
    .expect("ghi đích duy nhất");
}

/// Tạo một lead trong DB Leads với nguồn đã biết.
async fn tao_lead(
    leads: &PgPool,
    tree_id: i64,
    owner: &str,
    node_id: i64,
    source_id: i64,
) -> String {
    sqlx::query_scalar(
        "INSERT INTO leads
         (id, tree_id, phone_encrypted, phone_hash, phone_masked, source_code, source_id, status,
          owner_user_id, owner_org_node_id, owner_org_path, created_by_user_id, version)
         VALUES (gen_random_uuid(), $1, '\\x00'::bytea,
                 decode(md5(random()::text) || md5(random()::text), 'hex'),
                 '09****01', 'WEBHOOK', $2, 'DANG_CHAM_SOC',
                 $3::uuid, $4, 't1.d2'::text::ltree, $3::uuid, 1)
         RETURNING id::text",
    )
    .bind(tree_id)
    .bind(source_id)
    .bind(owner)
    .bind(node_id)
    .fetch_one(leads)
    .await
    .expect("tạo lead kiểm thử")
}

/// Tạo một nguồn trong DB Leads.
async fn tao_nguon(leads: &PgPool, tree_id: i64, owner: &str, node_id: i64) -> i64 {
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    sqlx::query_scalar(
        "INSERT INTO lead_sources
         (tree_id, name, source_type, owner_user_id, owner_level, owner_org_node_id,
          owner_org_path, webhook_token, webhook_secret_enc)
         VALUES ($1, $2, 'WEBHOOK', $3::uuid, 2, $4, 't1.d2'::text::ltree, $5, '\\x00'::bytea)
         RETURNING id",
    )
    .bind(tree_id)
    .bind(format!("Nguồn kiểm thử {stt}"))
    .bind(owner)
    .bind(node_id)
    .bind(format!("token-kiem-thu-{stt}-{}", std::process::id()))
    .fetch_one(leads)
    .await
    .expect("tạo nguồn")
}

/// Phong bì sự kiện lead mới, đúng định dạng service Lead phát ra.
fn phong_bi_lead_moi(lead_id: &str, source_id: i64) -> Vec<u8> {
    serde_json::json!({
        "event_id": uuid_v7_like(),
        "event_type": SU_KIEN_LEAD_MOI,
        "occurred_at": "2026-11-29T00:00:00Z",
        "payload": {
            "lead_id": lead_id,
            "source_id": source_id,
        }
    })
    .to_string()
    .into_bytes()
}

/// Mã sự kiện giả theo định dạng UUIDv7, chỉ dùng để phân biệt các lần gửi.
fn uuid_v7_like() -> String {
    format!(
        "0193{:04x}-0000-7000-8000-{:012x}",
        DEM.fetch_add(1, Ordering::SeqCst),
        DEM.load(Ordering::SeqCst)
    )
}

/// Gửi một sự kiện lên Kafka và chờ broker xác nhận.
async fn gui_su_kien(topic: &str, partition: i32, key: &str, value: Vec<u8>) {
    let mut builder = ProducerBuilder::<TcpConnection>::new(dia_chi(), vec![topic.to_owned()])
        .await
        .expect("khởi tạo producer Kafka");
    // Yêu cầu broker xác nhận đã ghi, để test biết chắc sự kiện đã nằm trong log.
    builder.required_acks(1);
    let mut producer = builder.build().await;
    producer
        .produce(ProduceMessage {
            topic: topic.to_owned(),
            partition_id: partition,
            key: Some(samsa::prelude::bytes::Bytes::from(key.to_owned())),
            value: Some(samsa::prelude::bytes::Bytes::from(value)),
            headers: Vec::new(),
        })
        .await;
    // Đợi kết quả gửi từ worker nền để chắc chắn broker đã nhận bản ghi.
    let _ = tokio::time::timeout(Duration::from_secs(20), producer.receiver.recv())
        .await
        .expect("broker không phản hồi khi gửi sự kiện");
}

/// Chờ đến khi lead đổi chủ sở hữu, hoặc hết thời gian chờ.
///
/// Nếu tiến trình consumer chết sớm (lỗi Kafka, topic chưa sẵn sàng), hàm trả
/// về ngay kèm lý do để test báo đúng nguyên nhân thay vì chờ hết thời gian.
async fn cho_den_khi_doi_chu_so_huu(
    leads: &PgPool,
    lead_id: &str,
    quan_ly: &str,
    tac_vu: &mut tokio::task::JoinHandle<Result<(), apex_routing_rs::consumer::Error>>,
) -> bool {
    for _ in 0..120 {
        if tac_vu.is_finished() {
            let ket_qua = tac_vu
                .await
                .expect("tiến trình consumer không được huỷ đột ngột");
            panic!("consumer đã dừng trước khi xử lý xong: {ket_qua:?}");
        }
        let owner: String =
            sqlx::query_scalar("SELECT owner_user_id::text FROM leads WHERE id = $1::uuid")
                .bind(lead_id)
                .fetch_one(leads)
                .await
                .expect("đọc chủ sở hữu lead");
        if owner == quan_ly {
            return true;
        }
        tokio::time::sleep(Duration::from_millis(250)).await;
    }
    false
}

/// Tạo topic kiểm thử. Topic đã tồn tại thì không báo lỗi.
///
/// Sau khi tạo xong phải chờ topic có leader. Broker chọn leader chậm hơn lệnh
/// tạo topic, nên nếu gửi sự kiện ngay thì lệnh đọc metadata của client sẽ báo
/// `UnknownTopicOrPartition` và test chết không rõ nguyên nhân.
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
    cho_topic_san_sang(topic).await;
}

/// Chờ tới khi broker báo topic có leader, tức là topic đã sẵn sàng nhận và đọc.
async fn cho_topic_san_sang(topic: &str) {
    for _ in 0..60 {
        let metadata = samsa::prelude::ClusterMetadata::<TcpConnection>::new(
            dia_chi(),
            1,
            "apex-test".to_owned(),
            vec![topic.to_owned()],
        )
        .await;
        if let Ok(metadata) = metadata {
            let co_leader = metadata
                .get_topic_partition_by_id(topic, 0)
                .is_some_and(|p| p.leader_id >= 0);
            if co_leader {
                return;
            }
        }
        tokio::time::sleep(Duration::from_millis(500)).await;
    }
    panic!("topic {topic} chưa có leader sau 30 giây");
}

/// Xoá topic kiểm thử sau khi test xong.
///
/// Không xoá thì mỗi lần chạy test để lại một topic trên broker, làm broker đầy
/// rác và làm các lần chạy sau chậm hơn. Lỗi xoá không làm test fail vì dữ liệu
/// rác trên broker không ảnh hưởng kết quả kiểm thử.
async fn xoa_topic(topic: &str) {
    let conn = match TcpConnection::new_(dia_chi()).await {
        Ok(conn) => conn,
        Err(err) => {
            eprintln!("không xoá được topic {topic}: {err:?}");
            return;
        }
    };
    let ket_qua = samsa::prelude::delete_topics(conn, 1, "apex-test", vec![topic]).await;
    if let Err(err) = ket_qua {
        eprintln!("không xoá được topic {topic}: {err:?}");
    }
}

/// Consumer chạy nền, dừng khi tác vụ bị huỷ.
fn bat_dau_consumer(
    cfg: CauHinh,
    iam: PgPool,
    leads: PgPool,
    valkey: MultiplexedConnection,
) -> tokio::task::JoinHandle<Result<(), apex_routing_rs::consumer::Error>> {
    tokio::spawn(async move {
        let mut valkey = valkey;
        apex_routing_rs::consumer::chay(&cfg, &iam, &leads, &mut valkey).await
    })
}

/// Kịch bản chính: sự kiện `crm.leads.lead_created` trên Kafka làm lead đổi chủ sở hữu
/// sang quản lý trực tiếp của nút đích, và ghi sự kiện `crm.leads.distributed` vào outbox.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn su_kien_lead_moi_tren_kafka_phan_bo_lead_thanh_cong() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads().await;
    let valkey = ket_noi_valkey().await;

    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let topic = format!("kt.phan-bo.{stt}.{}", std::process::id());
    let nhom = format!("kt-phan-bo-{stt}-{}", std::process::id());
    tao_topic(&topic, 1).await;

    let cay = dung_cay(&iam).await;
    let chu_so_huu = tao_nguoi_dung(&iam).await;
    let quan_ly = tao_nguoi_dung(&iam).await;
    let nguon_lead = tao_nguon(&leads, cay.tree_id, &chu_so_huu, cay.gd_node).await;
    let nguon_chinh_sach = i64::try_from(DEM.fetch_add(1, Ordering::SeqCst) + 1_000_000)
        .expect("mã nguồn trong phạm vi i64");
    tao_chinh_sach_mot_dich(&iam, &cay, nguon_chinh_sach).await;
    sqlx::query("UPDATE org_nodes SET manager_user_id = $1::uuid WHERE id = $2")
        .bind(&quan_ly)
        .bind(cay.nhom[0])
        .execute(&iam)
        .await
        .expect("gán quản lý trực tiếp");

    let lead_id = tao_lead(&leads, cay.tree_id, &chu_so_huu, cay.gd_node, nguon_lead).await;

    let cfg = CauHinh {
        brokers: brokers(),
        nhom: nhom.clone(),
        topic: topic.clone(),
        so_phan_vung: 1,
    };
    let mut tac_vu = bat_dau_consumer(cfg, iam.clone(), leads.clone(), valkey.clone());

    // Chờ consumer vào nhóm rồi gửi sự kiện.
    tokio::time::sleep(Duration::from_secs(3)).await;
    gui_su_kien(
        &topic,
        0,
        &lead_id,
        phong_bi_lead_moi(&lead_id, nguon_chinh_sach),
    )
    .await;

    let doi_chu_so_huu = cho_den_khi_doi_chu_so_huu(&leads, &lead_id, &quan_ly, &mut tac_vu).await;
    tac_vu.abort();
    assert!(
        doi_chu_so_huu,
        "consumer phải giao lead cho quản lý trực tiếp của nút đích"
    );

    let (node, version): (i64, i32) =
        sqlx::query_as("SELECT owner_org_node_id, version FROM leads WHERE id = $1::uuid")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đọc lead");
    assert_eq!(node, cay.nhom[0], "lead phải ở nút đích");
    assert_eq!(version, 2, "version tăng đúng một lần");

    let nhat_ky: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM lead_activities WHERE lead_id = $1::uuid AND action = 'PHAN_BO_TU_DONG'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm nhật ký");
    assert_eq!(nhat_ky, 1, "phải ghi nhật ký phân bổ tự động");

    let outbox: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = 'crm.leads.distributed'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm outbox");
    assert_eq!(outbox, 1, "phải ghi sự kiện distributed vào outbox");

    xoa_topic(&topic).await;
}

/// Kịch bản: Kafka giao lại cùng một sự kiện thì lead không bị ghi đè lần hai.
///
/// Kafka bảo đảm giao ít nhất một lần, nên cùng một sự kiện có thể tới lần hai.
/// Động cơ phân bổ phải là đồng nhất: nhật ký phân bổ và sự kiện outbox chỉ có một.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn su_kien_giao_lai_khong_ghi_de_lead() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads().await;
    let valkey = ket_noi_valkey().await;

    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let topic = format!("kt.giao-lai.{stt}.{}", std::process::id());
    let nhom = format!("kt-giao-lai-{stt}-{}", std::process::id());
    tao_topic(&topic, 1).await;

    let cay = dung_cay(&iam).await;
    let chu_so_huu = tao_nguoi_dung(&iam).await;
    let quan_ly = tao_nguoi_dung(&iam).await;
    let nguon_lead = tao_nguon(&leads, cay.tree_id, &chu_so_huu, cay.gd_node).await;
    let nguon_chinh_sach = i64::try_from(DEM.fetch_add(1, Ordering::SeqCst) + 1_000_000)
        .expect("mã nguồn trong phạm vi i64");
    tao_chinh_sach_mot_dich(&iam, &cay, nguon_chinh_sach).await;
    sqlx::query("UPDATE org_nodes SET manager_user_id = $1::uuid WHERE id = $2")
        .bind(&quan_ly)
        .bind(cay.nhom[0])
        .execute(&iam)
        .await
        .expect("gán quản lý trực tiếp");

    let lead_id = tao_lead(&leads, cay.tree_id, &chu_so_huu, cay.gd_node, nguon_lead).await;

    let cfg = CauHinh {
        brokers: brokers(),
        nhom,
        topic: topic.clone(),
        so_phan_vung: 1,
    };
    let mut tac_vu = bat_dau_consumer(cfg, iam.clone(), leads.clone(), valkey.clone());

    tokio::time::sleep(Duration::from_secs(3)).await;
    let su_kien = phong_bi_lead_moi(&lead_id, nguon_chinh_sach);
    gui_su_kien(&topic, 0, &lead_id, su_kien.clone()).await;

    assert!(
        cho_den_khi_doi_chu_so_huu(&leads, &lead_id, &quan_ly, &mut tac_vu).await,
        "consumer phải giao lead cho quản lý trực tiếp của nút đích"
    );

    // Giao lại đúng sự kiện đó.
    gui_su_kien(&topic, 0, &lead_id, su_kien).await;
    tokio::time::sleep(Duration::from_secs(5)).await;
    tac_vu.abort();

    let (owner, version): (String, i32) =
        sqlx::query_as("SELECT owner_user_id::text, version FROM leads WHERE id = $1::uuid")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đọc lead");
    assert_eq!(owner, quan_ly, "chủ sở hữu không được đổi");
    assert_eq!(version, 2, "không được tăng version thêm");

    let nhat_ky: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM lead_activities WHERE lead_id = $1::uuid AND action = 'PHAN_BO_TU_DONG'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm nhật ký");
    assert_eq!(nhat_ky, 1, "chỉ ghi một nhật ký phân bổ tự động");

    let outbox: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = 'crm.leads.distributed'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm outbox");
    assert_eq!(outbox, 1, "chỉ ghi một sự kiện distributed vào outbox");

    xoa_topic(&topic).await;
}

/// Kịch bản: sự kiện không phải lead mới thì consumer bỏ qua, lead không đổi chủ sở hữu.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn su_kien_khong_phai_lead_moi_bi_bo_qua() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads().await;
    let valkey = ket_noi_valkey().await;

    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let topic = format!("kt.bo-qua.{stt}.{}", std::process::id());
    let nhom = format!("kt-bo-qua-{stt}-{}", std::process::id());
    tao_topic(&topic, 1).await;

    let cay = dung_cay(&iam).await;
    let chu_so_huu = tao_nguoi_dung(&iam).await;
    let nguon_lead = tao_nguon(&leads, cay.tree_id, &chu_so_huu, cay.gd_node).await;
    let lead_id = tao_lead(&leads, cay.tree_id, &chu_so_huu, cay.gd_node, nguon_lead).await;

    let cfg = CauHinh {
        brokers: brokers(),
        nhom,
        topic: topic.clone(),
        so_phan_vung: 1,
    };
    let tac_vu = bat_dau_consumer(cfg, iam.clone(), leads.clone(), valkey.clone());

    tokio::time::sleep(Duration::from_secs(3)).await;
    let su_kien = serde_json::json!({
        "event_id": "01930000-0000-7000-8000-000000000001",
        "event_type": "crm.leads.lead_updated",
        "occurred_at": "2026-11-29T00:00:00Z",
        "payload": { "lead_id": lead_id },
    })
    .to_string()
    .into_bytes();
    gui_su_kien(&topic, 0, &lead_id, su_kien).await;

    tokio::time::sleep(Duration::from_secs(5)).await;
    tac_vu.abort();

    let (owner, version): (String, i32) =
        sqlx::query_as("SELECT owner_user_id::text, version FROM leads WHERE id = $1::uuid")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đọc lead");
    assert_eq!(owner, chu_so_huu, "lead không được đổi chủ sở hữu");
    assert_eq!(version, 1, "lead không được ghi");

    xoa_topic(&topic).await;
}

async fn ket_noi_db() -> PgPool {
    let url =
        std::env::var("ROUTING_TEST_DATABASE_URL").expect("thiếu biến ROUTING_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử routing");
    ap_dung_schema(&pool, "884422117", &ROUTING_DAU_HIEU, &ROUTING_SQL).await;
    pool
}

/// Kết nối DB kiểm thử leads, áp dụng schema Leads.
async fn ket_noi_db_leads() -> PgPool {
    let url = std::env::var("LEADS_TEST_DATABASE_URL").expect("thiếu biến LEADS_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử leads");
    ap_dung_schema(&pool, "884422118", &LEADS_DAU_HIEU, &LEADS_SQL).await;
    pool
}
