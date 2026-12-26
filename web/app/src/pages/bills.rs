use super::{shown, typed_or_bad};
use crate::net::Body;
use crate::state::{Deed, Sheet, Undo, expect_app};
use crate::ui::{Field, MoneyField, Pick, SheetFrame, Wrong};
use leptos::prelude::*;
use rokad_core::api::*;
use rokad_core::date::{Date, Month};
use serde_json::json;

#[component]
pub fn BillSheet(line: BillLine, month: Month) -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let amount = RwSignal::new(line.amount.field());
    let date = RwSignal::new(app.today.get_untracked().to_string());
    let (id, name) = (StoredValue::new(line.id.clone()), line.name.clone());
    let settled = matches!(line.state, BillState::Paid | BillState::Skipped);
    let here = month == untrack(|| app.this_month());
    let paid_name = name.clone();
    let pay = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let mut body = json!({"month": month, "amount": typed_or_bad(amount)});
        if here && let Ok(d) = date.get_untracked().parse::<Date>() {
            body["date"] = json!(d);
        }
        let name = paid_name.clone();
        deed.run("POST", format!("/api/bills/{}/pay", id.get_value()), Body::Json(body), move |e: Entry| {
            app.sheet.set(None);
            app.changed();
            app.say_undo(format!("{name} paid, {}.", e.amount.show()), Undo::Remove(e.id));
        });
    };
    let skip = move |_| {
        deed.run("POST", format!("/api/bills/{}/skip", id.get_value()), Body::Json(json!({"month": month})), move |()| {
            app.sheet.set(None);
            app.changed();
            app.say(format!("Skipped for {}.", month.name()));
        });
    };
    let undo = move |_| {
        deed.run("DELETE", format!("/api/bills/{}/marks/{month}", id.get_value()), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("It is waiting to be paid again.");
        });
    };
    let bill = move || app.bills.get(()).and_then(|b| b.bills.iter().find(|b| b.id == id.get_value()).cloned());
    let told = match line.state {
        BillState::Paid => format!("{} paid for {}.", line.amount.show(), month.title()),
        BillState::Skipped => format!("Skipped for {}.", month.title()),
        BillState::Late => format!("Was due on {}.", line.date.long()),
        BillState::Due if line.auto => format!("Goes by itself on {}.", line.date.long()),
        BillState::Due => format!("Due on {}.", line.date.long()),
    };
    view! {
        <SheetFrame title=name>
            <form class="form" on:submit=pay novalidate>
                <p class="sub">{told}</p>
                {(!settled)
                    .then(|| {
                        view! {
                            <MoneyField label="Amount" name="amount" value=amount fault=deed.fault />
                            {here.then(|| view! { <Field label="Paid on" name="date" value=date fault=deed.fault kind="date" /> })}
                        }
                    })}
                <Wrong fault=deed.fault />
                <div class="acts">
                    {if settled {
                        view! { <button type="button" class="btn" on:click=undo>"Undo"</button> }.into_any()
                    } else {
                        view! {
                            <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Mark as paid"</button>
                            <button type="button" class="link" on:click=skip>"Skip this month"</button>
                        }
                            .into_any()
                    }}
                    <Show when=move || bill().is_some()>
                        <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::EditBill(bill())))>"Change this bill"</button>
                    </Show>
                </div>
            </form>
        </SheetFrame>
    }
}

pub fn days() -> Vec<(String, String)> {
    (1..=31).map(|d: u8| (d.to_string(), ordinal(d))).collect()
}

pub fn ordinal(d: u8) -> String {
    let end = match (d % 10, d % 100) {
        (_, 11..=13) => "th",
        (1, _) => "st",
        (2, _) => "nd",
        (3, _) => "rd",
        _ => "th",
    };
    format!("{d}{end}")
}

pub fn months_near(from: Month, back: i32, ahead: i32) -> Vec<(String, String)> {
    (-back..=ahead).map(|n| from.plus(n)).map(|m| (m.to_string(), m.title())).collect()
}

#[component]
pub fn BillForm(bill: Option<Bill>) -> impl IntoView {
    let app = expect_app();
    let old = bill.clone();
    let name = RwSignal::new(old.as_ref().map(|b| b.name.clone()).unwrap_or_default());
    let amount = RwSignal::new(old.as_ref().map(|b| shown(b.amount)).unwrap_or_default());
    let day = RwSignal::new(old.as_ref().map_or(1, |b| b.day).to_string());
    let goes = RwSignal::new(match &old {
        Some(Bill { goal_id: Some(g), .. }) => format!("goal:{g}"),
        Some(Bill { category_id: Some(c), .. }) => format!("category:{c}"),
        _ => String::new(),
    });
    let paid = RwSignal::new(old.as_ref().map_or("upi", |b| b.paid_by.code()).to_string());
    let auto = RwSignal::new(old.as_ref().is_some_and(|b| b.auto));
    let now = untrack(|| app.this_month());
    let from = RwSignal::new(old.as_ref().map_or(now, |b| b.from).to_string());
    let until = RwSignal::new(old.as_ref().and_then(|b| b.until).map(|m| m.to_string()).unwrap_or_default());
    let deed = Deed::new();
    let id = old.as_ref().map(|b| b.id.clone());
    let edit = id.clone();
    let places = Signal::derive(move || {
        let mut all = vec![(String::new(), "Unsorted".to_string())];
        all.extend(app.active().into_iter().map(|c| (format!("category:{}", c.id), c.name)));
        if let Some(g) = app.goals.get(()) {
            all.extend(g.goals.iter().map(|g| (format!("goal:{}", g.id), format!("Savings, {}", g.name))));
        }
        all
    });
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let goes = goes.get_untracked();
        let body = json!({
            "name": name.get_untracked(), "amount": typed_or_bad(amount), "day": day.get_untracked().parse::<u8>().unwrap_or(1), "paid_by": paid.get_untracked(), "auto": auto.get_untracked(),
            "category_id": goes.strip_prefix("category:"), "goal_id": goes.strip_prefix("goal:"), "from": from.get_untracked(), "until": Some(until.get_untracked()).filter(|u| !u.is_empty()),
        });
        let (method, path) = match &edit {
            Some(id) => ("PATCH", format!("/api/bills/{id}")),
            None => ("POST", "/api/bills".to_string()),
        };
        let fresh = edit.is_none();
        deed.run(method, path, Body::Json(body), move |b: Bill| {
            app.sheet.set(None);
            app.changed();
            app.say(if fresh { format!("{} added.", b.name) } else { "Saved.".into() });
        });
    };
    let remove = move |_| {
        let Some(id) = id.clone() else { return };
        deed.run("DELETE", format!("/api/bills/{id}"), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("Bill stopped. Past entries stay in the passbook.");
        });
    };
    let editing = old.is_some();
    let start = old.as_ref().map_or(now, |b| b.from.min(now));
    let from_options = months_near(start, 0, now.since(start) + 12);
    let mut until_options = vec![(String::new(), "No end".to_string())];
    until_options.extend(months_near(start, 0, now.since(start) + 48));
    view! {
        <SheetFrame title=if editing { "Change this bill" } else { "A bill that repeats" }>
            <form class="form" on:submit=save novalidate>
                <Field label="Name" name="name" value=name fault=deed.fault placeholder="Room rent" most=60 />
                <div class="pair">
                    <MoneyField label="Amount" name="amount" value=amount fault=deed.fault />
                    <Pick label="Due every month on the" name="day" value=day options=days() fault=deed.fault />
                </div>
                <div class="pair">
                    <Pick label="Goes to" name="category_id" value=goes options=places fault=deed.fault />
                    <Pick label="Paid by" name="paid_by" value=paid options=PaidBy::ALL.map(|p| (p.code().to_string(), p.label().to_string())).to_vec() fault=deed.fault />
                </div>
                <div class="pair">
                    <Pick label="From" name="from" value=from options=from_options fault=deed.fault />
                    <Pick label="Until" name="until" value=until options=until_options fault=deed.fault />
                </div>
                <label class="check">
                    <input type="checkbox" prop:checked=move || auto.get() on:change=move |ev| auto.set(event_target_checked(&ev)) />
                    <span>"It goes by itself, like an auto-debit"</span>
                </label>
                <Wrong fault=deed.fault />
                <div class="foot">
                    <button class="btn" aria-busy=move || deed.busy.get().to_string()>{if editing { "Save changes" } else { "Add bill" }}</button>
                    {editing.then(|| view! { <button type="button" class="link risk" on:click=remove.clone()>"Stop this bill"</button> })}
                </div>
            </form>
        </SheetFrame>
    }
}
