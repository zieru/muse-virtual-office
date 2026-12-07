use crate::models::Agent;

pub fn normalize_room(room: &str) -> String {
    match room.trim().to_lowercase().as_str() {
        "command" | "meeting" | "manager" => "command".to_owned(),
        "riset" | "research" | "analysis" => "riset".to_owned(),
        "strategy" | "bizdev" | "business" => "strategy".to_owned(),
        "ops" | "operasional" | "coding" | "dev" | "engineering" => "ops".to_owned(),
        other if !other.is_empty() => other.to_owned(),
        _ => "ops".to_owned(),
    }
}

pub fn room_label(room: &str) -> String {
    match normalize_room(room).as_str() {
        "command" => "Command & Meeting".to_owned(),
        "riset" => "Research & Analysis".to_owned(),
        "strategy" => "Strategy & Business".to_owned(),
        "ops" => "Engineering & Ops".to_owned(),
        other => other.to_owned(),
    }
}

pub fn status_label(status: &str) -> &'static str {
    match status {
        "working" => "Working",
        "idle" => "Idle",
        "need_approval" => "Need Approval",
        "offline" => "Offline",
        _ => "Working",
    }
}

pub fn build_meeting_summary(agents: &[Agent]) -> String {
    if agents.is_empty() {
        return "Belum ada AI agent yang terdaftar di Virtual Office.".to_owned();
    }

    let mut lines = Vec::new();
    let mut approvals = Vec::new();
    let mut manager_name = None;

    for agent in agents {
        let badge = if agent.is_manager { " [Manager]" } else { "" };
        lines.push(format!(
            "• {}{} ({}): {} — progres {}% [{}]",
            agent.name,
            badge,
            agent.role,
            agent.current_task,
            agent.progress,
            status_label(&agent.status)
        ));
        if agent.is_manager {
            manager_name = Some(agent.name.as_str());
        }
        if agent.status == "need_approval" {
            approvals.push(agent.name.as_str());
        }
    }

    let action_line = if !approvals.is_empty() {
        format!(
            "Perhatian: {} sedang menunggu persetujuan Anda (Need Approval).",
            approvals.join(", ")
        )
    } else if let Some(mgr) = manager_name {
        format!(
            "Koordinator aktif: {} siap menerima command Anda untuk didelegasikan ke tim.",
            mgr
        )
    } else {
        "Seluruh agent berkumpul di Command & Meeting. Anda dapat menunjuk 1 agent sebagai Manager.".to_owned()
    };

    format!(
        "Ringkasan Koordinasi Tim ({} Agent):\n{}\n\n{}",
        agents.len(),
        lines.join("\n"),
        action_line
    )
}

pub fn system_prompt_for(agent: &Agent, all_agents: &[Agent]) -> String {
    let manager_note = if agent.is_manager {
        let team: Vec<String> = all_agents
            .iter()
            .filter(|a| a.slug != agent.slug)
            .map(|a| format!("{} ({}, {}%)", a.name, a.role, a.progress))
            .collect();
        format!(
            " Kamu adalah MANAGER / Koordinator Utama. Tugasmu memimpin, memecah instruksi user, dan mengoordinasikan anggota tim: [{}].",
            team.join("; ")
        )
    } else {
        String::new()
    };

    format!(
        "Kamu adalah AI Agent '{}' dengan peran '{}'.{} \
         Statusmu saat ini: {} di zona {} (progres {}%). Tugas aktif: {}. \
         Jawablah ringkas, jelas, dan langsung ke poin eksekusi dalam bahasa Indonesia.",
        agent.name,
        agent.role,
        manager_note,
        status_label(&agent.status),
        room_label(&agent.current_room),
        agent.progress,
        agent.current_task
    )
}

pub fn pick_color(slug: &str) -> &'static str {
    const PALETTE: [&str; 6] = [
        "#6366f1",
        "#0ea5e9",
        "#10b981",
        "#f59e0b",
        "#ec4899",
        "#8b5cf6",
    ];
    let sum: usize = slug.bytes().map(|b| b as usize).sum();
    PALETTE[sum % PALETTE.len()]
}
