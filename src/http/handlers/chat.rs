use std::time::Duration;

use laravel::config::Section;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::prelude::*;
use serde_json::json;

use crate::config::services::VirtualOffice;
use crate::models::{ActivityLog, Agent, ChatMessage};
use crate::services::{OfficeHub, persona, seeder};

#[laravel::input]
#[validate(anyone)]
pub struct SendChatInput {
    #[validate(required, max_length(2000))]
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
    seeder::ensure_seeded().await?;

    let agent = Agent::first_where(Agent::slug.eq(slug.as_str()))
        .await?
        .or_abort(404)?;

    let sender_name = input
        .sender_name
        .filter(|name| !name.trim().is_empty())
        .unwrap_or_else(|| "Anda".to_owned());

    let mut user_msg = create!(ChatMessage {
        agent_slug: agent.slug.clone(),
        sender: "user",
        sender_name,
        message: input.message.clone(),
        reply_status: "pending",
        in_reply_to: None::<i64>,
    })
    .await?;

    hub.emit("chat_message", json!({ "message": &user_msg }));

    // When the Muse VM outbound bridge is active, briefly wait for a live Muse VM reply first...
    if hub.is_muse_bridge_online() && voffice.chat_handoff_ms > 0 {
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
                "source": "muse_vm",
                "user_message": refreshed,
                "agent_reply": reply,
            })));
        }
    }

    let (reply_text, source) = match try_gateway_reply(&voffice, &agent, &input.message).await {
        Some(text) => (text, "muse_gateway"),
        None => {
            let all_agents = Agent::query().order_by(Agent::id.asc()).get().await?;
            let recent_logs = ActivityLog::query()
                .filter(ActivityLog::agent_slug.eq(agent.slug.as_str()))
                .order_by(ActivityLog::id.desc())
                .limit(5)
                .get()
                .await?;
            (
                persona::build_reply(&agent, &input.message, &all_agents, &recent_logs),
                "persona_fallback",
            )
        }
    };

    update!(user_msg {
        reply_status: "auto",
    })
    .await?;

    let agent_reply = create!(ChatMessage {
        agent_slug: agent.slug.clone(),
        sender: "agent",
        sender_name: agent.name.clone(),
        message: reply_text,
        reply_status: "answered",
        in_reply_to: Some(user_msg.id),
    })
    .await?;

    hub.emit("chat_message", json!({ "message": &agent_reply }));

    Ok(Json(json!({
        "ok": true,
        "source": source,
        "user_message": user_msg,
        "agent_reply": agent_reply,
    })))
}

async fn try_gateway_reply(
    voffice: &VirtualOffice,
    agent: &Agent,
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
                { "role": "system", "content": persona::system_prompt_for(agent) },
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
