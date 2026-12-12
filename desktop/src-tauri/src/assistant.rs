//! Personal chat lives in its own local webview. No remote IPC, server cookies, arbitrary URLs or tools.
use reqwest::{Client, RequestBuilder};
use serde::Deserialize;
use serde_json::{json, Value};
use std::time::Duration;
use tauri::webview::NewWindowResponse;
use tauri::{AppHandle, Manager, WebviewUrl, WebviewWindow, WebviewWindowBuilder};

const CATALOGUE: &str = include_str!("../../../backend/internal/assistant/providers.json");
const ROLE: &str = "Tu es Nestor, la loutre qui aide à gérer les serveurs dans l’application Nestor. Réponds dans la langue du message, en deux phrases simples. En français, vouvoie la personne. Sois curieux et un peu taquin, calme en cas de panne. Tu n’as aucun accès aux serveurs, ne prétends jamais avoir vérifié ou modifié quoi que ce soit. Aucun code, commande ou lien.";

pub fn ouvrir(app: &AppHandle) {
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        if let Some(window) = app.get_webview_window("assistant") {
            let _ = window.show();
            let _ = window.unminimize();
            let _ = window.set_focus();
            return;
        }
        let _ =
            WebviewWindowBuilder::new(&app, "assistant", WebviewUrl::App("assistant.html".into()))
                .title("Nestor · IA")
                .inner_size(568., 700.)
                .min_inner_size(380., 500.)
                .on_navigation(|u| {
                    crate::est_page_locale(u)
                        && u.path() == "/assistant.html"
                        && u.query().is_none()
                })
                .on_new_window(|_, _| NewWindowResponse::Deny)
                .build();
    });
}

#[derive(Deserialize)]
struct Provider {
    base: String,
    path: String,
    keys: String,
}

fn provider(name: &str) -> Result<Provider, &'static str> {
    let mut list: std::collections::HashMap<String, Provider> =
        serde_json::from_str(CATALOGUE).map_err(|_| "provider")?;
    list.remove(name).ok_or("provider")
}

fn local(window: &WebviewWindow) -> Result<(), &'static str> {
    if window.label() != "assistant"
        || !window
            .url()
            .is_ok_and(|u| crate::est_page_locale(&u) && u.path() == "/assistant.html")
    {
        return Err("window");
    }
    Ok(())
}

#[tauri::command]
pub fn obtenir_cle(window: WebviewWindow, fournisseur: String) -> Result<(), &'static str> {
    local(&window)?;
    crate::ouvrir_dans_le_navigateur(window.app_handle(), &provider(&fournisseur)?.keys);
    Ok(())
}

fn request(name: &str, key: &str, list: bool) -> Result<RequestBuilder, &'static str> {
    let p = provider(name)?;
    if key.is_empty() || key.len() > 512 || !key.bytes().all(|c| c.is_ascii_graphic()) {
        return Err("key");
    }
    let client = Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .https_only(true)
        .timeout(Duration::from_secs(40))
        .build()
        .map_err(|_| "network")?;
    let request = if list {
        client.get(p.base + "/models")
    } else {
        client.post(p.base + &p.path)
    };
    Ok(if name == "anthropic" {
        request
            .header("x-api-key", key)
            .header("anthropic-version", "2023-06-01")
    } else {
        request.bearer_auth(key)
    })
}

async fn send(request: RequestBuilder, max: usize) -> Result<Value, &'static str> {
    let mut response = request.send().await.map_err(|_| "network")?;
    match response.status().as_u16() {
        200 => (),
        401 | 403 => return Err("key"),
        402 | 429 => return Err("quota"),
        400 | 404 => return Err("model"),
        _ => return Err("network"),
    }
    let mut bytes = Vec::new();
    while let Some(chunk) = response.chunk().await.map_err(|_| "network")? {
        if bytes.len() + chunk.len() > max {
            return Err("response");
        }
        bytes.extend_from_slice(&chunk);
    }
    serde_json::from_slice(&bytes).map_err(|_| "response")
}

fn valid(id: &str) -> bool {
    !id.is_empty()
        && id.len() <= 128
        && id
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b"-_.:/".contains(&b))
}

fn chat_id(value: &Value) -> Option<&str> {
    let id = value["id"].as_str()?.trim_start_matches("models/");
    let lower = id.to_ascii_lowercase();
    (valid(id)
        && value.pointer("/capabilities/completion_chat") != Some(&Value::Bool(false))
        && ![
            "embed",
            "image",
            "audio",
            "tts",
            "moderation",
            "whisper",
            "realtime",
            "transcrib",
            "video",
            "sora",
            "dall-e",
            "rerank",
            "ocr",
            "veo-",
        ]
        .iter()
        .any(|s| lower.contains(s)))
    .then_some(id)
}

#[tauri::command]
pub async fn modeles(
    window: WebviewWindow,
    fournisseur: String,
    cle: String,
) -> Result<Vec<String>, &'static str> {
    local(&window)?;
    let data = send(request(&fournisseur, &cle, true)?, 1048576).await?;
    let mut ids: Vec<String> = data["data"]
        .as_array()
        .ok_or("response")?
        .iter()
        .filter_map(chat_id)
        .filter(|id| !id.contains(&cle))
        .take(500)
        .map(String::from)
        .collect();
    ids.sort();
    ids.dedup();
    Ok(ids)
}

#[derive(Deserialize)]
pub struct Turn {
    question: String,
    reply: String,
}

fn payload(
    name: &str,
    model: &str,
    question: &str,
    history: Vec<Turn>,
) -> Result<Value, &'static str> {
    if !valid(model)
        || history.len() > 2
        || question.trim().is_empty()
        || question.chars().count() > 240
    {
        return Err("model");
    }
    let mut messages = vec![];
    if name != "anthropic" && name != "openai" {
        messages.push(json!({"role":"system","content":ROLE}));
    }
    for t in history {
        if t.question.chars().count() > 240 || t.reply.chars().count() > 600 {
            return Err("response");
        }
        messages.push(json!({"role":"user","content":t.question}));
        messages.push(json!({"role":"assistant","content":t.reply}));
    }
    messages.push(json!({"role":"user","content":question}));
    Ok(match name {
        "openai" => {
            json!({"model":model,"store":false,"instructions":ROLE,"input":messages,"max_output_tokens":768})
        }
        "anthropic" => json!({"model":model,"system":ROLE,"messages":messages,"max_tokens":320}),
        _ => json!({"model":model,"messages":messages,"max_tokens":512}),
    })
}

fn reply(data: &Value, key: &str) -> Result<String, &'static str> {
    let text = data
        .pointer("/choices/0/message/content")
        .and_then(Value::as_str)
        .or_else(|| {
            data["content"]
                .as_array()?
                .iter()
                .find(|c| c["type"] == "text")?["text"]
                .as_str()
        })
        .or_else(|| {
            data["output"]
                .as_array()?
                .iter()
                .find(|v| v["type"] == "message")?["content"]
                .as_array()?
                .iter()
                .find(|c| c["type"] == "output_text")?["text"]
                .as_str()
        })
        .ok_or("response")?
        .trim();
    if text.is_empty()
        || text.chars().count() > 600
        || text.contains(key)
        || text.contains("<think>")
    {
        return Err("response");
    }
    Ok(text.into())
}

#[tauri::command]
pub async fn discuter(
    window: WebviewWindow,
    fournisseur: String,
    cle: String,
    modele: String,
    question: String,
    previous: Vec<Turn>,
) -> Result<String, &'static str> {
    local(&window)?;
    let body = payload(&fournisseur, &modele, &question, previous)?;
    let data = send(request(&fournisseur, &cle, false)?.json(&body), 65536).await?;
    reply(&data, &cle)
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn only_known_destinations() {
        for (name, host) in [
            ("openai", "api.openai.com"),
            ("anthropic", "api.anthropic.com"),
            ("gemini", "generativelanguage.googleapis.com"),
            ("mistral", "api.mistral.ai"),
        ] {
            for list in [false, true] {
                let r = request(name, "test", list).unwrap().build().unwrap();
                assert_eq!(r.url().host_str(), Some(host));
                assert_eq!(r.url().scheme(), "https");
                assert!(r.headers().contains_key(if name == "anthropic" {
                    "x-api-key"
                } else {
                    "authorization"
                }));
                assert_eq!(r.url().path().ends_with("/models"), list);
            }
        }
        assert!(request("https://example.com", "test", false).is_err());
        assert!(request("openai", "a\nb", false).is_err());
        assert!(chat_id(&json!({"id":"gpt-image-2"})).is_none());
        assert_eq!(
            chat_id(&json!({"id":"models/gemini-new"})),
            Some("gemini-new")
        );
    }
    #[test]
    fn protocols() {
        let body = payload("openai", "gpt-custom", "hi", vec![]).unwrap();
        assert_eq!(body["store"], false);
        assert_eq!(body["input"][0]["role"], "user");
        assert_eq!(
            payload("anthropic", "claude-test", "hi", vec![]).unwrap()["messages"][0]["role"],
            "user"
        );
        for result in [
            json!({"choices":[{"message":{"content":"hi"}}]}),
            json!({"content":[{"type":"text","text":"hi"}]}),
            json!({"output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"hi"}]}]}),
        ] {
            assert_eq!(reply(&result, "test").unwrap(), "hi");
            assert!(reply(&result, "hi").is_err());
        }
    }
}
