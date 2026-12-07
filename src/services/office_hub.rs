use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, AtomicI64, Ordering};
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

pub struct OfficeHub {
    tx: broadcast::Sender<OfficeEvent>,
    meeting_active: AtomicBool,
    meeting_summary: RwLock<Option<String>>,
    last_muse_heartbeat_ms: AtomicI64,
    reply_waiters: Mutex<HashMap<i64, Arc<Notify>>>,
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
            last_muse_heartbeat_ms: AtomicI64::new(0),
            reply_waiters: Mutex::new(HashMap::new()),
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

    pub fn touch_muse_heartbeat(&self) {
        self.last_muse_heartbeat_ms
            .store(now_epoch_ms(), Ordering::Relaxed);
    }

    pub fn is_muse_bridge_online(&self) -> bool {
        let last = self.last_muse_heartbeat_ms.load(Ordering::Relaxed);
        last > 0 && (now_epoch_ms() - last) <= 30_000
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
}

fn now_epoch_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as i64)
        .unwrap_or(0)
}
