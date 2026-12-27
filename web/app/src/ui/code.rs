use super::form::fresh_id;
use crate::net::Body;
use crate::state::{Deed, expect_app, matches_media};
use leptos::html::Input;
use leptos::prelude::*;
use rokad_core::api::Ticket;
use serde_json::json;
use std::time::Duration;

const COOLDOWN: u32 = 45;

fn countdown() -> (RwSignal<u32>, impl Fn() + Copy) {
    let left = RwSignal::new(COOLDOWN);
    if let Ok(timer) = set_interval_with_handle(move || left.update(|n| *n = n.saturating_sub(1)), Duration::from_secs(1)) {
        on_cleanup(move || timer.clear());
    }
    (left, move || left.set(COOLDOWN))
}

#[component]
pub fn Digits(value: RwSignal<String>, deed: Deed, #[prop(optional, into)] full: Option<Callback<()>>, #[prop(optional)] calm: bool) -> impl IntoView {
    let id = fresh_id("code");
    let input = NodeRef::<Input>::new();
    Effect::new(move |_| {
        if let Some(i) = input.get().filter(|_| !calm || matches_media("(pointer:fine)")) {
            let _ = i.focus();
        }
    });
    let wrong = move || {
        deed.fault.with(|f| {
            f.as_ref().map(|f| f.field("code").or_else(|| f.fields.is_empty().then(|| f.message.clone())).unwrap_or_default()).filter(|m| !m.is_empty())
        })
    };
    view! {
        <div class="field otp-box">
            <label for=id.clone()>"6-digit code"</label>
            <div class="otp">
                <input
                    id=id
                    name="code"
                    node_ref=input
                    inputmode="numeric"
                    autocomplete="one-time-code"
                    maxlength="8"
                    aria-invalid=move || wrong().is_some().to_string()
                    aria-describedby="code-note"
                    prop:value=move || value.get()
                    on:input=move |ev| {
                        let digits: String = event_target_value(&ev).chars().filter(char::is_ascii_digit).take(6).collect();
                        let done = digits.len() == 6 && value.get_untracked() != digits;
                        value.set(digits);
                        if let (true, Some(full)) = (done, full) {
                            full.run(());
                        }
                    }
                />
                <div class="cells" aria-hidden="true">
                    {(0..6)
                        .map(|i| {
                            let digit = Memo::new(move |_| value.with(|v| v.chars().nth(i)));
                            let now = move || value.with(String::len) == i;
                            view! { <b class:now=now>{move || digit.get().map(|d| view! { <span>{d.to_string()}</span> })}</b> }
                        })
                        .collect_view()}
                </div>
            </div>
            <p id="code-note" class="wrong" aria-live="polite">{wrong}</p>
        </div>
    }
}

#[component]
pub fn Resend(path: &'static str, ticket: String, deed: Deed) -> impl IntoView {
    let app = expect_app();
    let (left, restart) = countdown();
    let again = move |_| {
        deed.run("POST", path.into(), Body::Json(json!({"ticket": ticket.clone()})), move |_: Ticket| {
            restart();
            app.say("A new code is on its way.");
        });
    };
    view! {
        {move || {
            if left.get() > 0 {
                view! { <span class="minor">{format!("New code in {} s", left.get())}</span> }.into_any()
            } else {
                view! { <button type="button" class="link" on:click=again.clone()>"Send a new code"</button> }.into_any()
            }
        }}
    }
}
