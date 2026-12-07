use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("agents", |table| {
            table.id();
            table.string("slug").length(64).unique();
            table.string("name").length(120);
            table.string("role").length(160);
            table.string("home_room").length(64);
            table.string("current_room").length(64);
            table.string("status").length(32).default("working");
            table.string("current_task").length(255);
            table.integer("progress").default(0);
            table.string("thought_bubble").length(255);
            table.timestamps();
        })
        .await
}
