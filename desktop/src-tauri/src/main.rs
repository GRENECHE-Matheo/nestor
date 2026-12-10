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
    menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    webview::NewWindowResponse,
    AppHandle, Emitter, Manager, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder, Wry,
};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;
use tauri_plugin_updater::UpdaterExt;

/// Ports essayés pendant la recherche : 3552 (port par défaut) et 3553.
const DEPOT_PROBLEMES: &str = "https://github.com/GRENECHE-Matheo/nestor/issues/new";
const PORTS: [u16; 2] = [3552, 3553];

#[derive(Default, Serialize, Deserialize)]
struct Reglages {
    serveur: Option<String>,
    /// Mises à jour installées toutes seules au démarrage (oui tant qu'on ne l'a pas coupé).
    #[serde(default)]
    maj_auto: Option<bool>,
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
    let reglages = Reglages { serveur: Some(url.as_str().trim_end_matches('/').to_string()), ..lire_reglages(&app) };
    ecrire_reglages(&app, &reglages)?;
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

/// Page locale de l'appli, avec une demande (« changer=1 », « maj=1 »).
fn page_locale(demande: &str) -> Url {
    let base = if cfg!(windows) { "http://tauri.localhost/index.html" } else { "tauri://localhost/index.html" };
    let mut u = Url::parse(base).expect("url");
    u.set_query(Some(demande));
    u
}

/// Revient à la page locale pour choisir un autre serveur.
fn changer_de_serveur(app: &AppHandle) {
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(page_locale("changer=1"));
    }
    montrer(app);
}

/// Page locale de l'appli : tauri://localhost (Linux) ou http://tauri.localhost (Windows).
fn est_page_locale(url: &Url) -> bool {
    url.scheme() == "tauri" || (url.scheme() == "http" && url.host_str() == Some("tauri.localhost"))
}

/// Au démarrage : s'il existe une nouvelle version, elle s'installe tout de suite, sans fenêtre d'installation, puis
/// Nestor se rouvre. Déjà téléchargée en arrière-plan, elle s'installe en un instant ; sinon la page locale montre le
/// téléchargement. Rien ne se fait si les mises à jour automatiques sont coupées, sauf à la demande.
/// Renvoie false quand il n'y a rien à installer.
#[tauri::command]
async fn mettre_a_jour(app: AppHandle, fenetre: WebviewWindow, demandee: bool) -> bool {
    if cfg!(debug_assertions) || (!demandee && lire_reglages(&app).maj_auto == Some(false)) {
        return false;
    }
    let Ok(updater) = app.updater_builder().timeout(Duration::from_secs(6)).build() else {
        return false;
    };
    let maj = match updater.check().await {
        Ok(Some(maj)) => maj,
        Ok(None) => {
            // À jour : une mise à jour gardée d'avance a déjà été installée.
            oublier_maj(&app);
            return false;
        }
        Err(_) => return false,
    };
    let actuelle = app.package_info().version.to_string();
    let version = maj.version.clone();
    let envoyer = |recu: u64, total: Option<u64>, installation: bool| {
        let _ = fenetre.emit(
            "maj",
            Progression { actuelle: actuelle.clone(), version: version.clone(), recu, total, installation },
        );
    };
    let prete = fichier_maj(&app, &maj.version)
        .and_then(|fichier| std::fs::read(fichier).ok())
        .filter(|octets| maj.verify(octets).is_ok());
    let octets = match prete {
        Some(octets) => octets,
        None => {
            envoyer(0, None, false);
            // Un message par pour cent suffit à la barre de progression.
            let (mut recu, mut dernier) = (0u64, None);
            let telecharge = maj
                .download(
                    |morceau, total| {
                        recu += morceau as u64;
                        let pourcent = total.filter(|t| *t > 0).map(|t| recu * 100 / t);
                        if pourcent != dernier {
                            dernier = pourcent;
                            envoyer(recu, total, false);
                        }
                    },
                    || {},
                )
                .await;
            match telecharge {
                Ok(octets) => octets,
                Err(_) => return false,
            }
        }
    };
    envoyer(0, None, true);
    // Sous Windows, l'installation (sans fenêtre) ferme Nestor ici et le rouvre ensuite.
    if maj.install(&octets).is_ok() {
        app.restart();
    }
    false
}

/// Dossier où une mise à jour téléchargée d'avance attend le prochain démarrage.
fn dossier_maj(app: &AppHandle) -> Option<PathBuf> {
    app.path().app_cache_dir().ok().map(|d| d.join("mise-a-jour"))
}

fn fichier_maj(app: &AppHandle, version: &str) -> Option<PathBuf> {
    dossier_maj(app).map(|d| d.join(format!("nestor-{version}.maj")))
}

fn oublier_maj(app: &AppHandle) {
    if let Some(dossier) = dossier_maj(app) {
        let _ = std::fs::remove_dir_all(dossier);
    }
}

/// En arrière-plan : la nouvelle version est téléchargée (signature vérifiée) et gardée pour le prochain démarrage ; une
/// notification et le menu de la barre des tâches proposent de l'installer tout de suite. Si les mises à jour
/// automatiques sont coupées, le menu la signale seulement.
async fn preparer_mise_a_jour(app: &AppHandle) {
    let Ok(updater) = app.updater() else { return };
    let Ok(Some(maj)) = updater.check().await else { return };
    let auto = lire_reglages(app).maj_auto != Some(false);
    if auto {
        let Some(fichier) = fichier_maj(app, &maj.version) else { return };
        // Même vérification de signature qu'au téléchargement : un fichier abîmé est téléchargé à nouveau.
        let prete = std::fs::read(&fichier).is_ok_and(|octets| maj.verify(&octets).is_ok());
        if !prete {
            let Ok(octets) = maj.download(|_, _| {}, || {}).await else { return };
            oublier_maj(app);
            let Some(dossier) = fichier.parent() else { return };
            // Écrit à côté puis renommé : un fichier à moitié écrit n'est jamais pris pour une mise à jour prête.
            let partiel = fichier.with_extension("partiel");
            if std::fs::create_dir_all(dossier).is_err()
                || std::fs::write(&partiel, &octets).is_err()
                || std::fs::rename(&partiel, &fichier).is_err()
            {
                return;
            }
            let _ = app
                .notification()
                .builder()
                .title(format!("Nestor {} est prêt", maj.version))
                .body("La mise à jour s'installera à la prochaine ouverture de Nestor, ou tout de suite depuis son menu près de l'horloge.")
                .show();
        }
    }
    if let Some(menu) = app.try_state::<MenuMiseAJour>() {
        let texte = if auto { "Redémarrer pour installer Nestor" } else { "Installer Nestor" };
        let _ = menu.0.set_text(format!("{texte} {}", maj.version));
    }
}

/// Pendant que Nestor tourne : une minute après l'ouverture, puis toutes les 6 heures, la mise à jour suivante est
/// préparée sans rien interrompre.
async fn surveiller_mises_a_jour(app: AppHandle) {
    tokio::time::sleep(Duration::from_secs(60)).await;
    loop {
        preparer_mise_a_jour(&app).await;
        tokio::time::sleep(Duration::from_secs(6 * 60 * 60)).await;
    }
}

/// Coupe ou remet les mises à jour automatiques ; la case du menu se coche toute seule au clic.
fn basculer_maj_auto(app: &AppHandle) {
    let reglages = lire_reglages(app);
    let maj_auto = reglages.maj_auto == Some(false);
    let _ = ecrire_reglages(app, &Reglages { maj_auto: Some(maj_auto), ..reglages });
}

/// Repasse par la page locale, qui installe la mise à jour s'il y en a une (ou dit que Nestor est à jour).
fn installer_mise_a_jour(app: &AppHandle) {
    *app.state::<Serveur>().0.lock().expect("verrou") = None;
    if let Some(f) = fenetre(app) {
        let _ = f.navigate(page_locale("maj=1"));
    }
    montrer(app);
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
                ouvrir_dans_le_navigateur(&app_nav, url.as_str());
            }
            false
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
    let menu = Menu::with_items(app, &[&ouvrir, &recharger, &changer, &maj, &maj_auto, &signaler, &separateur, &quitter])?;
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
            "maj" => installer_mise_a_jour(app),
            "maj_auto" => basculer_maj_auto(app),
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
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .manage(Serveur::default())
        .invoke_handler(tauri::generate_handler![serveur_enregistre, chercher, verifier, ouvrir, mettre_a_jour])
        .setup(|app| {
            let handle = app.handle().clone();
            creer_fenetre(&handle)?;
            creer_icone_barre(&handle)?;
            // Au démarrage, la page locale installe déjà la mise à jour du moment (mettre_a_jour).
            if !cfg!(debug_assertions) {
                tauri::async_runtime::spawn(surveiller_mises_a_jour(handle.clone()));
            }
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("Nestor n'a pas pu démarrer");
}
