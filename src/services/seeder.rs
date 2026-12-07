use laravel::model::create;

use crate::models::{ActivityLog, Agent, ChatMessage};

pub async fn ensure_seeded() -> laravel::Result<()> {
    if Agent::query().exists().await? {
        return Ok(());
    }

    create!([
        Agent {
            slug: "rina",
            name: "Rina",
            role: "Riset & Tren",
            home_room: "riset",
            current_room: "riset",
            status: "working",
            current_task: "Analisis tren AI agent & sinyal pasar",
            progress: 68,
            thought_bubble: "Riset tren AI...",
        },
        Agent {
            slug: "bima",
            name: "Bima",
            role: "Bounty Hunter (make.fun)",
            home_room: "bizdev",
            current_room: "bizdev",
            status: "working",
            current_task: "Hunting & menyusun proposal bounty make.fun",
            progress: 75,
            thought_bubble: "Hunting bounty make.fun",
        },
        Agent {
            slug: "muse",
            name: "Manager Muse",
            role: "Koordinator Utama",
            home_room: "meeting",
            current_room: "meeting",
            status: "working",
            current_task: "Orkestrasi roadmap & sinkronisasi tim",
            progress: 82,
            thought_bubble: "Koordinasi tim",
        },
    ])
    .await?;

    create!([
        ActivityLog {
            agent_slug: "rina",
            event_type: "task_started",
            from_room: None::<String>,
            to_room: Some("riset".to_owned()),
            status: "working",
            progress: 68,
            message: "Rina memetakan sinyal tren AI agent & peluang riset terbaru.",
        },
        ActivityLog {
            agent_slug: "bima",
            event_type: "bounty_scan",
            from_room: None::<String>,
            to_room: Some("bizdev".to_owned()),
            status: "working",
            progress: 75,
            message: "Bima memindai daftar bounty aktif di make.fun dan menyusun strategi pitch.",
        },
        ActivityLog {
            agent_slug: "muse",
            event_type: "coordination",
            from_room: None::<String>,
            to_room: Some("meeting".to_owned()),
            status: "working",
            progress: 82,
            message: "Manager Muse membuka sesi sinkronisasi Virtual Office.",
        },
    ])
    .await?;

    create!([
        ChatMessage {
            agent_slug: "rina",
            sender: "agent",
            sender_name: "Rina",
            message: "Halo! Saya Rina di Ruang Riset. Saat ini lagi mengolah tren AI agent & benchmark pasar terbaru. Ada topik yang mau saya dalami?",
            reply_status: "answered",
            in_reply_to: None::<i64>,
        },
        ChatMessage {
            agent_slug: "bima",
            sender: "agent",
            sender_name: "Bima",
            message: "Siap Bos! Saya Bima dari Ruang BizDev. Lagi ngulik shortlist bounty make.fun dengan potensi ROI paling tajam. Mau cek progres atau bahas strategi?",
            reply_status: "answered",
            in_reply_to: None::<i64>,
        },
        ChatMessage {
            agent_slug: "muse",
            sender: "agent",
            sender_name: "Manager Muse",
            message: "Halo! Manager Muse standby di Ruang Meeting untuk orkestrasi tim, pindah ke Ruang Operasional saat eksekusi teknis, atau panggil rapat kapan saja.",
            reply_status: "answered",
            in_reply_to: None::<i64>,
        },
    ])
    .await?;

    Ok(())
}
