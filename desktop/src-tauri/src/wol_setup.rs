//! Assistant local sécurisé pour préparer le Wake-on-LAN (Windows et Linux).
//!
//! Principes de sécurité (projet grand public) :
//! - 100 % local : aucune API serveur ni ordre distant ne peut l'appeler (`verifier_page_locale`).
//! - Moindre privilège : l'analyse est en lecture seule sans droits admin ; seule l'application (après clic explicite)
//!   demande une élévation native (UAC sous Windows, pkexec sous Linux).
//! - Liste blanche fermée : seules des clés/valeurs codées en dur sont modifiées sur la carte Ethernet physique validée,
//!   et uniquement si la clé existe déjà sur le pilote (compatible Realtek, Intel, etc.).
//! - Réversible : les anciennes valeurs sont sauvegardées localement (`wol-sauvegarde.json`) et validées à la restauration.
//! - Confidentialité : le modèle de carte mère reste 100 % local et sert uniquement à afficher le bon guide BIOS.

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Webview};

#[cfg(any(windows, target_os = "linux"))]
use std::path::PathBuf;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ReglageId {
    FastStartup,
    PcieAspm,
    WakeOnMagicPacket,
    S5WakeOnLan,
    WolShutdownLinkSpeed,
    Eee,
    AdvancedEee,
    GreenEthernet,
    PowerSavingMode,
    GigaLite,
    PowerDownPll,
    DeviceWakeEnable,
    LinuxEthtoolWol,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct ReglageEtat {
    pub id: ReglageId,
    pub cle: String,
    pub actuel: String,
    pub cible: String,
    pub ok: bool,
    pub modifiable: bool,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct GuideBios {
    pub marque: String,
    pub fabricant: String,
    pub modele: String,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct RapportWol {
    pub plateforme: String,
    pub carte_nom: Option<String>,
    pub carte_mac: Option<String>,
    pub bios: GuideBios,
    pub reglages: Vec<ReglageEtat>,
    pub a_modifier: usize,
    pub sauvegarde_disponible: bool,
    pub commande_linux: Option<String>,
    pub note_code: Option<String>,
}

#[cfg(windows)]
#[derive(Clone, Debug, Serialize, Deserialize)]
struct EntreeSauvegarde {
    id: ReglageId,
    sous_cle: Option<String>,
    instance_id: Option<String>,
    valeur_avant: String,
    valeur_dc_avant: Option<String>,
}

#[cfg(windows)]
#[derive(Clone, Debug, Serialize, Deserialize)]
struct SauvegardeWol {
    version: u8,
    entrees: Vec<EntreeSauvegarde>,
}

fn detecter_marque_bios(fabricant: &str, modele: &str) -> &'static str {
    let f = fabricant.to_ascii_lowercase();
    let m = modele.to_ascii_lowercase();
    if f.contains("micro-star") || f.contains("msi") || m.starts_with("ms-") {
        "msi"
    } else if f.contains("asus") || m.contains("rog ") || m.contains("tuf ") {
        "asus"
    } else if f.contains("gigabyte") || f.contains("aorus") {
        "gigabyte"
    } else if f.contains("asrock") {
        "asrock"
    } else if f.contains("hewlett-packard") || f.starts_with("hp") || f.contains(" hp") {
        "hp"
    } else if f.contains("dell") || f.contains("alienware") {
        "dell"
    } else if f.contains("lenovo") {
        "lenovo"
    } else if f.contains("acer") {
        "acer"
    } else if f.contains("biostar") {
        "biostar"
    } else {
        "generic"
    }
}

#[cfg(any(windows, test))]
fn est_sous_cle_valide(s: &str) -> bool {
    s.len() == 4 && s.bytes().all(|b| b.is_ascii_digit())
}

#[cfg(any(windows, test))]
fn est_instance_id_valide(s: &str) -> bool {
    !s.is_empty()
        && s.len() <= 160
        && s.starts_with("PCI\\")
        && s.bytes()
            .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'_' | b'-' | b'&' | b'\\'))
}

#[cfg(any(windows, test))]
fn est_valeur_autorisee(id: ReglageId, s: &str) -> bool {
    match id {
        ReglageId::FastStartup
        | ReglageId::DeviceWakeEnable
        | ReglageId::WakeOnMagicPacket
        | ReglageId::S5WakeOnLan
        | ReglageId::Eee
        | ReglageId::AdvancedEee
        | ReglageId::GreenEthernet
        | ReglageId::PowerSavingMode
        | ReglageId::GigaLite
        | ReglageId::PowerDownPll => matches!(s, "0" | "1"),
        ReglageId::WolShutdownLinkSpeed => matches!(s, "0" | "1" | "2"),
        ReglageId::PcieAspm => matches!(s, "0" | "1" | "2" | "3"),
        ReglageId::LinuxEthtoolWol => false,
    }
}

#[cfg(any(windows, test))]
fn est_valeur_numerique_valide(s: &str) -> bool {
    !s.is_empty() && s.len() <= 10 && s.bytes().all(|b| b.is_ascii_digit())
}

#[cfg(any(target_os = "linux", test))]
fn est_nom_interface_valide(s: &str) -> bool {
    !s.is_empty()
        && s.len() <= 32
        && s.bytes()
            .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'_' | b'-'))
}

#[tauri::command]
pub async fn wol_analyser(app: AppHandle, webview: Webview) -> Result<RapportWol, String> {
    crate::verifier_page_locale(&webview)?;
    tauri::async_runtime::spawn_blocking(move || analyser_interne(&app))
        .await
        .map_err(|_| "erreur".to_string())?
}

#[tauri::command]
pub async fn wol_appliquer(app: AppHandle, webview: Webview) -> Result<RapportWol, String> {
    crate::verifier_page_locale(&webview)?;
    tauri::async_runtime::spawn_blocking(move || appliquer_interne(&app))
        .await
        .map_err(|_| "erreur".to_string())?
}

#[tauri::command]
pub async fn wol_restaurer(app: AppHandle, webview: Webview) -> Result<RapportWol, String> {
    crate::verifier_page_locale(&webview)?;
    tauri::async_runtime::spawn_blocking(move || restaurer_interne(&app))
        .await
        .map_err(|_| "erreur".to_string())?
}

#[cfg(windows)]
fn fichier_sauvegarde(app: &AppHandle) -> Option<PathBuf> {
    use tauri::Manager;
    app.path()
        .app_config_dir()
        .ok()
        .map(|d| d.join("wol-sauvegarde.json"))
}

#[cfg(windows)]
fn cle_classe_reseau() -> &'static str {
    r"HKLM\SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}"
}

#[cfg(windows)]
fn nom_registre_pour(id: ReglageId) -> Option<&'static str> {
    match id {
        ReglageId::WakeOnMagicPacket => Some("*WakeOnMagicPacket"),
        ReglageId::S5WakeOnLan => Some("S5WakeOnLan"),
        ReglageId::WolShutdownLinkSpeed => Some("WolShutdownLinkSpeed"),
        ReglageId::Eee => Some("*EEE"),
        ReglageId::AdvancedEee => Some("AdvancedEEE"),
        ReglageId::GreenEthernet => Some("EnableGreenEthernet"),
        ReglageId::PowerSavingMode => Some("PowerSavingMode"),
        ReglageId::GigaLite => Some("GigaLite"),
        ReglageId::PowerDownPll => Some("PowerDownPll"),
        _ => None,
    }
}

#[cfg(windows)]
fn valeur_cible_pour(id: ReglageId) -> Option<&'static str> {
    match id {
        ReglageId::WakeOnMagicPacket | ReglageId::S5WakeOnLan => Some("1"),
        ReglageId::WolShutdownLinkSpeed => Some("2"),
        ReglageId::Eee
        | ReglageId::AdvancedEee
        | ReglageId::GreenEthernet
        | ReglageId::PowerSavingMode
        | ReglageId::GigaLite
        | ReglageId::PowerDownPll => Some("0"),
        _ => None,
    }
}

#[cfg(windows)]
fn run_hidden(prog: &str, args: &[&str]) -> Option<String> {
    use std::os::windows::process::CommandExt;
    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    let out = std::process::Command::new(crate::liaison::binaire_systeme(prog))
        .args(args)
        .creation_flags(CREATE_NO_WINDOW)
        .output()
        .ok()?;
    if !out.status.success() {
        return None;
    }
    Some(String::from_utf8_lossy(&out.stdout).into_owned())
}

#[cfg(windows)]
fn reg_lire(cle: &str, valeur: &str) -> Option<String> {
    let txt = run_hidden("reg.exe", &["query", cle, "/v", valeur])?;
    parse_reg_query_value(&txt, valeur)
}

#[cfg(any(windows, test))]
fn parse_reg_query_value(txt: &str, valeur: &str) -> Option<String> {
    let target = valeur.to_ascii_lowercase();
    for line in txt.lines() {
        let trimmed = line.trim();
        let mut parts = trimmed.split_whitespace();
        let Some(name) = parts.next() else {
            continue;
        };
        if name.to_ascii_lowercase() != target {
            continue;
        }
        let Some(_reg_type) = parts.next() else {
            continue;
        };
        let rest: Vec<&str> = parts.collect();
        return Some(rest.join(" "));
    }
    None
}

#[cfg(windows)]
fn lire_aspm() -> Option<(u32, u32)> {
    let txt = run_hidden(
        "powercfg.exe",
        &["/q", "SCHEME_CURRENT", "SUB_PCIEXPRESS", "ASPM"],
    )?;
    parse_aspm_output(&txt)
}

#[cfg(any(windows, test))]
fn parse_aspm_output(txt: &str) -> Option<(u32, u32)> {
    let mut vals = Vec::new();
    for line in txt.lines() {
        if let Some(pos) = line.rfind("0x") {
            let hex = line[pos + 2..]
                .chars()
                .take_while(|c| c.is_ascii_hexdigit())
                .collect::<String>();
            if let Ok(v) = u32::from_str_radix(&hex, 16) {
                vals.push(v);
            }
        }
    }
    if vals.len() >= 2 {
        Some((vals[vals.len() - 2], vals[vals.len() - 1]))
    } else {
        None
    }
}

#[cfg(windows)]
struct CarteWindows {
    sous_cle: String,
    instance_id: String,
    nom: String,
    mac: String,
    est_realtek: bool,
}

#[cfg(windows)]
fn trouver_carte_physique_windows() -> Option<CarteWindows> {
    let cartes = netdev::get_interfaces();
    let eth_physiques: Vec<&netdev::Interface> = cartes
        .iter()
        .filter(|c| {
            c.is_up()
                && !c.is_loopback()
                && c.if_type == netdev::interface::types::InterfaceType::Ethernet
                && !crate::liaison::est_carte_virtuelle(c)
                && c.mac_addr.is_some()
        })
        .collect();
    // Privilégie la carte Ethernet avec passerelle par défaut (lien principal).
    let cible = eth_physiques
        .iter()
        .find(|c| c.gateway.is_some())
        .or_else(|| eth_physiques.first())
        .copied()?;

    let mac = cible.mac_addr.map(|m| m.to_string()).unwrap_or_default();
    let desc_cible = cible.description.as_deref().unwrap_or("").to_ascii_lowercase();
    let guid_cible = cible.name.to_ascii_lowercase();

    for i in 0..100u32 {
        let sous_cle = format!("{i:04}");
        let chemin = format!(r"{}\{}", cle_classe_reseau(), sous_cle);
        let Some(net_cfg) = reg_lire(&chemin, "NetCfgInstanceId") else {
            continue;
        };
        let desc = reg_lire(&chemin, "DriverDesc").unwrap_or_default();
        let net_cfg_l = net_cfg.to_ascii_lowercase();
        let desc_l = desc.to_ascii_lowercase();
        let correspond = (!guid_cible.is_empty() && net_cfg_l.contains(&guid_cible))
            || (!desc_cible.is_empty() && desc_l == desc_cible);
        if !correspond {
            continue;
        }
        let instance_id = reg_lire(&chemin, "DeviceInstanceID").unwrap_or_default();
        if !est_instance_id_valide(&instance_id) {
            continue;
        }
        let provider = reg_lire(&chemin, "ProviderName").unwrap_or_default();
        let est_realtek = desc_l.contains("realtek")
            || provider.to_ascii_lowercase().contains("realtek");
        return Some(CarteWindows {
            sous_cle,
            instance_id,
            nom: if desc.is_empty() {
                cible.friendly_name.clone().unwrap_or_else(|| "Ethernet".into())
            } else {
                desc
            },
            mac,
            est_realtek,
        });
    }
    None
}

#[cfg(windows)]
fn enum_wol_speed_accepte_2(sous_cle: &str, est_realtek: bool) -> bool {
    let enum_key = format!(
        r"{}\{}\Ndi\params\WolShutdownLinkSpeed\enum",
        cle_classe_reseau(),
        sous_cle
    );
    let Some(val) = reg_lire(&enum_key, "2") else {
        return false;
    };
    let lower = val.to_ascii_lowercase();
    est_realtek
        || lower.contains("not speed down")
        || lower.contains("no speed down")
        || lower.contains("pas vitesse")
        || lower.contains("ralentie")
        || lower.contains("sans réduction")
}

#[cfg(windows)]
fn lire_device_wake_enable(instance_id: &str) -> Option<bool> {
    if !est_instance_id_valide(instance_id) {
        return None;
    }
    let ps = crate::liaison::binaire_systeme("WindowsPowerShell\\v1.0\\powershell.exe");
    let script = "Get-CimInstance -Namespace root/wmi -ClassName MSPower_DeviceWakeEnable -ErrorAction SilentlyContinue | ForEach-Object { '{0}|{1}' -f $_.InstanceName, $_.Enable }";
    let out = {
        use std::os::windows::process::CommandExt;
        std::process::Command::new(ps)
            .args(["-NoProfile", "-NonInteractive", "-Command", script])
            .creation_flags(0x0800_0000)
            .output()
            .ok()?
    };
    if !out.status.success() {
        return None;
    }
    let txt = String::from_utf8_lossy(&out.stdout);
    let needle = instance_id.to_ascii_lowercase();
    for line in txt.lines() {
        if let Some((inst, val)) = line.trim().split_once('|') {
            if inst.to_ascii_lowercase().starts_with(&needle) {
                return match val.trim().to_ascii_lowercase().as_str() {
                    "true" => Some(true),
                    "false" => Some(false),
                    _ => None,
                };
            }
        }
    }
    None
}

#[cfg(windows)]
fn collecter_windows(app: &AppHandle) -> (RapportWol, Option<CarteWindows>, Option<(u32, u32)>) {
    let fabricant = reg_lire(
        r"HKLM\HARDWARE\DESCRIPTION\System\BIOS",
        "BaseBoardManufacturer",
    )
    .unwrap_or_default();
    let modele =
        reg_lire(r"HKLM\HARDWARE\DESCRIPTION\System\BIOS", "BaseBoardProduct").unwrap_or_default();
    let marque = detecter_marque_bios(&fabricant, &modele).to_string();
    let bios = GuideBios {
        marque,
        fabricant: fabricant.trim().to_string(),
        modele: modele.trim().to_string(),
    };

    let mut reglages = Vec::new();
    let mut note_code = None;

    // 1. Démarrage rapide Windows (HiberbootEnabled)
    if let Some(raw) = reg_lire(
        r"HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Power",
        "HiberbootEnabled",
    ) {
        let val = parse_hex_or_dec(&raw);
        let ok = val == Some(0);
        reglages.push(ReglageEtat {
            id: ReglageId::FastStartup,
            cle: "HiberbootEnabled".into(),
            actuel: val.map(|v| v.to_string()).unwrap_or(raw),
            cible: "0".into(),
            ok,
            modifiable: true,
        });
    }

    // 2. PCIe Link State Power Management (ASPM)
    let aspm = lire_aspm();
    if let Some((ac, dc)) = aspm {
        let ok = ac == 0 && dc == 0;
        reglages.push(ReglageEtat {
            id: ReglageId::PcieAspm,
            cle: "ASPM".into(),
            actuel: format!("{ac}/{dc}"),
            cible: "0".into(),
            ok,
            modifiable: true,
        });
    }

    // 3. Carte Ethernet physique
    let carte = trouver_carte_physique_windows();
    if let Some(ref c) = carte {
        let chemin = format!(r"{}\{}", cle_classe_reseau(), c.sous_cle);
        let liste_cles: &[ReglageId] = &[
            ReglageId::WakeOnMagicPacket,
            ReglageId::S5WakeOnLan,
            ReglageId::WolShutdownLinkSpeed,
            ReglageId::Eee,
            ReglageId::AdvancedEee,
            ReglageId::GreenEthernet,
            ReglageId::PowerSavingMode,
            ReglageId::GigaLite,
            ReglageId::PowerDownPll,
        ];
        for &id in liste_cles {
            let (Some(nom_cle), Some(cible)) = (nom_registre_pour(id), valeur_cible_pour(id))
            else {
                continue;
            };
            if id == ReglageId::WolShutdownLinkSpeed
                && !enum_wol_speed_accepte_2(&c.sous_cle, c.est_realtek)
            {
                continue;
            }
            // Les clés éco propriétaires ne sont touchées que si elles existent déjà sur le pilote.
            if matches!(
                id,
                ReglageId::GigaLite
                    | ReglageId::PowerDownPll
                    | ReglageId::GreenEthernet
                    | ReglageId::PowerSavingMode
                    | ReglageId::AdvancedEee
            ) && !c.est_realtek
            {
                continue;
            }
            if let Some(raw) = reg_lire(&chemin, nom_cle) {
                let val = raw.trim().to_string();
                let ok = val == cible;
                reglages.push(ReglageEtat {
                    id,
                    cle: nom_cle.into(),
                    actuel: val,
                    cible: cible.into(),
                    ok,
                    modifiable: true,
                });
            }
        }

        if let Some(wake_on) = lire_device_wake_enable(&c.instance_id) {
            reglages.push(ReglageEtat {
                id: ReglageId::DeviceWakeEnable,
                cle: "MSPower_DeviceWakeEnable".into(),
                actuel: if wake_on { "1" } else { "0" }.into(),
                cible: "1".into(),
                ok: wake_on,
                modifiable: true,
            });
        }
    } else {
        note_code = Some("aucune_carte".into());
    }

    let a_modifier = reglages.iter().filter(|r| !r.ok && r.modifiable).count();
    let sauvegarde_disponible = fichier_sauvegarde(app).is_some_and(|p| p.exists());

    let rapport = RapportWol {
        plateforme: "windows".into(),
        carte_nom: carte.as_ref().map(|c| c.nom.clone()),
        carte_mac: carte.as_ref().map(|c| c.mac.clone()),
        bios,
        reglages,
        a_modifier,
        sauvegarde_disponible,
        commande_linux: None,
        note_code,
    };
    (rapport, carte, aspm)
}

#[cfg(any(windows, test))]
fn parse_hex_or_dec(raw: &str) -> Option<u32> {
    let t = raw.trim();
    if let Some(h) = t.strip_prefix("0x").or_else(|| t.strip_prefix("0X")) {
        u32::from_str_radix(h, 16).ok()
    } else {
        t.parse::<u32>().ok()
    }
}

#[cfg(windows)]
fn encoder_utf16_b64(script: &str) -> String {
    use base64::Engine;
    let mut bytes = Vec::with_capacity(script.len() * 2);
    for unit in script.encode_utf16() {
        bytes.extend_from_slice(&unit.to_le_bytes());
    }
    base64::engine::general_purpose::STANDARD.encode(bytes)
}

#[cfg(windows)]
fn executer_script_admin(script: &str) -> Result<(), String> {
    use windows_sys::Win32::{
        Foundation::{CloseHandle, GetLastError, ERROR_CANCELLED, WAIT_OBJECT_0},
        System::Threading::{GetExitCodeProcess, WaitForSingleObject},
        UI::{
            Shell::{ShellExecuteExW, SEE_MASK_NOCLOSEPROCESS, SHELLEXECUTEINFOW},
            WindowsAndMessaging::SW_HIDE,
        },
    };

    let ps_path = crate::liaison::binaire_systeme("WindowsPowerShell\\v1.0\\powershell.exe");
    let encoded = encoder_utf16_b64(script);
    let params = format!(
        "-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand {encoded}"
    );
    let wide = |s: &str| -> Vec<u16> { s.encode_utf16().chain(std::iter::once(0)).collect() };
    let verb = wide("runas");
    let file = wide(&ps_path.to_string_lossy());
    let parameters = wide(&params);

    let mut info: SHELLEXECUTEINFOW = unsafe { std::mem::zeroed() };
    info.cbSize = std::mem::size_of::<SHELLEXECUTEINFOW>() as u32;
    info.fMask = SEE_MASK_NOCLOSEPROCESS;
    info.lpVerb = verb.as_ptr();
    info.lpFile = file.as_ptr();
    info.lpParameters = parameters.as_ptr();
    info.nShow = SW_HIDE;

    let ok = unsafe { ShellExecuteExW(&mut info) };
    if ok == 0 {
        let err = unsafe { GetLastError() };
        return Err(if err == ERROR_CANCELLED {
            "uac_annule".into()
        } else {
            "admin_echec".into()
        });
    }
    if info.hProcess.is_null() {
        return Err("admin_echec".into());
    }
    let wait = unsafe { WaitForSingleObject(info.hProcess, 60_000) };
    let mut exit_code: u32 = 1;
    if wait == WAIT_OBJECT_0 {
        unsafe { GetExitCodeProcess(info.hProcess, &mut exit_code) };
    }
    unsafe { CloseHandle(info.hProcess) };
    if wait != WAIT_OBJECT_0 || exit_code != 0 {
        return Err("admin_echec".into());
    }
    Ok(())
}

#[cfg(windows)]
fn construire_script_application(
    entrees: &[(ReglageId, Option<&str>, Option<&str>, &str, Option<&str>)],
    restart_instance: Option<&str>,
) -> Result<String, String> {
    let mut lignes = vec!["$ErrorActionPreference = 'Stop'".to_string()];
    let mut touched_aspm = false;
    for &(id, sous_cle, instance_id, valeur, valeur_dc) in entrees {
        match id {
            ReglageId::FastStartup => {
                if !est_valeur_numerique_valide(valeur) {
                    return Err("valeur".into());
                }
                lignes.push(format!(
                    "& reg.exe add 'HKLM\\SYSTEM\\CurrentControlSet\\Control\\Session Manager\\Power' /v HiberbootEnabled /t REG_DWORD /d {valeur} /f | Out-Null"
                ));
            }
            ReglageId::PcieAspm => {
                if !est_valeur_numerique_valide(valeur) {
                    return Err("valeur".into());
                }
                let dc = valeur_dc.unwrap_or(valeur);
                if !est_valeur_numerique_valide(dc) {
                    return Err("valeur".into());
                }
                lignes.push(format!(
                    "& powercfg.exe /setacvalueindex SCHEME_CURRENT SUB_PCIEXPRESS ASPM {valeur} | Out-Null"
                ));
                lignes.push(format!(
                    "& powercfg.exe /setdcvalueindex SCHEME_CURRENT SUB_PCIEXPRESS ASPM {dc} | Out-Null"
                ));
                touched_aspm = true;
            }
            ReglageId::DeviceWakeEnable => {
                let inst = instance_id.ok_or("carte")?;
                if !est_instance_id_valide(inst) || !matches!(valeur, "0" | "1") {
                    return Err("valeur".into());
                }
                let bool_lit = if valeur == "1" { "$true" } else { "$false" };
                lignes.push(format!(
                    "$d = Get-CimInstance -Namespace root/wmi -ClassName MSPower_DeviceWakeEnable -ErrorAction SilentlyContinue | Where-Object {{ $_.InstanceName.ToUpper().StartsWith('{inst}'.ToUpper()) }} | Select-Object -First 1; if ($d) {{ $d.Enable = {bool_lit}; Set-CimInstance -InputObject $d | Out-Null }}"
                ));
            }
            ReglageId::LinuxEthtoolWol => {}
            other => {
                let nom_cle = nom_registre_pour(other).ok_or("cle")?;
                let sc = sous_cle.ok_or("carte")?;
                if !est_sous_cle_valide(sc) || !est_valeur_numerique_valide(valeur) {
                    return Err("valeur".into());
                }
                lignes.push(format!(
                    "& reg.exe add '{}\\{sc}' /v '{nom_cle}' /t REG_SZ /d '{valeur}' /f | Out-Null",
                    cle_classe_reseau()
                ));
            }
        }
    }
    if touched_aspm {
        lignes.push("& powercfg.exe /setactive SCHEME_CURRENT | Out-Null".to_string());
    }
    if let Some(inst) = restart_instance {
        if !est_instance_id_valide(inst) {
            return Err("carte".into());
        }
        lignes.push(format!("& pnputil.exe /restart-device '{inst}' | Out-Null"));
    }
    Ok(lignes.join("\n"))
}

#[cfg(windows)]
fn sauver_entrees(app: &AppHandle, nouvelles: &[EntreeSauvegarde]) -> Result<(), String> {
    let f = fichier_sauvegarde(app).ok_or("dossier")?;
    let mut existant: SauvegardeWol = std::fs::read_to_string(&f)
        .ok()
        .and_then(|t| serde_json::from_str(&t).ok())
        .unwrap_or(SauvegardeWol {
            version: 1,
            entrees: Vec::new(),
        });
    for n in nouvelles {
        let deja = existant
            .entrees
            .iter()
            .any(|e| e.id == n.id && e.sous_cle == n.sous_cle && e.instance_id == n.instance_id);
        if !deja {
            existant.entrees.push(n.clone());
        }
    }
    if let Some(d) = f.parent() {
        std::fs::create_dir_all(d).map_err(|e| e.to_string())?;
    }
    let contenu = serde_json::to_string_pretty(&existant).map_err(|e| e.to_string())?;
    std::fs::write(&f, contenu).map_err(|e| e.to_string())
}

#[cfg(windows)]
fn analyser_interne(app: &AppHandle) -> Result<RapportWol, String> {
    Ok(collecter_windows(app).0)
}

#[cfg(windows)]
fn appliquer_interne(app: &AppHandle) -> Result<RapportWol, String> {
    let (rapport, carte, aspm) = collecter_windows(app);
    let mut sauvegarde = Vec::new();
    let mut ops: Vec<(ReglageId, Option<&str>, Option<&str>, &str, Option<&str>)> = Vec::new();
    let mut redemarrer_nic = false;

    for r in &rapport.reglages {
        if r.ok || !r.modifiable {
            continue;
        }
        match r.id {
            ReglageId::FastStartup => {
                if est_valeur_numerique_valide(&r.actuel) {
                    sauvegarde.push(EntreeSauvegarde {
                        id: r.id,
                        sous_cle: None,
                        instance_id: None,
                        valeur_avant: r.actuel.clone(),
                        valeur_dc_avant: None,
                    });
                }
                ops.push((r.id, None, None, "0", None));
            }
            ReglageId::PcieAspm => {
                if let Some((ac, dc)) = aspm {
                    sauvegarde.push(EntreeSauvegarde {
                        id: r.id,
                        sous_cle: None,
                        instance_id: None,
                        valeur_avant: ac.to_string(),
                        valeur_dc_avant: Some(dc.to_string()),
                    });
                }
                ops.push((r.id, None, None, "0", Some("0")));
            }
            ReglageId::DeviceWakeEnable => {
                let c = carte.as_ref().ok_or("carte")?;
                sauvegarde.push(EntreeSauvegarde {
                    id: r.id,
                    sous_cle: None,
                    instance_id: Some(c.instance_id.clone()),
                    valeur_avant: r.actuel.clone(),
                    valeur_dc_avant: None,
                });
                ops.push((r.id, None, Some(&c.instance_id), "1", None));
            }
            ReglageId::LinuxEthtoolWol => {}
            other => {
                let c = carte.as_ref().ok_or("carte")?;
                let cible = valeur_cible_pour(other).ok_or("cle")?;
                if est_valeur_numerique_valide(&r.actuel) {
                    sauvegarde.push(EntreeSauvegarde {
                        id: other,
                        sous_cle: Some(c.sous_cle.clone()),
                        instance_id: None,
                        valeur_avant: r.actuel.clone(),
                        valeur_dc_avant: None,
                    });
                }
                ops.push((other, Some(&c.sous_cle), None, cible, None));
                redemarrer_nic = true;
            }
        }
    }

    if ops.is_empty() {
        return Ok(rapport);
    }
    if !sauvegarde.is_empty() {
        sauver_entrees(app, &sauvegarde)?;
    }
    let restart = if redemarrer_nic {
        carte.as_ref().map(|c| c.instance_id.as_str())
    } else {
        None
    };
    let script = construire_script_application(&ops, restart)?;
    executer_script_admin(&script)?;
    if redemarrer_nic {
        std::thread::sleep(std::time::Duration::from_millis(1200));
    }
    Ok(collecter_windows(app).0)
}

#[cfg(windows)]
fn restaurer_interne(app: &AppHandle) -> Result<RapportWol, String> {
    let f = fichier_sauvegarde(app).ok_or("aucune_sauvegarde")?;
    let texte = std::fs::read_to_string(&f).map_err(|_| "aucune_sauvegarde".to_string())?;
    let sav: SauvegardeWol =
        serde_json::from_str(&texte).map_err(|_| "sauvegarde_invalide".to_string())?;
    let mut ops: Vec<(ReglageId, Option<&str>, Option<&str>, &str, Option<&str>)> = Vec::new();
    let mut redemarrer_nic = false;
    for e in &sav.entrees {
        if !est_valeur_autorisee(e.id, &e.valeur_avant) {
            return Err("sauvegarde_invalide".into());
        }
        if let Some(ref sc) = e.sous_cle {
            if !est_sous_cle_valide(sc) {
                return Err("sauvegarde_invalide".into());
            }
            redemarrer_nic = true;
        }
        if let Some(ref inst) = e.instance_id {
            if !est_instance_id_valide(inst) {
                return Err("sauvegarde_invalide".into());
            }
        }
        if let Some(ref dc) = e.valeur_dc_avant {
            if !est_valeur_autorisee(e.id, dc) {
                return Err("sauvegarde_invalide".into());
            }
        }
        ops.push((
            e.id,
            e.sous_cle.as_deref(),
            e.instance_id.as_deref(),
            &e.valeur_avant,
            e.valeur_dc_avant.as_deref(),
        ));
    }
    if ops.is_empty() {
        let _ = std::fs::remove_file(&f);
        return analyser_interne(app);
    }
    let restart = if redemarrer_nic {
        trouver_carte_physique_windows().map(|c| c.instance_id)
    } else {
        None
    };
    let script = construire_script_application(&ops, restart.as_deref())?;
    executer_script_admin(&script)?;
    let _ = std::fs::remove_file(&f);
    if redemarrer_nic {
        std::thread::sleep(std::time::Duration::from_millis(1200));
    }
    Ok(collecter_windows(app).0)
}

#[cfg(target_os = "linux")]
fn trouver_carte_linux() -> Option<(String, String)> {
    let cartes = netdev::get_interfaces();
    let eth: Vec<&netdev::Interface> = cartes
        .iter()
        .filter(|c| {
            c.is_up()
                && !c.is_loopback()
                && c.if_type == netdev::interface::types::InterfaceType::Ethernet
                && !crate::liaison::est_carte_virtuelle(c)
                && c.mac_addr.is_some()
                && est_nom_interface_valide(&c.name)
        })
        .collect();
    let c = eth
        .iter()
        .find(|i| i.gateway.is_some())
        .or_else(|| eth.first())
        .copied()?;
    Some((c.name.clone(), c.mac_addr.map(|m| m.to_string()).unwrap_or_default()))
}

#[cfg(target_os = "linux")]
fn lire_wol_linux(iface: &str) -> Option<String> {
    if !est_nom_interface_valide(iface) {
        return None;
    }
    let out = std::process::Command::new(crate::liaison::binaire_systeme("ethtool"))
        .arg(iface)
        .output()
        .ok()?;
    let txt = String::from_utf8_lossy(&out.stdout);
    for line in txt.lines() {
        let t = line.trim();
        if let Some(val) = t.strip_prefix("Wake-on:") {
            return Some(val.trim().to_string());
        }
    }
    None
}

#[cfg(target_os = "linux")]
fn analyser_interne(_app: &AppHandle) -> Result<RapportWol, String> {
    let fabricant = std::fs::read_to_string("/sys/class/dmi/id/board_vendor")
        .unwrap_or_default()
        .trim()
        .to_string();
    let modele = std::fs::read_to_string("/sys/class/dmi/id/board_name")
        .unwrap_or_default()
        .trim()
        .to_string();
    let bios = GuideBios {
        marque: detecter_marque_bios(&fabricant, &modele).to_string(),
        fabricant,
        modele,
    };

    let carte = trouver_carte_linux();
    let mut reglages = Vec::new();
    let mut commande_linux = None;
    let mut note_code = None;
    if let Some((ref nom, _)) = carte {
        let cmd = format!("sudo ethtool -s {nom} wol g");
        commande_linux = Some(cmd);
        if let Some(wol) = lire_wol_linux(nom) {
            let ok = wol.contains('g');
            reglages.push(ReglageEtat {
                id: ReglageId::LinuxEthtoolWol,
                cle: "ethtool wol".into(),
                actuel: wol,
                cible: "g".into(),
                ok,
                modifiable: PathBuf::from("/usr/bin/pkexec").exists(),
            });
        } else {
            note_code = Some("ethtool_absent".into());
        }
    } else {
        note_code = Some("aucune_carte".into());
    }
    let a_modifier = reglages.iter().filter(|r| !r.ok && r.modifiable).count();
    Ok(RapportWol {
        plateforme: "linux".into(),
        carte_nom: carte.as_ref().map(|(n, _)| n.clone()),
        carte_mac: carte.map(|(_, m)| m),
        bios,
        reglages,
        a_modifier,
        sauvegarde_disponible: false,
        commande_linux,
        note_code,
    })
}

#[cfg(target_os = "linux")]
fn appliquer_interne(app: &AppHandle) -> Result<RapportWol, String> {
    let (iface, _) = trouver_carte_linux().ok_or("carte")?;
    if !est_nom_interface_valide(&iface) {
        return Err("carte".into());
    }
    let ethtool = crate::liaison::binaire_systeme("ethtool");
    let status = std::process::Command::new("/usr/bin/pkexec")
        .arg(ethtool)
        .args(["-s", &iface, "wol", "g"])
        .status()
        .map_err(|_| "admin_echec".to_string())?;
    if !status.success() {
        return Err("uac_annule".into());
    }
    analyser_interne(app)
}

#[cfg(target_os = "linux")]
fn restaurer_interne(_app: &AppHandle) -> Result<RapportWol, String> {
    Err("aucune_sauvegarde".into())
}

#[cfg(not(any(windows, target_os = "linux")))]
fn analyser_interne(_app: &AppHandle) -> Result<RapportWol, String> {
    Ok(RapportWol {
        plateforme: std::env::consts::OS.into(),
        carte_nom: None,
        carte_mac: None,
        bios: GuideBios {
            marque: "generic".into(),
            fabricant: String::new(),
            modele: String::new(),
        },
        reglages: Vec::new(),
        a_modifier: 0,
        sauvegarde_disponible: false,
        commande_linux: None,
        note_code: Some("non_supporte".into()),
    })
}

#[cfg(not(any(windows, target_os = "linux")))]
fn appliquer_interne(_app: &AppHandle) -> Result<RapportWol, String> {
    Err("non_supporte".into())
}

#[cfg(not(any(windows, target_os = "linux")))]
fn restaurer_interne(_app: &AppHandle) -> Result<RapportWol, String> {
    Err("non_supporte".into())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detects_motherboard_brands() {
        assert_eq!(detecter_marque_bios("Micro-Star International Co., Ltd.", "B650 GAMING PLUS WIFI (MS-7E26)"), "msi");
        assert_eq!(detecter_marque_bios("ASUSTeK COMPUTER INC.", "ROG STRIX B650-A"), "asus");
        assert_eq!(detecter_marque_bios("Gigabyte Technology Co., Ltd.", "B650 AORUS ELITE AX"), "gigabyte");
        assert_eq!(detecter_marque_bios("ASRock", "B650M Pro RS"), "asrock");
        assert_eq!(detecter_marque_bios("HP", "8912"), "hp");
        assert_eq!(detecter_marque_bios("Dell Inc.", "0ABC12"), "dell");
        assert_eq!(detecter_marque_bios("LENOVO", "3176"), "lenovo");
        assert_eq!(detecter_marque_bios("Unknown Vendor", "CustomBoard"), "generic");
    }

    #[test]
    fn validates_strict_registry_and_device_identifiers() {
        assert!(est_sous_cle_valide("0000"));
        assert!(!est_sous_cle_valide("0000; whoami"));
        assert!(!est_sous_cle_valide("../0000"));
        assert!(est_instance_id_valide(r"PCI\VEN_10EC&DEV_8125&SUBSYS_7E261462&REV_05\01000000684CE00000"));
        assert!(!est_instance_id_valide(r"PCI\VEN_10EC'; calc.exe"));
        assert!(!est_instance_id_valide(r"USB\VID_1234"));
        assert!(est_valeur_numerique_valide("0"));
        assert!(est_valeur_numerique_valide("2"));
        assert!(!est_valeur_numerique_valide("0';calc"));
        assert!(est_valeur_autorisee(ReglageId::WolShutdownLinkSpeed, "2"));
        assert!(!est_valeur_autorisee(ReglageId::WolShutdownLinkSpeed, "9"));
        assert!(est_valeur_autorisee(ReglageId::FastStartup, "0"));
        assert!(!est_valeur_autorisee(ReglageId::FastStartup, "2"));
        assert!(!est_valeur_autorisee(ReglageId::LinuxEthtoolWol, "1"));
        assert!(est_nom_interface_valide("enp2s0"));
        assert!(!est_nom_interface_valide("eth0;id"));
    }

    #[test]
    fn parses_reg_and_aspm_outputs() {
        let reg = "\r\nHKEY_LOCAL_MACHINE\\test\r\n    WolShutdownLinkSpeed    REG_SZ    0\r\n";
        assert_eq!(parse_reg_query_value(reg, "WolShutdownLinkSpeed").as_deref(), Some("0"));
        let aspm = "    Index actuel du paramètre de courant alternatif : 0x00000001\r\n    Index actuel du paramètre de courant continu : 0x00000002\r\n";
        assert_eq!(parse_aspm_output(aspm), Some((1, 2)));
        assert_eq!(parse_hex_or_dec("0x0"), Some(0));
        assert_eq!(parse_hex_or_dec("2"), Some(2));
    }
}
