//! Liaison avec « Mes PC » : Nestor peut éteindre ce PC ou le mettre en veille, et le PC s'y inscrit tout seul.
//!
//! - On relie le PC depuis la page « Mes PC » ouverte dans l'appli : elle donne un code à usage unique (10 min) à la
//!   page locale, qui l'échange auprès du serveur contre une clé propre à ce PC (gardée dans les réglages de l'appli).
//! - Avec cette clé, l'appli se présente au serveur (connexion SORTANTE : rien n'est ouvert sur le PC ni sur la box)
//!   et reçoit seulement deux ordres : éteindre ou mettre en veille. Jamais une commande libre.
//! - Une fois relié, fermer la fenêtre la cache seulement, et l'appli démarre avec le PC, cachée, pour rester prête.
//!   Délié depuis Nestor, l'appli oublie la clé et reprend son fonctionnement habituel.

use std::{
    net::{IpAddr, UdpSocket},
    sync::atomic::{AtomicBool, Ordering},
    time::Duration,
};

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Manager, Url};
use tauri_plugin_autostart::ManagerExt;

/// Argument donné au lancement avec le PC : la fenêtre reste cachée.
pub const ARRIERE_PLAN: &str = "--en-arriere-plan";

/// Le serveur répond dans les 25 s quand il n'a pas d'ordre ; au-delà, la connexion est perdue.
const ATTENTE_ORDRE: Duration = Duration::from_secs(40);
/// Pause avant de réessayer quand le serveur ne répond pas (PC hors du réseau, serveur arrêté…).
const PAUSE_ERREUR: Duration = Duration::from_secs(20);

#[derive(Clone, Default, Serialize, Deserialize)]
pub struct Liaison {
    /// Serveur Nestor auquel ce PC est relié.
    pub serveur: String,
    /// Clé secrète de ce PC, donnée une seule fois par le serveur.
    pub cle: String,
    /// Identifiant du PC dans « Mes PC ».
    pub pc: String,
}

/// Une seule boucle d'écoute à la fois.
static ECOUTE: AtomicBool = AtomicBool::new(false);

pub fn actuelle(app: &AppHandle) -> Option<Liaison> {
    crate::lire_reglages(app).liaison.filter(|l| !l.cle.is_empty())
}

fn oublier(app: &AppHandle) {
    let reglages = crate::lire_reglages(app);
    let _ = crate::ecrire_reglages(app, &crate::Reglages { liaison: None, ..reglages });
    let _ = app.autolaunch().disable();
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

/// La carte réseau filaire de préférence (le réveil par le réseau ne marche qu'en câble), sinon celle qui parle au
/// serveur.
fn identite(serveur: &Url) -> Option<Identite> {
    let adresse = adresse_vers(serveur);
    let cartes = netdev::get_interfaces();
    let privee = |c: &netdev::Interface| c.ipv4.iter().any(|r| r.addr().is_private());
    let mac_de = |c: &netdev::Interface| c.mac_addr.map(|m| m.to_string()).filter(|m| m != "00:00:00:00:00:00");
    let filaire = cartes
        .iter()
        .filter(|c| c.is_up() && !c.is_loopback() && c.if_type == netdev::interface::types::InterfaceType::Ethernet && privee(c))
        .find_map(mac_de);
    let utilisee = cartes
        .iter()
        .filter(|c| adresse.is_some_and(|a| c.ipv4.iter().any(|r| IpAddr::V4(r.addr()) == a)))
        .find_map(mac_de);
    Some(Identite { nom: nom_du_pc(), mac: filaire.or(utilisee)?, adresse })
}

fn client(attente: Duration) -> reqwest::Client {
    reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(5))
        .timeout(attente)
        .no_proxy()
        .build()
        .expect("client HTTP")
}

/// Relie ce PC à « Mes PC » avec le code donné par la page, puis revient sur « Mes PC ». Appelée par la page locale.
#[tauri::command]
pub async fn relier(app: AppHandle, code: String) -> Result<(), String> {
    let serveur = crate::lire_reglages(&app).serveur.ok_or("serveur")?;
    let base = crate::normaliser(&serveur)?;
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
    let liaison = Liaison {
        serveur: base.as_str().trim_end_matches('/').to_string(),
        cle: donnees.get("key").and_then(|k| k.as_str()).ok_or("reponse")?.to_string(),
        pc: donnees.get("computerId").and_then(|k| k.as_str()).unwrap_or_default().to_string(),
    };
    let reglages = crate::lire_reglages(&app);
    crate::ecrire_reglages(&app, &crate::Reglages { liaison: Some(liaison), ..reglages })?;
    // Démarre avec le PC, caché, pour pouvoir l'éteindre même quand la fenêtre n'a pas été ouverte (pas en version
    // de développement : elle ne s'inscrit pas au démarrage du PC).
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
        let Ok(url) = base.join("api/computers/agent/poll") else { return };
        let rapport = serde_json::json!({
            "address": adresse_vers(&base).map(|a| a.to_string()).unwrap_or_default(),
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
                executer(&ordre);
            }
            _ => tokio::time::sleep(PAUSE_ERREUR).await,
        }
    }
}

/// Les deux seuls ordres possibles. Éteindre laisse une minute d'avertissement à l'écran (annulable sous Windows
/// avec « shutdown /a »), pour ne pas perdre un travail en cours.
fn executer(ordre: &str) {
    // Une version de développement n'éteint jamais le PC de celui qui la teste : elle note seulement l'ordre.
    if cfg!(debug_assertions) {
        eprintln!("[essai] ordre reçu, non exécuté : {ordre}");
        return;
    }
    let commande: Option<(&str, Vec<&str>)> = match (ordre, cfg!(windows)) {
        ("shutdown", true) => Some((
            "shutdown.exe",
            vec!["/s", "/t", "60", "/c", "Nestor va éteindre ce PC dans une minute. Pour annuler : shutdown /a"],
        )),
        ("sleep", true) => Some(("rundll32.exe", vec!["powrprof.dll,SetSuspendState", "0,1,0"])),
        ("shutdown", false) => Some(("systemctl", vec!["poweroff"])),
        ("sleep", false) => Some(("systemctl", vec!["suspend"])),
        _ => None,
    };
    let Some((programme, arguments)) = commande else { return };
    let mut c = std::process::Command::new(programme);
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
        }
    });
    let script = format!("window.nestorBureau = Object.assign(window.nestorBureau || {{}}, {infos});");
    let _ = fenetre.eval(script + "window.dispatchEvent(new CustomEvent('nestor-bureau'));");
}
