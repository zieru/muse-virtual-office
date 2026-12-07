use laravel::model::model;
use laravel::time::Timestamp;

#[model(route_key = "slug")]
pub struct Agent {
    pub id: i64,
    pub slug: String,
    pub name: String,
    pub role: String,
    pub home_room: String,
    pub current_room: String,
    pub status: String,
    pub current_task: String,
    pub progress: i64,
    pub thought_bubble: String,
    #[default]
    pub is_manager: bool,
    #[default]
    pub avatar_color: String,
    #[default]
    pub jobdescs: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
