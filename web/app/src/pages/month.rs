use super::Trouble;
use super::shell::{MonthSteps, QuickAdd};
use crate::net::Body;
use crate::route::{Place, Route};
use crate::state::{App, Deed, Filter, Sheet, Undo, expect_app};
use crate::ui::art::SLIP;
use crate::ui::{Art, CategoryArt, Headline, Road, TrayView};
use leptos::prelude::*;
use rokad_core::api::*;
use rokad_core::money::Paise;
use rokad_core::say;
use rokad_core::tray::Pile;
use serde_json::json;
use std::sync::Arc;

#[component]
pub fn MonthPage() -> impl IntoView {
    let app = expect_app();
    let month = Memo::new(move |old: Option<&Option<Arc<MonthSummary>>>| app.months.get(app.viewing()).or_else(|| old.cloned().flatten()));
    let hot = RwSignal::new(None::<Pile>);
    let ready = Memo::new(move |_| month.with(Option::is_some));
    let blank = Memo::new(move |_| month.get().is_some_and(|m| say::is_blank(&m)));
    let bits = Signal::derive(move || month.get().map(|m| say::month_headline(&m)).unwrap_or_default());
    let detail = move || month.get().map(|m| say::month_detail(&m)).unwrap_or_default();
    view! {
        <div class="top"><MonthSteps place=Place::Month /><QuickAdd /></div>
        {move || {
            if !ready.get() {
                return match app.months.fault(&app.viewing()) {
                    Some(f) => view! { <Trouble message=f.message /> }.into_any(),
                    None => view! { <div class="waiting" aria-busy="true"></div> }.into_any(),
                };
            }
            view! {
                <Headline bits=bits />
                <p class="sub gap">{detail}</p>
                <Show when=move || !blank.get() fallback=move || view! { <NoSalary month=month /> }>
                    <Road month=month />
                    <div class="count">
                        <div class="col">
                            <TrayView month=month hot=hot />
                            <Recent month=month />
                        </div>
                        <div class="col">
                            <Key month=month hot=hot />
                            <MonthBills month=month />
                        </div>
                    </div>
                </Show>
            }
                .into_any()
        }}
    }
}

#[component]
fn NoSalary(month: Memo<Option<Arc<MonthSummary>>>) -> impl IntoView {
    let app = expect_app();
    view! {
        <Road month=month />
        <div class="count start-here">
            <div class="ghost" aria-hidden="true">{(0..50).map(|_| view! { <i class="note due"></i> }).collect_view()}</div>
            <div class="empty">
            <Art svg=SLIP />
            <p>"Every ₹500 of it becomes one of these notes. They change colour as you spend, so you always see what is still yours."</p>
            <div class="acts">
                <button type="button" class="btn" on:click=move |_| app.sheet.set(Some(Sheet::Slip { month: app.viewing(), once: false }))>"Add my salary"</button>
                <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::NewEntry { kind: Kind::Spend, goal: None }))>"Just write down an expense"</button>
            </div>
            </div>
        </div>
    }
}

fn open_category(app: App, id: Option<String>) {
    app.filter.set(Filter { category: Some(id.unwrap_or_else(|| "none".into())), ..Filter::default() });
}

#[component]
fn Key(month: Memo<Option<Arc<MonthSummary>>>, hot: RwSignal<Option<Pile>>) -> impl IntoView {
    let app = expect_app();
    let lines = move || month.get().map(|m| m.categories.clone()).unwrap_or_default();
    let rest = Memo::new(move |_| month.get().map_or([Paise(0); 3], |m| [m.saved, m.due, m.left]));
    let to = move || app.at(Place::Passbook, app.viewing()).to_string();
    view! {
        <section class="key-box">
            <div class="head"><h2>"Where it went"</h2></div>
            <ul class="key">
                <For each=lines key=|c| (c.id.clone(), c.name.clone(), c.slot) let:line>
                    {
                        let id = line.id.clone();
                        let find = id.clone();
                        let live = Memo::new(move |old: Option<&CategoryLine>| month.with(|m| m.as_ref().and_then(|m| m.categories.iter().find(|c| c.id == find).cloned())).or_else(|| old.cloned()).unwrap_or_else(|| line.clone()));
                        let slot = line_slot(live);
                        let over = move || live.with(|c| c.limit.0 > 0 && c.spent > c.limit);
                        view! {
                            <li data-slot=move || slot.get().to_string()>
                                <a
                                    class="row"
                                    href=to
                                    on:click=move |_| open_category(app, id.clone())
                                    on:pointerenter=move |_| hot.set(live.with(|c| (c.spent.0 > 0).then_some(Pile::Spent(c.slot))))
                                    on:pointerleave=move |_| hot.set(None)
                                    on:focus=move |_| hot.set(live.with(|c| (c.spent.0 > 0).then_some(Pile::Spent(c.slot))))
                                    on:blur=move |_| hot.set(None)
                                >
                                    <CategoryArt hue=slot />
                                    <span class="name">{move || live.with(|c| c.name.clone())}</span>
                                    <span class="num" class:over=over>
                                        {move || live.with(|c| c.spent.show())}
                                        {move || live.with(|c| (c.limit.0 > 0).then(|| view! { <small>{format!(" of {}", c.limit.bare())}</small> }))}
                                    </span>
                                    <i style=("--p", move || format!("{:.4}", live.with(|c| if c.limit.0 > 0 { c.spent.share(c.limit).min(1.0) } else { 0.0 })))></i>
                                </a>
                            </li>
                        }
                    }
                </For>
                {[("Saved", "note kept", Pile::Saved, 0), ("Set aside for bills", "note due", Pile::Due, 1), ("Still yours", "note", Pile::Left, 2)]
                    .map(|(name, class, pile, i)| {
                        view! {
                            <Show when=move || rest.get()[i].0 != 0>
                                <li class:first=i == 0>
                                    <div class="row" on:pointerenter=move |_| hot.set(Some(pile)) on:pointerleave=move |_| hot.set(None)>
                                        <span class=class></span>
                                        <span class="name">{name}</span>
                                        <span class="num" class:over=move || rest.get()[i].0 < 0>{move || rest.get()[i].show()}</span>
                                    </div>
                                </li>
                            </Show>
                        }
                    })}
            </ul>
        </section>
    }
}

fn line_slot(live: Memo<CategoryLine>) -> Signal<u8> {
    Signal::derive(move || live.with(|c| c.slot))
}

pub fn entry_line(app: App, e: &Entry) -> String {
    let what = match e.kind {
        Kind::Spend => app.category(e.category_id.as_deref()).map_or("Unsorted".to_string(), |c| c.name),
        Kind::Income => "Came in".into(),
        Kind::Save => "Saved".into(),
        Kind::Withdraw => "Taken from savings".into(),
    };
    format!("{what}, {}, {}", e.paid_by.label(), e.date.near(app.today.get()))
}

pub fn entry_name(e: &Entry) -> String {
    if !e.note.is_empty() {
        return e.note.clone();
    }
    match e.kind {
        Kind::Spend => "No note".into(),
        Kind::Income => "Money in".into(),
        Kind::Save => "To savings".into(),
        Kind::Withdraw => "From savings".into(),
    }
}

#[component]
fn Recent(month: Memo<Option<Arc<MonthSummary>>>) -> impl IntoView {
    let app = expect_app();
    let entries = Memo::new(move |old: Option<&Vec<Entry>>| {
        app.entries.get(app.viewing()).map(|p| p.entries.iter().take(5).cloned().collect()).or_else(|| old.cloned()).unwrap_or_default()
    });
    let count = move || month.get().map_or(0, |m| m.count);
    view! {
        <section>
            <div class="head">
                <h2>"Last few entries"</h2>
                <Show when=move || { count() > 5 }><a class="link" href=move || app.at(Place::Passbook, app.viewing()).to_string()>{move || format!("All {}", count())}</a></Show>
            </div>
            <Show when=move || entries.with(|e| !e.is_empty()) fallback=|| view! { <p class="minor">"Nothing written down yet. Try the line at the top, or press the add button."</p> }>
                <ul class="rows">
                    <For each=move || entries.get() key=|e| (e.id.clone(), e.amount.0, e.note.clone(), e.category_id.clone(), e.date, e.paid_by.code()) let:e>
                        {
                            let edit = e.clone();
                            let line = e.clone();
                            let adds = e.kind.adds();
                            view! {
                                <li>
                                    <button type="button" class="row" on:click=move |_| app.sheet.set(Some(Sheet::EditEntry(edit.clone())))>
                                        <span class="cell"><span class="name">{entry_name(&e)}</span><small>{move || entry_line(app, &line)}</small></span>
                                        <span class="num" class:in=adds>{if adds { "+" } else { "" }}{e.amount.show()}</span>
                                    </button>
                                </li>
                            }
                        }
                    </For>
                </ul>
            </Show>
        </section>
    }
}

#[component]
fn MonthBills(month: Memo<Option<Arc<MonthSummary>>>) -> impl IntoView {
    let app = expect_app();
    let bills = move || {
        month.get().map_or(vec![], |m| {
            let mut all: Vec<(BillLine, rokad_core::date::Month)> = m.bills.iter().cloned().map(|b| (b, m.month)).collect();
            all.sort_by_key(|(b, _)| (matches!(b.state, BillState::Paid | BillState::Skipped), b.date));
            all
        })
    };
    let fresh = RwSignal::new(None::<String>);
    view! {
        <section>
            <div class="head">
                <h2>"Bills this month"</h2>
                <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::EditBill(None)))>"Add a bill"</button>
            </div>
            <Show when=move || !bills().is_empty() fallback=|| view! { <p class="minor">"Rent, recharge, a monthly fund. Add them once and they line up along the road above."</p> }>
                <ul class="rows">
                    <For each=bills key=|(b, m)| (b.id.clone(), b.state as u8, b.amount.0, b.date, *m) let:item>
                        <BillRow line=item.0 month=item.1 fresh=fresh />
                    </For>
                </ul>
            </Show>
        </section>
    }
}

#[component]
fn BillRow(line: BillLine, month: rokad_core::date::Month, fresh: RwSignal<Option<String>>) -> impl IntoView {
    let app = expect_app();
    let deed = Deed::aloud();
    let sheet = line.clone();
    let (id, name, amount) = (line.id.clone(), line.name.clone(), line.amount);
    let just = fresh.get_untracked().as_ref() == Some(&line.id);
    let pay = move |_| {
        let (id, name) = (id.clone(), name.clone());
        deed.run("POST", format!("/api/bills/{id}/pay"), Body::Json(json!({"month": month})), move |e: Entry| {
            fresh.set(Some(id));
            app.changed();
            app.say_undo(format!("{name} paid, {}.", amount.show()), Undo::Remove(e.id));
        });
    };
    let when = move |date: rokad_core::date::Date| date.near(app.today.get());
    let (state, date, auto) = (line.state, line.date, line.auto);
    view! {
        <li>
            <div class="row">
                <button type="button" class="cell plainly" on:click=move |_| app.sheet.set(Some(Sheet::Bill(sheet.clone(), month)))>
                    <span class="name">{line.name.clone()}</span>
                    <small class:over=state == BillState::Late>
                        {move || match state {
                            BillState::Late => format!("{}, was due {}", amount.show(), when(date)),
                            BillState::Due if auto => format!("{}, goes by itself {}", amount.show(), when(date)),
                            BillState::Due => format!("{}, due {}", amount.show(), when(date)),
                            BillState::Paid => format!("{}, {}", amount.show(), when(date)),
                            BillState::Skipped => "Skipped this month".to_string(),
                        }}
                    </small>
                </button>
                <span class="side">
                    {match state {
                        BillState::Paid => view! { <span class="stamp" class:fresh=just>"Paid"</span> }.into_any(),
                        BillState::Skipped => ().into_any(),
                        _ => view! { <button type="button" class="btn line" aria-busy=move || deed.busy.get().to_string() on:click=pay>"Mark paid"</button> }.into_any(),
                    }}
                </span>
            </div>
        </li>
    }
}

pub fn month_link(app: App, month: rokad_core::date::Month) -> String {
    let route: Route = app.at(Place::Month, month);
    route.to_string()
}
