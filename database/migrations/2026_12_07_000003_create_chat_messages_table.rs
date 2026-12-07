use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("chat_messages", |table| {
            table.id();
            table.string("agent_slug").length(64);
            table.string("sender").length(32);
            table.string("sender_name").length(120);
            table.text("message");
            table.string("reply_status").length(32).default("answered");
            table.big_integer("in_reply_to").nullable();
            table.timestamps();

            table.index(["agent_slug", "created_at"]);
            table.index(["reply_status", "created_at"]);
        })
        .await
}
