use laravel::config::Section;
use laravel::http::{Next, Request, Response, middleware};
use laravel::prelude::*;
use serde_json::json;

use crate::config::services::VirtualOffice;

#[middleware]
pub async fn verify_voffice_key(
    voffice: Section<VirtualOffice>,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    let expected = voffice.api_key.trim();

    let bearer = request
        .header("authorization")
        .and_then(|value| value.strip_prefix("Bearer ").or_else(|| value.strip_prefix("bearer ")))
        .map(str::trim);

    let header_key = request.header("x-voffice-key").map(str::trim);

    let authorized = !expected.is_empty() && (bearer == Some(expected) || header_key == Some(expected));

    if !authorized {
        return Ok((
            StatusCode::UNAUTHORIZED,
            Json(json!({
                "ok": false,
                "message": "Unauthorized: invalid or missing Virtual Office API key"
            })),
        )
            .into_response());
    }

    Ok(next.run(request).await)
}
