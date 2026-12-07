use laravel::prelude::*;

use crate::http::handlers::office;

pub fn routes(route: &mut Router) {
    route.get("/", office::show_ui);
    route.get("/virtual-office.html", office::show_ui);

    route.fallback(async || laravel::abort(404));
}
