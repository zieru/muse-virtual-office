use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{SystemTime, UNIX_EPOCH};

use serde::Serialize;
use serde_json::Value;
use tokio::sync::{Notify, RwLock, broadcast};

#[derive(Debug, Clone, Serialize)]
pub struct OfficeEvent {
    pub kind: String,
    pub data: Value,
}

#[derive(Debug, Clone, Serialize)]
pub struct ReleaseInfo {
    pub latest_version: String,
    pub release_url: String,
    pub checked_at_ms: i64,
}

pub struct OfficeHub {
    tx: broadcast::Sender<OfficeEvent>,
    meeting_active: AtomicBool,
    meeting_summary: RwLock<Option<String>>,
    agent_heartbeats_ms: Mutex<HashMap<String, i64>>,
    reply_waiters: Mutex<HashMap<i64, Arc<Notify>>>,
    release_cache: RwLock<Option<ReleaseInfo>>,
    updating: AtomicBool,
}

impl Default for OfficeHub {
    fn default() -> Self {
        Self::new()
    }
}

impl OfficeHub {
    pub fn new() -> Self {
        let (tx, _) = broadcast::channel(256);
        Self {
            tx,
            meeting_active: AtomicBool::new(false),
            meeting_summary: RwLock::new(None),
            agent_heartbeats_ms: Mutex::new(HashMap::new()),
            reply_waiters: Mutex::new(HashMap::new()),
            release_cache: RwLock::new(None),
            updating: AtomicBool::new(false),
        }
    }

    pub fn subscribe(&self) -> broadcast::Receiver<OfficeEvent> {
        self.tx.subscribe()
    }

    pub fn emit(&self, kind: &str, data: Value) {
        let _ = self.tx.send(OfficeEvent {
            kind: kind.to_owned(),
            data,
        });
    }

    pub fn is_meeting_active(&self) -> bool {
        self.meeting_active.load(Ordering::Relaxed)
    }

    pub async fn meeting_summary(&self) -> Option<String> {
        self.meeting_summary.read().await.clone()
    }

    pub async fn set_meeting(&self, active: bool, summary: Option<String>) {
        self.meeting_active.store(active, Ordering::Relaxed);
        *self.meeting_summary.write().await = summary;
    }

    pub fn touch_agent_heartbeat(&self, slug: &str) {
        if let Ok(mut map) = self.agent_heartbeats_ms.lock() {
            map.insert(slug.to_owned(), now_epoch_ms());
        }
    }

    pub fn is_agent_online(&self, slug: &str) -> bool {
        let now = now_epoch_ms();
        self.agent_heartbeats_ms
            .lock()
            .ok()
            .and_then(|map| map.get(slug).copied())
            .is_some_and(|last| (now - last) <= 35_000)
    }

    pub fn online_agents(&self) -> Vec<String> {
        let now = now_epoch_ms();
        self.agent_heartbeats_ms
            .lock()
            .map(|map| {
                map.iter()
                    .filter_map(|(slug, last)| ((now - *last) <= 35_000).then(|| slug.clone()))
                    .collect()
            })
            .unwrap_or_default()
    }

    pub fn register_waiter(&self, message_id: i64) -> Arc<Notify> {
        let notify = Arc::new(Notify::new());
        if let Ok(mut waiters) = self.reply_waiters.lock() {
            waiters.insert(message_id, Arc::clone(&notify));
        }
        notify
    }

    pub fn notify_reply(&self, message_id: i64) {
        if let Ok(mut waiters) = self.reply_waiters.lock()
            && let Some(notify) = waiters.remove(&message_id)
        {
            notify.notify_waiters();
        }
    }

    pub fn clear_waiter(&self, message_id: i64) {
        if let Ok(mut waiters) = self.reply_waiters.lock() {
            waiters.remove(&message_id);
        }
    }

    pub async fn cached_release(&self) -> Option<ReleaseInfo> {
        let guard = self.release_cache.read().await;
        guard.as_ref().and_then(|info| {
            if now_epoch_ms() - info.checked_at_ms <= 300_000 {
                Some(info.clone())
            } else {
                None
            }
        })
    }

    pub async fn set_cached_release(&self, latest_version: String, release_url: String) -> ReleaseInfo {
        let info = ReleaseInfo {
            latest_version,
            release_url,
            checked_at_ms: now_epoch_ms(),
        };
        *self.release_cache.write().await = Some(info.clone());
        info
    }

    pub async fn clear_release_cache(&self) {
        *self.release_cache.write().await = None;
    }

    pub fn try_begin_update(&self) -> bool {
        self.updating
            .compare_exchange(false, true, Ordering::SeqCst, Ordering::SeqCst)
            .is_ok()
    }

    pub fn end_update(&self) {
        self.updating.store(false, Ordering::SeqCst);
    }
}

fn now_epoch_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as i64)
        .unwrap_or(0)
}
