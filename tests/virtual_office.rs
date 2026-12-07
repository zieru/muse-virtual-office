use laravel::testing::prelude::*;

#[laravel::test]
async fn virtual_office_ui_renders(app: Application) {
    app.get("/")
        .await
        .assert_ok()
        .assert_see("Virtual Office")
        .assert_see("Live Work Feed")
        .assert_see("Fullscreen")
        .assert_dont_see("MUSE VIRTUAL OFFICE");

    app.get("/virtual-office.html")
        .await
        .assert_ok()
        .assert_see("Command & Meeting");
}

#[laravel::test]
async fn state_endpoint_starts_empty_without_fictional_agents(app: Application) {
    let res = app.get("/api/state").await;

    res.assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("version", "v0.2.0")
        .assert_json_count_at("agents", 0);
}

#[laravel::test]
async fn agent_event_requires_api_key_and_auto_registers_agent(app: Application) {
    app.post("/api/agent/event")
        .json(json!({
            "agent": "architect-ai",
            "room": "command",
            "progress": 50
        }))
        .await
        .assert_unauthorized();

    app.post("/api/agent/event")
        .token("wrong-key")
        .json(json!({
            "agent": "architect-ai",
            "room": "command",
            "progress": 50
        }))
        .await
        .assert_unauthorized();

    app.post("/api/agent/event")
        .token("test-voffice-key")
        .json(json!({
            "agent": "architect-ai",
            "name": "Architect AI",
            "role": "Engineering Manager",
            "is_manager": true,
            "room": "meeting",
            "status": "working",
            "progress": 40,
            "task": "Orkestrasi arsitektur v0.2.0",
            "thought": "Memecah tugas tim...",
            "log": "Architect AI aktif di Command Room"
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.slug", "architect-ai")
        .assert_json_path("agent.name", "Architect AI")
        .assert_json_path("agent.is_manager", true)
        .assert_json_path("agent.current_room", "command")
        .assert_json_path("agent.progress", 40);

    // Registering a second agent with is_manager=true demotes the previous manager
    app.post("/api/agent/event")
        .token("test-voffice-key")
        .json(json!({
            "agent": "lead-ops",
            "name": "Lead Ops",
            "role": "Ops Manager",
            "is_manager": true,
            "room": "ops",
            "status": "working",
            "progress": 60
        }))
        .await
        .assert_ok()
        .assert_json_path("agent.is_manager", true);

    app.assert_database_has(
        "agents",
        json!({
            "slug": "architect-ai",
            "is_manager": false
        }),
    )
    .await;
}

#[laravel::test]
async fn agents_crud_and_status_update_work(app: Application) {
    app.post("/api/agents")
        .json(json!({
            "slug": "coder-ai",
            "name": "Coder AI",
            "role": "Rust Engineer",
            "room": "operasional",
            "is_manager": false
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.slug", "coder-ai")
        .assert_json_path("agent.current_room", "ops");

    app.post("/api/agents/coder-ai/status")
        .json(json!({
            "status": "need_approval",
            "thought": "Butuh approval deploy produksi"
        }))
        .await
        .assert_ok()
        .assert_json_path("agent.status", "need_approval");

    app.post("/api/agents/coder-ai/status")
        .json(json!({
            "status": "unknown_status"
        }))
        .await
        .assert_unprocessable();

    app.delete("/api/agents/coder-ai")
        .await
        .assert_ok()
        .assert_json_path("ok", true);

    app.get("/api/state")
        .await
        .assert_ok()
        .assert_json_count_at("agents", 0);
}

#[laravel::test]
async fn meeting_toggle_moves_all_agents_to_command_and_back(app: Application) {
    app.post("/api/agents")
        .json(json!({
            "slug": "research-ai",
            "name": "Research AI",
            "room": "riset"
        }))
        .await
        .assert_ok();

    app.post("/api/agents")
        .json(json!({
            "slug": "ops-ai",
            "name": "Ops AI",
            "room": "ops"
        }))
        .await
        .assert_ok();

    app.post("/api/meeting")
        .json(json!({ "active": true }))
        .await
        .assert_ok()
        .assert_json_path("meeting_active", true);

    app.assert_database_has(
        "agents",
        json!({ "slug": "research-ai", "current_room": "command" }),
    )
    .await;

    app.post("/api/meeting")
        .json(json!({ "active": false }))
        .await
        .assert_ok()
        .assert_json_path("meeting_active", false);

    app.assert_database_has(
        "agents",
        json!({ "slug": "research-ai", "current_room": "riset" }),
    )
    .await;
}

#[laravel::test]
async fn command_queue_inbox_filter_and_reply_roundtrip(app: Application) {
    app.post("/api/agents")
        .json(json!({
            "slug": "architect-ai",
            "name": "Architect AI",
            "role": "Engineering Manager",
            "is_manager": true,
            "room": "command"
        }))
        .await
        .assert_ok();

    app.post("/api/agents")
        .json(json!({
            "slug": "research-ai",
            "name": "Research AI",
            "role": "Analyst",
            "room": "riset"
        }))
        .await
        .assert_ok();

    let chat_res = app
        .post("/api/agents/architect-ai/chat")
        .json(json!({
            "message": "Prioritaskan rilis v0.2.0"
        }))
        .await;

    chat_res
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("source", "queued")
        .assert_json_path("user_message.reply_status", "pending");

    // Other agent inbox should be empty
    app.get("/api/agent/inbox?agent=research-ai")
        .token("test-voffice-key")
        .await
        .assert_ok()
        .assert_json_count_at("pending", 0);

    // Target agent inbox has the queued command
    let inbox_res = app
        .get("/api/agent/inbox?agent=architect-ai")
        .token("test-voffice-key")
        .await;

    inbox_res
        .assert_ok()
        .assert_json_count_at("pending", 1)
        .assert_json_path("pending.0.user_message", "Prioritaskan rilis v0.2.0");

    let inbox_json = inbox_res.json();
    let msg_id = inbox_json["pending"][0]["message_id"].as_i64().unwrap();

    app.post("/api/agent/reply")
        .token("test-voffice-key")
        .json(json!({
            "agent": "architect-ai",
            "in_reply_to": msg_id,
            "message": "Siap, rilis v0.2.0 sedang diprioritaskan oleh tim."
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true);

    app.get("/api/agent/inbox?agent=architect-ai")
        .token("test-voffice-key")
        .await
        .assert_ok()
        .assert_json_count_at("pending", 0);
}

#[laravel::test]
async fn system_version_endpoint_returns_current_version(app: Application) {
    app.get("/api/system/version")
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("current_version", "v0.2.0");
}
