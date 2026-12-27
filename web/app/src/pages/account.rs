use super::bills::ordinal;
use super::safety::{Devices, Locks};
use crate::net::Body;
use crate::state::{Deed, expect_app, set_theme};
use crate::ui::{Digits, Field, Headline, Pick, Resend, Wrong};
use leptos::prelude::*;
use rokad_core::api::{Fault, Ticket, User};
use rokad_core::say::Bit;
use serde_json::json;
use wasm_bindgen::{JsCast, JsValue};
use web_sys::HtmlInputElement;

#[component]
pub fn Account() -> impl IntoView {
    let app = expect_app();
    let user = Memo::new(move |old: Option<&Option<User>>| app.user.get().or_else(|| old.cloned().flatten()));
    let sample = Memo::new(move |_| user.with(|u| u.as_ref().is_some_and(|u| u.sample)));
    let bits = Signal::derive(move || {
        let title = user.with(|u| match u {
            Some(u) if u.sample => "A sample book.".to_string(),
            Some(u) => format!("{}’s book.", u.name.split_whitespace().next().unwrap_or("Your")),
            None => String::new(),
        });
        vec![Bit::Text(title)]
    });
    view! {
        <div class="top"><span class="when">"Account"</span></div>
        <Headline bits=bits small=true />
        <p class="sub gap">{move || if sample.get() { "Change anything you like. It is deleted after a day.".to_string() } else { user.with(|u| u.as_ref().map(|u| format!("Signed in as {}.", u.email)).unwrap_or_default()) }}</p>
        <div class="account">
            <Profile user=user />
            <Files />
            <Show when=move || !sample.get()>
                <Locks />
                <Devices />
            </Show>
            <Leave sample=sample />
        </div>
    }
}

#[component]
fn Profile(user: Memo<Option<User>>) -> impl IntoView {
    let app = expect_app();
    let start = user.get_untracked();
    let name = RwSignal::new(start.as_ref().map(|u| u.name.clone()).unwrap_or_default());
    let payday = RwSignal::new(start.as_ref().map_or(1, |u| u.payday).to_string());
    let theme = RwSignal::new(start.as_ref().map_or("system".to_string(), |u| u.theme.clone()));
    let deed = Deed::new();
    let send = move |body: serde_json::Value, told: &'static str| {
        deed.run("PATCH", "/api/me".into(), Body::Json(body), move |u: User| {
            app.user.set(Some(u));
            app.changed();
            app.say(told);
        });
    };
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        send(json!({"name": name.get_untracked(), "payday": payday.get_untracked().parse::<u8>().unwrap_or(1)}), "Saved.");
    };
    let paint = move |t: &'static str| {
        theme.set(t.into());
        set_theme(t);
        send(json!({"theme": t}), "Saved.");
    };
    let paydays: Vec<(String, String)> = (1..=28).map(|d: u8| (d.to_string(), ordinal(d))).collect();
    view! {
        <section>
            <h2>"You"</h2>
            <form class="form" on:submit=save novalidate>
                <Field label="Name" name="name" value=name fault=deed.fault auto="name" most=60 />
                <Pick label="Salary comes on the" name="payday" value=payday options=paydays fault=deed.fault />
                <p class="minor">"Your month runs from one payday to the day before the next."</p>
                <Wrong fault=deed.fault />
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Save"</button>
            </form>
            <fieldset class="look">
                <legend class="label">"Look"</legend>
                <div class="tabs" role="group">
                    {[("system", "Same as device"), ("light", "Day"), ("dark", "Night")]
                        .map(|(t, label)| view! { <button type="button" aria-pressed=move || theme.with(|x| x == t).to_string() on:click=move |_| paint(t)>{label}</button> })}
                </div>
            </fieldset>
        </section>
    }
}

#[component]
fn Files() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let load = move |ev: web_sys::Event| {
        let input: HtmlInputElement = event_target(&ev);
        let Some(file) = input.files().and_then(|f| f.get(0)) else { return };
        leptos::task::spawn_local(async move {
            let blob: &web_sys::Blob = file.unchecked_ref();
            let text = wasm_bindgen_futures::JsFuture::from(blob.text()).await.unwrap_or(JsValue::NULL);
            input.set_value("");
            deed.run("POST", "/api/book".into(), Body::Text("application/json", text), move |()| {
                app.begin();
                app.changed();
                app.say("Your book is open.");
            });
        });
    };
    let told = move || {
        deed.fault.with(|f: &Option<Fault>| {
            f.as_ref().map(|f| if f.fields.is_empty() { f.message.clone() } else { f.fields.values().next().cloned().unwrap_or_default() })
        })
    };
    view! {
        <section>
            <h2>"Your data"</h2>
            <p class="minor">"Everything you write here is yours. Save it as one file, or open that file in an empty account to move."</p>
            <div class="acts">
                <a class="link" href="/api/book" download="rokad-book.json">"Save the whole book"</a>
                <a class="link" href="/api/entries.csv" download="">"Entries for a spreadsheet"</a>
                <label class="link pick-file">"Open a saved book"<input type="file" class="hush" accept=".json,application/json" on:change=load /></label>
            </div>
            <div aria-live="polite">{move || told().map(|m| view! { <p class="alert">{m}</p> })}</div>
        </section>
    }
}

#[component]
fn Leave(sample: Memo<bool>) -> impl IntoView {
    let app = expect_app();
    let out = Deed::new();
    let sure = RwSignal::new(false);
    view! {
        <section>
            <h2>"Leave"</h2>
            <div class="acts">
                <button type="button" class="btn line" aria-busy=move || out.busy.get().to_string() on:click=move |_| out.run("POST", "/api/sign-out".into(), Body::None, move |()| app.signed_out())>"Sign out"</button>
                <Show when=move || !sure.get()><button type="button" class="link risk" on:click=move |_| sure.set(true)>"Delete my account"</button></Show>
            </div>
            <Show when=move || sure.get()><Close sample=sample keep=move |()| sure.set(false) /></Show>
        </section>
    }
}

#[component]
fn Close(sample: Memo<bool>, #[prop(into)] keep: Callback<()>) -> impl IntoView {
    let app = expect_app();
    let mailed = move || !sample.get() && app.start.with(|s| s.as_ref().is_some_and(|s| s.mail));
    let close = Deed::new();
    let password = RwSignal::new(String::new());
    let code = RwSignal::new(String::new());
    let ticket = RwSignal::new(None::<Ticket>);
    let key = move || ticket.with(|t| t.as_ref().and_then(|t| t.ticket.clone()));
    let act = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let key = untrack(key);
        if untrack(mailed) && key.is_none() {
            return close.run("POST", "/api/me/close/code".into(), Body::None, move |t| ticket.set(Some(t)));
        }
        let body = json!({"ticket": key.unwrap_or_default(), "code": code.get_untracked(), "password": password.get_untracked()});
        close.run("POST", "/api/me/close".into(), Body::Json(body), move |()| {
            app.signed_out();
            app.say("Your account and everything in it is deleted.");
        });
    };
    let sent = move || ticket.with(Option::is_some);
    view! {
        <form class="form warn" on:submit=act novalidate>
            {move || match ticket.get() {
                Some(t) => view! {
                    <p>"We sent a code to "<b>{t.email}</b>". Typing it here deletes the account, and there is no way back."</p>
                    <Digits value=code deed=close />
                }
                    .into_any(),
                None => view! {
                    <p>"This deletes every entry, bill and goal for good. Save the whole book first if you may want it back."</p>
                    <Show when=move || !sample.get() && !mailed()><Field label="Your password" name="password" value=password fault=close.fault kind="password" auto="current-password" most=200 /></Show>
                    <Wrong fault=close.fault />
                }
                    .into_any(),
            }}
            <div class="acts">
                <button class="btn risk" aria-busy=move || close.busy.get().to_string()>{move || if mailed() && !sent() { "Email me a code" } else { "Delete everything" }}</button>
                {move || key().map(|k| view! { <Resend path="/api/me/close/resend" ticket=k deed=close /> })}
                <button type="button" class="link" on:click=move |_| keep.run(())>"Keep my account"</button>
            </div>
        </form>
    }
}
