//! Mises à jour de l'appli de bureau, sans jamais montrer d'installation :
//! - pendant que Nestor tourne (une minute après l'ouverture, puis toutes les heures), la version suivante est
//!   téléchargée en arrière-plan, avec sa signature, vérifiée avant toute installation ;
//! - Windows : elle s'installe sans fenêtre au moment où l'on ferme Nestor. À l'ouverture suivante, Nestor est déjà à
//!   jour. Si Nestor s'est arrêté autrement (PC éteint…), elle s'installe à l'ouverture,
//!   avant qu'aucune fenêtre n'apparaisse, et Nestor s'ouvre directement sur la nouvelle version ;
//! - Linux (AppImage) : le fichier de l'appli est remplacé dès le téléchargement, et la nouvelle version s'ouvre au
//!   lancement suivant. Les paquets .deb et .rpm demandent un mot de passe : le menu propose de les installer.
//!
//! Avec les mises à jour automatiques coupées, rien n'est téléchargé : le menu signale seulement la nouvelle version.
//!
//! Une nouvelle version connue est aussi signalée à la page Nestor ouverte dans la fenêtre : elle montre alors un bouton
//! « Mettre à jour » qui ouvre la page locale `?maj=1`, laquelle installe et relance (voir `mettre_a_jour`).

use std::{path::PathBuf, sync::Mutex, time::Duration};

use semver::Version;
use tauri::{AppHandle, Manager};
use tauri_plugin_updater::UpdaterExt;

use crate::{lire_reglages, MenuMiseAJour};

/// La version plus récente connue, signalée à la page Nestor à chaque chargement.
#[derive(Default)]
pub struct Disponible(Mutex<Option<String>>);

fn version_actuelle(app: &AppHandle) -> Version {
    app.package_info().version.clone()
}

fn automatiques(app: &AppHandle) -> bool {
    !cfg!(debug_assertions) && lire_reglages(app).maj_auto != Some(false)
}

/// Dossier où la version suivante attend d'être installée.
fn dossier(app: &AppHandle) -> Option<PathBuf> {
    app.path().app_cache_dir().ok().map(|d| d.join("mise-a-jour"))
}

/// Efface la mise à jour gardée d'avance (installée, ratée ou dépassée).
pub fn oublier(app: &AppHandle) {
    if let Some(d) = dossier(app) {
        let _ = std::fs::remove_dir_all(d);
    }
}

/// Écrit à côté dans un fichier temporaire unique puis renomme : un fichier à moitié écrit n'est jamais pris pour un fichier complet.
fn ecrire(fichier: &PathBuf, contenu: &[u8]) -> std::io::Result<()> {
    if let Some(d) = fichier.parent() {
        std::fs::create_dir_all(d)?;
    }
    let suffixe = format!(
        "partiel-{}-{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0)
    );
    let partiel = fichier.with_extension(suffixe);
    std::fs::OpenOptions::new()
        .create_new(true)
        .write(true)
        .open(&partiel)
        .and_then(|mut f| std::io::Write::write_all(&mut f, contenu))?;
    std::fs::rename(&partiel, fichier).inspect_err(|_| {
        let _ = std::fs::remove_file(&partiel);
    })
}

/// Vérifie qu'un fichier est bien signé par la clé de Nestor (celle de tauri.conf.json), sans réseau : c'est ce qui
/// permet d'installer à l'ouverture avant toute fenêtre.
fn signature_valide(app: &AppHandle, octets: &[u8], signature: &str) -> bool {
    use base64::Engine;
    let texte = |b64: &str| {
        base64::engine::general_purpose::STANDARD.decode(b64.trim()).ok().and_then(|o| String::from_utf8(o).ok())
    };
    let cle = app.config().plugins.0.get("updater").and_then(|u| u.get("pubkey")).and_then(|v| v.as_str()).and_then(texte);
    let (Some(cle), Some(signature)) = (cle, texte(signature)) else {
        return false;
    };
    let (Ok(cle), Ok(signature)) =
        (minisign_verify::PublicKey::decode(&cle), minisign_verify::Signature::decode(&signature))
    else {
        return false;
    };
    cle.verify(octets, &signature, true).is_ok()
}

/// Installateur Windows téléchargé d'avance et prêt : signature vérifiée, version plus récente, jamais essayé.
/// Le handle `_verrou` reste ouvert en lecture seule (FILE_SHARE_READ uniquement) jusqu'au lancement de l'exécutable,
/// empêchant tout remplacement ou suppression entre la vérification de signature et l'exécution (TOCTOU).
#[cfg(windows)]
struct Prete {
    version: Version,
    installateur: PathBuf,
    _verrou: std::fs::File,
}

#[cfg(windows)]
fn est_lien_ou_jonction(chemin: &std::path::Path) -> bool {
    use std::os::windows::fs::MetadataExt;
    const FILE_ATTRIBUTE_REPARSE_POINT: u32 = 0x0400;
    std::fs::symlink_metadata(chemin)
        .map(|m| m.file_type().is_symlink() || (m.file_attributes() & FILE_ATTRIBUTE_REPARSE_POINT) != 0)
        .unwrap_or(true)
}

#[cfg(windows)]
fn prete(app: &AppHandle) -> Option<Prete> {
    use std::io::Read;
    use std::os::windows::fs::OpenOptionsExt;
    const FILE_SHARE_READ: u32 = 0x0000_0001;

    let d = dossier(app)?;
    if est_lien_ou_jonction(&d) {
        return None;
    }
    let version = std::fs::read_dir(&d)
        .ok()?
        .filter_map(|e| e.ok()?.file_name().to_str()?.strip_prefix("nestor-")?.strip_suffix(".exe").map(str::to_owned))
        .filter_map(|v| Version::parse(&v).ok())
        .max()?;
    // Déjà installée, ou un essai précédent n'a pas abouti (on tourne encore sur l'ancienne) : on repart de zéro, la
    // version sera téléchargée à nouveau.
    if version <= version_actuelle(app) || d.join(format!("essai-{version}")).exists() {
        oublier(app);
        return None;
    }
    let installateur = d.join(format!("nestor-{version}.exe"));
    if est_lien_ou_jonction(&installateur) {
        oublier(app);
        return None;
    }
    let signature = std::fs::read_to_string(d.join(format!("nestor-{version}.sig"))).ok()?;
    // Verrouille le fichier contre toute écriture ou suppression le temps de vérifier sa signature et de le lancer.
    let mut verrou = std::fs::OpenOptions::new()
        .read(true)
        .share_mode(FILE_SHARE_READ)
        .open(&installateur)
        .ok()?;
    let mut octets = Vec::new();
    if verrou.read_to_end(&mut octets).is_err() || !signature_valide(app, &octets, &signature) {
        drop(verrou);
        oublier(app);
        return None;
    }
    Some(Prete { version, installateur, _verrou: verrou })
}

/// Lance l'installateur sans fenêtre (/S), en gardant le dossier et les raccourcis (/UPDATE) ; avec `relancer`, il
/// rouvre Nestor une fois fini (/R). Nestor doit se fermer juste après : l'installateur remplace son programme.
#[cfg(windows)]
fn installer(app: &AppHandle, p: &Prete, relancer: bool) -> bool {
    let Some(d) = dossier(app) else { return false };
    // Marque l'essai : s'il échoue, la prochaine ouverture le voit et n'essaie pas en boucle.
    if std::fs::write(d.join(format!("essai-{}", p.version)), b"").is_err() {
        return false;
    }
    let mut commande = std::process::Command::new(&p.installateur);
    commande.args(["/S", "/UPDATE"]);
    if relancer {
        commande.arg("/R");
    }
    commande.spawn().is_ok()
}

/// À l'ouverture, avant toute fenêtre : installe la version prête et ferme cette ancienne version ; l'installateur
/// rouvre Nestor sur la nouvelle. Renvoie true quand Nestor doit se fermer.
pub fn au_demarrage(app: &AppHandle) -> bool {
    #[cfg(windows)]
    if automatiques(app) {
        if let Some(p) = prete(app) {
            return installer(app, &p, true);
        }
    }
    let _ = app;
    false
}

/// Quand on ferme Nestor : la version prête s'installe sans fenêtre, et la prochaine ouverture est déjà à jour.
pub fn en_quittant(app: &AppHandle) {
    #[cfg(windows)]
    if automatiques(app) {
        if let Some(p) = prete(app) {
            installer(app, &p, false);
        }
    }
    let _ = app;
}

/// AppImage déjà remplacée par une version plus récente : il suffit de redémarrer. Un repère dépassé (la nouvelle
/// version tourne) est effacé.
#[cfg(not(windows))]
fn appimage_remplacee(app: &AppHandle) -> Option<String> {
    let marque = dossier(app)?.join("installee");
    let version = std::fs::read_to_string(&marque).ok()?;
    if Version::parse(version.trim()).ok()? <= version_actuelle(app) {
        oublier(app);
        return None;
    }
    Some(version.trim().to_string())
}

/// La version prête à prendre la place de celle qui tourne, sans rien télécharger.
pub fn version_prete(app: &AppHandle) -> Option<String> {
    #[cfg(windows)]
    return prete(app).map(|p| p.version.to_string());
    #[cfg(not(windows))]
    return appimage_remplacee(app);
}

/// Passe tout de suite à la version prête (menu, bouton de la page Nestor) : Nestor se ferme et se rouvre dessus.
/// Renvoie false s'il n'y en a pas (la page locale la télécharge alors devant vous).
pub fn maintenant(app: &AppHandle) -> bool {
    #[cfg(windows)]
    if let Some(p) = prete(app) {
        if installer(app, &p, true) {
            app.exit(0);
            return true;
        }
    }
    #[cfg(not(windows))]
    if appimage_remplacee(app).is_some() {
        app.restart();
    }
    false
}

/// Met à jour le menu et prévient la page Nestor ouverte qu'une nouvelle version existe.
fn annoncer(app: &AppHandle, version: &str, texte: String) {
    if let Some(menu) = app.try_state::<MenuMiseAJour>() {
        let _ = menu.0.set_text(texte);
    }
    if let Some(disponible) = app.try_state::<Disponible>() {
        *disponible.0.lock().expect("verrou") = Some(version.to_string());
    }
    signaler_page(app);
}

/// Dit à la page Nestor (le serveur, pas la page locale) la version de l'appli, la nouvelle version prête s'il y en a
/// une, et quelle page ouvrir pour mettre l'appli à jour. Rien d'autre ne lui est donné : elle n'a accès à aucune
/// commande de l'appli. La page propose ainsi la mise à jour dès que le serveur est plus récent que l'appli.
pub fn signaler_page(app: &AppHandle) {
    let prete = app.try_state::<Disponible>().and_then(|d| d.0.lock().ok()?.clone());
    let Some(fenetre) = app.get_webview_window("main") else { return };
    if fenetre.url().is_ok_and(|u| crate::est_page_locale(&u)) {
        return;
    }
    let infos = serde_json::json!({
        "versionAppli": app.package_info().version.to_string(),
        "majPrete": prete,
        "assistant": crate::page_locale("assistant=1").as_str(),
        "appli": crate::page_locale("appli=ouvrir").as_str(),
        "installer": crate::page_locale("maj=1").as_str(),
    });
    let script = format!("window.nestorBureau = Object.assign(window.nestorBureau || {{}}, {infos});");
    let _ = fenetre.eval(script + "window.dispatchEvent(new CustomEvent('nestor-bureau'));");
}

/// Une vérification : télécharge et prépare la version suivante, et met le menu à jour.
async fn preparer(app: &AppHandle) {
    let Ok(updater) = app.updater() else { return };
    let Ok(Some(maj)) = updater.check().await else { return };
    let version = maj.version.clone();
    let appimage = cfg!(target_os = "linux") && std::env::var_os("APPIMAGE").is_some();
    if !automatiques(app) || !(cfg!(windows) || appimage) {
        annoncer(app, &version, format!("Installer Nestor {version}"));
        return;
    }
    let Some(d) = dossier(app) else { return };
    if cfg!(windows) {
        let deja = std::fs::read_to_string(d.join(format!("nestor-{version}.sig")))
            .ok()
            .zip(std::fs::read(d.join(format!("nestor-{version}.exe"))).ok())
            .is_some_and(|(signature, octets)| signature_valide(app, &octets, &signature));
        if !deja {
            // `download` vérifie déjà la signature ; elle est gardée pour revérifier le fichier avant de l'installer.
            let Ok(octets) = maj.download(|_, _| {}, || {}).await else { return };
            oublier(app);
            if ecrire(&d.join(format!("nestor-{version}.exe")), &octets).is_err()
                || ecrire(&d.join(format!("nestor-{version}.sig")), maj.signature.as_bytes()).is_err()
            {
                return;
            }
        }
        annoncer(app, &version, format!("Redémarrer pour installer Nestor {version}"));
    } else {
        let marque = d.join("installee");
        if std::fs::read_to_string(&marque).ok().as_deref() != Some(version.as_str()) {
            // AppImage : le fichier lancé est remplacé, la version qui tourne n'est pas touchée.
            let Ok(octets) = maj.download(|_, _| {}, || {}).await else { return };
            if maj.install(&octets).is_err() {
                return;
            }
            let _ = ecrire(&marque, version.as_bytes());
        }
        annoncer(app, &version, format!("Redémarrer sur Nestor {version}"));
    }
}

/// Une minute après l'ouverture, puis toutes les heures.
pub async fn surveiller(app: AppHandle) {
    tokio::time::sleep(Duration::from_secs(60)).await;
    loop {
        preparer(&app).await;
        tokio::time::sleep(Duration::from_secs(60 * 60)).await;
    }
}

/// Page locale, à la demande (menu, quand rien n'est prêt) : télécharge devant vous puis installe.
pub async fn installer_devant_vous(
    app: &AppHandle,
    mut envoyer: impl FnMut(String, u64, Option<u64>, bool),
) -> bool {
    let Ok(updater) = app.updater_builder().timeout(Duration::from_secs(6)).build() else {
        return false;
    };
    let Ok(Some(maj)) = updater.check().await else { return false };
    let version = maj.version.clone();
    envoyer(version.clone(), 0, None, false);
    // Un message par pour cent suffit à la barre de progression.
    let (mut recu, mut dernier) = (0u64, None);
    let telecharge = maj
        .download(
            |morceau, total| {
                recu += morceau as u64;
                let pourcent = total.filter(|t| *t > 0).map(|t| recu * 100 / t);
                if pourcent != dernier {
                    dernier = pourcent;
                    envoyer(version.clone(), recu, total, false);
                }
            },
            || {},
        )
        .await;
    let Ok(octets) = telecharge else { return false };
    envoyer(version.clone(), 0, None, true);
    // Sous Windows, l'installation (sans fenêtre) ferme Nestor ici et le rouvre ensuite.
    if maj.install(&octets).is_ok() {
        app.restart();
    }
    false
}
