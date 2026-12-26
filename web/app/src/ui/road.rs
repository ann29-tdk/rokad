use crate::state::{Sheet, expect_app, moving};
use crate::ui::art::{FLAG, ROAD, STONE};
use crate::ui::{Art, Coach};
use leptos::prelude::*;
use rokad_core::api::{BillState, MonthSummary, Phase};
use std::sync::Arc;

fn progress(m: &MonthSummary) -> f64 {
    match m.phase {
        Phase::Past => 1.0,
        Phase::Future => 0.0,
        Phase::Current => (m.day - 1) as f64 / (m.days - 1).max(1) as f64,
    }
}

#[component]
pub fn Road(month: Memo<Option<Arc<MonthSummary>>>) -> impl IntoView {
    let app = expect_app();
    let real = Memo::new(move |old: Option<&f64>| month.get().map(|m| progress(&m)).or(old.copied()).unwrap_or(0.0));
    let at = RwSignal::new(if app.deal.get_untracked() && moving() { 0.0 } else { real.get_untracked() });
    Effect::new(move |_| {
        let to = real.get();
        request_animation_frame(move || request_animation_frame(move || at.set(to)));
    });
    let posts = move || {
        let Some(m) = month.get() else { return vec![] };
        let next = m.bills.iter().filter(|b| b.state == BillState::Due).map(|b| b.id.clone()).next();
        m.bills
            .iter()
            .filter(|b| matches!(b.state, BillState::Due | BillState::Late) && m.phase != Phase::Past)
            .map(|b| (b.clone(), b.date.since(m.start) as f64 / (m.days - 1).max(1) as f64, next.as_ref() == Some(&b.id), m.month))
            .collect::<Vec<_>>()
    };
    let told = move || {
        month
            .get()
            .map(|m| match m.phase {
                Phase::Current => format!("Day {} of {}. Payday is {}.", m.day, m.days, m.end.plus(1).long()),
                Phase::Past => format!("{} is over.", m.month.title()),
                Phase::Future => format!("{} has not started.", m.month.title()),
            })
            .unwrap_or_default()
    };
    view! {
        <div class="road" style=("--at", move || format!("{:.4}", at.get()))>
            <div class="land"><Art svg=ROAD /></div>
            <div class="tar"></div>
            <p class="hush">{told}</p>
            <For each=posts key=|(b, on, next, month)| (b.id.clone(), format!("{on:.3}{next}{}", b.amount.0), *month) let:post>
                {
                    let (bill, on, next, month) = post;
                    let short = format!("{}, {}", bill.name, bill.date.long());
                    let label = format!("{short}, {}", bill.amount.show());
                    let hint = short.clone();
                    view! {
                        <button type="button" class="post" class:start={on < 0.12} class:end={on > 0.78} style=("--on", format!("{on:.4}")) aria-label=label title=hint on:click=move |_| app.sheet.set(Some(Sheet::Bill(bill.clone(), month)))>
                            {next.then(|| view! { <span class="told" aria-hidden="true">{short}</span> })}
                            <Art svg=STONE />
                        </button>
                    }
                }
            </For>
            <div class="flagpole"><Art svg=FLAG /></div>
            <div class="bus" aria-hidden="true"><Coach /></div>
        </div>
    }
}
