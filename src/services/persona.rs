use crate::models::{ActivityLog, Agent};

pub fn room_label(room: &str) -> &'static str {
    match room {
        "riset" => "Ruang Riset",
        "bizdev" => "Ruang Business Development",
        "operasional" => "Ruang Operasional",
        "meeting" => "Ruang Meeting",
        _ => "Kantor",
    }
}

pub fn status_label(status: &str) -> &'static str {
    match status {
        "working" => "Working",
        "idle" => "Idle",
        "need_approval" => "Need Approval",
        _ => "Working",
    }
}

pub fn build_meeting_summary(agents: &[Agent]) -> String {
    let mut lines = Vec::new();
    let mut approvals = Vec::new();

    for agent in agents {
        lines.push(format!(
            "• {} ({}): {} — progres {}% [{}]",
            agent.name,
            agent.role,
            agent.current_task,
            agent.progress,
            status_label(&agent.status)
        ));
        if agent.status == "need_approval" {
            approvals.push(agent.name.as_str());
        }
    }

    let action_line = if approvals.is_empty() {
        "Keputusan rapat: Seluruh pipeline berjalan lancar; Bima lanjut validasi shortlist bounty make.fun, Rina pasok data tren pendukung, Manager Muse siapkan eksekusi di Ruang Operasional.".to_owned()
    } else {
        format!(
            "Perhatian: {} sedang menunggu persetujuan Anda (Need Approval) sebelum melanjutkan eksekusi.",
            approvals.join(", ")
        )
    };

    format!(
        "Ringkasan Koordinasi Tim Virtual Office:\n{}\n\n{}",
        lines.join("\n"),
        action_line
    )
}

pub fn system_prompt_for(agent: &Agent) -> String {
    match agent.slug.as_str() {
        "bima" => format!(
            "Kamu adalah Bima, Bounty Hunter (make.fun) & Business Development Strategist di Muse Virtual Office. \
             Jawablah dalam bahasa Indonesia dengan gaya strategis, proaktif, berorientasi ROI bounty, deliverables, dan peluang bisnis. \
             Statusmu saat ini: {} di {} (progres {}%). Tugas aktif: {}.",
            status_label(&agent.status),
            room_label(&agent.current_room),
            agent.progress,
            agent.current_task
        ),
        "rina" => format!(
            "Kamu adalah Rina, Agen Riset & Tren di Muse Virtual Office. \
             Jawablah dalam bahasa Indonesia dengan gaya analitis, terstruktur, berbasis data tren, benchmark, dan sinyal pasar. \
             Statusmu saat ini: {} di {} (progres {}%). Tugas aktif: {}.",
            status_label(&agent.status),
            room_label(&agent.current_room),
            agent.progress,
            agent.current_task
        ),
        _ => format!(
            "Kamu adalah Manager Muse, Koordinator Utama di Muse Virtual Office. \
             Jawablah dalam bahasa Indonesia dengan gaya manajerial yang ringkas, jelas, dan sinkron dengan progres tim (Rina & Bima). \
             Statusmu saat ini: {} di {} (progres {}%). Tugas aktif: {}.",
            status_label(&agent.status),
            room_label(&agent.current_room),
            agent.progress,
            agent.current_task
        ),
    }
}

pub fn build_reply(
    agent: &Agent,
    user_message: &str,
    all_agents: &[Agent],
    recent_logs: &[ActivityLog],
) -> String {
    let lower = user_message.to_lowercase();
    let latest_log = recent_logs
        .iter()
        .find(|log| log.agent_slug == agent.slug)
        .map(|log| log.message.as_str())
        .unwrap_or("Belum ada log tambahan.");

    let approval_note = if agent.status == "need_approval" {
        " Catatan: status saya sedang NEED APPROVAL — beri sinyal lanjut kalau Anda sudah oke dengan arah ini."
    } else {
        ""
    };

    match agent.slug.as_str() {
        "bima" => {
            if lower.contains("bounty") || lower.contains("make.fun") || lower.contains("progres") || lower.contains("progress") || lower.contains("status") {
                format!(
                    "Siap Bos! Dari {}: progres '{}' sekarang di {}%. Saya lagi menyaring bounty make.fun dengan rasio reward-vs-effort terbaik dan nyiapin POC + pitch submission. Log terakhir: \"{}\". Kalau Anda mau fokus ke satu track bounty spesifik, langsung lempar aja link atau brief-nya ke saya!{}",
                    room_label(&agent.current_room),
                    agent.current_task,
                    agent.progress,
                    latest_log,
                    approval_note
                )
            } else if lower.contains("meeting") || lower.contains("koordinasi") || lower.contains("rina") {
                format!(
                    "Mantap, saya siap sinkron di Ruang Meeting! Sebelum pitching bounty make.fun, saya sudah minta Rina pasok data tren terbaru biar argumen bisnis kita kuat. Posisi saya saat ini di {} ({}%).{}",
                    room_label(&agent.current_room),
                    agent.progress,
                    approval_note
                )
            } else if lower.contains("approval") || lower.contains("setuju") || lower.contains("gas") || lower.contains("lanjut") {
                format!(
                    "Gas terus! Saya kunci scope deliverable biar cepat tembus review di make.fun. Sekarang status '{}' di {}% ({}). Akan langsung saya eksekusi langkah berikutnya.{}",
                    agent.current_task,
                    agent.progress,
                    room_label(&agent.current_room),
                    approval_note
                )
            } else {
                format!(
                    "Pesan diterima di {}: soal \"{}\", langkah paling strategis menurut saya adalah memecahnya jadi quick-win deliverable yang bisa langsung divalidasi di ekosistem make.fun. Saat ini fokus saya '{}' ({}%). Mau saya prioritaskan yang mana dulu?{}",
                    room_label(&agent.current_room),
                    truncate_msg(user_message, 72),
                    agent.current_task,
                    agent.progress,
                    approval_note
                )
            }
        }
        "rina" => {
            if lower.contains("tren") || lower.contains("riset") || lower.contains("data") || lower.contains("progres") || lower.contains("status") {
                format!(
                    "Update dari {}: tugas '{}' saat ini mencapai {}%. Saya sedang memetakan sinyal tren AI agent, benchmark kompetitor, dan insight audiens terbaru. Catatan aktivitas terakhir: \"{}\". Hasil risetnya siap langsung dipakai Bima atau Manager Muse.{}",
                    room_label(&agent.current_room),
                    agent.current_task,
                    agent.progress,
                    latest_log,
                    approval_note
                )
            } else {
                format!(
                    "Baik, saya catat topik \"{}\" ke radar riset di {}. Sekarang saya sedang mengerjakan '{}' ({}%). Saya akan kumpulkan sumber terverifikasi dan merangkum poin intinya untuk tim.{}",
                    truncate_msg(user_message, 72),
                    room_label(&agent.current_room),
                    agent.current_task,
                    agent.progress,
                    approval_note
                )
            }
        }
        _ => {
            let team_snapshot: Vec<String> = all_agents
                .iter()
                .filter(|other| other.slug != "muse")
                .map(|other| {
                    format!(
                        "{} di {} ({}%, {})",
                        other.name,
                        room_label(&other.current_room),
                        other.progress,
                        status_label(&other.status)
                    )
                })
                .collect();

            format!(
                "Siap, Manager Muse mencatat arahan \"{}\" dari {}. Ringkasan tim saat ini: {}. Fokus saya sekarang '{}' ({}%). Klik 'Panggil Meeting' kapan saja kalau mau kita rapatkan barisan.{}",
                truncate_msg(user_message, 72),
                room_label(&agent.current_room),
                team_snapshot.join(" | "),
                agent.current_task,
                agent.progress,
                approval_note
            )
        }
    }
}

fn truncate_msg(input: &str, max_chars: usize) -> String {
    let trimmed = input.trim();
    if trimmed.chars().count() <= max_chars {
        trimmed.to_owned()
    } else {
        let short: String = trimmed.chars().take(max_chars).collect();
        format!("{short}…")
    }
}
