use laravel::http::middleware::Timeout;
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::{chat, muse, office};
use crate::http::middleware::verify_voffice_key;

pub fn routes(route: &mut Router) {
    route.get("/version", async || Json(json!({ "laravel": laravel::VERSION, "app": "muse-virtual-office" })));
    route.get("/state", office::state);
    route.get("/stream", office::stream).middleware(Timeout::none());

    route.post("/agents/{slug}/status", office::update_status);
    route.post("/agents/{slug}/chat", chat::send_message);
    route.post("/meeting", office::toggle_meeting);

    route
        .prefix("/muse")
        .middleware(verify_voffice_key)
        .group(|route| {
            route.post("/event", muse::ingest_event);
            route.get("/inbox", muse::poll_inbox);
            route.post("/reply", muse::post_reply);
        });
}
