// Intentionally no fictional default agents are seeded.
// Real AI agents register themselves dynamically via POST /api/agent/event
// (or via the "+ Tambah Agent" UI button).
pub async fn ensure_seeded() -> laravel::Result<()> {
    Ok(())
}
