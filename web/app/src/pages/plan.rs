use super::bills::{months_near, ordinal};
use super::shell::QuickAdd;
use super::{Trouble, shown, typed, typed_or_bad};
use crate::net::Body;
use crate::state::{Deed, Sheet, expect_app};
use crate::ui::art::SLIP;
use crate::ui::{Art, CategoryArt, Field, Headline, MoneyField, Pick, SheetFrame, Wrong};
use leptos::prelude::*;
use rokad_core::api::*;
use rokad_core::date::Month;
use rokad_core::money::Paise;
use rokad_core::say::Bit;
use serde_json::json;

fn latest(slips: &[Slip], month: Month) -> Option<Slip> {
    slips.iter().filter(|s| !s.once && s.month <= month).max_by_key(|s| s.month).cloned()
}

#[component]
pub fn Plan() -> impl IntoView {
    let app = expect_app();
    let slips = Memo::new(move |_| app.slips.get(()));
    let now = Memo::new(move |_| slips.get().and_then(|s| latest(&s.slips, app.this_month())));
    let ready = Memo::new(move |_| slips.with(Option::is_some));
    let bits = Signal::derive(move || match now.get() {
        Some(s) => vec![Bit::Money(s.in_hand()), Bit::Text(" reaches you each month.".into())],
        None => vec![Bit::Text("Start with your salary.".into())],
    });
    view! {
        <div class="top"><span class="when">"Plan"</span><QuickAdd /></div>
        {move || {
            if !ready.get() {
                return match app.slips.fault(&()) {
                    Some(f) => view! { <Trouble message=f.message /> }.into_any(),
                    None => view! { <div class="waiting" aria-busy="true"></div> }.into_any(),
                };
            }
            view! {
                <Headline bits=bits small=true />
                <p class="sub gap">"Your slip, your limits and the bills that repeat. Everything on the month page follows from here."</p>
                <div class="plan">
                    <div class="col">
                        <SlipCard now=now />
                        <BillList />
                    </div>
                    <Limits now=now />
                </div>
            }
                .into_any()
        }}
    }
}

#[component]
fn SlipCard(now: Memo<Option<Slip>>) -> impl IntoView {
    let app = expect_app();
    let change = move |once: bool| {
        let month = app.this_month();
        app.sheet.set(Some(Sheet::Slip { month, once }));
    };
    let others = move || {
        let current = now.get().map(|s| (s.month, s.once));
        app.slips.get(()).map(|s| s.slips.iter().filter(|s| Some((s.month, s.once)) != current).cloned().collect::<Vec<_>>()).unwrap_or_default()
    };
    view! {
        <section class="slip-box">
            <div class="head"><h2>"Salary slip"</h2></div>
            {move || match now.get() {
                None => view! {
                    <div class="empty">
                        <Art svg=SLIP />
                        <p>"Copy the numbers from your offer letter. Provident fund and professional tax are taken off for you."</p>
                        <button type="button" class="btn" on:click=move |_| change(false)>"Add my salary"</button>
                    </div>
                }
                    .into_any(),
                Some(s) => {
                    let mut lines = vec![("Monthly salary".to_string(), s.gross, false)];
                    for (name, amount) in [("Provident fund, your share", s.pf), ("Professional tax", s.tax), ("Other cuts", s.other)] {
                        if amount.0 > 0 {
                            lines.push((name.to_string(), amount, true));
                        }
                    }
                    let feb = (s.tax_feb != s.tax).then(|| format!("Professional tax is {} in February.", s.tax_feb.show()));
                    let employer = (s.employer_pf.0 > 0).then(|| format!("Your employer also puts {} in your provident fund.", s.employer_pf.show()));
                    view! {
                        <div class="payslip">
                            <dl>
                                {lines
                                    .into_iter()
                                    .map(|(name, amount, cut)| view! { <div><dt>{name}</dt><dd class="num">{if cut { (-amount).bare() } else { amount.bare() }}</dd></div> })
                                    .collect_view()}
                                <div class="total"><dt>"In hand"</dt><dd class="num">{s.in_hand().show()}</dd></div>
                            </dl>
                            <p class="minor">{[Some(format!("Since {}.", s.month.title())), employer, feb].into_iter().flatten().collect::<Vec<_>>().join(" ")}</p>
                        </div>
                        <div class="acts">
                            <button type="button" class="link" on:click=move |_| change(false)>"Change the slip"</button>
                            <button type="button" class="link" on:click=move |_| change(true)>"Change one month only"</button>
                        </div>
                    }
                        .into_any()
                }
            }}
            <Show when=move || !others().is_empty()>
                <ul class="rows">
                    <For each=others key=|s| (s.month, s.once, s.gross.0, s.pf.0, s.tax.0, s.other.0) let:s>
                        {
                            let (month, once) = (s.month, s.once);
                            let title = if once { format!("Only {}", month.title()) } else if month > app.this_month() { format!("From {}", month.title()) } else { format!("Earlier, from {}", month.title()) };
                            view! {
                                <li>
                                    <button type="button" class="row" on:click=move |_| app.sheet.set(Some(Sheet::Slip { month, once }))>
                                        <span class="name">{title}</span>
                                        <span class="num">{s.in_hand().show()}</span>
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
pub fn SlipSheet(month: Month, once: bool) -> impl IntoView {
    let app = expect_app();
    let known = untrack(|| app.slips.get(())).map(|s| s.slips.clone()).unwrap_or_default();
    let exact = known.iter().find(|s| s.month == month && s.once == once).cloned();
    let base = exact.clone().or_else(|| latest(&known, month));
    let field = |read: fn(&Slip) -> Paise| RwSignal::new(base.as_ref().map(|s| shown(read(s))).unwrap_or_default());
    let gross = field(|s| s.gross);
    let pf = field(|s| s.pf);
    let tax = field(|s| s.tax);
    let tax_feb = field(|s| s.tax_feb);
    let other = field(|s| s.other);
    let employer = field(|s| s.employer_pf);
    let from = RwSignal::new(month.to_string());
    let deed = Deed::new();
    let first = base.is_none();
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let flat = tax_feb.with_untracked(|t| t.trim().is_empty());
        let body = json!({
            "once": once, "gross": typed_or_bad(gross), "pf": typed_or_bad(pf), "tax": typed_or_bad(tax), "tax_feb": typed_or_bad(if flat { tax } else { tax_feb }),
            "other": typed_or_bad(other), "employer_pf": typed_or_bad(employer),
        });
        deed.run("PUT", format!("/api/slips/{}", from.get_untracked()), Body::Json(body), move |_: Slip| {
            app.sheet.set(None);
            if first {
                app.deal.set(true);
            }
            app.changed();
            app.say(if first { "Salary added. Here are your notes." } else { "Saved." });
        });
    };
    let removable = exact.is_some() && (once || known.iter().filter(|s| !s.once).count() > 1);
    let remove = move |_| {
        deed.run("DELETE", format!("/api/slips/{month}?once={once}"), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("Removed.");
        });
    };
    let in_hand = move || typed(gross) - typed(pf) - typed(tax) - typed(other);
    let options = months_near(month.min(untrack(|| app.this_month())), if first { 12 } else { 6 }, 18);
    let title = if once {
        format!("Only {}", month.title())
    } else if first {
        "Your salary slip".into()
    } else {
        "Change the slip".to_string()
    };
    view! {
        <SheetFrame title=title>
            <form class="form" on:submit=save novalidate>
                {(!once).then(|| view! { <Pick label="From" name="month" value=from options=options.clone() fault=deed.fault /> })}
                <MoneyField label="Monthly salary, before cuts" name="gross" value=gross fault=deed.fault placeholder="40,000" />
                <div class="pair">
                    <MoneyField label="Provident fund" name="pf" value=pf fault=deed.fault hint="Your share" />
                    <MoneyField label="Employer’s PF" name="employer_pf" value=employer fault=deed.fault hint="Not cut from salary" />
                    <MoneyField label="Professional tax" name="tax" value=tax fault=deed.fault />
                    <MoneyField label="In February" name="tax_feb" value=tax_feb fault=deed.fault hint="₹300 in Maharashtra" />
                </div>
                <MoneyField label="Any other cut" name="other" value=other fault=deed.fault hint="Income tax, hostel, insurance" />
                <div class="result"><span>"In hand each month"</span><b class:over=move || in_hand().0 < 0>{move || in_hand().show()}</b></div>
                <Wrong fault=deed.fault />
                <div class="foot">
                    <button class="btn" aria-busy=move || deed.busy.get().to_string()>"Save the slip"</button>
                    {removable.then(|| view! { <button type="button" class="link risk" on:click=remove>"Remove"</button> })}
                </div>
            </form>
        </SheetFrame>
    }
}

#[component]
fn Limits(now: Memo<Option<Slip>>) -> impl IntoView {
    let app = expect_app();
    let total = move || app.active().iter().map(|c| c.limit).sum::<Paise>();
    let told = move || match (now.get(), total()) {
        (_, t) if t.is_zero() => "Set a limit and the line under each category fills up as you spend.".to_string(),
        (Some(s), t) if t > s.in_hand() => format!("Limits add up to {}, which is {} more than you get in hand.", t.show(), (t - s.in_hand()).show()),
        (Some(s), t) => format!("Limits add up to {} of the {} you get in hand.", t.show(), s.in_hand().show()),
        (None, t) => format!("Limits add up to {}.", t.show()),
    };
    view! {
        <section class="limit-box">
            <div class="head">
                <h2>"Monthly limits"</h2>
                <Show when=move || { app.active().len() < 8 }><button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::Category(None)))>"Add a category"</button></Show>
            </div>
            <p class="minor">{told}</p>
            <ul class="key">
                <For each=move || app.active() key=|c| (c.id.clone(), c.name.clone(), c.limit.0) let:c>
                    {
                        let edit = c.clone();
                        view! {
                            <li>
                                <button type="button" class="row" on:click=move |_| app.sheet.set(Some(Sheet::Category(Some(edit.clone()))))>
                                    <CategoryArt hue=c.slot />
                                    <span class="name">{c.name.clone()}</span>
                                    <span class="num" class:none=c.limit.is_zero()>{if c.limit.is_zero() { "No limit".to_string() } else { c.limit.show() }}</span>
                                </button>
                            </li>
                        }
                    }
                </For>
            </ul>
        </section>
    }
}

#[component]
pub fn CategoryForm(category: Option<Category>) -> impl IntoView {
    let app = expect_app();
    let old = category.clone();
    let name = RwSignal::new(old.as_ref().map(|c| c.name.clone()).unwrap_or_default());
    let limit = RwSignal::new(old.as_ref().map(|c| shown(c.limit)).unwrap_or_default());
    let deed = Deed::new();
    let id = old.as_ref().map(|c| c.id.clone());
    let edit = id.clone();
    let save = move |ev: leptos::ev::SubmitEvent| {
        ev.prevent_default();
        let body = json!({"name": name.get_untracked(), "limit": typed_or_bad(limit)});
        let (method, path) = match &edit {
            Some(id) => ("PATCH", format!("/api/categories/{id}")),
            None => ("POST", "/api/categories".to_string()),
        };
        deed.run(method, path, Body::Json(body), move |_: Category| {
            app.sheet.set(None);
            app.changed();
            app.say("Saved.");
        });
    };
    let remove = move |_| {
        let Some(id) = id.clone() else { return };
        deed.run("DELETE", format!("/api/categories/{id}"), Body::None, move |()| {
            app.sheet.set(None);
            app.changed();
            app.say("Removed. Past entries keep it.");
        });
    };
    let slot = old.as_ref().map(|c| c.slot);
    let editing = old.is_some();
    view! {
        <SheetFrame title=if editing { "Change this category" } else { "A new category" }>
            <form class="form" on:submit=save novalidate>
                {slot.map(|s| view! { <div class="letter"><CategoryArt hue=s /></div> })}
                <Field label="Name" name="name" value=name fault=deed.fault most=60 />
                <MoneyField label="Limit for a month" name="limit" value=limit fault=deed.fault placeholder="No limit" />
                <Wrong fault=deed.fault />
                <div class="foot">
                    <button class="btn" aria-busy=move || deed.busy.get().to_string()>{if editing { "Save changes" } else { "Add category" }}</button>
                    {editing.then(|| view! { <button type="button" class="link risk" on:click=remove.clone()>"Remove"</button> })}
                </div>
            </form>
        </SheetFrame>
    }
}

#[component]
fn BillList() -> impl IntoView {
    let app = expect_app();
    let bills = move || app.bills.get(()).map(|b| b.bills.clone()).unwrap_or_default();
    let live = move || {
        let now = app.this_month();
        bills().iter().filter(|b| b.from <= now && b.until.is_none_or(|u| u >= now)).map(|b| b.amount).sum::<Paise>()
    };
    let place = move |b: &Bill| match (&b.goal_id, &b.category_id) {
        (Some(g), _) => {
            app.goals.get(()).and_then(|all| all.goals.iter().find(|x| x.id == *g).map(|x| format!("to {}", x.name))).unwrap_or_else(|| "to savings".into())
        }
        (_, c) => app.category(c.as_deref()).map_or("unsorted".into(), |c| c.name),
    };
    view! {
        <section class="bill-box">
            <div class="head">
                <h2>"Bills that repeat"</h2>
                <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::EditBill(None)))>"Add a bill"</button>
            </div>
            <Show when=move || !bills().is_empty() fallback=|| view! { <p class="minor">"Rent, recharge, a monthly fund. Each one becomes a milestone on the road to payday."</p> }>
                <p class="minor">{move || format!("{} goes to these every month.", live().show())}</p>
                <ul class="rows">
                    <For each=bills key=|b| (b.id.clone(), b.name.clone(), b.amount.0, b.day, b.auto, b.until, b.category_id.clone(), b.goal_id.clone()) let:b>
                        {
                            let (edit, seen) = (b.clone(), b.clone());
                            let end = b.until.map(|u| format!(", until {}", u.title())).unwrap_or_default();
                            let auto = if b.auto { ", by itself" } else { "" };
                            let day = ordinal(b.day);
                            view! {
                                <li>
                                    <button type="button" class="row" on:click=move |_| app.sheet.set(Some(Sheet::EditBill(Some(edit.clone()))))>
                                        <span class="cell"><span class="name">{b.name.clone()}</span><small>{move || format!("On the {day}{auto}, {}{end}", place(&seen))}</small></span>
                                        <span class="num">{b.amount.show()}</span>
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
