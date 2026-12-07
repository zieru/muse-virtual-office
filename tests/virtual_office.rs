use laravel::testing::prelude::*;

#[laravel::test]
async fn virtual_office_ui_renders(app: Application) {
    app.get("/")
        .await
        .assert_ok()
        .assert_see("MUSE VIRTUAL OFFICE")
        .assert_see("Panggil Meeting");

    app.get("/virtual-office.html")
        .await
        .assert_ok()
        .assert_see("Ruang Business Development");
}

#[laravel::test]
async fn state_endpoint_seeds_three_default_agents(app: Application) {
    let res = app.get("/api/state").await;

    res.assert_ok()
        .assert_json_path("ok", true)
        .assert_json_count_at("agents", 3)
        .assert_json_path("agents.0.slug", "rina")
        .assert_json_path("agents.1.slug", "bima")
        .assert_json_path("agents.2.slug", "muse");
}

#[laravel::test]
async fn muse_event_requires_api_key_and_moves_agent(app: Application) {
    app.post("/api/muse/event")
        .json(json!({
            "agent": "bima",
            "room": "operasional",
            "progress": 90
        }))
        .await
        .assert_unauthorized();

    app.post("/api/muse/event")
        .token("wrong-key")
        .json(json!({
            "agent": "bima",
            "room": "operasional",
            "progress": 90
        }))
        .await
        .assert_unauthorized();

    app.post("/api/muse/event")
        .token("test-voffice-key")
        .json(json!({
            "agent": "bima",
            "room": "operasional",
            "status": "working",
            "progress": 92,
            "task": "Deploy script bounty monitor",
            "thought": "Deploying ke operasional..."
        }))
        .await
        .assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("agent.slug", "bima")
        .assert_json_path("agent.current_room", "operasional")
        .assert_json_path("agent.progress", 92);

    app.assert_database_has(
        "agents",
        json!({
            "slug": "bima",
            "current_room": "operasional",
            "progress": 92
        }),
    )
    .await;
}

#[laravel::test]
async fn agent_status_can_be_toggled_and_validated(app: Application) {
    app.post("/api/agents/bima/status")
        .json(json!({
            "status": "need_approval",
            "thought": "Menunggu acc budget bounty"
        }))
        .await
        .assert_ok()
        .assert_json_path("agent.status", "need_approval");

    app.post("/api/agents/bima/status")
        .json(json!({
            "status": "unknown_status"
        }))
        .await
        .assert_unprocessable();

    app.post("/api/agents/nobody/status")
        .json(json!({
            "status": "idle"
        }))
        .await
        .assert_not_found();
}

#[laravel::test]
async fn panggil_meeting_moves_all_agents_and_restores_home_rooms(app: Application) {
    let start = app
        .post("/api/meeting")
        .json(json!({ "active": true }))
        .await;

    start.assert_ok()
        .assert_json_path("meeting_active", true)
        .assert_json_path("agents.0.current_room", "meeting")
        .assert_json_path("agents.1.current_room", "meeting")
        .assert_json_path("agents.2.current_room", "meeting");

    let summary = start.json()["summary"]
        .as_str()
        .unwrap_or_default()
        .to_owned();
    assert!(summary.contains("Bima"));
    assert!(summary.contains("Rina"));

    app.post("/api/meeting")
        .json(json!({ "active": false }))
        .await
        .assert_ok()
        .assert_json_path("meeting_active", false)
        .assert_json_path("agents.0.current_room", "riset")
        .assert_json_path("agents.1.current_room", "bizdev")
        .assert_json_path("agents.2.current_room", "meeting");
}

#[laravel::test]
async fn live_chat_produces_persona_reply_and_supports_muse_bridge_inbox(app: Application) {
    let res = app
        .post("/api/agents/bima/chat")
        .json(json!({ "message": "Bagaimana progres bounty make.fun?" }))
        .await;

    res.assert_ok()
        .assert_json_path("ok", true)
        .assert_json_path("source", "persona_fallback")
        .assert_json_path("agent_reply.agent_slug", "bima");

    let reply_text = res.json()["agent_reply"]["message"]
        .as_str()
        .unwrap_or_default()
        .to_owned();
    assert!(reply_text.contains("make.fun"));

    // Verify Muse VM outbound bridge endpoints
    app.get("/api/muse/inbox")
        .token("test-voffice-key")
        .await
        .assert_ok()
        .assert_json_path("ok", true);

    app.post("/api/muse/reply")
        .token("test-voffice-key")
        .json(json!({
            "agent": "bima",
            "message": "Balasan langsung dari VM Muse untuk bounty make.fun!"
        }))
        .await
        .assert_ok()
        .assert_json_path("reply.sender", "agent")
        .assert_json_path("reply.agent_slug", "bima");
}
