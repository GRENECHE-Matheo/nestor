fn main() {
    // Les commandes de l'appli passent par la liste d'autorisations (capabilities/default.json) :
    // seule la page locale peut les appeler, jamais les pages du serveur.
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(
        tauri_build::AppManifest::new().commands(&["serveur_enregistre", "chercher", "verifier", "ouvrir", "mettre_a_jour", "relier", "discuter", "obtenir_cle", "modeles"]),
    ))
    .expect("build Tauri");
}
