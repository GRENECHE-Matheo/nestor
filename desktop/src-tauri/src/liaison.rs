//! Liaison avec « Mes PC » : Nestor peut éteindre, redémarrer ou mettre ce PC en veille, et le PC s'y inscrit.
//!
//! - On relie le PC depuis la page « Mes PC » ouverte dans l'appli : après confirmation explicite de l'utilisateur sur la
//!   page locale, elle échange le code à usage unique contre une clé propre à ce PC (gardée dans le coffre Windows ou un
//!   fichier 0600 sous Linux).
//! - Avec cette clé, l'appli se présente au serveur (connexion SORTANTE : rien n'est ouvert sur le PC ni sur la box)
//!   et reçoit seulement trois ordres : éteindre, redémarrer ou mettre en veille. Jamais une commande libre.
//! - Une fois relié, fermer la fenêtre détruit le WebView2 (0 % GPU) et laisse tourner l'icône et la liaison en pur Rust.

use std::{
    net::{IpAddr, UdpSocket},
    path::PathBuf,
    sync::{
        atomic::{AtomicBool, Ordering},
        Mutex,
    },
    time::Duration,
};

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Manager, Url, Webview};
use tauri_plugin_autostart::ManagerExt;

/// Argument donné au lancement avec le PC : aucune fenêtre n'est créée tant qu'on n'ouvre pas Nestor.
pub const ARRIERE_PLAN: &str = "--en-arriere-plan";

/// Le serveur répond dans les 25 s quand il n'a pas d'ordre ; au-delà, la connexion est perdue.
const ATTENTE_ORDRE: Duration = Duration::from_secs(40);
/// Pause avant de réessayer quand le serveur ne répond pas (PC hors du réseau, serveur arrêté…).
const PAUSE_ERREUR: Duration = Duration::from_secs(20);

const MOTIFS_VIRTUELS: &[&str] = &[
    "vethernet",
    "hyper-v",
    "wsl",
    "virtualbox",
    "vbox",
    "vmware",
    "vmnet",
    "docker",
    "br-",
    "veth",
    "virbr",
    "tailscale",
    "wireguard",
    "zerotier",
    "hamachi",
    "radmin",
    "npcap",
    "bluetooth",
    "loopback",
    "teredo",
    "isatap",
    "6to4",
    "tap-",
    "tun",
];

const OUI_VIRTUELS: &[&str] = &[
    "00:15:5d", // Hyper-V / WSL
    "00:50:56", // VMware
    "00:0c:29", // VMware
    "00:05:69", // VMware
    "08:00:27", // VirtualBox
    "0a:00:27", // VirtualBox Host-Only
    "02:42:",   // Docker bridge
    "52:54:00", // QEMU / KVM
];

#[derive(Clone, Default, Serialize, Deserialize)]
pub struct Liaison {
    /// Serveur Nestor auquel ce PC est relié.
    pub serveur: String,
    /// Clé secrète (vide dans reglages.json sous Windows où elle vit dans le coffre Windows Credential Manager).
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub cle: String,
    /// Identifiant du PC dans « Mes PC ».
    pub pc: String,
}

/// Une seule boucle d'écoute à la fois.
static ECOUTE: AtomicBool = AtomicBool::new(false);
/// Cache mémoire de la liaison active pour éviter de relire reglages.json toutes les 25 s.
static CACHE: Mutex<Option<Option<Liaison>>> = Mutex::new(None);

fn vider_cache() {
    if let Ok(mut guard) = CACHE.lock() {
        *guard = None;
    }
}

pub fn actuelle(app: &AppHandle) -> Option<Liaison> {
    if let Ok(guard) = CACHE.lock() {
        if let Some(cached) = guard.as_ref() {
            return cached.clone();
        }
    }
    let resolved = lire_liaison(app);
    if let Ok(mut guard) = CACHE.lock() {
        *guard = Some(resolved.clone());
    }
    resolved
}

fn lire_liaison(app: &AppHandle) -> Option<Liaison> {
    #[cfg_attr(not(windows), allow(unused_mut))]
    let mut reglages = crate::lire_reglages(app);
    #[cfg_attr(not(windows), allow(unused_mut))]
    let mut liaison = reglages.liaison.clone()?;
    #[cfg(windows)]
    {
        if !liaison.cle.is_empty() {
            // Migration transparente de l'ancienne clé en clair vers le coffre Windows.
            if crate::vault::save_liaison_key(&liaison.cle).is_ok() {
                if let Some(stockee) = reglages.liaison.as_mut() {
                    stockee.cle.clear();
                }
                let _ = crate::ecrire_reglages(app, &reglages);
            }
        } else if let Ok(Some(cle)) = crate::vault::read_liaison_key() {
            liaison.cle = cle;
        }
    }
    if liaison.cle.is_empty() {
        None
    } else {
        Some(liaison)
    }
}

fn oublier(app: &AppHandle) {
    #[cfg(windows)]
    let _ = crate::vault::remove_liaison_key();
    let reglages = crate::lire_reglages(app);
    let _ = crate::ecrire_reglages(app, &crate::Reglages { liaison: None, ..reglages });
    vider_cache();
    let _ = app.autolaunch().disable();
}

/// Autorise HTTPS partout, et HTTP uniquement sur le réseau local ou cette machine.
fn url_securisee(url: &Url) -> bool {
    if url.scheme() == "https" {
        return true;
    }
    if url.scheme() != "http" {
        return false;
    }
    let Some(host) = url.host_str() else { return false };
    let h = host.trim_end_matches('.').to_ascii_lowercase();
    if h == "localhost" || h.ends_with(".local") || h.ends_with(".lan") || h.ends_with(".home") {
        return true;
    }
    match h.trim_matches(|c| c == '[' || c == ']').parse::<IpAddr>() {
        Ok(IpAddr::V4(ip)) => ip.is_private() || ip.is_loopback() || ip.is_link_local(),
        Ok(IpAddr::V6(ip)) => ip.is_loopback() || (ip.segments()[0] & 0xfe00) == 0xfc00,
        Err(_) => false,
    }
}

/// Nom, adresse de carte réseau et adresse IP de ce PC, vus depuis le serveur.
struct Identite {
    nom: String,
    mac: String,
    adresse: Option<IpAddr>,
}

fn nom_du_pc() -> String {
    let nom = if cfg!(windows) {
        std::env::var("COMPUTERNAME").unwrap_or_default()
    } else {
        std::fs::read_to_string("/proc/sys/kernel/hostname").unwrap_or_default()
    };
    let nom = nom.trim();
    if nom.is_empty() { "PC".into() } else { nom.chars().take(60).collect() }
}

/// L'adresse IP par laquelle ce PC parle au serveur (aucun paquet n'est envoyé pour la connaître).
fn adresse_vers(serveur: &Url) -> Option<IpAddr> {
    let hote = serveur.host_str()?;
    let port = serveur.port_or_known_default()?;
    let socket = UdpSocket::bind("0.0.0.0:0").ok()?;
    socket.connect((hote, port)).ok()?;
    Some(socket.local_addr().ok()?.ip())
}

fn est_mac_virtuelle(mac: &str) -> bool {
    let lower = mac.to_ascii_lowercase();
    lower == "00:00:00:00:00:00" || OUI_VIRTUELS.iter().any(|prefix| lower.starts_with(prefix))
}

fn est_nom_virtuel(texte: &str) -> bool {
    let lower = texte.to_ascii_lowercase();
    MOTIFS_VIRTUELS.iter().any(|m| lower.contains(m))
}

pub(crate) fn est_carte_virtuelle(c: &netdev::Interface) -> bool {
    if est_nom_virtuel(&c.name)
        || c.friendly_name.as_deref().is_some_and(est_nom_virtuel)
        || c.description.as_deref().is_some_and(est_nom_virtuel)
    {
        return true;
    }
    c.mac_addr.is_some_and(|m| est_mac_virtuelle(&m.to_string()))
}

/// Choisit la vraie carte réseau physique (en ignorant WSL, Hyper-V, VMware, VirtualBox, Docker, VPN) :
/// d'abord la carte filaire qui parle au serveur, puis une carte filaire physique avec passerelle, puis celle utilisée.
fn identite(serveur: &Url) -> Option<Identite> {
    let adresse = adresse_vers(serveur);
    let cartes = netdev::get_interfaces();
    let privee = |c: &netdev::Interface| c.ipv4.iter().any(|r| r.addr().is_private());
    let mac_de = |c: &netdev::Interface| {
        c.mac_addr
            .map(|m| m.to_string())
            .filter(|m| m != "00:00:00:00:00:00")
    };
    let possede_adresse = |c: &netdev::Interface| {
        adresse.is_some_and(|a| c.ipv4.iter().any(|r| IpAddr::V4(r.addr()) == a))
    };
    let est_eth = |c: &netdev::Interface| {
        c.is_up() && !c.is_loopback() && c.if_type == netdev::interface::types::InterfaceType::Ethernet && !est_carte_virtuelle(c)
    };

    // 1. La carte filaire physique qui parle directement au serveur.
    let eth_utilisee = cartes.iter().filter(|c| est_eth(c) && possede_adresse(c)).find_map(mac_de);
    // 2. Une autre carte filaire physique active avec passerelle par défaut (cas d'un PC branché en Ethernet + Wi-Fi).
    let eth_passerelle = cartes
        .iter()
        .filter(|c| est_eth(c) && privee(c) && c.gateway.is_some())
        .find_map(mac_de);
    // 3. Toute carte filaire physique active sur un réseau privé.
    let eth_privee = cartes.iter().filter(|c| est_eth(c) && privee(c)).find_map(mac_de);
    // 4. La carte utilisée vers le serveur si elle n'est pas virtuelle (ex: Wi-Fi).
    let utilisee_physique = cartes
        .iter()
        .filter(|c| possede_adresse(c) && !est_carte_virtuelle(c))
        .find_map(mac_de);
    // 5. Dernier recours : la carte utilisée vers le serveur.
    let utilisee = cartes.iter().filter(|c| possede_adresse(c)).find_map(mac_de);

    let mac = eth_utilisee
        .or(eth_passerelle)
        .or(eth_privee)
        .or(utilisee_physique)
        .or(utilisee)?;
    Some(Identite { nom: nom_du_pc(), mac, adresse })
}

fn client(attente: Duration) -> reqwest::Client {
    reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(5))
        .timeout(attente)
        .redirect(reqwest::redirect::Policy::none())
        .no_proxy()
        .build()
        .expect("client HTTP")
}

/// Relie ce PC à « Mes PC » avec le code donné par la page, puis revient sur « Mes PC ». Appelée par la page locale
/// après confirmation explicite de l'utilisateur.
#[tauri::command]
pub async fn relier(app: AppHandle, webview: Webview, code: String) -> Result<(), String> {
    crate::verifier_page_locale(&webview)?;
    let serveur = crate::lire_reglages(&app).serveur.ok_or("serveur")?;
    let base = crate::normaliser(&serveur)?;
    if !url_securisee(&base) {
        return Err("https".into());
    }
    let moi = identite(&base).ok_or("carte")?;
    let corps = serde_json::json!({
        "code": code.trim(),
        "name": moi.nom,
        "mac": moi.mac,
        "address": moi.adresse.map(|a| a.to_string()).unwrap_or_default(),
        "os": std::env::consts::OS,
        "version": app.package_info().version.to_string(),
    });
    let reponse = client(Duration::from_secs(15))
        .post(base.join("api/computers/agent/link").map_err(|_| "adresse")?)
        .json(&corps)
        .send()
        .await
        .map_err(|_| "injoignable")?;
    if !reponse.status().is_success() {
        return Err(if reponse.status().as_u16() == 401 { "code".into() } else { "refus".into() });
    }
    let v: serde_json::Value = reponse.json().await.map_err(|_| "reponse")?;
    let donnees = v.get("data").ok_or("reponse")?;
    let cle = donnees.get("key").and_then(|k| k.as_str()).ok_or("reponse")?.to_string();
    let pc = donnees.get("computerId").and_then(|k| k.as_str()).unwrap_or_default().to_string();
    let serveur_url = base.as_str().trim_end_matches('/').to_string();

    #[cfg(windows)]
    let cle_disque = match crate::vault::save_liaison_key(&cle) {
        Ok(()) => String::new(),
        Err(_) => cle.clone(),
    };
    #[cfg(not(windows))]
    let cle_disque = cle.clone();

    let reglages = crate::lire_reglages(&app);
    crate::ecrire_reglages(
        &app,
        &crate::Reglages {
            liaison: Some(Liaison { serveur: serveur_url.clone(), cle: cle_disque, pc: pc.clone() }),
            ..reglages
        },
    )?;
    if let Ok(mut guard) = CACHE.lock() {
        *guard = Some(Some(Liaison { serveur: serveur_url, cle, pc }));
    }
    // Démarre avec le PC en arrière-plan (sans fenêtre ni GPU), pour rester prêt (pas en version de dev).
    if !cfg!(debug_assertions) {
        let _ = app.autolaunch().enable();
    }
    demarrer(app.clone());
    if let Ok(retour) = base.join("pc?relie=1") {
        crate::aller_au_serveur(&app, retour);
    }
    Ok(())
}

/// Lance la boucle qui attend les ordres du serveur, si ce PC est relié et qu'elle ne tourne pas déjà.
pub fn demarrer(app: AppHandle) {
    if actuelle(&app).is_none() || ECOUTE.swap(true, Ordering::SeqCst) {
        return;
    }
    tauri::async_runtime::spawn(async move {
        ecouter(&app).await;
        ECOUTE.store(false, Ordering::SeqCst);
    });
}

async fn ecouter(app: &AppHandle) {
    let http = client(ATTENTE_ORDRE);
    while let Some(liaison) = actuelle(app) {
        let Ok(base) = crate::normaliser(&liaison.serveur) else { return };
        if !url_securisee(&base) {
            return;
        }
        let Ok(url) = base.join("api/computers/agent/poll") else { return };
        let moi = identite(&base);
        let rapport = serde_json::json!({
            "address": moi.as_ref().and_then(|m| m.adresse).or_else(|| adresse_vers(&base)).map(|a| a.to_string()).unwrap_or_default(),
            "mac": moi.as_ref().map(|m| m.mac.as_str()).unwrap_or_default(),
            "os": std::env::consts::OS,
            "version": app.package_info().version.to_string(),
        });
        match http.post(url).header("X-Nestor-PC-Key", &liaison.cle).json(&rapport).send().await {
            // La clé n'est plus valable : le PC a été délié ou retiré de « Mes PC ».
            Ok(r) if r.status().as_u16() == 401 => {
                oublier(app);
                return;
            }
            Ok(r) if r.status().is_success() => {
                let ordre = r
                    .json::<serde_json::Value>()
                    .await
                    .ok()
                    .and_then(|v| v.get("data")?.get("order")?.as_str().map(str::to_owned))
                    .unwrap_or_default();
                if !ordre.is_empty() {
                    executer(&ordre);
                    // Laisse le temps à l'OS de se couper sans renvoyer un battement de cœur « en ligne ».
                    tokio::time::sleep(Duration::from_secs(10)).await;
                }
            }
            _ => tokio::time::sleep(PAUSE_ERREUR).await,
        }
    }
}

pub(crate) fn binaire_systeme(nom: &str) -> PathBuf {
    #[cfg(windows)]
    {
        let root = std::env::var_os("SystemRoot").unwrap_or_else(|| "C:\\Windows".into());
        PathBuf::from(root).join("System32").join(nom)
    }
    #[cfg(not(windows))]
    {
        for dir in ["/usr/bin", "/bin", "/sbin", "/usr/sbin"] {
            let p = PathBuf::from(dir).join(nom);
            if p.exists() {
                return p;
            }
        }
        PathBuf::from(nom)
    }
}

/// Les trois seuls ordres possibles : immédiats, puisque la confirmation est déjà demandée dans « Mes PC ».
fn executer(ordre: &str) {
    // Une version de développement n'éteint jamais le PC de celui qui la teste : elle note seulement l'ordre.
    if cfg!(debug_assertions) {
        eprintln!("[essai] ordre reçu, non exécuté : {ordre}");
        return;
    }
    let commande: Option<(&str, Vec<&str>)> = match (ordre, cfg!(windows)) {
        ("shutdown", true) => Some(("shutdown.exe", vec!["/s", "/t", "0"])),
        ("restart", true) => Some(("shutdown.exe", vec!["/r", "/t", "0"])),
        ("sleep", true) => Some(("rundll32.exe", vec!["powrprof.dll,SetSuspendState", "0,1,0"])),
        ("shutdown", false) => Some(("systemctl", vec!["poweroff"])),
        ("restart", false) => Some(("systemctl", vec!["reboot"])),
        ("sleep", false) => Some(("systemctl", vec!["suspend"])),
        _ => None,
    };
    let Some((programme, arguments)) = commande else { return };
    let mut c = std::process::Command::new(binaire_systeme(programme));
    c.args(arguments);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const SANS_FENETRE: u32 = 0x0800_0000;
        c.creation_flags(SANS_FENETRE);
    }
    let _ = c.spawn();
}

/// Dit à la page Nestor si ce PC est relié, et lui donne la page locale qui relie avec un code.
pub fn signaler_page(app: &AppHandle) {
    let Some(fenetre) = app.get_webview_window("main") else { return };
    if fenetre.url().is_ok_and(|u| crate::est_page_locale(&u)) {
        return;
    }
    let liaison = actuelle(app);
    let infos = serde_json::json!({
        "pc": {
            "relie": liaison.is_some(),
            "id": liaison.map(|l| l.pc),
            "relier": crate::page_locale("relier=").as_str(),
            "wol": crate::page_locale("wol=1").as_str(),
        }
    });
    let script = format!("window.nestorBureau = Object.assign(window.nestorBureau || {{}}, {infos});");
    let _ = fenetre.eval(script + "window.dispatchEvent(new CustomEvent('nestor-bureau'));");
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn filters_virtual_macs_and_names() {
        assert!(est_mac_virtuelle("00:15:5D:01:02:03"));
        assert!(est_mac_virtuelle("08:00:27:AA:BB:CC"));
        assert!(est_mac_virtuelle("02:42:AC:11:00:02"));
        assert!(!est_mac_virtuelle("D8:BB:C1:44:55:66"));
        assert!(est_nom_virtuel("vEthernet (WSL (Hyper-V firewall))"));
        assert!(est_nom_virtuel("VirtualBox Host-Only Ethernet Adapter"));
        assert!(!est_nom_virtuel("Ethernet"));
        assert!(!est_nom_virtuel("Realtek PCIe 2.5GbE Family Controller"));
    }

    #[test]
    fn enforces_https_for_public_hosts() {
        assert!(url_securisee(&Url::parse("https://nestor.example.com/").unwrap()));
        assert!(url_securisee(&Url::parse("http://192.168.1.50:3552/").unwrap()));
        assert!(url_securisee(&Url::parse("http://10.0.0.5:3552/").unwrap()));
        assert!(url_securisee(&Url::parse("http://nas.local:3552/").unwrap()));
        assert!(url_securisee(&Url::parse("http://127.0.0.1:3552/").unwrap()));
        assert!(!url_securisee(&Url::parse("http://nestor.example.com/").unwrap()));
        assert!(!url_securisee(&Url::parse("http://203.0.113.10:3552/").unwrap()));
    }
}
