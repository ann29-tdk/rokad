use rokad_core::api::{Fault, FaultBody};
use serde::de::DeserializeOwned;
use std::cell::Cell;
use wasm_bindgen::{JsCast, JsValue};
use wasm_bindgen_futures::JsFuture;
use web_sys::{AbortSignal, Headers, RequestInit, Response};

const PATIENCE: u32 = 90_000;

thread_local! {
    static HEARD: Cell<f64> = const { Cell::new(0.0) };
}

pub fn silence() -> f64 {
    js_sys::Date::now() - HEARD.get()
}

fn post_letters() {
    let init = RequestInit::new();
    init.set_method("POST");
    let _ = js_sys::Reflect::set(&init, &"keepalive".into(), &JsValue::TRUE);
    let sent = leptos::prelude::window().fetch_with_str_and_init("/api/letters", &init);
    leptos::task::spawn_local(async move {
        let _ = JsFuture::from(sent).await;
    });
}

pub enum Body {
    None,
    Json(serde_json::Value),
    Text(&'static str, JsValue),
}

pub async fn text(method: &str, path: &str, body: Body, key: Option<&str>) -> Result<String, Fault> {
    let lost = |_: JsValue| Fault::offline();
    let headers = Headers::new().map_err(lost)?;
    headers.set("Accept", "application/json").map_err(lost)?;
    let init = RequestInit::new();
    init.set_method(method);
    init.set_signal(Some(&AbortSignal::timeout_with_u32(PATIENCE)));
    match body {
        Body::None => {}
        Body::Json(v) => {
            headers.set("Content-Type", "application/json").map_err(lost)?;
            init.set_body(&JsValue::from_str(&v.to_string()));
        }
        Body::Text(kind, v) => {
            headers.set("Content-Type", kind).map_err(lost)?;
            init.set_body(&v);
        }
    }
    if let Some(key) = key {
        headers.set("Idempotency-Key", key).map_err(lost)?;
    }
    init.set_headers(&headers);
    let reply = JsFuture::from(leptos::prelude::window().fetch_with_str_and_init(path, &init)).await.map_err(lost)?;
    let reply: Response = reply.unchecked_into();
    if reply.headers().has("X-Letters").unwrap_or(false) {
        post_letters();
    }
    let text = JsFuture::from(reply.text().map_err(lost)?).await.map_err(lost)?.as_string().unwrap_or_default();
    if reply.ok() {
        HEARD.set(js_sys::Date::now());
        return Ok(text);
    }
    let mut fault = serde_json::from_str::<FaultBody>(&text).map(|b| b.error).unwrap_or_else(|_| Fault::offline());
    fault.status = reply.status();
    Err(fault)
}

pub async fn send<T: DeserializeOwned>(method: &str, path: &str, body: Body) -> Result<T, Fault> {
    let reply = text(method, path, body, None).await?;
    let reply = if reply.is_empty() { "null" } else { &reply };
    serde_json::from_str(reply).map_err(|e| Fault {
        code: "unreadable".into(),
        message: format!("The server sent something this page cannot read. {e}"),
        ..Fault::default()
    })
}

pub async fn get<T: DeserializeOwned>(path: &str) -> Result<T, Fault> {
    send("GET", path, Body::None).await
}

pub fn escape(text: &str) -> String {
    js_sys::encode_uri_component(text).into()
}

pub fn new_key() -> String {
    let part = || format!("{:x}", (js_sys::Math::random() * 9e15) as u64);
    format!("{}{}", part(), part())
}
