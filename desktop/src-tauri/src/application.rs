//! A separate webview under the Nestor toolbar. No desktop capability is granted to "service".
use std::sync::atomic::{AtomicU64, Ordering};
use tauri::{
    webview::{NewWindowResponse, WebviewBuilder},
    AppHandle, Manager, PhysicalPosition, PhysicalSize, Rect, Url, WebviewUrl,
};

const LABEL: &str = "service";
const HEADER: f64 = 72.0;
static GENERATION: AtomicU64 = AtomicU64::new(0);

fn signal(app: &AppHandle, status: &str) {
    if let Some(main) = crate::fenetre(app) {
        let _ = main.eval(format!(
            "window.dispatchEvent(new CustomEvent('nestor-app',{{detail:'{status}'}}))"
        ));
    }
}

pub fn close(app: &AppHandle) {
    GENERATION.fetch_add(1, Ordering::SeqCst);
    if let Some(view) = app.get_webview(LABEL) {
        let _ = view.close();
        if let Some(main) = crate::fenetre(app) {
            let _ = main.set_focus();
            signal(app, "closed");
        }
    }
}

fn bounds(app: &AppHandle) -> Option<(PhysicalPosition<i32>, PhysicalSize<u32>)> {
    let win = app.get_window("main")?;
    let size = win.inner_size().ok()?;
    let top = (HEADER * win.scale_factor().ok()?).ceil() as u32;
    if size.width == 0 || size.height <= top {
        return None;
    }
    Some((
        PhysicalPosition::new(0, top as i32),
        PhysicalSize::new(size.width, size.height - top),
    ))
}

pub fn resize(app: &AppHandle) {
    if let Some(view) = app.get_webview(LABEL) {
        if let Some((pos, size)) = bounds(app) {
            let _ = view.set_bounds(Rect {
                position: pos.into(),
                size: size.into(),
            });
        }
    }
}

fn is_local_host(host: &str) -> bool {
    let trimmed = host.trim_end_matches('.').to_ascii_lowercase();
    if trimmed == "localhost" || trimmed.ends_with(".local") || trimmed.ends_with(".lan") || trimmed.ends_with(".home") {
        return true;
    }
    match trimmed.trim_matches(|c| c == '[' || c == ']').parse::<std::net::IpAddr>() {
        Ok(std::net::IpAddr::V4(ip)) => ip.is_private() || ip.is_loopback() || ip.is_link_local(),
        Ok(std::net::IpAddr::V6(ip)) => ip.is_loopback() || (ip.segments()[0] & 0xfe00) == 0xfc00,
        Err(_) => false,
    }
}

fn is_loopback_host(host: &str) -> bool {
    let trimmed = host.trim_end_matches('.').to_ascii_lowercase();
    if trimmed == "localhost" {
        return true;
    }
    trimmed
        .trim_matches(|c| c == '[' || c == ']')
        .parse::<std::net::IpAddr>()
        .is_ok_and(|ip| ip.is_loopback())
}

fn allowed(url: &Url, server: &Url) -> bool {
    let Some(host) = url.host_str() else { return false };
    let trimmed = host.trim_end_matches('.').to_ascii_lowercase();
    if trimmed == "tauri.localhost" || trimmed.ends_with(".localhost") {
        return false;
    }
    let server_loopback = server.host_str().is_some_and(is_loopback_host);
    if is_loopback_host(host) && !server_loopback {
        return false;
    }
    matches!(url.scheme(), "http" | "https")
        && url.username().is_empty()
        && url.password().is_none()
        && url.origin() != server.origin()
        // Only embed apps on the same server host or local network; external sites open in the real browser.
        && (url.host() == server.host() || is_local_host(host))
}

pub fn handle(app: &AppHandle, target: &Url, server: Option<&Url>) -> bool {
    let mut command = target.clone();
    command.set_query(None);
    let mut index = crate::page_locale("");
    index.set_query(None);
    if command != index || !target.query().is_some_and(|q| q.starts_with("appli=")) {
        return false;
    }
    let Some(server) = server else { return true };
    if !crate::fenetre(app)
        .and_then(|v| v.url().ok())
        .is_some_and(|u| u.origin() == server.origin())
    {
        return true;
    }
    let pairs: Vec<_> = target.query_pairs().collect();
    match pairs[0].1.as_ref() {
        "fermer" => close(app),
        "actualiser" => {
            if let Some(view) = app.get_webview(LABEL) {
                let _ = view.reload();
            }
        }
        "ouvrir" => {
            let url = pairs
                .get(1)
                .filter(|(k, _)| k == "url")
                .and_then(|(_, v)| Url::parse(v).ok());
            if let Some(url) = url.filter(|u| allowed(u, server)) {
                open(app.clone(), url);
            } else {
                signal(app, "blocked");
            }
        }
        _ => {}
    }
    true
}

fn open(app: AppHandle, url: Url) {
    let ticket = GENERATION.fetch_add(1, Ordering::SeqCst) + 1;
    tauri::async_runtime::spawn(async move {
        if let Some(old) = app.get_webview(LABEL) {
            let _ = old.close();
        }
        let Some(window) = app.get_window("main") else {
            return;
        };
        let Some((pos, size)) = bounds(&app) else {
            signal(&app, "blocked");
            return;
        };
        let origin = url.origin();
        let nav = app.clone();
        let popup = app.clone();
        let child = WebviewBuilder::new(LABEL, WebviewUrl::External(url))
            .incognito(true)
            .disable_drag_drop_handler()
            .on_navigation(move |next| {
                let ok = next.origin() == origin
                    && matches!(next.scheme(), "http" | "https")
                    && next.username().is_empty()
                    && next.password().is_none();
                if !ok {
                    signal(&nav, "redirect");
                }
                ok
            })
            .on_new_window(move |_, _| {
                signal(&popup, "redirect");
                NewWindowResponse::Deny
            });
        if ticket != GENERATION.load(Ordering::SeqCst) {
            return;
        }
        match window.add_child(child, pos, size) {
            Ok(view) => {
                if ticket != GENERATION.load(Ordering::SeqCst) {
                    let _ = view.close();
                    return;
                }
                resize(&app);
                let _ = view.set_focus();
                signal(&app, "opened");
            }
            Err(_) => signal(&app, "blocked"),
        }
    });
}
