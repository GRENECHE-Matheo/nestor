// Nestor pour Windows et Linux : ouvre ton serveur Nestor dans sa propre fenêtre.
// La page locale (ui/) sert seulement à trouver et choisir le serveur ; ensuite la fenêtre
// affiche Nestor lui-même. Les pages du serveur n'ont accès à aucune commande de l'appli.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::{
    net::Ipv4Addr,
    path::PathBuf,
    sync::{Arc, Mutex},
    time::Duration,
};

use futures::{stream, StreamExt};
use serde::{Deserialize, Serialize};
use tauri::{
    menu::{Menu, MenuItem, PredefinedMenuItem},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    webview::NewWindowResponse,
    AppHandle, Manager, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder,
};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};
use tauri_plugin_opener::OpenerExt;
use tauri_plugin_updater::UpdaterExt;

/// Ports essayés pendant la recherche : 3552 (port par défaut) et 3553.
const DEPOT_PROBLEMES: &str = "https://github.com/GRENECHE-Matheo/nestor/issues/new";
const PORTS: [u16; 2] = [3552, 3553];

#[derive(Default, Serialize, Deserialize)]
struct Reglages {
    serveur: Option<String>,
}

/// Adresse du serveur actuellement ouvert, partagée avec le filtre de navigation.
#[derive(Default, Clone)]
struct Serveur(Arc<Mutex<Option<Url>>>);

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
    }
    std::fs::write(f, serde_json::to_string_pretty(r).unwrap_or_default()).map_err(|e| e.to_string())
}

fn client(rapide: bool) -> reqwest::Client {
    let (connexion, total) = if rapide { (700, 1500) } else { (2500, 5000) };
    reqwest::Client::builder()
        .connect_timeout(Duration::from_millis(connexion))
        .timeout(Duration::from_millis(total))
        .no_proxy()
        .build()
        .expect("client HTTP")
}

/// Transforme « 192.168.1.50:3552 » ou « nas.local » en adresse complète.
fn normaliser(adresse: &str) -> Result<Url, String> {
    let a = adresse.trim();
    if a.is_empty() {
        return Err("adresse".into());
    }
    let avec_schema = if a.contains("://") { a.to_string() } else { format!("http://{a}") };
    let mut url = Url::parse(&avec_schema).map_err(|_| "adresse")?;
    if !matches!(url.scheme(), "http" | "https") || url.host_str().is_none() {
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

#[tauri::command]
fn serveur_enregistre(app: AppHandle) -> Option<String> {
    lire_reglages(&app).serveur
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
async fn chercher() -> Vec<Trouve> {
    let mut cibles: Vec<Url> = PORTS
        .iter()
        .map(|port| Url::parse(&format!("http://127.0.0.1:{port}/")).expect("url"))
        .collect();
    cibles.extend(cibles_reseau(&reseaux_locaux()));
    sonder_tout(cibles).await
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
async fn verifier(adresse: String) -> Result<Trouve, String> {
    let url = normaliser(&adresse)?;
    sonder(&client(false), &url).await.ok_or_else(|| "injoignable".to_string())
}

#[tauri::command]
async fn ouvrir(app: AppHandle, adresse: String) -> Result<(), String> {
    let url = normaliser(&adresse)?;
    sonder(&client(false), &url).await.ok_or("injoignable")?;
    ecrire_reglages(&app, &Reglages { serveur: Some(url.as_str().trim_end_matches('/').to_string()) })?;
    aller_au_serveur(&app, url);
    Ok(())
}

fn fenetre(app: &AppHandle) -> Option<WebviewWindow> {
    app.get_webview_window("main")
}

fn montrer(app: &AppHandle) {
    if let Some(f) = fenetre(app) {
        let _ = f.unminimize();
        let _ = f.show();
        let _ = f.set_focus();
    }
}

fn aller_au_serveur(app: &AppHandle, url: Url) {
    *app.state::<Serveur>().0.lock().expect("verrou") = Some(url.clone());
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(url);
    }
}

/// Revient à la page locale pour choisir un autre serveur.
fn changer_de_serveur(app: &AppHandle) {
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let base = if cfg!(windows) { "http://tauri.localhost/index.html" } else { "tauri://localhost/index.html" };
        let mut u = Url::parse(base).expect("url");
        u.set_query(Some("changer=1"));
        let _ = f.navigate(u);
    }
    montrer(app);
}

/// Page locale de l'appli : tauri://localhost (Linux) ou http://tauri.localhost (Windows).
fn est_page_locale(url: &Url) -> bool {
    url.scheme() == "tauri" || (url.scheme() == "http" && url.host_str() == Some("tauri.localhost"))
}

async fn chercher_mise_a_jour(app: AppHandle, manuel: bool) {
    let Ok(updater) = app.updater() else { return };
    match updater.check().await {
        Ok(Some(maj)) => {
            let version = maj.version.clone();
            let app2 = app.clone();
            app.dialog()
                .message(format!("Nestor {version} est disponible. L'installer maintenant ?"))
                .title("Mise à jour de Nestor")
                .buttons(MessageDialogButtons::OkCancelCustom("Mettre à jour".into(), "Plus tard".into()))
                .show(move |oui| {
                    if oui {
                        tauri::async_runtime::spawn(async move {
                            if maj.download_and_install(|_, _| {}, || {}).await.is_ok() {
                                app2.restart();
                            } else {
                                app2.dialog()
                                    .message("La mise à jour n'a pas pu s'installer. Réessaie plus tard.")
                                    .title("Mise à jour de Nestor")
                                    .show(|_| {});
                            }
                        });
                    }
                });
        }
        Ok(None) if manuel => {
            app.dialog().message("Nestor est à jour.").title("Mise à jour de Nestor").show(|_| {});
        }
        Err(_) if manuel => {
            app.dialog()
                .message("Impossible de vérifier les mises à jour pour l'instant.")
                .title("Mise à jour de Nestor")
                .show(|_| {});
        }
        _ => {}
    }
}

fn creer_fenetre(app: &AppHandle) -> tauri::Result<()> {
    let serveur = app.state::<Serveur>().inner().clone();
    let pour_navigation = serveur.clone();
    let app_nav = app.clone();
    let app_popup = app.clone();
    WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
        .title("Nestor")
        .inner_size(1360.0, 860.0)
        .min_inner_size(900.0, 600.0)
        .background_color(tauri::window::Color(11, 13, 18, 255))
        // Reste sur Nestor ; tout autre site s'ouvre dans le navigateur.
        .on_navigation(move |url| {
            if est_page_locale(url) {
                return true;
            }
            let courant = pour_navigation.0.lock().expect("verrou").clone();
            if courant.is_some_and(|s| s.origin() == url.origin()) {
                return true;
            }
            if matches!(url.scheme(), "http" | "https" | "mailto") {
                let _ = app_nav.opener().open_url(url.as_str(), None::<&str>);
            }
            false
        })
        // Liens « nouvel onglet » (tuiles des applis…) : navigateur par défaut.
        .on_new_window(move |url, _| {
            if matches!(url.scheme(), "http" | "https" | "mailto") {
                let _ = app_popup.opener().open_url(url.as_str(), None::<&str>);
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
    let _ = app.opener().open_url(url.as_str(), None::<&str>);
}

fn creer_icone_barre(app: &AppHandle) -> tauri::Result<()> {
    let ouvrir = MenuItem::with_id(app, "ouvrir", "Ouvrir Nestor", true, None::<&str>)?;
    let recharger = MenuItem::with_id(app, "recharger", "Recharger", true, None::<&str>)?;
    let changer = MenuItem::with_id(app, "changer", "Changer de serveur…", true, None::<&str>)?;
    let maj = MenuItem::with_id(app, "maj", "Rechercher une mise à jour", true, None::<&str>)?;
    let signaler = MenuItem::with_id(app, "signaler", "Signaler un problème…", true, None::<&str>)?;
    let quitter = MenuItem::with_id(app, "quitter", "Quitter", true, None::<&str>)?;
    let separateur = PredefinedMenuItem::separator(app)?;
    let menu = Menu::with_items(app, &[&ouvrir, &recharger, &changer, &maj, &signaler, &separateur, &quitter])?;
    let mut icone = TrayIconBuilder::with_id("nestor")
        .tooltip("Nestor")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, e| match e.id().as_ref() {
            "ouvrir" => montrer(app),
            "recharger" => {
                if let Some(f) = fenetre(app) {
                    let _ = f.reload();
                }
            }
            "changer" => changer_de_serveur(app),
            "maj" => {
                tauri::async_runtime::spawn(chercher_mise_a_jour(app.clone(), true));
            }
            "signaler" => signaler_un_probleme(app),
            "quitter" => app.exit(0),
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
    tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _, _| montrer(app)))
        .plugin(tauri_plugin_window_state::Builder::default().build())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .manage(Serveur::default())
        .invoke_handler(tauri::generate_handler![serveur_enregistre, chercher, verifier, ouvrir])
        .setup(|app| {
            let handle = app.handle().clone();
            creer_fenetre(&handle)?;
            creer_icone_barre(&handle)?;
            if !cfg!(debug_assertions) {
                let h = handle.clone();
                tauri::async_runtime::spawn(async move {
                    tokio::time::sleep(Duration::from_secs(8)).await;
                    chercher_mise_a_jour(h, false).await;
                });
            }
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("Nestor n'a pas pu démarrer");
}
