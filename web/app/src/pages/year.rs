use super::Trouble;
use super::month::month_link;
use super::shell::QuickAdd;
use crate::route::{Place, Route};
use crate::state::expect_app;
use crate::ui::art::BOOK;
use crate::ui::{Art, CategoryArt, Headline, Icon};
use leptos::html::Div;
use leptos::prelude::*;
use rokad_core::api::*;
use rokad_core::money::Paise;
use rokad_core::say::{self, year_title};
use std::sync::Arc;
use wasm_bindgen::JsCast;
use web_sys::Element;

struct Slab {
    slot: Option<u8>,
    class: &'static str,
    share: f64,
}

fn slabs(m: &YearMonth, most: Paise) -> Vec<Slab> {
    let mut out: Vec<Slab> = m.categories.iter().map(|c| Slab { slot: Some(c.slot), class: "slab gone", share: c.spent.share(most) }).collect();
    if m.saved.0 > 0 {
        out.push(Slab { slot: None, class: "slab saved", share: m.saved.share(most) });
    }
    if m.left.0 > 0 {
        out.push(Slab { slot: None, class: "slab", share: m.left.share(most) });
    }
    out
}

fn total(m: &YearMonth) -> Paise {
    m.spent + Paise(m.saved.0.max(0)) + Paise(m.left.0.max(0))
}

const TIP_WIDE: f64 = 224.0;

#[component]
fn Shelf(#[prop(into)] months: Signal<Vec<YearMonth>>, most: Memo<Paise>) -> impl IntoView {
    let app = expect_app();
    let root = NodeRef::<Div>::new();
    let over = RwSignal::new(None::<(usize, f64, f64)>);
    let last = Memo::new(move |old: Option<&(usize, f64, f64)>| over.get().or(old.copied()).unwrap_or((0, 0.0, 0.0)));
    let point = move |ev: leptos::ev::PointerEvent| {
        let found = ev.target().and_then(|t| t.dyn_into::<Element>().ok()).and_then(|e| e.closest(".stack").ok().flatten());
        let at = found.and_then(|e| Some((e.get_attribute("data-at")?.parse::<usize>().ok()?, e)));
        let (Some((at, stack)), Some(root)) = (at, root.get_untracked()) else {
            over.set(None);
            return;
        };
        if over.with_untracked(|o| o.is_some_and(|o| o.0 == at)) {
            return;
        }
        if months.with_untracked(|m| m.get(at).is_none_or(|m| total(m).is_zero())) {
            over.set(None);
            return;
        }
        let (outer, inner) = (root.get_bounding_client_rect(), stack.get_bounding_client_rect());
        let after = inner.right() - outer.left() + 8.0;
        let x = if after + TIP_WIDE > outer.width() { (inner.left() - outer.left() - TIP_WIDE - 8.0).max(0.0) } else { after };
        over.set(Some((at, x, 0.0)));
    };
    let card = move || {
        months.with(|all| all.get(last.get().0).cloned()).map(|m| {
            let mut lines: Vec<(Option<u8>, &'static str, String, Paise)> = m.categories.iter().map(|c| (Some(c.slot), "slab gone", c.name.clone(), c.spent)).collect();
            lines.reverse();
            if m.saved.0 != 0 {
                lines.insert(0, (None, "slab saved", "Saved".into(), m.saved));
            }
            lines.insert(0, (None, "slab", "Left over".into(), m.left));
            view! {
                <b>{m.month.title()}</b>
                {lines.into_iter().map(|(slot, class, name, amount)| view! { <span><i class=class data-slot=slot.map(|s| s.to_string())></i>{name}<em>{amount.bare()}</em></span> }).collect_view()}
            }
        })
    };
    view! {
        <div class="shelf" aria-hidden="true" node_ref=root on:pointermove=point on:pointerleave=move |_| over.set(None)>
            {move || {
                months
                    .get()
                    .into_iter()
                    .enumerate()
                    .map(|(at, m)| {
                        let height = total(&m).share(most.get());
                        view! {
                            <a class="stack" href=month_link(app, m.month) data-at=at.to_string() tabindex="-1">
                                <span class="pillar" style=("--h", format!("{height:.4}"))>
                                    {slabs(&m, total(&m).max(Paise(1)))
                                        .into_iter()
                                        .map(|s| view! { <i class=s.class data-slot=s.slot.map(|s| s.to_string()) style=("--h", format!("{:.4}", s.share))></i> })
                                        .collect_view()}
                                </span>
                                <span class="short">{m.month.name()[..3].to_string()}</span>
                            </a>
                        }
                    })
                    .collect_view()
            }}
            <div class="tip card" class:on=move || over.get().is_some() style=("--x", move || format!("{:.0}px", last.get().1)) style=("--y", move || format!("{:.0}px", last.get().2))>{card}</div>
        </div>
    }
}

#[component]
pub fn Year() -> impl IntoView {
    let app = expect_app();
    let year = Memo::new(move |_| app.route.get().year.unwrap_or_else(|| app.this_month().year()));
    let data = Memo::new(move |old: Option<&Option<Arc<YearSummary>>>| app.years.get(year.get()).or_else(|| old.cloned().flatten()));
    let ready = Memo::new(move |_| data.with(Option::is_some));
    let bits = Signal::derive(move || data.get().map(|y| say::year_headline(&y)).unwrap_or_default());
    let detail = move || {
        data.get().map(|y| {
            let pf = y.pf + y.employer_pf;
            let mut out = format!("From April {} to March {}.", y.year, y.year + 1);
            if y.saved.0 > 0 {
                out += &format!(" {} of it went to savings goals.", y.saved.show());
            }
            if pf.0 > 0 {
                out += &format!(" {} more went into your provident fund, and {} to professional tax.", pf.show(), y.tax.show());
            }
            out
        })
    };
    let months = move || data.get().map(|y| y.months.clone()).unwrap_or_default();
    let most = Memo::new(move |_| data.get().map_or(Paise(1), |y| y.months.iter().map(total).max().unwrap_or_default().max(Paise(1))));
    let categories = move || {
        data.get()
            .map(|y| {
                let mut c = y.categories.clone();
                c.sort_by_key(|c| std::cmp::Reverse(c.spent));
                c
            })
            .unwrap_or_default()
    };
    let empty = Memo::new(move |_| data.get().is_some_and(|y| y.months.iter().all(|m| total(m).is_zero())));
    let top = Memo::new(move |_| categories().first().map_or(Paise(1), |c| c.spent));
    view! {
        <div class="top">
            <span class="when" aria-live="polite">{move || year_title(year.get())}</span>
            <span class="steps">
                <a class="icon" href=move || Route::year(year.get() - 1).to_string() aria-label=move || year_title(year.get() - 1)><Icon name="back" /></a>
                <a class="icon" href=move || Route::year(year.get() + 1).to_string() aria-label=move || year_title(year.get() + 1)><Icon name="next" /></a>
            </span>
            <QuickAdd />
        </div>
        {move || {
            if !ready.get() {
                return match app.years.fault(&year.get()) {
                    Some(f) => view! { <Trouble message=f.message /> }.into_any(),
                    None => view! { <div class="waiting" aria-busy="true"></div> }.into_any(),
                };
            }
            view! {
                <Headline bits=bits small=true />
                <p class="sub gap">{detail}</p>
                <Show when=move || !empty.get() fallback=|| view! { <Unwritten /> }>
                    <Shelf months=Signal::derive(months) most=most />
                    <div class="legend minor"><span><i class="slab gone" data-slot="1"></i>"Spent, by category"</span><span><i class="slab saved"></i>"Saved"</span><span><i class="slab"></i>"Left over"</span></div>
                    <div class="year-cols">
                        <section>
                            <h2>"Month by month"</h2>
                            <div class="fit"><table class="figures">
                                <thead><tr><th scope="col">"Month"</th><th scope="col" class="num">"Came in"</th><th scope="col" class="num">"Spent"</th><th scope="col" class="num">"Saved"</th><th scope="col" class="num">"Left"</th></tr></thead>
                                <tbody>
                                    {move || {
                                        months()
                                            .into_iter()
                                            .filter(|m| m.phase != Phase::Future && (total(m).0 > 0 || m.in_hand.0 > 0))
                                            .map(|m| {
                                                view! {
                                                    <tr>
                                                        <th scope="row"><a href=month_link(app, m.month)>{m.month.name()}</a></th>
                                                        <td class="num">{(m.in_hand + m.extra).bare()}</td>
                                                        <td class="num">{m.spent.bare()}</td>
                                                        <td class="num">{m.saved.bare()}</td>
                                                        <td class="num" class:over=m.left.0 < 0>{m.left.bare()}</td>
                                                    </tr>
                                                }
                                            })
                                            .collect_view()
                                    }}
                                </tbody>
                                <tfoot>
                                    {move || data.get().map(|y| view! { <tr><th scope="row">"Total"</th><td class="num">{(y.in_hand + y.extra).bare()}</td><td class="num">{y.spent.bare()}</td><td class="num">{y.saved.bare()}</td><td class="num">{y.left.bare()}</td></tr> })}
                                </tfoot>
                            </table></div>
                        </section>
                        <section>
                            <h2>"Where the year went"</h2>
                            <ul class="key">
                                <For each=categories key=|c| (c.id.clone(), c.spent.0, c.name.clone()) let:c>
                                    <li data-slot=c.slot.to_string()>
                                        <div class="row">
                                            <CategoryArt hue=c.slot />
                                            <span class="name">{c.name.clone()}</span>
                                            <span class="num">{c.spent.show()}</span>
                                            <i style=("--p", move || format!("{:.4}", c.spent.share(top.get())))></i>
                                        </div>
                                    </li>
                                </For>
                            </ul>
                        </section>
                    </div>
                </Show>
            }
                .into_any()
        }}
    }
}

#[component]
fn Unwritten() -> impl IntoView {
    let app = expect_app();
    view! {
        <div class="empty">
            <Art svg=BOOK />
            <p>"Each month becomes a stack of notes here, once a salary or an entry is in."</p>
            <a class="btn" href=move || app.at(Place::Month, app.this_month()).to_string()>"Go to this month"</a>
        </div>
    }
}
