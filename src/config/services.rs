use laravel::config::Section;

#[derive(Debug, Clone, Section)]
pub struct VirtualOffice {
    #[env("VOFFICE_API_KEY", default = "voffice-secret-change-me")]
    pub api_key: String,

    #[env("MUSE_CHAT_HANDOFF_MS", default = 2500)]
    pub chat_handoff_ms: u64,

    #[env("MUSE_GATEWAY_URL")]
    pub gateway_url: Option<String>,

    #[env("MUSE_GATEWAY_MODEL", default = "default")]
    pub gateway_model: String,

    #[env("MUSE_GATEWAY_API_KEY")]
    pub gateway_api_key: Option<String>,

    #[env("TRUSTED_HOSTS", default = "")]
    pub trusted_hosts: String,

    #[env("VOFFICE_GITHUB_REPO", default = "zieru/muse-virtual-office")]
    pub github_repo: String,

    #[env("VOFFICE_USE_EXTERNAL_HTML", default = false)]
    pub use_external_html: bool,
}
