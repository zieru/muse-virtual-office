use laravel::model::model;
use laravel::time::Timestamp;

#[model]
pub struct ChatMessage {
    pub id: i64,
    pub agent_slug: String,
    pub sender: String,
    pub sender_name: String,
    pub message: String,
    pub reply_status: String,
    pub in_reply_to: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
