use crate::net::{self, Body};
use crate::route::{Place, Route};
use crate::state::{Deed, expect_app};
use crate::ui::art::{LOCK, SCAN};
use crate::ui::stand::copy;
use crate::ui::{Art, Digits, Field, SpareCodes, Stand, Token, Wrong};
use leptos::prelude::*;
use leptos::task::spawn_local;
use rokad_core::api::{AppSetup, Fault, ScanAnswer, ScanAsk, ScanState, ScanStep, Spares, User};
use serde_json::json;
use std::time::Duration;

#[component]
pub fn Second(ticket: String, #[prop(into)] back: Callback<()>) -> impl IntoView {
    let app = expect_app();
    let digits = RwSignal::new(String::new());
    let words = RwSignal::new(String::new());
    let spare = RwSignal::new(false);
    let deed = Deed::new();
    let ticket = StoredValue::new(ticket);
    let send = move || {
        let code = if spare.get_untracked() { words.get_untracked() } else { digits.get_untracked() };
        deed.run("POST", "/api/sign-in/second".into(), Body::Json(json!({"ticket": ticket.get_value(), "code": code})), move |u: User| app.enter(u, true));
    };
    view! {
        <div class="emblem"><Art svg=LOCK /></div>
        <h1 class="say small">"One more lock to open."</h1>
        <p class="sub">{move || if spare.get() { "Type one of the ten codes you saved when you set up the app." } else { "Open the authenticator app on your phone and type the 6 digits it shows for Rokad." }}</p>
        <form
            class="form"
            novalidate
            on:submit=move |ev| {
                ev.prevent_default();
                send();
            }
        >
            {move || {
                if spare.get() {
                    view! {
                        <Field label="Backup code" name="code" value=words fault=deed.fault most=16 placeholder="abcde-fgh23" hint="Each one works once." />
                        <Wrong fault=deed.fault />
                    }
                        .into_any()
                } else {
                    view! { <Digits value=digits deed=deed full=move |()| send() /> }.into_any()
                }
            }}
            <div class="acts">
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Open my book"</button>
                <button
                    type="button"
                    class="link"
                    on:click=move |_| {
                        deed.fault.set(None);
                        spare.update(|s| *s = !*s);
                    }
                >
                    {move || if spare.get() { "Use the app instead" } else { "Use a backup code" }}
                </button>
                <button type="button" class="link" on:click=move |_| back.run(())>"Start again"</button>
            </div>
        </form>
    }
}

const POLL: Duration = Duration::from_secs(2);

#[component]
pub fn ScanPanel(#[prop(into)] back: Callback<()>) -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let scan = RwSignal::new(None::<rokad_core::api::Scan>);
    let step = RwSignal::new(ScanStep::Waiting);
    let asking = StoredValue::new(false);
    let ask = move || {
        deed.run("POST", "/api/scan".into(), Body::None, move |s| {
            step.set(ScanStep::Waiting);
            scan.set(Some(s));
        });
    };
    ask();
    let look = move || {
        let open = matches!(step.get_untracked(), ScanStep::Waiting | ScanStep::Seen);
        let Some(key) = scan.with_untracked(|s| s.as_ref().map(|s| s.key.clone())) else { return };
        if !open || asking.get_value() || document().hidden() {
            return;
        }
        asking.set_value(true);
        spawn_local(async move {
            let reply = net::send::<ScanState>("POST", "/api/scan/check", Body::Json(json!({"key": key}))).await;
            let _ = asking.try_set_value(false);
            match reply {
                Ok(ScanState { user: Some(u), .. }) => app.enter(u, true),
                Ok(s) => {
                    let _ = step.try_set(s.state);
                }
                Err(_) => {}
            }
        });
    };
    if let Ok(timer) = set_interval_with_handle(look, POLL) {
        on_cleanup(move || timer.clear());
    }
    let over = move || matches!(step.get(), ScanStep::Refused | ScanStep::Gone);
    let title = move || match step.get() {
        ScanStep::Seen => "Your phone has it.",
        ScanStep::Refused => "The phone said no.",
        ScanStep::Gone => "This code has run out.",
        _ => "Scan it with your phone.",
    };
    view! {
        <h1 class="say small" aria-live="polite">{title}</h1>
        <p class="sub">{move || match step.get() {
            ScanStep::Seen => "Tap the number below on the phone, and your book opens here.",
            ScanStep::Refused | ScanStep::Gone => "Nobody was let in. Show a new code to try once more.",
            _ => "Use a phone where your book is already open. Point its camera here, open the link, then tap the number.",
        }}</p>
        {move || {
            if over() {
                return None;
            }
            scan.get()
                .map(|s| {
                    let origin = window().location().origin().unwrap_or_default();
                    view! {
                        <Stand text=format!("{origin}/#scan-{}", s.code) label="QR code that signs you in">
                            <Token number=s.number />
                            <span>"The number for your phone"</span>
                        </Stand>
                    }
                })
        }}
        <Wrong fault=deed.fault />
        <div class="acts" class:after=move || deed.fault.with(Option::is_some)>
            <Show when=move || over() || deed.fault.with(Option::is_some)>
                <button type="button" class="btn" aria-busy=move || deed.busy.get().to_string() on:click=move |_| ask()>"Show a new code"</button>
            </Show>
            <button type="button" class="link" on:click=move |_| back.run(())>"Use my password instead"</button>
        </div>
    }
}

fn grouped(secret: &str) -> String {
    secret.as_bytes().chunks(4).map(|c| String::from_utf8_lossy(c)).collect::<Vec<_>>().join(" ")
}

#[component]
pub fn AppCode(setup: AppSetup, #[prop(into)] done: Callback<Vec<String>>, #[prop(optional)] children: Option<Children>) -> impl IntoView {
    let code = RwSignal::new(String::new());
    let deed = Deed::new();
    let ticket = StoredValue::new(setup.ticket.clone());
    let secret = StoredValue::new(setup.secret.clone());
    let confirm = move || {
        let body = json!({"ticket": ticket.get_value(), "code": code.get_untracked()});
        deed.run("POST", "/api/authenticator/confirm".into(), Body::Json(body), move |s: Spares| done.run(s.codes));
    };
    view! {
        <div class="pairing">
            <Stand text=setup.address.clone() label="QR code for your authenticator app"><span>"For your authenticator app"</span></Stand>
            <div class="by-hand">
                <a class="btn line here-app" href=setup.address rel="external">"Add it to an app on this phone"</a>
                <p class="minor">"No camera? Type this key into the app."</p>
                <p class="key-text">{grouped(&setup.secret)}</p>
                <button type="button" class="link" on:click=move |_| copy(secret.get_value(), "Key copied.")>"Copy the key"</button>
            </div>
        </div>
        <form
            class="form"
            novalidate
            on:submit=move |ev| {
                ev.prevent_default();
                confirm();
            }
        >
            <Digits value=code deed=deed full=move |()| confirm() calm=true />
            <div class="acts">
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Turn it on"</button>
                {children.map(|c| c())}
            </div>
        </form>
    }
}

#[component]
pub fn Protect(password: String, #[prop(into)] done: Callback<()>) -> impl IntoView {
    let deed = Deed::new();
    let setup = RwSignal::new(None::<AppSetup>);
    let codes = RwSignal::new(None::<Vec<String>>);
    deed.run("POST", "/api/authenticator".into(), Body::Json(json!({"password": password})), move |s| setup.set(Some(s)));
    view! {
        {move || match codes.get() {
            Some(list) => {
                view! {
                    <div class="emblem shut"><Art svg=LOCK /></div>
                    <h1 class="say small">"Locked twice. Keep these safe."</h1>
                    <p class="sub">"Each code opens your book once, for the day your phone is lost or broken."</p>
                    <SpareCodes codes=list />
                    <button type="button" class="btn after" on:click=move |_| done.run(())>"I have saved them"</button>
                }
                    .into_any()
            }
            None => {
                view! {
                    <h1 class="say small">"Put a second lock on it."</h1>
                    <p class="sub">"Scan this with an authenticator app, like Google Authenticator. Signing in then also asks for the 6 digits on your phone."</p>
                    {move || setup.get().map(|s| view! {
                        <AppCode setup=s done=move |c| codes.set(Some(c))>
                            <button type="button" class="link" on:click=move |_| done.run(())>"Not now, open my book"</button>
                        </AppCode>
                    })}
                    <Show when=move || deed.fault.with(Option::is_some)>
                        <Wrong fault=deed.fault />
                        <button type="button" class="btn after" on:click=move |_| done.run(())>"Open my book"</button>
                    </Show>
                }
                    .into_any()
            }
        }}
    }
}

#[derive(Clone, PartialEq)]
enum Answer {
    Open,
    In,
    Out,
}

#[component]
pub fn Asked() -> impl IntoView {
    let app = expect_app();
    let code = Memo::new(move |_| app.route.get().code.map(|c| c.to_string()));
    let ask = RwSignal::new(None::<ScanAsk>);
    let answer = RwSignal::new(Answer::Open);
    let look = Deed::new();
    let deed = Deed::new();
    Effect::new(move |_| {
        document().set_title("Let a device in, Rokad");
        answer.set(Answer::Open);
        ask.set(None);
        match code.get() {
            Some(c) => look.run("POST", "/api/scan/open".into(), Body::Json(json!({"code": c})), move |a| ask.set(Some(a))),
            None => look.fault.set(Some(Fault { message: "That link is not complete. Scan the code once more.".into(), ..Fault::default() })),
        }
    });
    let reply = move |number: u32| {
        deed.run("POST", "/api/scan/answer".into(), Body::Json(json!({"code": code.get_untracked(), "number": number})), move |a: ScanAnswer| {
            answer.set(if a.allowed { Answer::In } else { Answer::Out });
        });
    };
    let leave = move |_| app.go(Route::to(Place::Month));
    let name = move || ask.with(|a| a.as_ref().map(|a| a.device.clone()).unwrap_or_default());
    let place = move || ask.with(|a| a.as_ref().map(|a| a.place.clone()).unwrap_or_default());
    view! {
        <div class="asked">
            <header class="cloth"><span class="mark" lang="hi">"रोकड़"</span></header>
            <main>
                {move || match (answer.get(), look.fault.get()) {
                    (Answer::In, _) => view! {
                        <div class="emblem"><Art svg=SCAN /></div>
                        <h1 class="say small">{format!("{} is in.", name())}</h1>
                        <p class="sub">"Your book is open there now. You can sign it out at any time under Your devices."</p>
                        <button type="button" class="btn after" on:click=leave>"Back to my book"</button>
                    }
                        .into_any(),
                    (Answer::Out, _) => view! {
                        <h1 class="say small">"Nobody was let in."</h1>
                        <p class="sub">"If you did not start this sign-in yourself, you are safe. If you tapped the wrong number, show a new code on the other screen."</p>
                        <button type="button" class="btn after" on:click=leave>"Back to my book"</button>
                    }
                        .into_any(),
                    (Answer::Open, Some(f)) => view! {
                        <h1 class="say small">"This did not work."</h1>
                        <p class="sub">{f.message}</p>
                        <button type="button" class="btn after" on:click=leave>"Back to my book"</button>
                    }
                        .into_any(),
                    (Answer::Open, None) => view! {
                        {move || ask.with(Option::is_some).then(|| {
                            let from = place();
                            let from = if from.is_empty() { String::new() } else { format!(" It is asking from {from}, or a town nearby.") };
                            view! {
                                <h1 class="say small">{format!("Let {} in?", name())}</h1>
                                <p class="sub">{format!("Only say yes if that screen is in front of you.{from}")}</p>
                                <p class="pick-one">"Tap the number it shows."</p>
                                <div class="tokens" aria-busy=move || deed.busy.get().to_string()>
                                    {ask.with(|a| a.as_ref().map(|a| a.choices.clone()).unwrap_or_default()).into_iter().map(|n| view! {
                                        <button type="button" on:click=move |_| reply(n)><Token number=n /></button>
                                    }).collect_view()}
                                </div>
                                <Wrong fault=deed.fault />
                                <button type="button" class="link risk" on:click=move |_| reply(0)>"This was not me, turn it away"</button>
                            }
                        })}
                    }
                        .into_any(),
                }}
            </main>
        </div>
    }
}
