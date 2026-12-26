use crate::net::Body;
use crate::route::{Place, Route};
use crate::state::{Deed, expect_app};
use crate::ui::art::{C4, HILLS, MIDDLE, NEAR};
use crate::ui::form::fresh_id;
use crate::ui::{Art, Coach, Field, Wrong};
use leptos::html::Input;
use leptos::prelude::*;
use rokad_core::api::{Ticket, User};
use serde_json::json;
use std::time::Duration;

#[component]
pub fn Label(name: RwSignal<String>) -> impl IntoView {
    let app = expect_app();
    view! {
        <div class="tag">
            <div class="frame">
                <div class="scene">
                    <div class="rays"></div>
                    <div class="sun"></div>
                    <div class="hills" inner_html=HILLS></div>
                    <div class="pan mid" inner_html=[MIDDLE, MIDDLE].concat()></div>
                    <div class="pan near" inner_html=[NEAR, NEAR].concat()></div>
                    <div class="way"></div>
                    <div class="dash"></div>
                    {[1, 2, 3, 0, 6].map(|s| view! { <i class="fly note gone" data-slot=s.to_string()></i> }).collect_view()}
                    <div class="coach"><Coach /></div>
                    <p class="word mark" lang="hi">"रोकड़"</p>
                </div>
                <div class="lines">
                    <p>"Rokad, a cash book for your salary"</p>
                    <dl>
                        <dt>"Name"</dt>
                        <dd>{move || name.get()}</dd>
                        <dt>"From"</dt>
                        <dd>{move || app.this_month().title()}</dd>
                    </dl>
                </div>
            </div>
        </div>
    }
}

#[component]
pub fn Cover() -> impl IntoView {
    let app = expect_app();
    let name = RwSignal::new(String::new());
    let email = RwSignal::new(String::new());
    let signups = move || app.start.with(|s| s.as_ref().is_none_or(|s| s.signups));
    let samples = move || app.start.with(|s| s.as_ref().is_some_and(|s| s.samples));
    let mail = move || app.start.with(|s| s.as_ref().is_none_or(|s| s.mail));
    let place = Memo::new(move |_| match app.route.get().place {
        Place::Join if signups() => Place::Join,
        Place::SignIn | Place::Join => Place::SignIn,
        Place::Forgot if mail() => Place::Forgot,
        Place::Forgot => Place::SignIn,
        _ if signups() => Place::Join,
        _ => Place::SignIn,
    });
    let coding = RwSignal::new(false);
    let sample = Deed::new();
    Effect::new(|_| document().set_title("Rokad"));
    let peek = move |_| sample.run("POST", "/api/sample".into(), Body::None, move |u: User| app.enter(u, true));
    view! {
        <div class="cover">
            <section class="board" aria-hidden="true"><Label name=name /></section>
            <main class="enter">
                <div>
                    {move || match place.get() {
                        Place::Join => view! { <Join name=name email=email coding=coding /> }.into_any(),
                        Place::Forgot => view! { <Forgot email=email coding=coding /> }.into_any(),
                        _ => view! { <SignIn email=email signups=Signal::derive(signups) mail=Signal::derive(mail) /> }.into_any(),
                    }}
                    <Show when=move || samples() && !coding.get()>
                        <div class="also">
                            <button type="button" class="link" aria-busy=move || sample.busy.get().to_string() on:click=peek>"Look inside with sample figures"</button>
                        </div>
                    </Show>
                </div>
            </main>
        </div>
    }
}

fn follow(ticket: RwSignal<Option<Ticket>>, coding: RwSignal<bool>) {
    Effect::new(move |_| coding.set(ticket.with(Option::is_some)));
    on_cleanup(move || {
        let _ = coding.try_set(false);
    });
}

#[component]
fn Join(name: RwSignal<String>, email: RwSignal<String>, coding: RwSignal<bool>) -> impl IntoView {
    let app = expect_app();
    let password = RwSignal::new(String::new());
    let deed = Deed::new();
    let ticket = RwSignal::new(None::<Ticket>);
    follow(ticket, coding);
    let go = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let body = json!({"name": name.get_untracked(), "email": email.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/join".into(), Body::Json(body), move |t: Ticket| match t.user.clone() {
            Some(u) => app.enter(u, true),
            None => ticket.set(Some(t)),
        });
    };
    let verify = move || app.start.with(|s| s.as_ref().is_some_and(|s| s.verify_email));
    let advice = move || match app.start.with(|s| s.as_ref().is_none_or(|s| s.mail)) {
        true => "At least 8 characters. A short sentence works well.",
        false => "At least 8 characters. It cannot be reset by email yet, so keep it safe.",
    };
    view! {
        {move || match ticket.get() {
            Some(t) => view! { <Code ticket=t back=move || ticket.set(None) /> }.into_any(),
            None => {
                view! {
                    <h1 class="say small">"See where your salary goes, note by note."</h1>
                    <form class="form" on:submit=go novalidate>
                        <Field label="Your name" name="name" value=name fault=deed.fault auto="name" most=60 />
                        <Field label="Email" name="email" value=email fault=deed.fault kind="email" mode="email" auto="email" most=254 hint=if verify() { "We send a 6-digit code here." } else { "" } />
                        <Field label="Password" name="password" value=password fault=deed.fault kind="password" auto="new-password" most=200 hint=advice() />
                        <Wrong fault=deed.fault />
                        <div class="acts">
                            <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Create account"</button>
                            <a class="link" href=Route::to(Place::SignIn).to_string()>"I have an account"</a>
                        </div>
                    </form>
                }
                    .into_any()
            }
        }}
    }
}

#[component]
fn SignIn(email: RwSignal<String>, signups: Signal<bool>, mail: Signal<bool>) -> impl IntoView {
    let app = expect_app();
    let password = RwSignal::new(String::new());
    let deed = Deed::new();
    let go = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let body = json!({"email": email.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/sign-in".into(), Body::Json(body), move |u: User| app.enter(u, true));
    };
    view! {
        <h1 class="say small">"Back to your book."</h1>
        <form class="form" on:submit=go novalidate>
            <Field label="Email" name="email" value=email fault=deed.fault kind="email" mode="email" auto="username" most=254 />
            <Field label="Password" name="password" value=password fault=deed.fault kind="password" auto="current-password" most=200 />
            <Wrong fault=deed.fault />
            <div class="acts">
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Sign in"</button>
                <Show when=move || mail.get()><a class="link" href=Route::to(Place::Forgot).to_string()>"Forgot password"</a></Show>
                <Show when=move || signups.get()><a class="link" href=Route::to(Place::Join).to_string()>"Create an account"</a></Show>
            </div>
        </form>
    }
}

const COOLDOWN: u32 = 45;

fn countdown() -> (RwSignal<u32>, impl Fn() + Copy) {
    let left = RwSignal::new(COOLDOWN);
    if let Ok(timer) = set_interval_with_handle(move || left.update(|n| *n = n.saturating_sub(1)), Duration::from_secs(1)) {
        on_cleanup(move || timer.clear());
    }
    (left, move || left.set(COOLDOWN))
}

#[component]
fn Digits(value: RwSignal<String>, deed: Deed, #[prop(into)] full: Callback<()>) -> impl IntoView {
    let id = fresh_id("code");
    let input = NodeRef::<Input>::new();
    Effect::new(move |_| {
        if let Some(i) = input.get() {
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
                    maxlength="6"
                    aria-invalid=move || wrong().is_some().to_string()
                    aria-describedby="code-note"
                    prop:value=move || value.get()
                    on:input=move |ev| {
                        let digits: String = event_target_value(&ev).chars().filter(char::is_ascii_digit).take(6).collect();
                        let done = digits.len() == 6 && value.get_untracked() != digits;
                        value.set(digits);
                        if done {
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
fn Resend(path: &'static str, ticket: String, deed: Deed) -> impl IntoView {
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

#[component]
fn Code(ticket: Ticket, back: impl Fn() + 'static) -> impl IntoView {
    let app = expect_app();
    let code = RwSignal::new(String::new());
    let deed = Deed::new();
    let key = ticket.ticket.clone().unwrap_or_default();
    let stored = StoredValue::new(key.clone());
    let confirm = move || {
        let body = json!({"ticket": stored.get_value(), "code": code.get_untracked()});
        deed.run("POST", "/api/join/confirm".into(), Body::Json(body), move |u: User| app.enter(u, true));
    };
    view! {
        <div class="letter" data-slot="4"><Art svg=C4 /></div>
        <h1 class="say small">"Check your email."</h1>
        <p class="sub">"We sent a code to "<b>{ticket.email.clone()}</b>". It works for 10 minutes."</p>
        <form
            class="form"
            novalidate
            on:submit=move |ev| {
                ev.prevent_default();
                confirm();
            }
        >
            <Digits value=code deed=deed full=move |()| confirm() />
            <div class="acts">
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Open my book"</button>
                <Resend path="/api/join/resend" ticket=key deed=deed />
                <button type="button" class="link" on:click=move |_| back()>"Use another email"</button>
            </div>
        </form>
    }
}

#[component]
fn Forgot(email: RwSignal<String>, coding: RwSignal<bool>) -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let ticket = RwSignal::new(None::<Ticket>);
    follow(ticket, coding);
    let ask = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        deed.run("POST", "/api/forgot".into(), Body::Json(json!({"email": email.get_untracked()})), move |t: Ticket| ticket.set(Some(t)));
    };
    let code = RwSignal::new(String::new());
    let password = RwSignal::new(String::new());
    let save = move || {
        let key = ticket.with_untracked(|t| t.as_ref().and_then(|t| t.ticket.clone()));
        let body = json!({"ticket": key, "code": code.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/forgot/confirm".into(), Body::Json(body), move |u: User| app.enter(u, true));
    };
    view! {
        {move || match ticket.get() {
            None => {
                view! {
                    <h1 class="say small">"Choose a new password."</h1>
                    <form class="form" on:submit=ask novalidate>
                        <Field label="Email" name="email" value=email fault=deed.fault kind="email" mode="email" auto="username" most=254 hint="We send a code here if it has an account." />
                        <Wrong fault=deed.fault />
                        <div class="acts">
                            <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Send code"</button>
                            <a class="link" href=Route::to(Place::SignIn).to_string()>"Back to sign in"</a>
                        </div>
                    </form>
                }
                    .into_any()
            }
            Some(t) => {
                view! {
                    <div class="letter" data-slot="4"><Art svg=C4 /></div>
                    <h1 class="say small">"Check your email."</h1>
                    <p class="sub">"If "<b>{t.email.clone()}</b>" has an account, a code is on its way."</p>
                    <form
                        class="form"
                        novalidate
                        on:submit=move |ev| {
                            ev.prevent_default();
                            save();
                        }
                    >
                        <Digits value=code deed=deed full=move |()| () />
                        <Field label="New password" name="password" value=password fault=deed.fault kind="password" auto="new-password" most=200 hint="At least 8 characters." />
                        <div class="acts">
                            <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Save password"</button>
                            <Resend path="/api/forgot/resend" ticket=t.ticket.clone().unwrap_or_default() deed=deed />
                        </div>
                    </form>
                }
                    .into_any()
            }
        }}
    }
}
