use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("agents", |table| {
            table.text("jobdescs").default("[]");
        })
        .await
}
