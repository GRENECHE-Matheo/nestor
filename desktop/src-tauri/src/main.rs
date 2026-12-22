// Nestor pour Windows et Linux : ouvre ton serveur Nestor dans sa propre fenêtre.
// La page locale (ui/) sert seulement à trouver et choisir le serveur ; ensuite la fenêtre
// affiche Nestor lui-même. Les pages du serveur n'ont accès à aucune commande de l'appli.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod application;
mod assistant;
mod liaison;
mod maj;
#[cfg(windows)]
mod vault;
mod wol_setup;

use std::{
    net::Ipv4Addr,
    path::PathBuf,
    sync::{
        atomic::{AtomicBool, Ordering},
        Arc, Mutex,
    },
    time::Duration,
};

use futures::{stream, StreamExt};
use serde::{Deserialize, Serialize};
use tauri::{
    menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    webview::{NewWindowResponse, PageLoadEvent},
    AppHandle, Emitter, Manager, Url, Webview, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent, Wry,
};
use tauri_plugin_opener::OpenerExt;

/// Ports essayés pendant la recherche : 3552 (port par défaut) et 3553.
const DEPOT_PROBLEMES: &str = "https://github.com/GRENECHE-Matheo/nestor/issues/new";
const PORTS: [u16; 2] = [3552, 3553];

#[derive(Default, Serialize, Deserialize)]
struct Reglages {
    serveur: Option<String>,
    /// Mises à jour téléchargées et installées toutes seules (oui tant qu'on ne l'a pas coupé).
    #[serde(default)]
    maj_auto: Option<bool>,
    /// Ce PC est relié à « Mes PC » : Nestor peut l'éteindre, le redémarrer ou le mettre en veille.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    liaison: Option<liaison::Liaison>,
}

/// Adresse du serveur actuellement ouvert, partagée avec le filtre de navigation.
#[derive(Default, Clone)]
struct Serveur(Arc<Mutex<Option<Url>>>);

/// Entrée « mise à jour » du menu de la barre des tâches : elle annonce une nouvelle version.
struct MenuMiseAJour(MenuItem<Wry>);

/// Avancement d'une mise à jour, envoyé à la page locale pour sa barre de progression.
#[derive(Clone, Serialize)]
struct Progression {
    actuelle: String,
    version: String,
    recu: u64,
    total: Option<u64>,
    installation: bool,
}

#[derive(Serialize)]
struct Trouve {
    url: String,
    /// Aucun compte n'existe encore : Nestor affichera « Créez votre compte ».
    nouveau: bool,
}

fn fichier_reglages(app: &AppHandle) -> Option<PathBuf> {
    app.path().app_config_dir().ok().map(|d| d.join("reglages.json"))
}

fn lire_reglages(app: &AppHandle) -> Reglages {
    fichier_reglages(app)
        .and_then(|f| std::fs::read_to_string(f).ok())
        .and_then(|t| serde_json::from_str(&t).ok())
        .unwrap_or_default()
}

fn ecrire_reglages(app: &AppHandle, r: &Reglages) -> Result<(), String> {
    let f = fichier_reglages(app).ok_or("dossier")?;
    if let Some(d) = f.parent() {
        std::fs::create_dir_all(d).map_err(|e| e.to_string())?;
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let _ = std::fs::set_permissions(d, std::fs::Permissions::from_mode(0o700));
        }
    }
    let contenu = serde_json::to_string_pretty(r).unwrap_or_default();
    let temporaire = f.with_extension(format!("tmp.{}", std::process::id()));
    #[cfg(unix)]
    {
        use std::io::Write;
        use std::os::unix::fs::OpenOptionsExt;
        let mut fichier = std::fs::OpenOptions::new()
            .create(true)
            .write(true)
            .truncate(true)
            .mode(0o600)
            .open(&temporaire)
            .map_err(|e| e.to_string())?;
        fichier.write_all(contenu.as_bytes()).map_err(|e| e.to_string())?;
        fichier.sync_all().map_err(|e| e.to_string())?;
    }
    #[cfg(not(unix))]
    {
        std::fs::write(&temporaire, contenu.as_bytes()).map_err(|e| e.to_string())?;
    }
    std::fs::rename(&temporaire, &f).map_err(|e| {
        let _ = std::fs::remove_file(&temporaire);
        e.to_string()
    })
}

fn client(rapide: bool) -> reqwest::Client {
    let (connexion, total) = if rapide { (700, 1500) } else { (2500, 5000) };
    reqwest::Client::builder()
        .connect_timeout(Duration::from_millis(connexion))
        .timeout(Duration::from_millis(total))
        .redirect(reqwest::redirect::Policy::none())
        .no_proxy()
        .build()
        .expect("client HTTP")
}

/// Transforme « 192.168.1.50:3552 » ou « nas.local » en adresse complète, sans identifiants intégrés.
fn normaliser(adresse: &str) -> Result<Url, String> {
    let a = adresse.trim();
    if a.is_empty() {
        return Err("adresse".into());
    }
    let avec_schema = if a.contains("://") { a.to_string() } else { format!("http://{a}") };
    let mut url = Url::parse(&avec_schema).map_err(|_| "adresse")?;
    if !matches!(url.scheme(), "http" | "https")
        || url.host_str().is_none()
        || !url.username().is_empty()
        || url.password().is_some()
    {
        return Err("adresse".into());
    }
    url.set_path("/");
    url.set_query(None);
    url.set_fragment(None);
    Ok(url)
}

/// Un Nestor répond à /api/auth/setup avec { data: { required: bool } }.
async fn sonder(client: &reqwest::Client, base: &Url) -> Option<Trouve> {
    let r = client.get(base.join("api/auth/setup").ok()?).send().await.ok()?;
    if !r.status().is_success() {
        return None;
    }
    let v: serde_json::Value = r.json().await.ok()?;
    let nouveau = v.get("data")?.get("required")?.as_bool()?;
    Some(Trouve { url: base.as_str().trim_end_matches('/').to_string(), nouveau })
}

/// Réseaux locaux en IPv4 privé (au plus 4), pour la recherche automatique.
fn reseaux_locaux() -> Vec<[u8; 3]> {
    let mut reseaux: Vec<[u8; 3]> = Vec::new();
    for i in if_addrs::get_if_addrs().unwrap_or_default() {
        if let std::net::IpAddr::V4(ip) = i.ip() {
            if ip.is_private() && !ip.is_loopback() {
                let o = ip.octets();
                let r = [o[0], o[1], o[2]];
                if !reseaux.contains(&r) {
                    reseaux.push(r);
                }
            }
        }
    }
    reseaux.truncate(4);
    reseaux
}

pub(crate) fn verifier_page_locale(webview: &Webview) -> Result<(), String> {
    if webview.label() != "main" || !webview.url().is_ok_and(|u| est_page_locale(&u)) {
        return Err("window".into());
    }
    Ok(())
}

#[tauri::command]
fn serveur_enregistre(app: AppHandle, webview: Webview) -> Result<Option<String>, String> {
    verifier_page_locale(&webview)?;
    Ok(lire_reglages(&app).serveur)
}

fn cibles_reseau(reseaux: &[[u8; 3]]) -> Vec<Url> {
    let mut cibles = Vec::new();
    for r in reseaux {
        for h in 1..=254u8 {
            let ip = Ipv4Addr::new(r[0], r[1], r[2], h);
            for port in PORTS {
                cibles.push(Url::parse(&format!("http://{ip}:{port}/")).expect("url"));
            }
        }
    }
    cibles
}

#[tauri::command]
async fn chercher(webview: Webview) -> Result<Vec<Trouve>, String> {
    verifier_page_locale(&webview)?;
    let mut cibles: Vec<Url> = PORTS
        .iter()
        .map(|port| Url::parse(&format!("http://127.0.0.1:{port}/")).expect("url"))
        .collect();
    cibles.extend(cibles_reseau(&reseaux_locaux()));
    Ok(sonder_tout(cibles).await)
}

async fn sonder_tout(cibles: Vec<Url>) -> Vec<Trouve> {
    let c = client(true);
    let mut trouves: Vec<Trouve> = stream::iter(cibles)
        .map(|u| {
            let c = c.clone();
            async move { sonder(&c, &u).await }
        })
        .buffer_unordered(256)
        .filter_map(|t| async move { t })
        .collect()
        .await;
    trouves.sort_by(|a, b| a.url.cmp(&b.url));
    trouves
}

#[tauri::command]
async fn verifier(webview: Webview, adresse: String) -> Result<Trouve, String> {
    verifier_page_locale(&webview)?;
    let url = normaliser(&adresse)?;
    sonder(&client(false), &url).await.ok_or_else(|| "injoignable".to_string())
}

#[tauri::command]
async fn ouvrir(app: AppHandle, webview: Webview, adresse: String) -> Result<(), String> {
    verifier_page_locale(&webview)?;
    let url = normaliser(&adresse)?;
    sonder(&client(false), &url).await.ok_or("injoignable")?;
    let reglages = Reglages { serveur: Some(url.as_str().trim_end_matches('/').to_string()), ..lire_reglages(&app) };
    ecrire_reglages(&app, &reglages)?;
    aller_au_serveur(&app, url);
    Ok(())
}

/// Empêche deux créations simultanées de la fenêtre « main » (double-clic rapide, single_instance + icône…).
static CREATION_FENETRE: AtomicBool = AtomicBool::new(false);

fn fenetre(app: &AppHandle) -> Option<tauri::Webview> {
    app.get_webview("main")
}

/// Crée « main » hors du thread de la boucle d'événements Win32 (single_instance, menu/clic barre des tâches) :
/// appeler WebviewWindowBuilder::build() de manière synchrone dans ces callbacks provoque un deadlock WebView2 sous Windows.
fn creer_fenetre_async(app: &AppHandle, page: &'static str) {
    if CREATION_FENETRE.swap(true, Ordering::SeqCst) {
        return;
    }
    let handle = app.clone();
    std::thread::spawn(move || {
        if handle.get_window("main").is_none() {
            let _ = creer_fenetre(&handle, page);
        }
        CREATION_FENETRE.store(false, Ordering::SeqCst);
    });
}

fn montrer(app: &AppHandle) {
    if let Some(f) = app.get_window("main") {
        let _ = f.unminimize();
        let _ = f.show();
        let _ = f.set_focus();
    } else {
        creer_fenetre_async(app, "index.html");
    }
}

fn aller_au_serveur(app: &AppHandle, url: Url) {
    *app.state::<Serveur>().0.lock().expect("verrou") = Some(url.clone());
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(url);
    }
}

/// Page locale de l'appli, avec une demande (« changer=1 », « maj=1 »).
fn page_locale(demande: &str) -> Url {
    let base = if cfg!(windows) { "http://tauri.localhost/index.html" } else { "tauri://localhost/index.html" };
    let mut u = Url::parse(base).expect("url");
    u.set_query(Some(demande));
    u
}

/// Ouvre la page locale d'assistant Wake-on-LAN (100 % locale, jamais déclenchable à distance).
fn ouvrir_assistant_wol(app: &AppHandle) {
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(page_locale("wol=1"));
        montrer(app);
    } else {
        creer_fenetre_async(app, "index.html?wol=1");
    }
}

/// Revient à la page locale pour choisir un autre serveur.
fn changer_de_serveur(app: &AppHandle) {
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(page_locale("changer=1"));
        montrer(app);
    } else {
        creer_fenetre_async(app, "index.html?changer=1");
    }
}

/// Page locale de l'appli : strictement http://tauri.localhost (Windows) ou tauri://localhost (Linux), sans port.
fn est_page_locale(url: &Url) -> bool {
    #[cfg(windows)]
    {
        url.scheme() == "http" && url.host_str() == Some("tauri.localhost") && url.port().is_none()
    }
    #[cfg(not(windows))]
    {
        url.scheme() == "tauri" && url.host_str() == Some("localhost") && url.port().is_none()
    }
}

/// Page locale `?maj=1` (menu, ou bouton « Mettre à jour » de la page Nestor) : la version prête s'installe tout de
/// suite et Nestor se rouvre dessus ; sinon la page montre son téléchargement. Renvoie false quand Nestor est à jour.
#[tauri::command]
async fn mettre_a_jour(app: AppHandle, fenetre: WebviewWindow) -> Result<bool, String> {
    if fenetre.label() != "main" || !fenetre.url().is_ok_and(|u| est_page_locale(&u)) {
        return Err("window".into());
    }
    let actuelle = app.package_info().version.to_string();
    if let Some(version) = maj::version_prete(&app) {
        let _ = fenetre
            .emit("maj", Progression { actuelle, version, recu: 0, total: None, installation: true });
        return Ok(maj::maintenant(&app));
    }
    Ok(maj::installer_devant_vous(&app, |version, recu, total, installation| {
        let _ = fenetre.emit("maj", Progression { actuelle: actuelle.clone(), version, recu, total, installation });
    })
    .await)
}

/// Coupe ou remet les mises à jour automatiques ; la case du menu se coche toute seule au clic.
fn basculer_maj_auto(app: &AppHandle) {
    let reglages = lire_reglages(app);
    let maj_auto = reglages.maj_auto == Some(false);
    let _ = ecrire_reglages(app, &Reglages { maj_auto: Some(maj_auto), ..reglages });
}

/// Passe à la version déjà prête ; sinon la page locale la télécharge devant vous (ou dit que Nestor est à jour).
fn installer_mise_a_jour(app: &AppHandle) {
    if maj::maintenant(app) {
        return;
    }
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(page_locale("maj=1"));
        montrer(app);
    } else {
        creer_fenetre_async(app, "index.html?maj=1");
    }
}

fn creer_fenetre(app: &AppHandle, page: &str) -> tauri::Result<()> {
    let serveur = app.state::<Serveur>().inner().clone();
    let pour_navigation = serveur.clone();
    let app_nav = app.clone();
    let app_popup = app.clone();
    WebviewWindowBuilder::new(app, "main", WebviewUrl::App(page.into()))
        .title("Nestor")
        .inner_size(1360.0, 860.0)
        .min_inner_size(900.0, 600.0)
        .background_color(tauri::window::Color(11, 13, 18, 255))
        .visible(true)
        // Un fichier glissé dans la fenêtre va à la page (pack de textures…), pas à l'appli.
        .disable_drag_drop_handler()
        // Reste sur Nestor ; tout autre site s'ouvre dans le navigateur.
        .on_navigation(move |url| {
            let courant = pour_navigation.0.lock().expect("verrou").clone();
            if application::handle(&app_nav, url, courant.as_ref()) {
                return false;
            }
            if url == &page_locale("assistant=1") {
                assistant::ouvrir(&app_nav);
                return false;
            }
            if url.path() == "/assistant.html" && est_page_locale(url) { return false; }
            if est_page_locale(url) {
                return true;
            }
            if courant.is_some_and(|s| s.origin() == url.origin()) {
                return true;
            }
            if matches!(url.scheme(), "http" | "https" | "mailto") {
                ouvrir_dans_le_navigateur(&app_nav, url.as_str());
            }
            false
        })
        // Chaque page de Nestor apprend si une nouvelle version de l'appli attend (bouton « Mettre à jour »).
        .on_page_load(|f, chargement| {
            if matches!(chargement.event(), PageLoadEvent::Started) {
                application::close(f.app_handle());
                assistant::fermer(f.app_handle());
            }
            if matches!(chargement.event(), PageLoadEvent::Finished) {
                maj::signaler_page(f.app_handle());
                liaison::signaler_page(f.app_handle());
            }
        })
        // Liens « nouvel onglet » (tuiles des applis…) : navigateur par défaut.
        .on_new_window(move |url, _| {
            if matches!(url.scheme(), "http" | "https" | "mailto") {
                ouvrir_dans_le_navigateur(&app_popup, url.as_str());
            }
            NewWindowResponse::Deny
        })
        .build()?;
    Ok(())
}

/// Opens Nestor's bug form on GitHub, already holding the app version and system: the person
/// describes the problem and sends it there, so the app needs no account or key of its own.
fn signaler_un_probleme(app: &AppHandle) {
    let infos = format!(
        "Appli de bureau Nestor : {}
Système : {} {}",
        app.package_info().version,
        std::env::consts::OS,
        std::env::consts::ARCH
    );
    let mut url = Url::parse(DEPOT_PROBLEMES).expect("url");
    url.query_pairs_mut().append_pair("template", "bug.yml").append_pair("environment", &infos);
    ouvrir_dans_le_navigateur(app, url.as_str());
}

/// Ouvre une adresse dans le navigateur par défaut, au premier plan. Sous Windows, un navigateur déjà
/// ouvert n'a pas le droit de passer devant : l'onglet s'ouvrait caché et l'icône clignotait seulement
/// dans la barre des tâches. Nestor, au premier plan puisqu'on vient de cliquer, lui donne ce droit.
fn ouvrir_dans_le_navigateur(app: &AppHandle, url: &str) {
    #[cfg(windows)]
    // SAFETY: appel Windows sans pointeur ; sans effet si Nestor n'est pas au premier plan.
    unsafe {
        use windows_sys::Win32::UI::WindowsAndMessaging::{AllowSetForegroundWindow, ASFW_ANY};
        AllowSetForegroundWindow(ASFW_ANY);
    }
    let _ = app.opener().open_url(url, None::<&str>);
}

fn creer_icone_barre(app: &AppHandle) -> tauri::Result<()> {
    let ouvrir = MenuItem::with_id(app, "ouvrir", "Ouvrir Nestor", true, None::<&str>)?;
    let chat = MenuItem::with_id(app, "assistant", "Nestor · GPT, Claude, Gemini, Mistral…", true, None::<&str>)?;
    let wol = MenuItem::with_id(app, "wol", "Configurer l’allumage à distance (WoL)…", true, None::<&str>)?;
    let recharger = MenuItem::with_id(app, "recharger", "Recharger", true, None::<&str>)?;
    let changer = MenuItem::with_id(app, "changer", "Changer de serveur…", true, None::<&str>)?;
    let maj = MenuItem::with_id(app, "maj", "Rechercher une mise à jour", true, None::<&str>)?;
    app.manage(MenuMiseAJour(maj.clone()));
    let maj_auto = CheckMenuItem::with_id(
        app,
        "maj_auto",
        "Mises à jour automatiques",
        true,
        lire_reglages(app).maj_auto != Some(false),
        None::<&str>,
    )?;
    let signaler = MenuItem::with_id(app, "signaler", "Signaler un problème…", true, None::<&str>)?;
    let quitter = MenuItem::with_id(app, "quitter", "Quitter", true, None::<&str>)?;
    let separateur = PredefinedMenuItem::separator(app)?;
    let menu = Menu::with_items(app, &[&ouvrir, &chat, &wol, &recharger, &changer, &maj, &maj_auto, &signaler, &separateur, &quitter])?;
    let mut icone = TrayIconBuilder::with_id("nestor")
        .tooltip("Nestor")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, e| match e.id().as_ref() {
            "ouvrir" => montrer(app),
            "assistant" => assistant::ouvrir(app),
            "wol" => ouvrir_assistant_wol(app),
            "recharger" => {
                if let Some(f) = fenetre(app) {
                    let _ = f.reload();
                } else {
                    montrer(app);
                }
            }
            "changer" => changer_de_serveur(app),
            "maj" => installer_mise_a_jour(app),
            "maj_auto" => basculer_maj_auto(app),
            "signaler" => signaler_un_probleme(app),
            "quitter" => {
                maj::en_quittant(app);
                app.exit(0);
            }
            _ => {}
        })
        .on_tray_icon_event(|icone, e| {
            if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = e {
                montrer(icone.app_handle());
            }
        });
    if let Some(i) = app.default_window_icon() {
        icone = icone.icon(i.clone());
    }
    icone.build(app)?;
    Ok(())
}

fn main() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _, _| montrer(app)))
        // La fenêtre n'est pas créée au démarrage en arrière-plan : sa visibilité n'est pas restaurée.
        .plugin(
            tauri_plugin_window_state::Builder::default()
                .with_state_flags(tauri_plugin_window_state::StateFlags::all() & !tauri_plugin_window_state::StateFlags::VISIBLE)
                .build(),
        )
        .plugin(tauri_plugin_autostart::init(
            tauri_plugin_autostart::MacosLauncher::LaunchAgent,
            Some(vec![liaison::ARRIERE_PLAN]),
        ))
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .manage(Serveur::default())
        .manage(maj::Disponible::default())
        .invoke_handler(tauri::generate_handler![
            serveur_enregistre,
            chercher,
            verifier,
            ouvrir,
            mettre_a_jour,
            assistant::coffre,
            assistant::discuter,
            assistant::obtenir_cle,
            assistant::modeles,
            assistant::fermer_assistant,
            liaison::relier,
            wol_setup::wol_analyser,
            wol_setup::wol_appliquer,
            wol_setup::wol_restaurer
        ])
        .on_window_event(|f, e| {
            if f.label() == "main" && matches!(e, WindowEvent::Resized(_) | WindowEvent::ScaleFactorChanged { .. }) {
                application::resize(f.app_handle());
            }
            if let WindowEvent::CloseRequested { .. } = e {
                if f.label() != "main" {
                    return;
                }
                application::close(f.app_handle());
                assistant::fermer(f.app_handle());
                CREATION_FENETRE.store(false, Ordering::SeqCst);
                *f.app_handle().state::<Serveur>().0.lock().expect("verrou") = None;
                // Relié à « Mes PC », la fenêtre et son WebView2 sont détruits pour libérer 100 % du GPU/RAM ;
                // seul le processus Rust léger (icône + liaison + mises à jour) reste actif via ExitRequested.
                if liaison::actuelle(f.app_handle()).is_none() {
                    maj::en_quittant(f.app_handle());
                }
            }
        })
        .setup(|app| {
            let handle = app.handle().clone();
            // Une version prête s'installe avant toute fenêtre ; l'installateur rouvre Nestor dessus.
            if maj::au_demarrage(&handle) {
                std::process::exit(0);
            }
            let arriere_plan = std::env::args().any(|a| a == liaison::ARRIERE_PLAN);
            // En arrière-plan au démarrage du PC, aucun WebView2 n'est lancé : 0 % GPU, ~10 Mo de RAM.
            if !arriere_plan {
                creer_fenetre(&handle, "index.html")?;
            }
            creer_icone_barre(&handle)?;
            liaison::demarrer(handle.clone());
            if !cfg!(debug_assertions) {
                tauri::async_runtime::spawn(maj::surveiller(handle.clone()));
            }
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("Nestor n'a pas pu démarrer");

    app.run(|handle, event| {
        if let tauri::RunEvent::ExitRequested { api, code, .. } = event {
            // Quand la dernière fenêtre se ferme (code == None), reste vivant en tâche de fond si ce PC est relié.
            if code.is_none() && liaison::actuelle(handle).is_some() {
                api.prevent_exit();
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normaliser_rejects_credentials() {
        assert!(normaliser("http://user:pass@192.168.1.50:3552").is_err());
        assert!(normaliser("https://user@example.com").is_err());
        assert_eq!(normaliser("192.168.1.50:3552").unwrap().as_str(), "http://192.168.1.50:3552/");
    }

    #[test]
    fn local_page_rejects_ports_and_wrong_scheme() {
        assert!(!est_page_locale(&Url::parse("http://tauri.localhost:8080/index.html").unwrap()));
        assert!(!est_page_locale(&Url::parse("https://tauri.localhost/index.html").unwrap()));
        #[cfg(windows)]
        {
            assert!(est_page_locale(&Url::parse("http://tauri.localhost/index.html").unwrap()));
            assert!(!est_page_locale(&Url::parse("tauri://localhost/index.html").unwrap()));
        }
        #[cfg(not(windows))]
        {
            assert!(est_page_locale(&Url::parse("tauri://localhost/index.html").unwrap()));
            assert!(!est_page_locale(&Url::parse("http://tauri.localhost/index.html").unwrap()));
        }
    }
}
