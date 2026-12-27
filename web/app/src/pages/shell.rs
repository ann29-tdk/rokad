use super::{account, month, passbook, plan, savings, year};
use crate::net::{Body, new_key};
use crate::route::{Place, Route};
use crate::state::{Deed, Sheet, Undo, expect_app};
use crate::ui::Icon;
use leptos::html::Input;
use leptos::prelude::*;
use rokad_core::api::{Entry, Kind, PaidBy};
use rokad_core::quick::{self, Quick};
use serde_json::json;

#[component]
pub fn Shell() -> impl IntoView {
    let app = expect_app();
    let place = Memo::new(move |_| match app.route.get().place {
        Place::Join | Place::SignIn | Place::Forgot | Place::Scan => Place::Month,
        p => p,
    });
    let link = move |to: Place| match to {
        Place::Passbook if matches!(place.get(), Place::Month | Place::Passbook) => app.at(to, app.viewing()).to_string(),
        _ => Route::to(to).to_string(),
    };
    let here = move |to: Place| (place.get() == to).then_some("page");
    let title = move || {
        let page = match place.get() {
            Place::Month => app.viewing().title(),
            Place::Passbook => "Passbook".into(),
            Place::Plan => "Plan".into(),
            Place::Savings => "Savings".into(),
            Place::Year => "Year".into(),
            _ => "Account".into(),
        };
        format!("{page}, Rokad")
    };
    Effect::new(move |_| document().set_title(&title()));
    let main = NodeRef::<leptos::html::Main>::new();
    let name = move || app.user.with(|u| u.as_ref().map(|u| u.name.clone()).unwrap_or_default());
    view! {
        <div class="shell">
            <button type="button" class="skip" on:click=move |_| { if let Some(m) = main.get() { let _ = m.focus(); } }>"Skip to the page"</button>
            <header class="rail cloth">
                <a class="brand mark" href=Route::to(Place::Month).to_string()><span lang="hi">"रोकड़"</span><span class="hush">", this month"</span></a>
                <nav aria-label="Pages">
                    <a href=move || link(Place::Month) aria-current=move || here(Place::Month)>"This month"</a>
                    <a href=move || link(Place::Passbook) aria-current=move || here(Place::Passbook)>"Passbook"</a>
                    <a href=move || link(Place::Plan) aria-current=move || here(Place::Plan)>"Plan"</a>
                    <a href=move || link(Place::Savings) aria-current=move || here(Place::Savings)>"Savings"</a>
                    <a class="far" href=move || link(Place::Year) aria-current=move || here(Place::Year)>"Year"</a>
                </nav>
                <a class="who" href=move || link(Place::Account) aria-current=move || here(Place::Account) aria-label=move || format!("Account, {}", name())><span>{name}</span></a>
            </header>
            <main id="main" tabindex="-1" node_ref=main>
                {move || match place.get() {
                    Place::Passbook => view! { <passbook::Passbook /> }.into_any(),
                    Place::Plan => view! { <plan::Plan /> }.into_any(),
                    Place::Savings => view! { <savings::Savings /> }.into_any(),
                    Place::Year => view! { <year::Year /> }.into_any(),
                    Place::Account => view! { <account::Account /> }.into_any(),
                    _ => view! { <month::MonthPage /> }.into_any(),
                }}
            </main>
            <nav class="dock" aria-label="Bottom bar">
                <a href=move || link(Place::Month) aria-current=move || here(Place::Month)><Icon name="month" />"Month"</a>
                <a href=move || link(Place::Passbook) aria-current=move || here(Place::Passbook)><Icon name="book" />"Passbook"</a>
                <button type="button" aria-label="Add an entry" on:click=move |_| app.sheet.set(Some(Sheet::NewEntry { kind: Kind::Spend, goal: None }))><Icon name="add" /></button>
                <a href=move || link(Place::Savings) aria-current=move || here(Place::Savings)><Icon name="pot" />"Savings"</a>
                <a href=move || link(Place::Plan) aria-current=move || here(Place::Plan)><Icon name="slip" />"Plan"</a>
            </nav>
        </div>
    }
}

#[component]
pub fn MonthSteps(place: Place) -> impl IntoView {
    let app = expect_app();
    let to = move |n: i32| app.at(place, app.viewing().plus(n)).to_string();
    view! {
        <span class="when" aria-live="polite">{move || app.viewing().title()}</span>
        <span class="steps">
            <a class="icon" href=move || to(-1) aria-label=move || app.viewing().plus(-1).title()><Icon name="back" /></a>
            <a class="icon" href=move || to(1) aria-label=move || app.viewing().plus(1).title()><Icon name="next" /></a>
        </span>
        <Show when=move || app.viewing() != app.this_month()>
            <a class="link back" href=Route::to(place).to_string()>"Back to now"</a>
        </Show>
    }
}

fn spoken(q: &Quick, app: crate::state::App) -> (String, String) {
    let date = q.date.unwrap_or(app.today.get()).near(app.today.get());
    (date, q.paid_by.unwrap_or(PaidBy::Upi).label().to_string())
}

#[component]
pub fn QuickAdd() -> impl IntoView {
    let app = expect_app();
    let text = RwSignal::new(String::new());
    let read = Memo::new(move |_| quick::read(&text.get(), app.today.get()));
    let guess = Memo::new(move |_| app.words.get(()).and_then(|w| w.guess(&read.get().note)));
    let chosen = RwSignal::new(None::<String>);
    let category = move || chosen.get().or_else(|| guess.get()).unwrap_or_default();
    let deed = Deed::aloud();
    let input = NodeRef::<Input>::new();
    let key = StoredValue::new(new_key());
    let open = Memo::new(move |_| !text.with(|t| t.trim().is_empty()));
    let add = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let q = read.get_untracked();
        let Some(amount) = q.amount else {
            if text.with_untracked(|t| t.trim().is_empty()) {
                app.sheet.set(Some(Sheet::NewEntry { kind: Kind::Spend, goal: None }));
            }
            return;
        };
        let category = untrack(category);
        let kind = if q.income { Kind::Income } else { Kind::Spend };
        let body = json!({
            "kind": kind, "amount": amount, "note": q.note, "date": q.date.unwrap_or(app.today.get_untracked()), "paid_by": q.paid_by.unwrap_or(if q.income { PaidBy::Bank } else { PaidBy::Upi }),
            "category_id": (!q.income && !category.is_empty()).then_some(category),
        });
        deed.run_once("POST", "/api/entries".into(), Body::Json(body), Some(key.get_value()), move |e: Entry| {
            key.set_value(new_key());
            text.set(String::new());
            chosen.set(None);
            app.changed();
            app.say_undo(
                format!("Added {} {}.", e.amount.show(), if e.note.is_empty() { String::new() } else { format!("for {}", e.note) }).replace(" .", "."),
                Undo::Remove(e.id),
            );
            if let Some(i) = input.get_untracked() {
                let _ = i.focus();
            }
        });
    };
    view! {
        <div class="quick">
            <form on:submit=add>
                <input
                    node_ref=input
                    aria-label="Add an entry in one line"
                    placeholder="240 dinner at the mess"
                    autocomplete="off"
                    enterkeyhint="done"
                    maxlength="160"
                    bind:value=text
                    on:keydown=move |ev| {
                        if ev.key() == "Escape" {
                            text.set(String::new());
                        }
                    }
                />
                <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Add"</button>
            </form>
            <Show when=move || open.get()>
                <div class="reading" aria-live="polite">
                    {move || {
                        let q = read.get();
                        let Some(amount) = q.amount else {
                            return view! { <p>"Write an amount too, like "<b>"240 dinner"</b>"."</p> }.into_any();
                        };
                        let (date, paid) = spoken(&q, app);
                        let what = if q.note.is_empty() { "no note".to_string() } else { q.note.clone() };
                        if q.income {
                            return view! { <p><b>{amount.show()}</b>" came in for "<b>{what}</b>", "{date}"."</p> }.into_any();
                        }
                        view! {
                            <p>
                                <b>{amount.show()}</b>" for "<b>{what}</b>" in "
                                <select class="pick" aria-label="Category" prop:value=category on:change=move |ev| chosen.set(Some(event_target_value(&ev)))>
                                    <option value="" selected=move || category().is_empty()>"no category"</option>
                                    <For each=move || app.active() key=|c| (c.id.clone(), c.name.clone()) let:c>
                                        <option value=c.id.clone() selected=move || category() == c.id>{c.name.clone()}</option>
                                    </For>
                                </select>
                                ", "{date}", by "{paid}"."
                            </p>
                        }
                            .into_any()
                    }}
                </div>
            </Show>
        </div>
    }
}
