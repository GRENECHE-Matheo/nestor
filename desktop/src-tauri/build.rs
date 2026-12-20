fn main() {
    // Bundle the same typeface as the app without requesting a font from the server.
    let font = "../../frontend/static/fonts/MonaSans-latin.woff2";
    println!("cargo:rerun-if-changed={font}");
    let target = "../ui/MonaSans-latin.woff2";
    let bytes = std::fs::read(font).expect("Mona Sans");
    if std::fs::read(target).ok().as_ref() != Some(&bytes) {
        std::fs::write(target, bytes).expect("bundle Mona Sans");
    }
    // Les commandes de l'appli passent par la liste d'autorisations (capabilities/default.json) :
    // seule la page locale peut les appeler, jamais les pages du serveur.
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(
        tauri_build::AppManifest::new().commands(&[
            "serveur_enregistre",
            "chercher",
            "verifier",
            "ouvrir",
            "mettre_a_jour",
            "relier",
            "coffre",
            "discuter",
            "obtenir_cle",
            "modeles",
            "fermer_assistant",
            "wol_analyser",
            "wol_appliquer",
            "wol_restaurer",
        ]),
    ))
    .expect("build Tauri");
}
