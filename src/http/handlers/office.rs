use std::collections::HashMap;

use laravel::config::Section;
use laravel::http::client;
use laravel::http::sse::{Event, EventStream};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::view::Html;
use serde_json::json;
use tokio::sync::broadcast::error::RecvError;

use crate::config::services::VirtualOffice;
use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona};

const EMBEDDED_OFFICE_HTML: &str = include_str!("../../../public/virtual-office.html");
const CURRENT_VERSION: &str = concat!("v", env!("CARGO_PKG_VERSION"));

#[laravel::input]
#[validate(anyone)]
pub struct CreateAgentInput {
    #[transform(lowercase)]
    #[validate(required, alpha_dash, max_length(64))]
    pub slug: String,
    #[validate(required, max_length(120))]
    pub name: String,
    #[validate(max_length(160))]
    pub role: Option<String>,
    pub room: Option<String>,
    pub is_manager: Option<bool>,
    #[validate(max_length(24))]
    pub avatar_color: Option<String>,
}

#[laravel::input]
#[validate(anyone)]
pub struct UpdateAgentStatusInput {
    #[validate(required, one_of("working", "idle", "need_approval", "offline"))]
    pub status: String,
    pub room: Option<String>,
    #[validate(max_length(240))]
    pub task: Option<String>,
    #[validate(min_value(0), max_value(100))]
    pub progress: Option<i64>,
    #[validate(max_length(240))]
    pub thought: Option<String>,
    pub is_manager: Option<bool>,
}

#[laravel::input]
#[validate(anyone)]
pub struct ToggleMeetingInput {
    pub active: bool,
}

pub async fn show_ui() -> Html {
    let path = laravel::config().app.public_path("virtual-office.html");
    match tokio::fs::read_to_string(&path).await {
        Ok(html) => Html::raw(html),
        Err(_) => Html::raw(EMBEDDED_OFFICE_HTML),
    }
}

pub async fn state(hub: Inject<OfficeHub>) -> laravel::Result<Json<serde_json::Value>> {
    let agents = Agent::query()
        .order_by(Agent::is_manager.desc())
        .order_by(Agent::id.asc())
        .get()
        .await?;

    let logs = ActivityLog::query()
        .order_by(ActivityLog::id.desc())
        .limit(50)
        .get()
        .await?;

    let recent_chats = ChatMessage::query()
        .order_by(ChatMessage::id.desc())
        .limit(120)
        .get()
        .await?;

    let mut chats_by_agent: HashMap<String, Vec<ChatMessage>> = HashMap::new();
    for agent in &agents {
        chats_by_agent.insert(agent.slug.clone(), Vec::new());
    }
    for msg in recent_chats.into_iter().rev() {
        chats_by_agent
            .entry(msg.agent_slug.clone())
            .or_default()
            .push(msg);
    }

    Ok(Json(json!({
        "ok": true,
        "version": CURRENT_VERSION,
        "agents": agents,
        "logs": logs,
        "chats": chats_by_agent,
        "meeting_active": hub.is_meeting_active(),
        "meeting_summary": hub.meeting_summary().await,
        "online_agents": hub.online_agents(),
    })))
}

pub async fn stream(hub: Inject<OfficeHub>) -> EventStream {
    let mut rx = hub.subscribe();
    let meeting_active = hub.is_meeting_active();
    let online_agents = hub.online_agents();

    EventStream::channel(async move |sse| {
        sse.send(Event::new(
            "connected",
            Json(json!({
                "ok": true,
                "version": CURRENT_VERSION,
                "meeting_active": meeting_active,
                "online_agents": online_agents,
            })),
        ))
        .await?;

        loop {
            match rx.recv().await {
                Ok(evt) => {
                    sse.send(Event::new(evt.kind, Json(evt.data))).await?;
                }
                Err(RecvError::Lagged(_)) => continue,
                Err(RecvError::Closed) => break,
            }
        }

        Ok(())
    })
    .without_end_event()
}

pub async fn create_agent(
    hub: Inject<OfficeHub>,
    Valid(input): Valid<CreateAgentInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    let is_manager = input.is_manager.unwrap_or(false);
    let default_room = if is_manager { "command" } else { "ops" };
    let home_room = input
        .room
        .as_deref()
        .map(persona::normalize_room)
        .unwrap_or_else(|| default_room.to_owned());
    let role = input
        .role
        .filter(|r| !r.trim().is_empty())
        .unwrap_or_else(|| {
            if is_manager {
                "Manager / Koordinator".to_owned()
            } else {
                "AI Worker Agent".to_owned()
            }
        });
    let color = input
        .avatar_color
        .filter(|c| !c.trim().is_empty())
        .unwrap_or_else(|| persona::pick_color(&input.slug).to_owned());

    if is_manager {
        demote_other_managers(&input.slug).await?;
    }

    let agent = if let Some(mut existing) = Agent::first_where(Agent::slug.eq(input.slug.as_str())).await? {
        update!(existing {
            name: input.name,
            role,
            home_room: home_room.clone(),
            current_room: home_room.clone(),
            is_manager,
            avatar_color: color,
        })
        .await?;
        existing
    } else {
        create!(Agent {
            slug: input.slug.clone(),
            name: input.name,
            role,
            home_room: home_room.clone(),
            current_room: home_room.clone(),
            status: "idle",
            current_task: "Standby menunggu command",
            progress: 0,
            thought_bubble: "Siap bertugas",
            is_manager,
            avatar_color: color,
        })
        .await?
    };

    let log = create!(ActivityLog {
        agent_slug: agent.slug.clone(),
        event_type: "agent_registered",
        from_room: None::<String>,
        to_room: Some(agent.current_room.clone()),
        status: agent.status.clone(),
        progress: agent.progress,
        message: format!(
            "{}{} bergabung di {}.",
            agent.name,
            if agent.is_manager { " [Manager]" } else { "" },
            persona::room_label(&agent.current_room)
        ),
    })
    .await?;

    hub.emit("agent_updated", json!({ "agent": &agent }));
    hub.emit("log_added", json!({ "log": &log }));

    Ok(Json(json!({
        "ok": true,
        "agent": agent,
        "log": log,
    })))
}

pub async fn delete_agent(
    Params(slug): Params<String>,
    hub: Inject<OfficeHub>,
) -> laravel::Result<Json<serde_json::Value>> {
    let agent = Agent::first_where(Agent::slug.eq(slug.as_str()))
        .await?
        .or_abort(404)?;

    let name = agent.name.clone();
    agent.delete().await?;

    hub.emit("agent_removed", json!({ "slug": slug, "name": name }));

    Ok(Json(json!({
        "ok": true,
        "removed": slug,
    })))
}

pub async fn update_status(
    Params(slug): Params<String>,
    hub: Inject<OfficeHub>,
    Valid(input): Valid<UpdateAgentStatusInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    let mut agent = Agent::first_where(Agent::slug.eq(slug.as_str()))
        .await?
        .or_abort(404)?;

    if input.is_manager == Some(true) {
        demote_other_managers(&agent.slug).await?;
    }

    let previous_room = agent.current_room.clone();
    let next_room = input
        .room
        .as_deref()
        .map(persona::normalize_room)
        .unwrap_or_else(|| agent.current_room.clone());
    let next_task = input.task.unwrap_or_else(|| agent.current_task.clone());
    let next_progress = input.progress.unwrap_or(agent.progress);
    let next_manager = input.is_manager.unwrap_or(agent.is_manager);
    let next_thought = input.thought.unwrap_or_else(|| match input.status.as_str() {
        "idle" => "Standby...".to_owned(),
        "need_approval" => "Butuh approval Anda!".to_owned(),
        "offline" => "Offline".to_owned(),
        _ => agent.thought_bubble.clone(),
    });

    update!(agent {
        current_room: next_room.clone(),
        status: input.status.clone(),
        current_task: next_task.clone(),
        progress: next_progress,
        thought_bubble: next_thought,
        is_manager: next_manager,
    })
    .await?;

    let message = if previous_room != next_room {
        format!(
            "{} berpindah ke {} ({}) — {} ({}%)",
            agent.name,
            persona::room_label(&next_room),
            persona::status_label(&input.status),
            next_task,
            next_progress
        )
    } else {
        format!(
            "{} berstatus {} — {} ({}%)",
            agent.name,
            persona::status_label(&input.status),
            next_task,
            next_progress
        )
    };

    let log = create!(ActivityLog {
        agent_slug: agent.slug.clone(),
        event_type: "status_changed",
        from_room: Some(previous_room),
        to_room: Some(next_room),
        status: agent.status.clone(),
        progress: agent.progress,
        message,
    })
    .await?;

    hub.emit("agent_updated", json!({ "agent": &agent }));
    hub.emit("log_added", json!({ "log": &log }));

    Ok(Json(json!({
        "ok": true,
        "agent": agent,
        "log": log,
    })))
}

pub async fn toggle_meeting(
    hub: Inject<OfficeHub>,
    Valid(input): Valid<ToggleMeetingInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    let agents = Agent::query()
        .order_by(Agent::is_manager.desc())
        .order_by(Agent::id.asc())
        .get()
        .await?;

    let mut updated_agents = Vec::with_capacity(agents.len());

    for mut agent in agents {
        let target_room = if input.active {
            "command".to_owned()
        } else {
            agent.home_room.clone()
        };
        let next_thought = if input.active {
            "Menuju Command & Meeting...".to_owned()
        } else {
            agent.current_task.clone()
        };

        update!(agent {
            current_room: target_room,
            thought_bubble: next_thought,
        })
        .await?;

        updated_agents.push(agent);
    }

    let summary = if input.active {
        Some(persona::build_meeting_summary(&updated_agents))
    } else {
        None
    };

    hub.set_meeting(input.active, summary.clone()).await;

    let log_message = if input.active {
        "Panggil Meeting diaktifkan: seluruh agent berkumpul di Command & Meeting.".to_owned()
    } else {
        "Meeting selesai: seluruh agent kembali ke zona kerja masing-masing.".to_owned()
    };

    let lead_slug = updated_agents
        .first()
        .map(|a| a.slug.clone())
        .unwrap_or_else(|| "system".to_owned());

    let log = create!(ActivityLog {
        agent_slug: lead_slug,
        event_type: if input.active { "meeting_called" } else { "meeting_ended" },
        from_room: None::<String>,
        to_room: Some("command".to_owned()),
        status: "working",
        progress: 100,
        message: log_message,
    })
    .await?;

    for agent in &updated_agents {
        hub.emit("agent_updated", json!({ "agent": agent }));
    }
    hub.emit(
        "meeting_toggled",
        json!({
            "active": input.active,
            "summary": summary,
            "agents": updated_agents,
        }),
    );
    hub.emit("log_added", json!({ "log": &log }));

    Ok(Json(json!({
        "ok": true,
        "meeting_active": input.active,
        "summary": summary,
        "agents": updated_agents,
        "log": log,
    })))
}

pub async fn system_version(
    hub: Inject<OfficeHub>,
    voffice: Section<VirtualOffice>,
) -> Json<serde_json::Value> {
    if let Some(cached) = hub.cached_release().await {
        let update_available = is_newer_version(CURRENT_VERSION, &cached.latest_version);
        return Json(json!({
            "ok": true,
            "current_version": CURRENT_VERSION,
            "latest_version": cached.latest_version,
            "update_available": update_available,
            "release_url": cached.release_url,
            "github_repo": voffice.github_repo,
        }));
    }

    let api_url = format!(
        "https://api.github.com/repos/{}/releases/latest",
        voffice.github_repo.trim()
    );

    if let Ok(resp) = client::get(&api_url)
        .header("user-agent", "ai-virtual-office-updater")
        .timeout(3.seconds())
        .await
        && resp.successful()
        && let Ok(payload) = resp.json::<serde_json::Value>()
        && let Some(tag) = payload["tag_name"].as_str()
    {
        let url = payload["html_url"]
            .as_str()
            .unwrap_or("https://github.com/zieru/muse-virtual-office/releases")
            .to_owned();
        let cached = hub.set_cached_release(tag.to_owned(), url).await;
        let update_available = is_newer_version(CURRENT_VERSION, &cached.latest_version);
        return Json(json!({
            "ok": true,
            "current_version": CURRENT_VERSION,
            "latest_version": cached.latest_version,
            "update_available": update_available,
            "release_url": cached.release_url,
            "github_repo": voffice.github_repo,
        }));
    }

    Json(json!({
        "ok": true,
        "current_version": CURRENT_VERSION,
        "latest_version": CURRENT_VERSION,
        "update_available": false,
        "release_url": format!("https://github.com/{}/releases", voffice.github_repo),
        "github_repo": voffice.github_repo,
    }))
}

pub async fn demote_other_managers(except_slug: &str) -> laravel::Result<()> {
    let existing = Agent::query()
        .filter(Agent::is_manager.eq(true) & Agent::slug.ne(except_slug))
        .get()
        .await?;
    for mut other in existing {
        update!(other { is_manager: false }).await?;
    }
    Ok(())
}

fn is_newer_version(current: &str, latest: &str) -> bool {
    let parse = |s: &str| -> Vec<u64> {
        s.trim_start_matches('v')
            .split('.')
            .filter_map(|p| p.parse::<u64>().ok())
            .collect()
    };
    parse(latest) > parse(current)
}
