use super::Art;
use super::art::TOKEN;
use crate::state::expect_app;
use js_sys::{Function, Promise, Reflect};
use leptos::prelude::*;
use rokad_core::qr;
use wasm_bindgen::{JsCast, JsValue};
use wasm_bindgen_futures::JsFuture;

#[component]
pub fn Stand(text: String, label: &'static str, children: Children) -> impl IntoView {
    let code = qr::draw(&text).map(|d| {
        view! {
            <svg class="qr" viewBox=format!("0 0 {0} {0}", d.side) role="img" aria-label=label shape-rendering="crispEdges">
                <path d=d.path></path>
            </svg>
        }
    });
    view! {
        <figure class="stand">
            <div class="cloth"><span class="mark" lang="hi" aria-hidden="true">"रोकड़"</span></div>
            {code}
            <figcaption>{children()}</figcaption>
        </figure>
    }
}

#[component]
pub fn Token(number: u32) -> impl IntoView {
    view! { <span class="token"><Art svg=TOKEN /><b>{number}</b></span> }
}

fn clipboard(text: &str) -> Result<Promise, JsValue> {
    let holder = Reflect::get(&Reflect::get(&window(), &"navigator".into())?, &"clipboard".into())?;
    let write: Function = Reflect::get(&holder, &"writeText".into())?.dyn_into()?;
    write.call1(&holder, &text.into())?.dyn_into()
}

pub fn copy(text: String, told: &'static str) {
    leptos::task::spawn_local(async move {
        let done = match clipboard(&text) {
            Ok(p) => JsFuture::from(p).await.is_ok(),
            Err(_) => false,
        };
        expect_app().say(if done { told } else { "This browser does not allow copying. Select the text instead." });
    });
}

#[component]
pub fn SpareCodes(codes: Vec<String>) -> impl IntoView {
    let text = StoredValue::new(codes.join("\n"));
    let file = format!("data:text/plain;charset=utf-8,{}", crate::net::escape(&format!("Rokad backup codes. Each one works once.\n\n{}\n", codes.join("\n"))));
    view! {
        <div class="payslip"><ul class="spares">{codes.into_iter().map(|c| view! { <li>{c}</li> }).collect_view()}</ul></div>
        <div class="acts">
            <button type="button" class="link" on:click=move |_| copy(text.get_value(), "Ten codes copied.")>"Copy the codes"</button>
            <a class="link" href=file download="rokad-backup-codes.txt">"Save them as a file"</a>
        </div>
    }
}
