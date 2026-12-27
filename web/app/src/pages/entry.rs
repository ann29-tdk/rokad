use crate::net::{Body, new_key};
use crate::state::{Deed, Undo, expect_app};
use crate::ui::art::CAME;
use crate::ui::form::fresh_id;
use crate::ui::{Art, CategoryArt, Field, Pick, SheetFrame, Wrong};
use leptos::html::Input;
use leptos::prelude::*;
use rokad_core::api::{Entry, Kind, PaidBy};
use rokad_core::date::Date;
use rokad_core::money::Paise;
use serde_json::json;

#[component]
pub fn EntrySheet(kind: Kind, goal: Option<String>, #[prop(optional)] entry: Option<Entry>) -> impl IntoView {
    let app = expect_app();
    let old = entry.clone();
    let editing = old.is_some();
    let kind = RwSignal::new(kind);
    let amount = RwSignal::new(old.as_ref().map(|e| e.amount.field()).unwrap_or_default());
    let note = RwSignal::new(old.as_ref().map(|e| e.note.clone()).unwrap_or_default());
    let category = RwSignal::new(old.as_ref().and_then(|e| e.category_id.clone()));
    let picked = RwSignal::new(category.with_untracked(Option::is_some));
    let first_goal = move || app.goals.get(()).and_then(|g| g.goals.first().map(|g| g.id.clone()));
    let goal = RwSignal::new(goal.unwrap_or_default());
    let date = RwSignal::new(old.as_ref().map_or(app.today.get_untracked(), |e| e.date).to_string());
    let paid = RwSignal::new(old.as_ref().map_or(PaidBy::Upi, |e| e.paid_by));
    let deed = Deed::new();
    let removal = Deed::new();
    let key = StoredValue::new(new_key());
    let first = NodeRef::<Input>::new();
    Effect::new(move |_| {
        if let Some(i) = first.get() {
            let _ = i.focus();
        }
    });
    Effect::new(move |_| {
        if kind.get() == Kind::Spend
            && !picked.get()
            && let Some(id) = app.words.get(()).and_then(|w| w.guess(&note.get()))
        {
            category.set(Some(id));
        }
    });
    Effect::new(move |_| {
        if goal.with(String::is_empty)
            && let Some(id) = first_goal()
        {
            goal.set(id);
        }
    });
    let id = old.as_ref().map(|e| e.id.clone());
    let edit_id = id.clone();
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        removal.fault.set(None);
        let k = kind.get_untracked();
        let mut body = json!({
            "amount": Paise::parse(&amount.get_untracked()).unwrap_or_default(), "note": note.get_untracked(), "paid_by": paid.get_untracked(),
            "date": date.get_untracked().parse::<Date>().unwrap_or(app.today.get_untracked()),
        });
        if k == Kind::Spend {
            body["category_id"] = json!(category.get_untracked());
        }
        if matches!(k, Kind::Save | Kind::Withdraw) {
            body["goal_id"] = json!(goal.get_untracked());
        }
        let done = move |e: Entry| {
            app.sheet.set(None);
            app.changed();
            if editing {
                app.say("Saved.");
            } else {
                app.say_undo(format!("Added {}.", e.amount.show()), Undo::Remove(e.id));
            }
        };
        match edit_id.clone() {
            Some(id) => deed.run("PATCH", format!("/api/entries/{id}"), Body::Json(body), done),
            None => {
                body["kind"] = json!(k);
                deed.run_once("POST", "/api/entries".into(), Body::Json(body), Some(key.get_value()), done);
            }
        }
    };
    let remove = move |_| {
        let Some(id) = id.clone() else { return };
        deed.fault.set(None);
        removal.run("DELETE", format!("/api/entries/{id}"), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say_undo("Deleted.", Undo::Restore(id));
        });
    };
    let title = move || match (editing, kind.get()) {
        (true, _) => "Change this entry",
        (false, Kind::Income) => "Money came in",
        (false, Kind::Save) => "Add to savings",
        (false, Kind::Withdraw) => "Take from savings",
        (false, Kind::Spend) => "What did you spend?",
    };
    let big = fresh_id("amount");
    let wrong = move |name: &'static str| deed.fault.with(|f| f.as_ref().and_then(|f| f.field(name)));
    let goals = Signal::derive(move || {
        app.goals.get(()).map(|g| g.goals.iter().map(|g| (g.id.clone(), format!("{}, {}", g.name, g.balance.show()))).collect::<Vec<_>>()).unwrap_or_default()
    });
    let tab = move |k: Kind, name: &'static str| {
        view! { <button type="button" aria-pressed=move || (kind.get() == k).to_string() on:click=move |_| kind.set(k)>{name}</button> }
    };
    view! {
        <SheetFrame title=Signal::derive(move || title().to_string())>
            <form class="form" on:submit=save novalidate>
                {(!editing).then(|| view! { <div class="tabs" role="group" aria-label="Kind of entry">{tab(Kind::Spend, "Spent")}{tab(Kind::Income, "Came in")}{tab(Kind::Save, "Saved")}{tab(Kind::Withdraw, "Taken out")}</div> })}
                <div>
                    <label class="hush" for=big.clone()>"Amount in rupees"</label>
                    <div class="big" data-bad=move || wrong("amount").is_some().to_string()>
                        <span aria-hidden="true">"₹"</span>
                        <input id=big node_ref=first inputmode="decimal" autocomplete="off" enterkeyhint="next" placeholder="0" maxlength="14" bind:value=amount />
                    </div>
                    <p class="wrong" aria-live="polite">{move || wrong("amount")}</p>
                </div>
                <Field label="For" name="note" value=note fault=deed.fault placeholder="Dinner at the mess" most=120 />
                <Show when=move || kind.get() == Kind::Spend>
                    <fieldset>
                        <legend class="label">"Category"</legend>
                        <div class="choices" role="radiogroup" aria-label="Category">
                            <For each=move || app.active() key=|c| (c.id.clone(), c.name.clone()) let:c>
                                {
                                    let (mine, press) = (c.id.clone(), c.id.clone());
                                    let on = Memo::new(move |_| category.with(|k| k.as_ref() == Some(&mine)));
                                    view! {
                                        <button
                                            type="button"
                                            class="choice"
                                            role="radio"
                                            aria-checked=move || on.get().to_string()
                                            on:click=move |_| {
                                                let again = picked.get_untracked() && on.get_untracked();
                                                picked.set(true);
                                                category.set((!again).then(|| press.clone()));
                                            }
                                        >
                                            <CategoryArt hue=c.slot />
                                            {c.name.clone()}
                                        </button>
                                    }
                                }
                            </For>
                        </div>
                        <p class="wrong">{move || wrong("category_id")}</p>
                    </fieldset>
                </Show>
                <Show when=move || matches!(kind.get(), Kind::Save | Kind::Withdraw)>
                    <Show when=move || !goals.get().is_empty() fallback=|| view! { <p class="alert">"Add a savings goal first, on the Savings page."</p> }>
                        <Pick label="Goal" name="goal_id" value=goal options=goals fault=deed.fault />
                    </Show>
                </Show>
                <Show when=move || kind.get() == Kind::Income>
                    <div class="aside"><Art svg=CAME /><p class="minor">"Your salary is already counted. Use this for anything on top, like exam duty or a refund."</p></div>
                </Show>
                <Field label="Date" name="date" value=date fault=deed.fault kind="date" />
                <fieldset>
                    <legend class="label">"Paid by"</legend>
                    <div class="tabs" role="group">
                        {PaidBy::ALL.map(|p| view! { <button type="button" aria-pressed=move || (paid.get() == p).to_string() on:click=move |_| paid.set(p)>{p.label()}</button> })}
                    </div>
                </fieldset>
                <Wrong fault=deed.fault />
                <Wrong fault=removal.fault />
                <div class="foot">
                    <button class="btn" aria-busy=move || deed.busy.get().to_string()>{if editing { "Save changes" } else { "Add entry" }}</button>
                    {editing.then(|| view! { <button type="button" class="link risk" aria-busy=move || removal.busy.get().to_string() on:click=remove.clone()>"Delete"</button> })}
                </div>
            </form>
        </SheetFrame>
    }
}
