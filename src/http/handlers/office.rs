use std::collections::HashMap;

use laravel::http::sse::{Event, EventStream};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use laravel::view::Html;
use serde_json::json;
use tokio::sync::broadcast::error::RecvError;

use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona, seeder};

const EMBEDDED_OFFICE_HTML: &str = include_str!("../../../public/virtual-office.html");

#[laravel::input]
#[validate(anyone)]
pub struct UpdateAgentStatusInput {
    #[validate(required, one_of("working", "idle", "need_approval"))]
    pub status: String,
    pub room: Option<String>,
    #[validate(max_length(240))]
    pub task: Option<String>,
    #[validate(min_value(0), max_value(100))]
    pub progress: Option<i64>,
    #[validate(max_length(240))]
    pub thought: Option<String>,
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
    seeder::ensure_seeded().await?;

    let agents = Agent::query().order_by(Agent::id.asc()).get().await?;
    let logs = ActivityLog::query()
        .order_by(ActivityLog::id.desc())
        .limit(40)
        .get()
        .await?;

    let recent_chats = ChatMessage::query()
        .order_by(ChatMessage::id.desc())
        .limit(90)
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
        "agents": agents,
        "logs": logs,
        "chats": chats_by_agent,
        "meeting_active": hub.is_meeting_active(),
        "meeting_summary": hub.meeting_summary().await,
        "muse_bridge_online": hub.is_muse_bridge_online(),
    })))
}

pub async fn stream(hub: Inject<OfficeHub>) -> EventStream {
    let mut rx = hub.subscribe();
    let meeting_active = hub.is_meeting_active();
    let muse_bridge_online = hub.is_muse_bridge_online();

    EventStream::channel(async move |sse| {
        sse.send(Event::new(
            "connected",
            Json(json!({
                "ok": true,
                "meeting_active": meeting_active,
                "muse_bridge_online": muse_bridge_online,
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

pub async fn update_status(
    Params(slug): Params<String>,
    hub: Inject<OfficeHub>,
    Valid(input): Valid<UpdateAgentStatusInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    seeder::ensure_seeded().await?;

    let mut agent = Agent::first_where(Agent::slug.eq(slug.as_str()))
        .await?
        .or_abort(404)?;

    if let Some(room) = input.room.as_deref()
        && !matches!(room, "riset" | "bizdev" | "operasional" | "meeting")
    {
        invalid!(room => "Ruangan harus salah satu dari: riset, bizdev, operasional, meeting.");
    }

    let previous_room = agent.current_room.clone();
    let next_room = input.room.unwrap_or_else(|| agent.current_room.clone());
    let next_task = input.task.unwrap_or_else(|| agent.current_task.clone());
    let next_progress = input.progress.unwrap_or(agent.progress);
    let next_thought = input.thought.unwrap_or_else(|| match input.status.as_str() {
        "idle" => "Standby sebentar...".to_owned(),
        "need_approval" => "Butuh approval Anda!".to_owned(),
        _ => agent.thought_bubble.clone(),
    });

    update!(agent {
        current_room: next_room.clone(),
        status: input.status.clone(),
        current_task: next_task.clone(),
        progress: next_progress,
        thought_bubble: next_thought,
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
            "{} mengubah status ke {} — {} ({}%)",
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
    seeder::ensure_seeded().await?;

    let agents = Agent::query().order_by(Agent::id.asc()).get().await?;
    let mut updated_agents = Vec::with_capacity(agents.len());

    for mut agent in agents {
        let target_room = if input.active {
            "meeting".to_owned()
        } else {
            agent.home_room.clone()
        };
        let next_thought = if input.active {
            "Menuju Ruang Meeting...".to_owned()
        } else {
            match agent.slug.as_str() {
                "rina" => "Riset tren AI...".to_owned(),
                "bima" => "Hunting bounty make.fun".to_owned(),
                _ => "Koordinasi tim".to_owned(),
            }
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
        "Panggil Meeting diaktifkan: Rina, Bima, dan Manager Muse berkumpul di Ruang Meeting."
            .to_owned()
    } else {
        "Meeting selesai: seluruh agen kembali ke meja kerja masing-masing.".to_owned()
    };

    let log = create!(ActivityLog {
        agent_slug: "muse",
        event_type: if input.active { "meeting_called" } else { "meeting_ended" },
        from_room: None::<String>,
        to_room: Some("meeting".to_owned()),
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
