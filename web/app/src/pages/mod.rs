mod account;
mod bills;
mod cover;
mod doors;
mod entry;
mod month;
mod passbook;
mod plan;
mod safety;
mod savings;
mod shell;
mod statement;
mod year;

pub use bills::{BillForm, BillSheet};
pub use entry::EntrySheet;
pub use plan::{CategoryForm, SlipSheet};
pub use safety::{AppOffSheet, AppOnSheet, PasskeySheet, PasswordSheet, SparesSheet};
pub use savings::GoalForm;
pub use statement::StatementSheet;

use crate::route::Place;
use crate::state::{self, expect_app};
use crate::ui::art::BROKEN;
use crate::ui::{Art, Sheets};
use leptos::prelude::*;
use rokad_core::money::Paise;

#[derive(Clone, Copy, PartialEq)]
enum Stage {
    Boot,
    Down,
    Cover,
    Asked,
    Inside,
}

#[component]
pub fn App() -> impl IntoView {
    let app = state::App::launch();
    let stage = Memo::new(move |_| match (app.start.with(Option::is_some), app.user.with(Option::is_some)) {
        (_, true) if app.route.get().place == Place::Scan => Stage::Asked,
        (_, true) => Stage::Inside,
        (true, false) => Stage::Cover,
        (false, false) if app.failed.with(Option::is_some) => Stage::Down,
        (false, false) => Stage::Boot,
    });
    view! {
        {move || match stage.get() {
            Stage::Boot => view! { <Boot /> }.into_any(),
            Stage::Down => view! { <Down /> }.into_any(),
            Stage::Cover => view! { <cover::Cover /> }.into_any(),
            Stage::Asked => view! { <doors::Asked /> }.into_any(),
            Stage::Inside => view! { <shell::Shell /> }.into_any(),
        }}
        <Show when=move || app.opening.get()>
            <div class="opening board" aria-hidden="true" on:animationend=move |_| app.opening.set(false)>
                <cover::Label name=RwSignal::new(String::new()) />
            </div>
        </Show>
        <Sheets />
        <Toasts />
    }
}

#[component]
fn Boot() -> impl IntoView {
    view! { <div class="boot cloth"><span class="mark" lang="hi">"रोकड़"</span><p>"Opening your book"</p></div> }
}

#[component]
fn Down() -> impl IntoView {
    let app = expect_app();
    view! {
        <main class="down">
            <Art svg=BROKEN />
            <h1 class="say small">"The server is not answering."</h1>
            <p class="sub">"Your book is safe. A free server can take a minute to wake up."</p>
            <button type="button" class="btn" on:click=move |_| app.begin()>"Try again"</button>
        </main>
    }
}

#[component]
fn Toasts() -> impl IntoView {
    let app = expect_app();
    let id = Memo::new(move |_| app.toast.with(|t| t.as_ref().map(|t| t.id)));
    view! {
        <div role="status" aria-live="polite">
            {move || {
                id.get();
                app.toast
                    .get_untracked()
                    .map(|t| {
                        let undo = t.undo.clone();
                        view! {
                            <div class="toast">
                                <span>{t.text}</span>
                                {undo.map(|u| view! { <button type="button" class="link" on:click=move |_| app.undo(u.clone())>"Undo"</button> })}
                            </div>
                        }
                    })
            }}
        </div>
    }
}

fn typed(value: RwSignal<String>) -> Paise {
    Paise::parse(&value.get()).unwrap_or_default()
}

fn typed_or_bad(value: RwSignal<String>) -> i64 {
    let text = value.get_untracked();
    if text.trim().is_empty() || text.trim() == "0" {
        return 0;
    }
    Paise::parse(&text).map_or(-1, |p| p.0)
}

fn shown(amount: Paise) -> String {
    if amount.is_zero() { String::new() } else { amount.field() }
}

#[component]
fn Trouble(message: String) -> impl IntoView {
    let app = expect_app();
    view! {
        <div class="empty">
            <Art svg=BROKEN />
            <p>{message}</p>
            <button type="button" class="btn" on:click=move |_| app.changed()>"Try again"</button>
        </div>
    }
}
