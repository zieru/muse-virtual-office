use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("agents", |table| {
            table.boolean("is_manager").default(false);
            table.string("avatar_color").length(24).default("#38bdf8");
        })
        .await
}
