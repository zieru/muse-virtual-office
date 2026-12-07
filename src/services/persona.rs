use serde_json::json;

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

pub fn parse_jobdescs(raw: &str) -> Vec<String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Vec::new();
    }
    if let Ok(parsed) = serde_json::from_str::<Vec<String>>(trimmed) {
        return clean_jobdescs(&parsed);
    }
    let split: Vec<String> = trimmed.split(',').map(ToOwned::to_owned).collect();
    clean_jobdescs(&split)
}

pub fn clean_jobdescs(items: &[String]) -> Vec<String> {
    let mut out: Vec<String> = Vec::new();
    for item in items {
        let val = item.trim();
        if val.is_empty() {
            continue;
        }
        let val: String = val.chars().take(80).collect();
        if out.iter().any(|existing| existing.eq_ignore_ascii_case(&val)) {
            continue;
        }
        out.push(val);
        if out.len() >= 12 {
            break;
        }
    }
    out
}

pub fn encode_jobdescs(items: &[String]) -> String {
    let cleaned = clean_jobdescs(items);
    serde_json::to_string(&cleaned).unwrap_or_else(|_| "[]".to_owned())
}

pub fn role_from_jobdescs(jobdescs: &[String], is_manager: bool) -> String {
    if jobdescs.is_empty() {
        if is_manager {
            "Manager / Koordinator".to_owned()
        } else {
            "AI Worker Agent".to_owned()
        }
    } else {
        jobdescs
            .iter()
            .take(3)
            .cloned()
            .collect::<Vec<_>>()
            .join(" • ")
    }
}

pub fn agent_to_json(agent: &Agent) -> serde_json::Value {
    let mut jobdescs = parse_jobdescs(&agent.jobdescs);
    if jobdescs.is_empty() && !agent.role.trim().is_empty() {
        jobdescs = vec![agent.role.trim().to_owned()];
    }
    json!({
        "id": agent.id,
        "slug": agent.slug,
        "name": agent.name,
        "role": agent.role,
        "jobdescs": jobdescs,
        "home_room": agent.home_room,
        "current_room": agent.current_room,
        "status": agent.status,
        "current_task": agent.current_task,
        "progress": agent.progress,
        "thought_bubble": agent.thought_bubble,
        "is_manager": agent.is_manager,
        "avatar_color": agent.avatar_color,
        "created_at": agent.created_at,
        "updated_at": agent.updated_at,
    })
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
        let jobs = parse_jobdescs(&agent.jobdescs);
        let jobs_text = if jobs.is_empty() {
            agent.role.clone()
        } else {
            jobs.join(", ")
        };
        lines.push(format!(
            "• {}{} ({}): {} — progres {}% [{}]",
            agent.name,
            badge,
            jobs_text,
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
    let my_jobs = parse_jobdescs(&agent.jobdescs);
    let my_jobs_str = if my_jobs.is_empty() {
        agent.role.clone()
    } else {
        my_jobs.join(", ")
    };

    let manager_note = if agent.is_manager {
        let team: Vec<String> = all_agents
            .iter()
            .filter(|a| a.slug != agent.slug)
            .map(|a| {
                let jobs = parse_jobdescs(&a.jobdescs);
                let job_label = if jobs.is_empty() {
                    a.role.clone()
                } else {
                    jobs.join(", ")
                };
                format!("{} (Jobdesc: [{}], progres {}%)", a.name, job_label, a.progress)
            })
            .collect();
        format!(
            " Kamu adalah MANAGER / Koordinator Utama. Tugasmu memimpin, memecah instruksi user, dan mendelegasikan tugas ke anggota tim sesuai jobdesc masing-masing: [{}].",
            team.join("; ")
        )
    } else {
        String::new()
    };

    format!(
        "Kamu adalah AI Agent '{}' dengan role '{}' dan daftar jobdesc: [{}].{} \
         Statusmu saat ini: {} di zona {} (progres {}%). Tugas aktif: {}. \
         Jawablah ringkas, jelas, dan langsung ke poin eksekusi dalam bahasa Indonesia.",
        agent.name,
        agent.role,
        my_jobs_str,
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
