use super::shell::QuickAdd;
use super::{Trouble, shown, typed_or_bad};
use crate::net::Body;
use crate::state::{Deed, Sheet, expect_app, moving};
use crate::ui::art::{COIN, GULLAK};
use crate::ui::{Art, Field, Headline, MoneyField, Pick, SheetFrame, Wrong};
use leptos::prelude::*;
use rokad_core::api::{Goal, Goals, Kind};
use rokad_core::say::Bit;
use serde_json::json;
use std::sync::Arc;
use std::sync::atomic::{AtomicU32, Ordering};
use std::time::Duration;

static POTS: AtomicU32 = AtomicU32::new(1);

#[component]
pub fn Gullak(#[prop(into)] fill: Signal<f64>) -> impl IntoView {
    let drawn = GULLAK.replace("gk-", &format!("gk{}-", POTS.fetch_add(1, Ordering::Relaxed)));
    let drop = RwSignal::new(false);
    Effect::new(move |old: Option<f64>| {
        let now = fill.get();
        if old.is_some_and(|o| now > o) && moving() {
            drop.set(true);
            set_timeout(
                move || {
                    let _ = drop.try_set(false);
                },
                Duration::from_millis(900),
            );
        }
        now
    });
    view! {
        <div class="gullak" class:drop=move || drop.get() style=("--y", move || format!("{:.1}px", 115.0 - 90.0 * fill.get().clamp(0.0, 1.0))) aria-hidden="true">
            <span class="coin"><Art svg=COIN /></span>
            <span class="art" inner_html=drawn></span>
        </div>
    }
}

#[component]
pub fn Savings() -> impl IntoView {
    let app = expect_app();
    let all = Memo::new(move |old: Option<&Option<Arc<Goals>>>| app.goals.get(()).or_else(|| old.cloned().flatten()));
    let ready = Memo::new(move |_| all.with(Option::is_some));
    let bits = Signal::derive(move || match all.get() {
        Some(g) if g.goals.is_empty() => vec![Bit::Text("Pick something to save for.".into())],
        Some(g) if g.put_away.is_zero() => vec![Bit::Text("The pot is empty, for now.".into())],
        Some(g) => vec![Bit::Money(g.put_away), Bit::Text(" put away.".into())],
        None => vec![],
    });
    let detail = move || {
        all.get().map(|g| {
            let pf = &g.pf;
            match pf.since {
                Some(since) if pf.monthly.0 > 0 => {
                    format!("On top of this, your provident fund grows by {} a month. That is {} since {}.", pf.monthly.show(), pf.total.show(), since.title())
                }
                _ => "Money you set aside here leaves the month’s notes and moves into a pot.".into(),
            }
        })
    };
    let goals = move || all.get().map(|g| g.goals.clone()).unwrap_or_default();
    view! {
        <div class="top"><span class="when">"Savings"</span><QuickAdd /></div>
        {move || {
            if !ready.get() {
                return match app.goals.fault(&()) {
                    Some(f) => view! { <Trouble message=f.message /> }.into_any(),
                    None => view! { <div class="waiting" aria-busy="true"></div> }.into_any(),
                };
            }
            view! {
                <Headline bits=bits small=true />
                <p class="sub gap">{detail}</p>
                <Show when=move || goals().is_empty()>
                    <div class="first-pot"><Gullak fill=Signal::derive(|| 0.16) /></div>
                </Show>
                <ul class="pots">
                    <For each=goals key=|g| g.id.clone() let:goal>
                        <Pot first=goal all=all />
                    </For>
                </ul>
                <button type="button" class="btn line" on:click=move |_| app.sheet.set(Some(Sheet::EditGoal(None)))>"Add a goal"</button>
            }
                .into_any()
        }}
    }
}

#[component]
fn Pot(first: Goal, all: Memo<Option<Arc<Goals>>>) -> impl IntoView {
    let app = expect_app();
    let id = first.id.clone();
    let goal = Memo::new(move |old: Option<&Goal>| {
        all.with(|g| g.as_ref().and_then(|g| g.goals.iter().find(|g| g.id == id).cloned())).or_else(|| old.cloned()).unwrap_or_else(|| first.clone())
    });
    let fill = Signal::derive(move || goal.with(|g| g.balance.share(g.target)));
    let story = move || {
        goal.with(|g| {
            if g.reached {
                return "You are there.".to_string();
            }
            let mut out = match (g.pace.0 > 0, g.eta) {
                (true, Some(eta)) => format!("At {} a month you get there in {}.", g.pace.whole(), eta.title()),
                _ => "Nothing going in yet.".to_string(),
            };
            if let Some(by) = g.by {
                let late = g.eta.is_none_or(|e| e > by);
                if late {
                    out += &format!(" To make {}, it needs {} a month.", by.title(), g.needed.whole());
                } else {
                    out += &format!(" That is in time for {}.", by.title());
                }
            }
            out
        })
    };
    let move_money = move |kind: Kind| app.sheet.set(Some(Sheet::NewEntry { kind, goal: Some(goal.with_untracked(|g| g.id.clone())) }));
    view! {
        <li class="pot">
            <Gullak fill=fill />
            <div>
                <h2>{move || goal.with(|g| g.name.clone())}</h2>
                <p class="held"><b>{move || goal.with(|g| g.balance.show())}</b>" of "{move || goal.with(|g| g.target.show())}</p>
                <p class="minor">{story}</p>
                <div class="acts">
                    <button type="button" class="link" on:click=move |_| move_money(Kind::Save)>"Add money"</button>
                    <Show when=move || goal.with(|g| g.balance.0 > 0)>
                        <button type="button" class="link" on:click=move |_| move_money(Kind::Withdraw)>"Take out"</button>
                    </Show>
                    <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::EditGoal(Some(goal.get_untracked()))))>"Change"</button>
                </div>
            </div>
        </li>
    }
}

#[component]
pub fn GoalForm(goal: Option<Goal>) -> impl IntoView {
    let app = expect_app();
    let old = goal.clone();
    let name = RwSignal::new(old.as_ref().map(|g| g.name.clone()).unwrap_or_default());
    let target = RwSignal::new(old.as_ref().map(|g| shown(g.target)).unwrap_or_default());
    let opening = RwSignal::new(old.as_ref().map(|g| shown(g.opening)).unwrap_or_default());
    let by = RwSignal::new(old.as_ref().and_then(|g| g.by).map(|m| m.to_string()).unwrap_or_default());
    let deed = Deed::new();
    let id = old.as_ref().map(|g| g.id.clone());
    let edit = id.clone();
    let now = untrack(|| app.this_month());
    let mut options = vec![(String::new(), "Whenever".to_string())];
    options.extend(super::bills::months_near(now, 0, 72));
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let body = json!({"name": name.get_untracked(), "target": typed_or_bad(target), "opening": typed_or_bad(opening), "by": Some(by.get_untracked()).filter(|b| !b.is_empty())});
        let (method, path) = match &edit {
            Some(id) => ("PATCH", format!("/api/goals/{id}")),
            None => ("POST", "/api/goals".to_string()),
        };
        deed.run(method, path, Body::Json(body), move |_: Goal| {
            app.sheet.set(None);
            app.changed();
            app.say("Saved.");
        });
    };
    let remove = move |_| {
        let Some(id) = id.clone() else { return };
        deed.run("DELETE", format!("/api/goals/{id}"), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("Goal removed.");
        });
    };
    let editing = old.is_some();
    view! {
        <SheetFrame title=if editing { "Change this goal" } else { "Something to save for" }>
            <form class="form" on:submit=save novalidate>
                <Field label="Name" name="name" value=name fault=deed.fault placeholder="Emergency fund" most=60 />
                <MoneyField label="How much you need" name="target" value=target fault=deed.fault placeholder="1,00,000" />
                <MoneyField label="Already saved for this" name="opening" value=opening fault=deed.fault />
                <Pick label="By when" name="by" value=by options=options fault=deed.fault />
                <Wrong fault=deed.fault />
                <div class="foot">
                    <button class="btn" aria-busy=move || deed.busy.get().to_string()>{if editing { "Save changes" } else { "Add goal" }}</button>
                    {editing.then(|| view! { <button type="button" class="link risk" on:click=remove.clone()>"Remove"</button> })}
                </div>
            </form>
        </SheetFrame>
    }
}
