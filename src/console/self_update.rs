use std::path::PathBuf;

use laravel::console::{Console, command};
use laravel::http::client;

use crate::config::services::VirtualOffice;

const CURRENT_VERSION: &str = concat!("v", env!("CARGO_PKG_VERSION"));

/// Check GitHub Releases for a newer Alpine x86_64 musl binary and update in place.
#[command("self-update")]
async fn self_update(console: &mut Console) -> laravel::Result<()> {
    let repo = laravel::config()
        .section::<VirtualOffice>()
        .github_repo
        .clone();
    let api_url = format!("https://api.github.com/repos/{repo}/releases/latest");

    console.line(format!("Versi saat ini: {CURRENT_VERSION}"));
    console.line(format!("Memeriksa rilis terbaru di {repo}..."));

    let resp = client::get(&api_url)
        .header("user-agent", "ai-virtual-office-self-update")
        .timeout(std::time::Duration::from_secs(15))
        .await?;

    if !resp.successful() {
        console.error(format!("Gagal memeriksa GitHub Releases: HTTP {}", resp.status()));
        return Ok(());
    }

    let payload: serde_json::Value = resp.json()?;
    let latest_tag = payload["tag_name"].as_str().unwrap_or(CURRENT_VERSION);

    if !is_newer(CURRENT_VERSION, latest_tag) {
        console.info(format!("Sudah versi terbaru ({CURRENT_VERSION})."));
        return Ok(());
    }

    let assets = payload["assets"].as_array();
    let bin_url = assets.and_then(|list| {
        list.iter().find_map(|item| {
            let name = item["name"].as_str()?;
            if name == "muse-virtual-office-x86_64-alpine-musl" {
                item["browser_download_url"].as_str().map(ToOwned::to_owned)
            } else {
                None
            }
        })
    });

    let Some(download_url) = bin_url else {
        console.error(format!(
            "Rilis {latest_tag} ditemukan, tetapi aset 'muse-virtual-office-x86_64-alpine-musl' tidak ada."
        ));
        return Ok(());
    };

    console.line(format!("Mengunduh {latest_tag} dari {download_url}..."));
    let bin_resp = client::get(&download_url)
        .header("user-agent", "ai-virtual-office-self-update")
        .timeout(std::time::Duration::from_secs(120))
        .await?;

    if !bin_resp.successful() {
        console.error(format!("Gagal mengunduh binary: HTTP {}", bin_resp.status()));
        return Ok(());
    }

    let exe_path = std::env::current_exe()?;
    let tmp_path = PathBuf::from(format!("{}.new", exe_path.display()));
    tokio::fs::write(&tmp_path, bin_resp.bytes()).await?;

    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let perms = std::fs::Permissions::from_mode(0o755);
        std::fs::set_permissions(&tmp_path, perms)?;
    }

    std::fs::rename(&tmp_path, &exe_path)?;

    // Remove stale external virtual-office.html if present so the new embedded HTML is served,
    // or user can extract the full tarball if preferred.
    let public_html = laravel::config().app.public_path("virtual-office.html");
    if public_html.exists() {
        let _ = tokio::fs::remove_file(&public_html).await;
    }

    console.info(format!(
        "Berhasil update ke {latest_tag}! Jalankan:\n  {} migrate --force\n  rc-service virtual-office restart",
        exe_path.display()
    ));

    Ok(())
}

fn is_newer(current: &str, latest: &str) -> bool {
    let parse = |s: &str| -> Vec<u64> {
        s.trim_start_matches('v')
            .split('.')
            .filter_map(|p| p.parse::<u64>().ok())
            .collect()
    };
    parse(latest) > parse(current)
}
