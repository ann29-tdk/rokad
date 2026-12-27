use super::doors::{Protect, ScanPanel, Second};
use crate::net::Body;
use crate::passkey;
use crate::route::{Place, Route};
use crate::state::{Deed, expect_app};
use crate::ui::art::{C4, HILLS, MIDDLE, NEAR, SCAN, THUMB};
use crate::ui::{Art, Coach, Digits, Field, Resend, Wrong};
use leptos::prelude::*;
use rokad_core::api::{Entered, Ticket, User};
use serde_json::json;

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
        Place::SignIn | Place::Join | Place::Scan => Place::SignIn,
        Place::Forgot if mail() => Place::Forgot,
        Place::Forgot => Place::SignIn,
        _ if signups() => Place::Join,
        _ => Place::SignIn,
    });
    let coding = RwSignal::new(false);
    let sample = Deed::aloud();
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
                        _ => view! { <SignIn email=email coding=coding signups=Signal::derive(signups) mail=Signal::derive(mail) /> }.into_any(),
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

fn follow(coding: RwSignal<bool>, inside: impl Fn() -> bool + 'static) {
    Effect::new(move |_| coding.set(inside()));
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
    let joined = RwSignal::new(None::<User>);
    follow(coding, move || ticket.with(Option::is_some));
    let go = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let body = json!({"name": name.get_untracked(), "email": email.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/join".into(), Body::Json(body), move |t: Ticket| match t.user.clone() {
            Some(u) => joined.set(Some(u)),
            None => ticket.set(Some(t)),
        });
    };
    let verify = move || app.start.with(|s| s.as_ref().is_some_and(|s| s.verify_email));
    let advice = move || match app.start.with(|s| s.as_ref().is_none_or(|s| s.mail)) {
        true => "At least 8 characters. A short sentence works well.",
        false => "At least 8 characters. It cannot be reset by email yet, so keep it safe.",
    };
    view! {
        {move || match (joined.get(), ticket.get()) {
            (Some(u), _) => view! { <Protect password=password.get_untracked() done=move |()| app.enter(u.clone(), true) /> }.into_any(),
            (None, Some(t)) => view! { <Code ticket=t back=move || ticket.set(None) done=move |u| joined.set(Some(u)) /> }.into_any(),
            (None, None) => {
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
fn SignIn(email: RwSignal<String>, coding: RwSignal<bool>, signups: Signal<bool>, mail: Signal<bool>) -> impl IntoView {
    let app = expect_app();
    let password = RwSignal::new(String::new());
    let deed = Deed::new();
    let key = Deed::new();
    let second = RwSignal::new(None::<String>);
    let scanning = RwSignal::new(false);
    let asked = move || app.route.get().place == Place::Scan;
    follow(coding, move || scanning.get() || second.with(Option::is_some) || asked());
    let go = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        key.fault.set(None);
        let body = json!({"email": email.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/sign-in".into(), Body::Json(body), move |e: Entered| match e.user {
            Some(u) => app.enter(u, true),
            None => second.set(e.second),
        });
    };
    let touch = move |_| {
        deed.fault.set(None);
        key.follow(passkey::sign_in(), move |u| app.enter(u, true));
    };
    view! {
        {move || {
            if let Some(ticket) = second.get() {
                return view! {
                    <Second ticket=ticket back=move |()| {
                        password.set(String::new());
                        second.set(None);
                    } />
                }
                    .into_any();
            }
            if scanning.get() {
                return view! { <ScanPanel back=move |()| scanning.set(false) /> }.into_any();
            }
            view! {
                <h1 class="say small">{move || if asked() { "Sign in on this phone first." } else { "Back to your book." }}</h1>
                <Show when=asked><p class="sub">"Then you can let the other device in. Use the browser where your book is already open to skip this."</p></Show>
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
                <div class="ways">
                    {passkey::possible().then(|| view! { <button type="button" class="way" aria-busy=move || key.busy.get().to_string() on:click=touch><Art svg=THUMB /><span>"Use a passkey"</span></button> })}
                    <Show when=move || !asked()>
                        <button type="button" class="way wide" on:click=move |_| scanning.set(true)><Art svg=SCAN /><span>"Scan with your phone"</span></button>
                    </Show>
                </div>
                <Wrong fault=key.fault />
            }
                .into_any()
        }}
    }
}

#[component]
fn Code(ticket: Ticket, back: impl Fn() + 'static, #[prop(into)] done: Callback<User>) -> impl IntoView {
    let code = RwSignal::new(String::new());
    let deed = Deed::new();
    let key = ticket.ticket.clone().unwrap_or_default();
    let stored = StoredValue::new(key.clone());
    let confirm = move || {
        let body = json!({"ticket": stored.get_value(), "code": code.get_untracked()});
        deed.run("POST", "/api/join/confirm".into(), Body::Json(body), move |u: User| done.run(u));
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
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Confirm my email"</button>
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
    let second = RwSignal::new(None::<String>);
    follow(coding, move || ticket.with(Option::is_some));
    let ask = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        deed.run("POST", "/api/forgot".into(), Body::Json(json!({"email": email.get_untracked()})), move |t: Ticket| ticket.set(Some(t)));
    };
    let code = RwSignal::new(String::new());
    let password = RwSignal::new(String::new());
    let save = move || {
        let key = ticket.with_untracked(|t| t.as_ref().and_then(|t| t.ticket.clone()));
        let body = json!({"ticket": key, "code": code.get_untracked(), "password": password.get_untracked()});
        deed.run("POST", "/api/forgot/confirm".into(), Body::Json(body), move |e: Entered| match e.user {
            Some(u) => app.enter(u, true),
            None => second.set(e.second),
        });
    };
    let again = move |()| {
        second.set(None);
        ticket.set(None);
        code.set(String::new());
    };
    view! {
        {move || match (second.get(), ticket.get()) {
            (Some(key), _) => view! { <Second ticket=key back=again /> }.into_any(),
            (None, None) => {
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
            (None, Some(t)) => {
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
                        <Digits value=code deed=deed />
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
