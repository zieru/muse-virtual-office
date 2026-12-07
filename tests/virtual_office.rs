use laravel::testing::prelude::*;

#[laravel::test]
async fn virtual_office_ui_renders_isometric_canvas_without_webgl_or_muse(app: Application) {
    app.get("/")
        .await
        .assert_ok()
        .assert_see("AI VIRTUAL OFFICE")
        .assert_see("iso-canvas")
        .assert_see("Live Work Feed")
        .assert_see("Edit Jobdesc")
        .assert_see("Fullscreen")
        .assert_dont_see("three.min.js")
        .assert_dont_see("WebGLRenderer")
        .assert_dont_see("MUSE VIRTUAL OFFICE");

    app.get("/virtual-office.html")
        .await
        .assert_ok()
        .assert_see("Command & Meeting")
        .assert_see("Research & Analysis");
}

#[laravel::test]
async fn state_endpoint_starts_empty_without_fictional_agents(app: Application) {
    let res = app.get("/api/state").await;

    res.assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("version", "v0.3.0")
        .assert_json_count_at("agents", 0);
}

#[laravel::test]
async fn agent_event_registers_single_character_with_multi_jobdescs(app: Application) {
    app.post("/api/agent/event")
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
            "is_manager": true,
            "jobdescs": ["Arsitektur Sistem", "Orkestrasi Tim", "Code Review"],
            "room": "meeting",
            "status": "working",
            "progress": 40,
            "task": "Orkestrasi arsitektur v0.3.0",
            "thought": "Memecah tugas tim..."
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.slug", "architect-ai")
        .assert_json_path("agent.name", "Architect AI")
        .assert_json_path("agent.is_manager", true)
        .assert_json_path("agent.current_room", "command")
        .assert_json_count_at("agent.jobdescs", 3)
        .assert_json_path("agent.jobdescs.0", "Arsitektur Sistem")
        .assert_json_path("agent.jobdescs.1", "Orkestrasi Tim")
        .assert_json_path("agent.jobdescs.2", "Code Review");

    // Sending another manager demotes the previous manager
    app.post("/api/agent/event")
        .token("test-voffice-key")
        .json(json!({
            "agent": "lead-ops",
            "name": "Lead Ops",
            "is_manager": true,
            "jobdescs": ["Deploy Alpine", "Monitoring"],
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
async fn agents_crud_and_patch_multi_jobdesc_work(app: Application) {
    app.post("/api/agents")
        .json(json!({
            "slug": "coder-ai",
            "name": "Coder AI",
            "jobdescs": ["Backend Rust", "SQLite Migration"],
            "room": "operasional",
            "is_manager": false
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.slug", "coder-ai")
        .assert_json_path("agent.current_room", "ops")
        .assert_json_count_at("agent.jobdescs", 2);

    // Edit jobdescs to > 2 items and move room via PATCH
    app.patch("/api/agents/coder-ai")
        .json(json!({
            "name": "Coder AI Pro",
            "jobdescs": ["Backend Rust", "DevOps Alpine", "Security Audit"],
            "room": "riset",
            "is_manager": true
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.name", "Coder AI Pro")
        .assert_json_path("agent.is_manager", true)
        .assert_json_path("agent.current_room", "riset")
        .assert_json_count_at("agent.jobdescs", 3)
        .assert_json_path("agent.jobdescs.2", "Security Audit");

    app.get("/api/state")
        .await
        .assert_ok()
        .assert_json_count_at("agents", 1)
        .assert_json_count_at("agents.0.jobdescs", 3);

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
            "jobdescs": ["Riset Web", "Benchmark"],
            "room": "riset"
        }))
        .await
        .assert_ok();

    app.post("/api/agents")
        .json(json!({
            "slug": "ops-ai",
            "name": "Ops AI",
            "jobdescs": ["Deploy"],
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
async fn command_queue_inbox_includes_team_jobdescs_for_manager(app: Application) {
    app.post("/api/agents")
        .json(json!({
            "slug": "architect-ai",
            "name": "Architect AI",
            "jobdescs": ["Koordinasi Tim", "Arsitektur"],
            "is_manager": true,
            "room": "command"
        }))
        .await
        .assert_ok();

    app.post("/api/agents")
        .json(json!({
            "slug": "research-ai",
            "name": "Research AI",
            "jobdescs": ["Deep Research", "Competitor Analysis"],
            "room": "riset"
        }))
        .await
        .assert_ok();

    let chat_res = app
        .post("/api/agents/architect-ai/chat")
        .json(json!({
            "message": "Tolong delegasikan riset benchmark"
        }))
        .await;

    chat_res
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("source", "queued")
        .assert_json_path("user_message.reply_status", "pending");

    let inbox_res = app
        .get("/api/agent/inbox?agent=architect-ai")
        .token("test-voffice-key")
        .await;

    inbox_res
        .assert_ok()
        .assert_json_count_at("pending", 1)
        .assert_json_count_at("pending.0.jobdescs", 2)
        .assert_json_path("pending.0.user_message", "Tolong delegasikan riset benchmark");

    let inbox_json = inbox_res.json();
    let prompt = inbox_json["pending"][0]["system_prompt"].as_str().unwrap();
    assert!(prompt.contains("Deep Research"));
    assert!(prompt.contains("Competitor Analysis"));

    let msg_id = inbox_json["pending"][0]["message_id"].as_i64().unwrap();
    app.post("/api/agent/reply")
        .token("test-voffice-key")
        .json(json!({
            "agent": "architect-ai",
            "in_reply_to": msg_id,
            "message": "Siap, Research AI ditugaskan untuk benchmark."
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true);
}

#[laravel::test]
async fn system_version_endpoint_returns_current_version_and_self_update_flag(app: Application) {
    app.get("/api/system/version")
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("current_version", "v0.3.0")
        .assert_json_path("can_self_update", true);
}
