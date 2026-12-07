use std::path::PathBuf;
use std::time::Duration;

use laravel::http::client;
use sha2::{Digest, Sha256};

pub const CURRENT_VERSION: &str = concat!("v", env!("CARGO_PKG_VERSION"));
pub const ASSET_NAME: &str = "muse-virtual-office-x86_64-alpine-musl";
pub const CHECKSUM_ASSET_NAME: &str = "SHA256SUMS.txt";

#[derive(Debug, Clone)]
pub struct LatestRelease {
    pub tag_name: String,
    pub html_url: String,
    pub body: String,
    pub binary_url: Option<String>,
    pub checksums_url: Option<String>,
}

#[derive(Debug, Clone)]
pub enum UpdateOutcome {
    AlreadyUpToDate {
        current: String,
        latest: String,
    },
    Updated {
        from: String,
        to: String,
        release_url: String,
    },
}

pub fn is_newer_version(current: &str, latest: &str) -> bool {
    let parse = |s: &str| -> Vec<u64> {
        s.trim()
            .trim_start_matches(['v', 'V'])
            .split(['-', '+'])
            .next()
            .unwrap_or("")
            .split('.')
            .filter_map(|p| p.parse::<u64>().ok())
            .collect()
    };
    parse(latest) > parse(current)
}

pub fn verify_sha256_manifest(manifest: &str, asset_name: &str, bytes: &[u8]) -> Result<(), String> {
    let mut hasher = Sha256::new();
    hasher.update(bytes);
    let actual_hex = format!("{:x}", hasher.finalize());

    let suffix = format!("/{asset_name}");
    for line in manifest.lines() {
        let trimmed = line.trim();
        if trimmed.is_empty() {
            continue;
        }
        let mut parts = trimmed.split_whitespace();
        let Some(expected_hash) = parts.next() else {
            continue;
        };
        let Some(path) = parts.next() else {
            continue;
        };
        if path == asset_name || path.ends_with(&suffix) {
            if expected_hash.eq_ignore_ascii_case(&actual_hex) {
                return Ok(());
            }
            return Err(format!(
                "SHA256 mismatch untuk {asset_name}: expected {expected_hash}, got {actual_hex}"
            ));
        }
    }

    Err(format!(
        "Entri checksum untuk '{asset_name}' tidak ditemukan di {CHECKSUM_ASSET_NAME}"
    ))
}

pub async fn fetch_latest_release(repo: &str) -> Result<LatestRelease, String> {
    let clean_repo = repo.trim();
    let api_url = format!("https://api.github.com/repos/{clean_repo}/releases/latest");

    let resp = client::get(&api_url)
        .header("user-agent", "ai-virtual-office-updater")
        .timeout(Duration::from_secs(15))
        .await
        .map_err(|err| format!("Gagal menghubungi GitHub API: {err}"))?;

    if !resp.successful() {
        return Err(format!("GitHub API mengembalikan HTTP {}", resp.status()));
    }

    let payload: serde_json::Value = resp
        .json()
        .map_err(|err| format!("Payload GitHub Releases tidak valid: {err}"))?;

    let tag_name = payload["tag_name"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or(CURRENT_VERSION)
        .to_owned();

    let html_url = payload["html_url"]
        .as_str()
        .unwrap_or("https://github.com/zieru/muse-virtual-office/releases")
        .to_owned();

    let raw_body = payload["body"].as_str().unwrap_or("").trim();
    let body: String = raw_body.chars().take(600).collect();

    let assets = payload["assets"].as_array();
    let find_asset = |target: &str| -> Option<String> {
        assets.and_then(|list| {
            list.iter().find_map(|item| {
                let name = item["name"].as_str()?;
                if name == target {
                    item["browser_download_url"].as_str().map(ToOwned::to_owned)
                } else {
                    None
                }
            })
        })
    };

    Ok(LatestRelease {
        tag_name,
        html_url,
        body,
        binary_url: find_asset(ASSET_NAME),
        checksums_url: find_asset(CHECKSUM_ASSET_NAME),
    })
}

pub async fn perform_self_update(repo: &str) -> Result<UpdateOutcome, String> {
    let release = fetch_latest_release(repo).await?;

    if !is_newer_version(CURRENT_VERSION, &release.tag_name) {
        return Ok(UpdateOutcome::AlreadyUpToDate {
            current: CURRENT_VERSION.to_owned(),
            latest: release.tag_name,
        });
    }

    let Some(download_url) = release.binary_url else {
        return Err(format!(
            "Rilis {} ditemukan, tetapi aset '{}' belum tersedia.",
            release.tag_name, ASSET_NAME
        ));
    };

    let bin_resp = client::get(&download_url)
        .header("user-agent", "ai-virtual-office-updater")
        .timeout(Duration::from_secs(180))
        .await
        .map_err(|err| format!("Gagal mengunduh binary {ASSET_NAME}: {err}"))?;

    if !bin_resp.successful() {
        return Err(format!(
            "Gagal mengunduh binary {}: HTTP {}",
            release.tag_name,
            bin_resp.status()
        ));
    }

    let bytes = bin_resp.bytes();
    if bytes.is_empty() {
        return Err("File binary yang diunduh kosong.".to_owned());
    }

    if let Some(sum_url) = release.checksums_url {
        let sum_resp = client::get(&sum_url)
            .header("user-agent", "ai-virtual-office-updater")
            .timeout(Duration::from_secs(15))
            .await
            .map_err(|err| format!("Gagal mengunduh {CHECKSUM_ASSET_NAME}: {err}"))?;

        if !sum_resp.successful() {
            return Err(format!(
                "Gagal mengunduh {CHECKSUM_ASSET_NAME}: HTTP {}",
                sum_resp.status()
            ));
        }

        let manifest = std::str::from_utf8(sum_resp.bytes())
            .map_err(|err| format!("{CHECKSUM_ASSET_NAME} bukan UTF-8 valid: {err}"))?;
        verify_sha256_manifest(manifest, ASSET_NAME, bytes)?;
    }

    let exe_path = std::env::current_exe()
        .map_err(|err| format!("Tidak dapat menentukan path executable: {err}"))?;
    let tmp_path = PathBuf::from(format!("{}.new", exe_path.display()));

    tokio::fs::write(&tmp_path, bytes)
        .await
        .map_err(|err| format!("Gagal menulis file sementara {}: {err}", tmp_path.display()))?;

    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let perms = std::fs::Permissions::from_mode(0o755);
        std::fs::set_permissions(&tmp_path, perms)
            .map_err(|err| format!("Gagal mengatur permission 0755: {err}"))?;
    }

    std::fs::rename(&tmp_path, &exe_path)
        .map_err(|err| format!("Gagal mengganti binary {}: {err}", exe_path.display()))?;

    // Run embedded database migrations using the newly installed binary.
    let migrate_status = tokio::process::Command::new(&exe_path)
        .arg("migrate")
        .arg("--force")
        .status()
        .await
        .map_err(|err| format!("Gagal menjalankan migrasi binary baru: {err}"))?;

    if !migrate_status.success() {
        return Err(format!(
            "Migrasi database dengan binary baru gagal (exit status: {:?})",
            migrate_status.code()
        ));
    }

    Ok(UpdateOutcome::Updated {
        from: CURRENT_VERSION.to_owned(),
        to: release.tag_name,
        release_url: release.html_url,
    })
}

pub fn schedule_in_place_restart() {
    tokio::spawn(async {
        tokio::time::sleep(Duration::from_millis(450)).await;
        if let Ok(exe) = std::env::current_exe() {
            #[cfg(unix)]
            {
                use std::os::unix::process::CommandExt;
                let args: Vec<std::ffi::OsString> = std::env::args_os().skip(1).collect();
                let mut cmd = std::process::Command::new(&exe);
                cmd.args(&args);
                let err = cmd.exec();
                tracing::error!("In-place exec restart gagal: {err}");
            }
            #[cfg(not(unix))]
            {
                let args: Vec<std::ffi::OsString> = std::env::args_os().skip(1).collect();
                let _ = std::process::Command::new(&exe).args(&args).spawn();
                std::process::exit(0);
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn semantic_version_comparison_works() {
        assert!(is_newer_version("v0.2.0", "v0.3.0"));
        assert!(is_newer_version("0.2.0", "v0.2.1"));
        assert!(is_newer_version("v0.9.9", "v0.10.0"));
        assert!(!is_newer_version("v0.3.0", "v0.3.0"));
        assert!(!is_newer_version("v0.3.0", "v0.2.9"));
    }

    #[test]
    fn sha256_manifest_matches_bin_prefix_and_rejects_corruption() {
        let payload = b"alpine-static-binary-payload";
        let mut hasher = Sha256::new();
        hasher.update(payload);
        let digest = format!("{:x}", hasher.finalize());

        let manifest = format!(
            "deadbeef00000000000000000000000000000000000000000000000000000000  muse-virtual-office-v0.3.0-x86_64-alpine-musl.tar.gz\n{digest}  bin/{ASSET_NAME}\n"
        );
        assert!(verify_sha256_manifest(&manifest, ASSET_NAME, payload).is_ok());
        assert!(verify_sha256_manifest(&manifest, ASSET_NAME, b"tampered").is_err());

        let bare_manifest = format!("{digest}  {ASSET_NAME}\n");
        assert!(verify_sha256_manifest(&bare_manifest, ASSET_NAME, payload).is_ok());
        assert!(verify_sha256_manifest("deadbeef  other-file", ASSET_NAME, payload).is_err());
    }
}
