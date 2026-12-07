use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::json;

use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona, seeder};

#[laravel::input]
#[validate(anyone)]
pub struct MuseEventInput {
    #[transform(lowercase)]
    #[validate(required, one_of("rina", "bima", "muse"))]
    pub agent: String,
    #[transform(lowercase)]
    pub room: Option<String>,
    #[transform(lowercase)]
    pub status: Option<String>,
    #[validate(max_length(240))]
    pub task: Option<String>,
    #[validate(min_value(0), max_value(100))]
    pub progress: Option<i64>,
    #[validate(max_length(240))]
    pub thought: Option<String>,
    #[validate(max_length(1000))]
    pub log: Option<String>,
    #[validate(max_length(64))]
    pub event_type: Option<String>,
}

#[laravel::input]
#[validate(anyone)]
pub struct MuseReplyInput {
    #[transform(lowercase)]
    #[validate(required, one_of("rina", "bima", "muse"))]
    pub agent: String,
    #[validate(required, max_length(4000))]
    pub message: String,
    pub in_reply_to: Option<i64>,
}

pub async fn ingest_event(
    hub: Inject<OfficeHub>,
    Valid(input): Valid<MuseEventInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    hub.touch_muse_heartbeat();
    seeder::ensure_seeded().await?;

    if let Some(room) = input.room.as_deref()
        && !matches!(room, "riset" | "bizdev" | "operasional" | "meeting")
    {
        invalid!(room => "Ruangan harus salah satu dari: riset, bizdev, operasional, meeting.");
    }

    if let Some(status) = input.status.as_deref()
        && !matches!(status, "working" | "idle" | "need_approval")
    {
        invalid!(status => "Status harus salah satu dari: working, idle, need_approval.");
    }

    let mut agent = Agent::first_where(Agent::slug.eq(input.agent.as_str()))
        .await?
        .or_abort(404)?;

    let from_room = agent.current_room.clone();
    let to_room = input.room.unwrap_or_else(|| agent.current_room.clone());
    let next_status = input.status.unwrap_or_else(|| agent.status.clone());
    let next_task = input.task.unwrap_or_else(|| agent.current_task.clone());
    let next_progress = input.progress.unwrap_or(agent.progress).clamp(0, 100);
    let next_thought = input.thought.unwrap_or_else(|| next_task.clone());

    update!(agent {
        current_room: to_room.clone(),
        status: next_status.clone(),
        current_task: next_task.clone(),
        progress: next_progress,
        thought_bubble: next_thought,
    })
    .await?;

    let log_message = input.log.unwrap_or_else(|| {
        format!(
            "{} di {} — {} ({}%)",
            agent.name,
            persona::room_label(&to_room),
            next_task,
            next_progress
        )
    });
    let event_type = input.event_type.unwrap_or_else(|| "muse_event".to_owned());

    let log = create!(ActivityLog {
        agent_slug: agent.slug.clone(),
        event_type,
        from_room: Some(from_room),
        to_room: Some(to_room),
        status: next_status,
        progress: next_progress,
        message: log_message,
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

pub async fn poll_inbox(hub: Inject<OfficeHub>) -> laravel::Result<Json<serde_json::Value>> {
    hub.touch_muse_heartbeat();
    seeder::ensure_seeded().await?;

    let pending = ChatMessage::query()
        .filter(ChatMessage::sender.eq("user") & ChatMessage::reply_status.eq("pending"))
        .order_by(ChatMessage::id.asc())
        .limit(20)
        .get()
        .await?;

    let agents = Agent::query().order_by(Agent::id.asc()).get().await?;
    let mut items = Vec::with_capacity(pending.len());

    for msg in pending {
        let Some(agent) = agents.iter().find(|a| a.slug == msg.agent_slug) else {
            continue;
        };
        let recent_logs = ActivityLog::query()
            .filter(ActivityLog::agent_slug.eq(agent.slug.as_str()))
            .order_by(ActivityLog::id.desc())
            .limit(5)
            .get()
            .await?;

        items.push(json!({
            "message_id": msg.id,
            "agent": agent.slug,
            "agent_name": agent.name,
            "agent_role": agent.role,
            "current_room": agent.current_room,
            "status": agent.status,
            "current_task": agent.current_task,
            "progress": agent.progress,
            "system_prompt": persona::system_prompt_for(agent),
            "user_message": msg.message,
            "sender_name": msg.sender_name,
            "recent_logs": recent_logs,
        }));
    }

    Ok(Json(json!({
        "ok": true,
        "pending": items,
    })))
}

pub async fn post_reply(
    hub: Inject<OfficeHub>,
    Valid(input): Valid<MuseReplyInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    hub.touch_muse_heartbeat();
    seeder::ensure_seeded().await?;

    let agent = Agent::first_where(Agent::slug.eq(input.agent.as_str()))
        .await?
        .or_abort(404)?;

    if let Some(reply_to_id) = input.in_reply_to
        && let Some(mut original) = ChatMessage::find(reply_to_id).await?
    {
        update!(original {
            reply_status: "answered",
        })
        .await?;
    }

    let reply = create!(ChatMessage {
        agent_slug: agent.slug.clone(),
        sender: "agent",
        sender_name: agent.name.clone(),
        message: input.message,
        reply_status: "answered",
        in_reply_to: input.in_reply_to,
    })
    .await?;

    if let Some(reply_to_id) = input.in_reply_to {
        hub.notify_reply(reply_to_id);
    }
    hub.emit("chat_message", json!({ "message": &reply }));

    Ok(Json(json!({
        "ok": true,
        "reply": reply,
    })))
}
