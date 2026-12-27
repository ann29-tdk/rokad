use super::Trouble;
use super::doors::AppCode;
use crate::net::Body;
use crate::passkey;
use crate::state::{Deed, Sheet, expect_app};
use crate::ui::art::{APP_CODE, C4, KEYS, LAPTOP, LOCK, PHONE, TABLET, THUMB};
use crate::ui::{Art, Field, SheetFrame, SpareCodes, Wrong};
use leptos::html::Input;
use leptos::prelude::*;
use rokad_core::api::{AppSetup, Device, Passkey, Spares, User};
use rokad_core::date::Date;
use serde_json::json;
use wasm_bindgen::JsValue;

fn day(at: i64) -> Date {
    let d = js_sys::Date::new(&JsValue::from_f64(at as f64));
    Date { y: d.get_full_year() as i32, m: d.get_month() as u8 + 1, d: d.get_date() as u8 }
}

fn opens(sheet: Sheet, label: &'static str) -> impl IntoView {
    let app = expect_app();
    view! { <button type="button" class="link" on:click=move |_| app.sheet.set(Some(sheet.clone()))>{label}</button> }
}

#[component]
fn Lock(svg: &'static str, title: &'static str, #[prop(into)] note: Signal<String>, children: Children) -> impl IntoView {
    view! {
        <li>
            <Art svg=svg />
            <div><b>{title}</b><span class="minor">{note}</span></div>
            <div class="side">{children()}</div>
        </li>
    }
}

#[component]
pub fn Locks() -> impl IntoView {
    let app = expect_app();
    let security = Memo::new(move |_| app.security.get(()));
    let on = Memo::new(move |_| security.with(|s| s.as_ref().is_some_and(|s| s.app)));
    let left = Memo::new(move |_| security.with(|s| s.as_ref().map_or(0, |s| s.backup_codes)));
    let keys = Memo::new(move |_| security.with(|s| s.as_ref().map(|s| s.passkeys.clone()).unwrap_or_default()));
    let able = passkey::possible();
    let mail = move || app.start.with(|s| s.as_ref().is_some_and(|s| s.mail));
    view! {
        <section>
            <h2>"Signing in"</h2>
            {move || {
                if security.with(Option::is_none) {
                    return app.security.fault(&()).map(|f| view! { <Trouble message=f.message /> }.into_any());
                }
                Some(view! {
                    <ul class="locks">
                        <Lock svg=LOCK title="Password" note="Changing it signs your other devices out.">{opens(Sheet::Password, "Change it")}</Lock>
                        <Lock svg=APP_CODE title="Authenticator app" note=Signal::derive(move || if on.get() { "On. A new sign-in also needs 6 digits from your phone." } else { "Off. Turn it on to ask for 6 digits from your phone as well." }.to_string())>
                            {move || if on.get() { opens(Sheet::AppOff, "Turn off").into_any() } else { opens(Sheet::AppOn, "Set up").into_any() }}
                        </Lock>
                        <Show when=move || on.get()>
                            <Lock svg=KEYS title="Backup codes" note=Signal::derive(move || match left.get() {
                                0 => "None left. Make new ones now.".to_string(),
                                n => format!("{n} left, for the day your phone is lost."),
                            })>{opens(Sheet::NewSpares, "Make new ones")}</Lock>
                        </Show>
                        <Lock svg=THUMB title="Passkeys" note=if able { "Sign in with your fingerprint, face or screen lock." } else { "This browser cannot make them. Try a newer one." }>
                            {able.then(|| opens(Sheet::NewPasskey, "Add one"))}
                        </Lock>
                        <For each=move || keys.get() key=|k| (k.id.clone(), k.used_at) let:k><KeyRow known=k /></For>
                    </ul>
                }
                    .into_any())
            }}
            <Show when=mail><Notices /></Show>
        </section>
    }
}

#[component]
fn KeyRow(known: Passkey) -> impl IntoView {
    let app = expect_app();
    let sure = RwSignal::new(false);
    let deed = Deed::aloud();
    let id = StoredValue::new(known.id);
    let added = day(known.created_at);
    let used = known.used_at.map(day);
    let note = move || {
        let today = app.today.get();
        match used {
            Some(u) => format!("Added {}, last used {}.", added.near(today), u.near(today)),
            None => format!("Added {}, not used yet.", added.near(today)),
        }
    };
    let remove = move |_| {
        deed.run("DELETE", format!("/api/passkeys/{}", id.get_value()), Body::None, move |()| {
            app.changed();
            app.say("Passkey removed. Delete it on your device too.");
        });
    };
    let name = StoredValue::new(known.name.clone());
    view! {
        <li class="sub-row">
            <div><b>{known.name}</b><span class="minor">{note}</span></div>
            <div class="side">
                {move || if sure.get() {
                    view! {
                        <button type="button" class="link risk" aria-busy=move || deed.busy.get().to_string() on:click=remove>"Yes, remove"</button>
                        <button type="button" class="link" on:click=move |_| sure.set(false)>"Keep"</button>
                    }.into_any()
                } else {
                    view! { <button type="button" class="link" aria-label=format!("Remove {}", name.get_value()) on:click=move |_| sure.set(true)>"Remove"</button> }.into_any()
                }}
            </div>
        </li>
    }
}

#[component]
fn Notices() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let on = Memo::new(move |_| app.user.with(|u| u.as_ref().is_some_and(|u| u.notices)));
    let tick = NodeRef::<Input>::new();
    Effect::new(move |_| {
        if deed.fault.with(Option::is_some)
            && let Some(t) = tick.get_untracked()
        {
            t.set_checked(on.get_untracked());
        }
    });
    let flip = move |ev| {
        let want = event_target_checked(&ev);
        deed.run("PATCH", "/api/me".into(), Body::Json(json!({"notices": want})), move |u: User| {
            app.user.set(Some(u));
            app.say(if want { "You get an email for every sign-in and sign-out." } else { "No more emails about sign-ins." });
        });
    };
    view! {
        <label class="check notices">
            <input node_ref=tick type="checkbox" prop:checked=move || on.get() on:change=flip />
            <span class="art" data-slot="4" aria-hidden="true" inner_html=C4></span>
            <span>"Email me when a device signs in or out"</span>
        </label>
        <Wrong fault=deed.fault />
    }
}

fn picture(device: &str) -> &'static str {
    match device {
        d if d.ends_with("iPad") => TABLET,
        d if d.ends_with("iPhone") || d.ends_with("Android") => PHONE,
        _ => LAPTOP,
    }
}

#[component]
pub fn Devices() -> impl IntoView {
    let app = expect_app();
    let devices = Memo::new(move |_| app.devices.get(()));
    let others = Deed::aloud();
    let many = move || devices.with(|d| d.as_ref().is_some_and(|d| d.devices.len() > 1));
    let end_others = move |_| {
        others.run("POST", "/api/sign-out-others".into(), Body::None, move |()| {
            app.changed();
            app.say("Every other device is signed out.");
        });
    };
    view! {
        <section>
            <h2>"Your devices"</h2>
            {move || if devices.with(Option::is_none) { app.devices.fault(&()).map(|f| view! { <Trouble message=f.message /> }) } else { None }}
            <ul class="locks">
                <For each=move || devices.with(|d| d.as_ref().map(|d| d.devices.clone()).unwrap_or_default()) key=|d| (d.id.clone(), d.seen, d.place.clone()) let:d><DeviceRow device=d /></For>
            </ul>
            <Show when=many>
                <button type="button" class="link" aria-busy=move || others.busy.get().to_string() on:click=end_others>"Sign out other devices"</button>
            </Show>
        </section>
    }
}

#[component]
fn DeviceRow(device: Device) -> impl IntoView {
    let app = expect_app();
    let deed = Deed::aloud();
    let Device { id, device: name, place, seen, here, .. } = device;
    let seen = day(seen);
    let note = move || {
        let when = if here { "This device".to_string() } else { format!("Last used {}", seen.near(app.today.get())) };
        if place.is_empty() { format!("{when}.") } else { format!("{when}, {place}.") }
    };
    let told = name.clone();
    let end = move |_| {
        let told = told.clone();
        deed.run("DELETE", format!("/api/devices/{id}"), Body::None, move |()| {
            app.changed();
            app.say(format!("{told} is signed out."));
        });
    };
    view! {
        <li>
            <Art svg=picture(&name) />
            <div><b>{name.clone()}</b><span class="minor">{note}</span></div>
            <div class="side">
                {(!here).then(|| view! { <button type="button" class="link" aria-label=format!("Sign out {name}") aria-busy=move || deed.busy.get().to_string() on:click=end>"Sign out"</button> })}
            </div>
        </li>
    }
}

#[component]
pub fn PasswordSheet() -> impl IntoView {
    let app = expect_app();
    let current = RwSignal::new(String::new());
    let password = RwSignal::new(String::new());
    let deed = Deed::new();
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        deed.run("POST", "/api/me/password".into(), Body::Json(json!({"current": current.get_untracked(), "password": password.get_untracked()})), move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("Password changed. Other devices are signed out.");
        });
    };
    view! {
        <SheetFrame title="Change the password">
            <form class="form" on:submit=save novalidate>
                <Field label="Current password" name="current" value=current fault=deed.fault kind="password" auto="current-password" most=200 />
                <Field label="New password" name="password" value=password fault=deed.fault kind="password" auto="new-password" most=200 hint="At least 8 characters." />
                <Wrong fault=deed.fault />
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Change password"</button>
            </form>
        </SheetFrame>
    }
}

#[component]
fn Proof(deed: Deed, button: &'static str, #[prop(optional)] risk: bool, #[prop(into)] go: Callback<String>) -> impl IntoView {
    let password = RwSignal::new(String::new());
    let send = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        go.run(password.get_untracked());
    };
    view! {
        <form class="form" on:submit=send novalidate>
            <Field label="Your password" name="password" value=password fault=deed.fault kind="password" auto="current-password" most=200 hint="To make sure it is you." />
            <Wrong fault=deed.fault />
            <button class="btn" class:risk=risk aria-busy=move || deed.busy.get().to_string()>{button}</button>
        </form>
    }
}

#[component]
pub fn AppOnSheet() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let setup = RwSignal::new(None::<AppSetup>);
    let codes = RwSignal::new(None::<Vec<String>>);
    let begin = move |password: String| deed.run("POST", "/api/authenticator".into(), Body::Json(json!({"password": password})), move |s| setup.set(Some(s)));
    let title = Signal::derive(move || if codes.with(Option::is_some) { "Your backup codes" } else { "Authenticator app" }.to_string());
    view! {
        <SheetFrame title=title>
            {move || match (codes.get(), setup.get()) {
                (Some(list), _) => view! { <Kept codes=list /> }.into_any(),
                (None, Some(s)) => view! {
                    <p>"Scan this with an authenticator app, then type the 6 digits it shows for Rokad."</p>
                    <AppCode setup=s done=move |c| {
                        codes.set(Some(c));
                        app.changed();
                    } />
                }
                    .into_any(),
                (None, None) => view! {
                    <div class="aside"><Art svg=APP_CODE /><p>"You need an app like Google Authenticator, Microsoft Authenticator or your phone’s own password app."</p></div>
                    <Proof deed=deed button="Show the QR code" go=begin />
                }
                    .into_any(),
            }}
        </SheetFrame>
    }
}

#[component]
fn Kept(codes: Vec<String>) -> impl IntoView {
    let app = expect_app();
    view! {
        <p>"Each code opens your book once, for the day your phone is lost or broken. They are not shown again."</p>
        <SpareCodes codes=codes />
        <button type="button" class="btn" on:click=move |_| app.sheet.set(None)>"I have saved them"</button>
    }
}

#[component]
pub fn AppOffSheet() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let stop = move |password: String| {
        deed.run("POST", "/api/authenticator/off".into(), Body::Json(json!({"password": password})), move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("The authenticator app is off.");
        });
    };
    view! {
        <SheetFrame title="Turn off the app">
            <p>"Your password alone will open your book again, and your backup codes stop working."</p>
            <Proof deed=deed button="Turn it off" risk=true go=stop />
        </SheetFrame>
    }
}

#[component]
pub fn SparesSheet() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let codes = RwSignal::new(None::<Vec<String>>);
    let make = move |password: String| {
        deed.run("POST", "/api/authenticator/codes".into(), Body::Json(json!({"password": password})), move |s: Spares| {
            codes.set(Some(s.codes));
            app.changed();
        });
    };
    view! {
        <SheetFrame title="Your backup codes">
            {move || match codes.get() {
                Some(list) => view! { <Kept codes=list /> }.into_any(),
                None => view! {
                    <div class="aside"><Art svg=KEYS /><p>"You get ten new codes. The old ones stop working at once."</p></div>
                    <Proof deed=deed button="Make ten new codes" go=make />
                }
                    .into_any(),
            }}
        </SheetFrame>
    }
}

#[component]
pub fn PasskeySheet() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let add = move |password: String| {
        deed.follow(passkey::add(password), move |k| {
            app.sheet.set(None);
            app.changed();
            app.say(format!("Passkey saved in {}.", k.name));
        });
    };
    view! {
        <SheetFrame title="Add a passkey">
            <div class="aside"><Art svg=THUMB /><p>"Your device keeps the key and asks for your fingerprint, face or screen lock. It opens your book without a password or a code."</p></div>
            <Proof deed=deed button="Make a passkey" go=add />
        </SheetFrame>
    }
}
