use laravel::http::middleware::Timeout;
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::{chat, muse, office};
use crate::http::middleware::verify_voffice_key;
use crate::services::updater;

pub fn routes(route: &mut Router) {
    route.get("/version", async || {
        Json(json!({
            "laravel": laravel::VERSION,
            "app": "ai-virtual-office",
            "version": updater::CURRENT_VERSION,
        }))
    });
    route.get("/system/version", office::system_version);
    route.post("/system/update", office::trigger_update);
    route.get("/state", office::state);
    route.get("/stream", office::stream).middleware(Timeout::none());

    route.post("/agents", office::create_agent);
    route.patch("/agents/{slug}", office::update_agent);
    route.delete("/agents/{slug}", office::delete_agent);
    route.post("/agents/{slug}/status", office::update_status);
    route.post("/agents/{slug}/chat", chat::send_message);
    route.post("/meeting", office::toggle_meeting);

    // Primary generic AI Agent API
    route
        .prefix("/agent")
        .middleware(verify_voffice_key)
        .group(|route| {
            route.post("/event", muse::ingest_event);
            route.get("/inbox", muse::poll_inbox);
            route.post("/reply", muse::post_reply);
        });

    // Backward-compatible aliases
    route
        .prefix("/muse")
        .middleware(verify_voffice_key)
        .group(|route| {
            route.post("/event", muse::ingest_event);
            route.get("/inbox", muse::poll_inbox);
            route.post("/reply", muse::post_reply);
        });
}
