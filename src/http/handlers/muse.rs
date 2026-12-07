use laravel::model::{create, update};
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::office::demote_other_managers;
use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona};

#[laravel::input]
#[validate(anyone)]
pub struct AgentEventInput {
    #[transform(lowercase)]
    #[validate(required, alpha_dash, max_length(64))]
    pub agent: String,
    #[validate(max_length(120))]
    pub name: Option<String>,
    #[validate(max_length(160))]
    pub role: Option<String>,
    pub jobdescs: Option<Vec<String>>,
    pub is_manager: Option<bool>,
    #[validate(max_length(24))]
    pub avatar_color: Option<String>,
    #[transform(lowercase)]
    pub room: Option<String>,
    #[transform(lowercase)]
    #[validate(one_of("working", "idle", "need_approval", "offline"))]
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
pub struct AgentReplyInput {
    #[transform(lowercase)]
    #[validate(required, alpha_dash, max_length(64))]
    pub agent: String,
    #[validate(required, max_length(4000))]
    pub message: String,
    pub in_reply_to: Option<i64>,
}

#[laravel::query]
pub struct InboxQuery {
    pub agent: Option<String>,
}

pub async fn ingest_event(
    hub: Inject<OfficeHub>,
    Valid(input): Valid<AgentEventInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    hub.touch_agent_heartbeat(&input.agent);

    if input.is_manager == Some(true) {
        demote_other_managers(&input.agent, &hub).await?;
    }

    let cleaned_jobdescs = input
        .jobdescs
        .as_ref()
        .map(|list| persona::clean_jobdescs(list));

    let mut agent = match Agent::first_where(Agent::slug.eq(input.agent.as_str())).await? {
        Some(mut existing) => {
            let from_room = existing.current_room.clone();
            let to_room = input
                .room
                .as_deref()
                .map(persona::normalize_room)
                .unwrap_or_else(|| existing.current_room.clone());
            let next_manager = input.is_manager.unwrap_or(existing.is_manager);
            let next_name = input.name.unwrap_or_else(|| existing.name.clone());
            let next_jobdescs_str = match &cleaned_jobdescs {
                Some(list) => persona::encode_jobdescs(list),
                None => existing.jobdescs.clone(),
            };
            let next_role = match input.role.filter(|r| !r.trim().is_empty()) {
                Some(r) => r,
                None => match &cleaned_jobdescs {
                    Some(list) if !list.is_empty() => persona::role_from_jobdescs(list, next_manager),
                    _ => existing.role.clone(),
                },
            };
            let next_status = input.status.unwrap_or_else(|| existing.status.clone());
            let next_task = input.task.unwrap_or_else(|| existing.current_task.clone());
            let next_progress = input.progress.unwrap_or(existing.progress).clamp(0, 100);
            let next_thought = input.thought.unwrap_or_else(|| next_task.clone());
            let next_color = input
                .avatar_color
                .unwrap_or_else(|| existing.avatar_color.clone());

            update!(existing {
                name: next_name,
                role: next_role,
                jobdescs: next_jobdescs_str,
                current_room: to_room.clone(),
                status: next_status.clone(),
                current_task: next_task.clone(),
                progress: next_progress,
                thought_bubble: next_thought,
                is_manager: next_manager,
                avatar_color: next_color,
            })
            .await?;

            (existing, Some(from_room))
        }
        None => {
            let is_manager = input.is_manager.unwrap_or(false);
            let default_room = if is_manager { "command" } else { "ops" };
            let to_room = input
                .room
                .as_deref()
                .map(persona::normalize_room)
                .unwrap_or_else(|| default_room.to_owned());
            let name = input.name.unwrap_or_else(|| input.agent.clone());
            let jobdesc_list = cleaned_jobdescs.unwrap_or_else(|| {
                input
                    .role
                    .as_deref()
                    .filter(|r| !r.trim().is_empty())
                    .map(|r| vec![r.trim().to_owned()])
                    .unwrap_or_default()
            });
            let jobdescs_str = persona::encode_jobdescs(&jobdesc_list);
            let role = input
                .role
                .filter(|r| !r.trim().is_empty())
                .unwrap_or_else(|| persona::role_from_jobdescs(&jobdesc_list, is_manager));
            let status = input.status.unwrap_or_else(|| "working".to_owned());
            let task = input
                .task
                .unwrap_or_else(|| format!("{name} aktif mengerjakan tugas"));
            let progress = input.progress.unwrap_or(10).clamp(0, 100);
            let thought = input.thought.unwrap_or_else(|| task.clone());
            let color = input
                .avatar_color
                .unwrap_or_else(|| persona::pick_color(&input.agent).to_owned());

            let created = create!(Agent {
                slug: input.agent.clone(),
                name,
                role,
                jobdescs: jobdescs_str,
                home_room: to_room.clone(),
                current_room: to_room.clone(),
                status,
                current_task: task,
                progress,
                thought_bubble: thought,
                is_manager,
                avatar_color: color,
            })
            .await?;

            (created, None)
        }
    };

    let (agent, from_room) = (&mut agent.0, agent.1);

    let log_message = input.log.unwrap_or_else(|| {
        format!(
            "{} di {} — {} ({}%)",
            agent.name,
            persona::room_label(&agent.current_room),
            agent.current_task,
            agent.progress
        )
    });
    let event_type = input.event_type.unwrap_or_else(|| "agent_event".to_owned());

    let log = create!(ActivityLog {
        agent_slug: agent.slug.clone(),
        event_type,
        from_room,
        to_room: Some(agent.current_room.clone()),
        status: agent.status.clone(),
        progress: agent.progress,
        message: log_message,
    })
    .await?;

    let agent_json = persona::agent_to_json(agent);
    hub.emit("agent_updated", json!({ "agent": &agent_json }));
    hub.emit("log_added", json!({ "log": &log }));

    Ok(Json(json!({
        "ok": true,
        "agent": agent_json,
        "log": log,
    })))
}

pub async fn poll_inbox(
    Query(query): Query<InboxQuery>,
    hub: Inject<OfficeHub>,
) -> laravel::Result<Json<serde_json::Value>> {
    let filter_slug = query
        .agent
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(|s| s.to_lowercase());

    if let Some(slug) = filter_slug.as_deref() {
        hub.touch_agent_heartbeat(slug);
    }

    let pending = if let Some(slug) = filter_slug.as_deref() {
        ChatMessage::query()
            .filter(
                ChatMessage::sender.eq("user")
                    & ChatMessage::reply_status.eq("pending")
                    & ChatMessage::agent_slug.eq(slug),
            )
            .order_by(ChatMessage::id.asc())
            .limit(20)
            .get()
            .await?
    } else {
        ChatMessage::query()
            .filter(ChatMessage::sender.eq("user") & ChatMessage::reply_status.eq("pending"))
            .order_by(ChatMessage::id.asc())
            .limit(20)
            .get()
            .await?
    };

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
            "jobdescs": persona::parse_jobdescs(&agent.jobdescs),
            "is_manager": agent.is_manager,
            "current_room": agent.current_room,
            "status": agent.status,
            "current_task": agent.current_task,
            "progress": agent.progress,
            "system_prompt": persona::system_prompt_for(agent, &agents),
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
    Valid(input): Valid<AgentReplyInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    hub.touch_agent_heartbeat(&input.agent);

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
