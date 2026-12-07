use laravel::console::{Console, command};

use crate::config::services::VirtualOffice;
use crate::services::updater::{self, UpdateOutcome};

/// Print the compiled application version (e.g. v0.3.0).
#[command("app:version")]
async fn app_version(console: &mut Console) -> laravel::Result<()> {
    console.line(updater::CURRENT_VERSION);
    Ok(())
}

/// Check GitHub Releases for a newer Alpine x86_64 musl binary and update in place.
#[command("self-update")]
async fn self_update(console: &mut Console) -> laravel::Result<()> {
    let repo = laravel::config()
        .section::<VirtualOffice>()
        .github_repo
        .clone();

    console.line(format!("Versi saat ini: {}", updater::CURRENT_VERSION));
    console.line(format!("Memeriksa rilis terbaru di {repo}..."));

    match updater::perform_self_update(&repo).await {
        Ok(UpdateOutcome::AlreadyUpToDate { current, .. }) => {
            console.info(format!("Sudah versi terbaru ({current})."));
        }
        Ok(UpdateOutcome::Updated { from, to, release_url }) => {
            console.info(format!(
                "Berhasil update {from} -> {to} ({release_url}) dan menjalankan migrasi! Restart service Anda (mis. `rc-service virtual-office restart`)."
            ));
        }
        Err(err) => {
            console.error(err);
        }
    }

    Ok(())
}
