use crate::net::{self, Body};
use js_sys::{Array, Function, JSON, Object, Promise, Reflect, Uint8Array};
use leptos::prelude::window;
use rokad_core::api::Fault;
use rokad_core::bytes;
use serde_json::{Value, json};
use wasm_bindgen::{JsCast, JsValue};
use wasm_bindgen_futures::JsFuture;

fn trouble(message: &str) -> Fault {
    Fault { code: "passkey".into(), message: message.into(), ..Fault::default() }
}

fn told(error: &JsValue) -> Fault {
    match get(error, "name").as_string().as_deref() {
        Some("NotAllowedError" | "AbortError") => trouble("No passkey was used. Try again when you are ready."),
        Some("InvalidStateError") => trouble("This device already holds a passkey for your book."),
        _ => trouble("This browser could not use a passkey here."),
    }
}

fn get(from: &JsValue, name: &str) -> JsValue {
    Reflect::get(from, &name.into()).unwrap_or(JsValue::UNDEFINED)
}

pub fn possible() -> bool {
    let host = window().location().hostname().unwrap_or_default();
    let numeric = host.starts_with('[') || host.chars().all(|c| c.is_ascii_digit() || c == '.');
    !numeric && get(&window(), "PublicKeyCredential").is_function()
}

fn unpack(from: &JsValue, name: &str) {
    if let Some(data) = get(from, name).as_string().and_then(|t| bytes::decode(&t)) {
        let _ = Reflect::set(from, &name.into(), &Uint8Array::from(&data[..]));
    }
}

fn pack(from: &JsValue, name: &str) -> String {
    let data = get(from, name);
    if data.is_object() { bytes::encode(&Uint8Array::new(&data).to_vec()) } else { String::new() }
}

async fn call(method: &str, options: &Value) -> Result<JsValue, Fault> {
    let options = JSON::parse(&options.to_string()).map_err(|e| told(&e))?;
    unpack(&options, "challenge");
    unpack(&get(&options, "user"), "id");
    for list in ["excludeCredentials", "allowCredentials"] {
        if let Ok(items) = get(&options, list).dyn_into::<Array>() {
            items.iter().for_each(|item| unpack(&item, "id"));
        }
    }
    let wrapped = Object::new();
    let _ = Reflect::set(&wrapped, &"publicKey".into(), &options);
    let holder = get(&get(&window(), "navigator"), "credentials");
    let ask: Function = get(&holder, method).dyn_into().map_err(|e| told(&e))?;
    let answer: Promise = ask.call1(&holder, &wrapped).and_then(JsCast::dyn_into).map_err(|e| told(&e))?;
    let key = JsFuture::from(answer).await.map_err(|e| told(&e))?;
    if key.is_object() { Ok(key) } else { Err(told(&JsValue::NULL)) }
}

pub async fn add(password: String) -> Result<rokad_core::api::Passkey, Fault> {
    let options: Value = net::send("POST", "/api/passkeys/new", Body::Json(json!({"password": password}))).await?;
    let key = call("create", &options).await?;
    let response = get(&key, "response");
    let body = json!({"client_data": pack(&response, "clientDataJSON"), "attestation": pack(&response, "attestationObject")});
    net::send("POST", "/api/passkeys", Body::Json(body)).await
}

pub async fn sign_in() -> Result<rokad_core::api::User, Fault> {
    let options: Value = net::send("POST", "/api/sign-in/passkey", Body::None).await?;
    let key = call("get", &options).await?;
    let response = get(&key, "response");
    let body = json!({
        "id": pack(&key, "rawId"), "client_data": pack(&response, "clientDataJSON"), "authenticator_data": pack(&response, "authenticatorData"),
        "signature": pack(&response, "signature"), "user_handle": pack(&response, "userHandle"),
    });
    net::send("POST", "/api/sign-in/passkey/confirm", Body::Json(body)).await
}
