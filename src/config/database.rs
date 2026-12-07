use laravel::config::database::{ConnectionConfig, Database};
use laravel::config::{self, Env};

#[config::section]
fn database(env: &Env) -> Database {
    let mut database = Database::from_env(env);
    database.default = env.get("DB_CONNECTION").unwrap_or_else(|| "sqlite".into());

    if !database.connections.contains_key(&database.default) {
        database.add_connection(
            "sqlite",
            ConnectionConfig::new(
                "sqlite://storage/app/database.sqlite?mode=rwc&journal_mode=wal&synchronous=normal&busy_timeout=5000",
            ),
        );
    }

    database.apply_env(env);
    database
}
