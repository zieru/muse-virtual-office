use laravel::model::model;
use laravel::time::Timestamp;

#[model]
pub struct ActivityLog {
    pub id: i64,
    pub agent_slug: String,
    pub event_type: String,
    pub from_room: Option<String>,
    pub to_room: Option<String>,
    pub status: String,
    pub progress: i64,
    pub message: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
