use std::time::Duration;

use laravel::config::Section;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::prelude::*;
use serde_json::json;

use crate::config::services::VirtualOffice;
use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona};

#[laravel::input]
#[validate(anyone)]
pub struct SendChatInput {
    #[validate(required, max_length(4000))]
    pub message: String,
    #[validate(max_length(80))]
    pub sender_name: Option<String>,
}

pub async fn send_message(
    Params(slug): Params<String>,
    hub: Inject<OfficeHub>,
    voffice: Section<VirtualOffice>,
    Valid(input): Valid<SendChatInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    let agent = Agent::first_where(Agent::slug.eq(slug.as_str()))
        .await?
        .or_abort(404)?;

    let sender_name = input
        .sender_name
        .filter(|name| !name.trim().is_empty())
        .unwrap_or_else(|| "Commander".to_owned());

    let user_msg = create!(ChatMessage {
        agent_slug: agent.slug.clone(),
        sender: "user",
        sender_name,
        message: input.message.clone(),
        reply_status: "pending",
        in_reply_to: None::<i64>,
    })
    .await?;

    let log = create!(ActivityLog {
        agent_slug: agent.slug.clone(),
        event_type: "command_sent",
        from_room: None::<String>,
        to_room: Some(agent.current_room.clone()),
        status: agent.status.clone(),
        progress: agent.progress,
        message: format!("Command ke {}: \"{}\"", agent.name, truncate(&input.message, 80)),
    })
    .await?;

    hub.emit("chat_message", json!({ "message": &user_msg }));
    hub.emit("log_added", json!({ "log": &log }));

    // If this specific agent's outbound bridge is online, wait briefly for its live reply.
    if hub.is_agent_online(&agent.slug) && voffice.chat_handoff_ms > 0 {
        let notify = hub.register_waiter(user_msg.id);
        let _ = tokio::time::timeout(
            Duration::from_millis(voffice.chat_handoff_ms),
            notify.notified(),
        )
        .await;
        hub.clear_waiter(user_msg.id);

        if let Some(refreshed) = ChatMessage::find(user_msg.id).await?
            && refreshed.reply_status == "answered"
        {
            let reply = ChatMessage::query()
                .filter(ChatMessage::in_reply_to.eq(user_msg.id))
                .order_by(ChatMessage::id.desc())
                .first()
                .await?;

            return Ok(Json(json!({
                "ok": true,
                "source": "agent_live",
                "user_message": refreshed,
                "agent_reply": reply,
            })));
        }
    }

    // Optional OpenAI-compatible gateway fallback (if configured via MUSE_GATEWAY_URL)
    let all_agents = Agent::query().order_by(Agent::id.asc()).get().await?;
    if let Some(gateway_reply) = try_gateway_reply(&voffice, &agent, &all_agents, &input.message).await {
        let mut msg_mut = user_msg;
        update!(msg_mut { reply_status: "answered" }).await?;

        let agent_reply = create!(ChatMessage {
            agent_slug: agent.slug.clone(),
            sender: "agent",
            sender_name: agent.name.clone(),
            message: gateway_reply,
            reply_status: "answered",
            in_reply_to: Some(msg_mut.id),
        })
        .await?;

        hub.emit("chat_message", json!({ "message": &agent_reply }));
        return Ok(Json(json!({
            "ok": true,
            "source": "gateway",
            "user_message": msg_mut,
            "agent_reply": agent_reply,
        })));
    }

    // Keep reply_status = "pending" so the real AI agent picks it up on its next /api/agent/inbox poll!
    Ok(Json(json!({
        "ok": true,
        "source": "queued",
        "user_message": user_msg,
        "agent_reply": serde_json::Value::Null,
        "queued_note": format!(
            "Command #{} masuk antrean inbox untuk {}. Agent akan membalas otomatis saat polling /api/agent/inbox?agent={}.",
            user_msg.id, agent.name, agent.slug
        ),
    })))
}

async fn try_gateway_reply(
    voffice: &VirtualOffice,
    agent: &Agent,
    all_agents: &[Agent],
    user_message: &str,
) -> Option<String> {
    let url = voffice
        .gateway_url
        .as_deref()
        .map(str::trim)
        .filter(|url| !url.is_empty())?;

    let mut req = client::post(url)
        .timeout(5.seconds())
        .json(json!({
            "model": voffice.gateway_model,
            "messages": [
                { "role": "system", "content": persona::system_prompt_for(agent, all_agents) },
                { "role": "user", "content": user_message }
            ]
        }));

    if let Some(api_key) = voffice
        .gateway_api_key
        .as_deref()
        .map(str::trim)
        .filter(|key| !key.is_empty())
    {
        req = req.token(api_key);
    }

    let response = req.await.ok()?;
    if !response.successful() {
        return None;
    }

    let payload: serde_json::Value = response.json().ok()?;
    payload
        .pointer("/choices/0/message/content")
        .and_then(|value| value.as_str())
        .map(str::trim)
        .filter(|text| !text.is_empty())
        .map(ToOwned::to_owned)
}

fn truncate(s: &str, max: usize) -> String {
    if s.chars().count() <= max {
        s.to_owned()
    } else {
        let part: String = s.chars().take(max).collect();
        format!("{part}…")
    }
}
