use laravel::Application;
use laravel::foundation::ApplicationBuilder;
use laravel::model;

use crate::config::services::VirtualOffice;
use crate::models::User;
use crate::routes;
use crate::services::OfficeHub;

laravel::db::migrations!(fn migrations = "database/migrations");

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_migrations(migrations())
        .with_schema(laravel::db::schema!("database/schema"))
        .with_services(|app| {
            app.instance(OfficeHub::new());
        })
        .with_auth(|auth, _| {
            auth.session::<model::Users<User>>();
        })
        .with_routing(|routing, _| {
            routing
                .web(routes::web::routes)
                .api(routes::api::routes)
                .channels(routes::channels::routes)
                .health("/up");
        })
        .with_middleware(|middleware, config| {
            middleware.trust_proxies(["127.0.0.1", "::1"]);

            let trusted = &config.section::<VirtualOffice>().trusted_hosts;
            if !trusted.trim().is_empty() {
                let mut hosts: Vec<String> = trusted
                    .split(',')
                    .map(str::trim)
                    .filter(|host| !host.is_empty())
                    .map(ToOwned::to_owned)
                    .collect();
                hosts.push("127.0.0.1".to_owned());
                hosts.push("localhost".to_owned());
                middleware.trust_hosts(hosts);
            }
        })
}

pub fn create() -> Application {
    configure().create()
}
