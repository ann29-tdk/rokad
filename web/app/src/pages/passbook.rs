use super::Trouble;
use super::month::{entry_line, entry_name};
use super::shell::{MonthSteps, QuickAdd};
use crate::net;
use crate::route::Place;
use crate::state::{Filter, Sheet, expect_app};
use crate::ui::art::BOOK;
use crate::ui::{Art, CategoryArt, Headline, Icon};
use leptos::prelude::*;
use leptos::task::spawn_local;
use rokad_core::api::*;
use rokad_core::date::Date;
use rokad_core::money::Paise;
use rokad_core::say::{self, Bit};
use std::sync::Arc;
use std::time::Duration;

fn keeps(f: &Filter, e: &Entry) -> bool {
    let text = f.text.trim().to_lowercase();
    (text.is_empty() || e.note.to_lowercase().contains(&text))
        && f.kind.is_none_or(|k| e.kind == k || (k == Kind::Save && e.kind == Kind::Withdraw))
        && f.paid_by.is_none_or(|p| e.paid_by == p)
        && f.category.as_ref().is_none_or(|c| if c == "none" { e.kind == Kind::Spend && e.category_id.is_none() } else { e.category_id.as_ref() == Some(c) })
}

fn sums(all: &[Entry]) -> (Paise, Paise, Paise) {
    let of = |k: Kind| all.iter().filter(|e| e.kind == k).map(|e| e.amount).sum::<Paise>();
    (of(Kind::Spend), of(Kind::Income), of(Kind::Save) - of(Kind::Withdraw))
}

#[derive(Clone, PartialEq)]
struct Row {
    entry: Entry,
    first: bool,
}

#[component]
pub fn Passbook() -> impl IntoView {
    let app = expect_app();
    let filter = app.filter;
    let page = Memo::new(move |old: Option<&Option<Arc<Page>>>| app.entries.get(app.viewing()).or_else(|| old.cloned().flatten()));
    let everywhere = RwSignal::new(false);
    let far = RwSignal::new(None::<Page>);
    let wide = Memo::new(move |_| everywhere.get() && far.with(Option::is_some));
    let ask = StoredValue::new(0u32);
    Effect::new(move |_| {
        let (on, f, _) = (everywhere.get(), filter.get(), page.get());
        ask.update_value(|n| *n += 1);
        let turn = ask.get_value();
        if !on {
            far.set(None);
            return;
        }
        let mut path = format!("/api/entries?limit=200&q={}", net::escape(f.text.trim()));
        for (name, value) in [("kind", f.kind.map(|k| k.code().to_string())), ("category", f.category), ("paid_by", f.paid_by.map(|p| p.code().to_string()))] {
            if let Some(v) = value {
                path += &format!("&{name}={}", net::escape(&v));
            }
        }
        set_timeout(
            move || {
                if ask.try_get_value() == Some(turn) {
                    spawn_local(async move {
                        let reply = net::get::<Page>(&path).await;
                        if ask.try_get_value() != Some(turn) {
                            return;
                        }
                        match reply {
                            Ok(p) => far.set(Some(p)),
                            Err(f) => {
                                everywhere.set(false);
                                app.trouble(&f);
                            }
                        }
                    });
                }
            },
            Duration::from_millis(180),
        );
    });
    let entries = Memo::new(move |_| match far.get() {
        Some(p) if everywhere.get() => p.entries,
        _ => page.with(|p| p.as_ref().map(|p| filter.with(|f| p.entries.iter().filter(|e| keeps(f, e)).cloned().collect())).unwrap_or_default()),
    });
    let rows = Memo::new(move |_| {
        let mut last = None::<Date>;
        entries.with(|all| {
            all.iter()
                .map(|e| {
                    let first = last != Some(e.date);
                    last = Some(e.date);
                    Row { entry: e.clone(), first }
                })
                .collect::<Vec<_>>()
        })
    });
    let bits = Signal::derive(move || {
        let n = entries.with(Vec::len);
        let (out, came, saved) = entries.with(|e| sums(e));
        let many = if n == 1 { "1 entry".to_string() } else { format!("{n} entries") };
        if n == 0 {
            let empty = page.with(|p| p.as_ref().is_some_and(|p| p.count == 0)) && !wide.get();
            return vec![Bit::Text(if empty { format!("{} is still a blank page.", app.viewing().name()) } else { "Nothing matches that.".into() })];
        }
        if out.0 == 0 && came.0 > 0 {
            return vec![Bit::Money(came), Bit::Text(format!(" came in, in {many}."))];
        }
        if out.0 == 0 {
            return vec![Bit::Money(saved), Bit::Text(format!(" put away in {many}."))];
        }
        vec![Bit::Money(out), Bit::Text(format!(" went out in {many}."))]
    });
    let ready = Memo::new(move |_| page.with(Option::is_some));
    let blank = Memo::new(move |_| page.with(|p| p.as_ref().is_some_and(|p| p.count == 0)) && !wide.get() && filter.with(Filter::is_off));
    let month = Memo::new(move |_| app.months.get(app.viewing()));
    let paid = Memo::new(move |_| filter.with(Filter::is_off) && !wide.get() && month.get().is_some_and(|m| m.salary.in_hand.0 > 0));
    let detail = move || {
        month.get().filter(|m| !say::is_blank(m) && filter.with(Filter::is_off) && !wide.get()).map(|m| {
            let most = m.categories.iter().max_by_key(|c| c.spent).filter(|c| c.spent.0 > 0).map(|c| format!("Most of it on {}. ", c.name)).unwrap_or_default();
            let due = if m.due.0 > 0 { format!(", after {} set aside for bills", m.due.show()) } else { String::new() };
            if m.left.0 >= 0 { format!("{most}{} is left{due}.", m.left.show()) } else { format!("{most}The month is {} over{due}.", (-m.left).show()) }
        })
    };
    view! {
        <div class="top"><MonthSteps place=Place::Passbook /><QuickAdd /></div>
        {move || {
            if !ready.get() {
                return match app.entries.fault(&app.viewing()) {
                    Some(f) => view! { <Trouble message=f.message /> }.into_any(),
                    None => view! { <div class="waiting" aria-busy="true"></div> }.into_any(),
                };
            }
            view! {
                <div class="lead">
                    <div>
                        <Headline bits=bits small=true />
                        <p class="sub gap">{detail}</p>
                    </div>
                    <Show when=move || !blank.get()><Tools everywhere=everywhere /></Show>
                </div>
                <Filters everywhere=everywhere />
                <div class="fit" hidden=move || rows.with(Vec::is_empty) && !paid.get()><table class="book" class:far=move || wide.get()>
                    <thead>
                        <tr>
                            <th scope="col">"Date"</th>
                            <th scope="col">"Particulars"</th>
                            <th scope="col">"Category"</th>
                            <th scope="col">"Paid by"</th>
                            <th scope="col" class="num">"Out"</th>
                            <th scope="col" class="num">"In"</th>
                            <th scope="col" class="num">"Left"</th>
                        </tr>
                    </thead>
                    <tbody>
                        <For each=move || rows.get() key=|r| (r.entry.id.clone(), r.entry.amount.0, r.entry.note.clone(), r.entry.category_id.clone(), r.entry.date, r.first, r.entry.left_after.map(|l| l.0), r.entry.paid_by.code()) let:row>
                            <BookRow row=row wide=wide />
                        </For>
                        <Show when=move || paid.get()>
                            <tr class="first opening-row">
                                <td class="day"><b>{move || month.get().map(|m| m.start.d.to_string())}</b><small>{move || month.get().map(|m| m.start.weekday_name()[..3].to_string())}</small></td>
                                <td class="what">{move || format!("Salary for {}", app.viewing().name())}</td>
                                <td class="cat">"Came in"</td>
                                <td class="by">"Bank"</td>
                                <td class="num out"></td>
                                <td class="num in">{move || month.get().map(|m| m.salary.in_hand.bare())}</td>
                                <td class="num left">{move || month.get().map(|m| m.salary.in_hand.bare())}</td>
                            </tr>
                        </Show>
                    </tbody>
                </table></div>
                <Show when=move || page.with(|p| p.as_ref().is_some_and(|p| p.next.is_some())) && !wide.get()>
                    <p class="minor">"Showing the newest 500 entries of this month. Choose Every month and search to find older ones."</p>
                </Show>
                <Show when=move || blank.get()>
                    <div class="empty">
                        <Art svg=BOOK />
                        <p>"Write entries as they happen, or bring in a CSV statement from your bank and sort a whole month at once."</p>
                        <button type="button" class="btn" on:click=move |_| app.sheet.set(Some(Sheet::Statement))>"Bring in a statement"</button>
                    </div>
                </Show>
            }
                .into_any()
        }}
    }
}

#[component]
fn Filters(everywhere: RwSignal<bool>) -> impl IntoView {
    let app = expect_app();
    let filter = app.filter;
    let kind = move |k: Option<Kind>, name: &'static str| {
        view! { <button type="button" aria-pressed=move || filter.with(|f| f.kind == k).to_string() on:click=move |_| filter.update(|f| f.kind = k)>{name}</button> }
    };
    view! {
        <div class="filters">
            <div class="find">
                <input type="search" aria-label="Search particulars" placeholder="Search particulars" maxlength="100" prop:value=move || filter.with(|f| f.text.clone()) on:input=move |ev| filter.update(|f| f.text = event_target_value(&ev)) />
            </div>
            <div class="tabs" role="group" aria-label="Kind">{kind(None, "All")}{kind(Some(Kind::Spend), "Went out")}{kind(Some(Kind::Income), "Came in")}{kind(Some(Kind::Save), "Saved")}</div>
            <select class="pick" aria-label="Category" on:change=move |ev| filter.update(|f| f.category = Some(event_target_value(&ev)).filter(|v| !v.is_empty()))>
                <option value="" selected=move || filter.with(|f| f.category.is_none())>"Any category"</option>
                <For each=move || app.categories.get(()).map(|c| c.categories.clone()).unwrap_or_default() key=|c| (c.id.clone(), c.name.clone()) let:c>
                    {
                        let id = c.id.clone();
                        view! { <option value=c.id.clone() selected=move || filter.with(|f| f.category.as_ref() == Some(&id))>{c.name.clone()}</option> }
                    }
                </For>
                <option value="none" selected=move || filter.with(|f| f.category.as_deref() == Some("none"))>"Unsorted"</option>
            </select>
            <select class="pick" aria-label="Paid by" on:change=move |ev| { let v = event_target_value(&ev); filter.update(|f| f.paid_by = PaidBy::ALL.into_iter().find(|p| p.code() == v)); }>
                <option value="" selected=move || filter.with(|f| f.paid_by.is_none())>"Any payment"</option>
                {PaidBy::ALL.map(|p| view! { <option value=p.code() selected=move || filter.with(|f| f.paid_by == Some(p))>{p.label()}</option> })}
            </select>
            <Show when=move || filter.with(|f| !f.is_off()) || everywhere.get()>
                <button type="button" class="icon" aria-label="Clear the search" on:click=move |_| { filter.set(Filter::default()); everywhere.set(false); }><Icon name="close" /></button>
            </Show>
            <button type="button" class="link" aria-pressed=move || everywhere.get().to_string() on:click=move |_| everywhere.update(|e| *e = !*e)>{move || if everywhere.get() { "Only this month" } else { "Every month" }}</button>
        </div>
    }
}

#[component]
fn Tools(everywhere: RwSignal<bool>) -> impl IntoView {
    let app = expect_app();
    let download = move || {
        if everywhere.get() { "/api/entries.csv".to_string() } else { format!("/api/entries.csv?month={}", app.viewing()) }
    };
    view! {
        <div class="acts">
            <button type="button" class="link" on:click=move |_| app.sheet.set(Some(Sheet::Statement))>"Bring in a statement"</button>
            <a class="link" href=download download="">"Download"</a>
        </div>
    }
}

#[component]
fn BookRow(row: Row, wide: Memo<bool>) -> impl IntoView {
    let app = expect_app();
    let e = row.entry;
    let edit = StoredValue::new(e.clone());
    let open = move || app.sheet.set(Some(Sheet::EditEntry(edit.get_value())));
    let category = {
        let id = e.category_id.clone();
        Memo::new(move |_| app.category(id.as_deref()))
    };
    let kind = e.kind;
    let label = move || match kind {
        Kind::Spend => category.get().map_or("Unsorted".to_string(), |c| c.name),
        Kind::Income => "Came in".into(),
        Kind::Save => "Saved".into(),
        Kind::Withdraw => "From savings".into(),
    };
    let slot = Signal::derive(move || category.get().map_or(0, |c| c.slot));
    let (amount, adds) = (e.amount.bare(), e.kind.adds());
    let line = e.clone();
    view! {
        <tr class:first=row.first on:click=move |_| open()>
            <td class="day">
                {row.first.then(|| {
                    let d = e.date;
                    view! { <b>{d.d}</b><small>{move || if wide.get() { d.full()[d.d.to_string().len() + 1..].to_string() } else { d.weekday_name()[..3].to_string() }}</small> }
                })}
            </td>
            <td class="what">
                <button type="button" class="plainly" on:click=move |ev| { ev.stop_propagation(); open(); }>{entry_name(&e)}</button>
                <small class="only-small">{move || entry_line(app, &line)}</small>
            </td>
            <td class="cat">{(kind == Kind::Spend).then(|| view! { <CategoryArt hue=slot /> })}<span>{label}</span></td>
            <td class="by">{e.paid_by.label()}</td>
            <td class="num out">{(!adds).then(|| amount.clone())}</td>
            <td class="num in">{adds.then(|| amount.clone())}</td>
            <td class="num left">{e.left_after.map(|l| l.bare())}</td>
        </tr>
    }
}
