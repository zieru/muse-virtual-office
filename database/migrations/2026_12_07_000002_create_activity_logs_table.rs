use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("activity_logs", |table| {
            table.id();
            table.string("agent_slug").length(64);
            table.string("event_type").length(64);
            table.string("from_room").length(64).nullable();
            table.string("to_room").length(64).nullable();
            table.string("status").length(32);
            table.integer("progress").default(0);
            table.text("message");
            table.timestamps();

            table.index(["agent_slug", "created_at"]);
        })
        .await
}
