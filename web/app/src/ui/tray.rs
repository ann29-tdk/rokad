use crate::state::{expect_app, moving};
use leptos::html::Div;
use leptos::prelude::*;
use rokad_core::api::MonthSummary;
use rokad_core::money::Paise;
use rokad_core::tray::{Note, Order, PER_ROW, Pile, Tray, parts};
use std::sync::Arc;
use std::time::Duration;
use wasm_bindgen::JsCast;
use web_sys::Element;

fn describe(m: &MonthSummary, note: Note) -> String {
    match note.pile {
        Pile::Spent(slot) => {
            let line = m.categories.iter().find(|c| c.slot == slot);
            let (name, spent) = line.map_or(("Unsorted".to_string(), Paise(0)), |c| (c.name.clone(), c.spent));
            let when = note.date.map(|d| format!(". This one went by {}", d.long())).unwrap_or_default();
            format!("{name}, {} in all{when}", spent.show())
        }
        Pile::Saved => format!("Saved, {} in all", m.saved.show()),
        Pile::Due => format!("Set aside for bills, {}", m.due.show()),
        Pile::Left => format!("Still yours, {}", m.left.show()),
    }
}

fn picture(m: &MonthSummary, tray: &Tray) -> String {
    let mut all: Vec<String> = m.categories.iter().filter(|c| c.spent.0 > 0).map(|c| format!("{} {}", c.name, c.spent.show())).collect();
    for (name, amount) in [("saved", m.saved), ("set aside for bills", m.due), ("left", m.left)] {
        if amount.0 > 0 {
            all.push(format!("{name} {}", amount.show()));
        }
    }
    format!("{} notes of {} each: {}.", tray.notes.len(), tray.unit.show(), all.join(", "))
}

#[component]
fn NoteView(id: u32, notes: RwSignal<Vec<Note>>, face: Memo<String>, last: Memo<f64>, hot: RwSignal<Option<Pile>>) -> impl IntoView {
    let me = Memo::new(move |old: Option<&Note>| {
        notes.with(|all| all.binary_search_by_key(&id, |n| n.key).ok().map(|i| all[i])).or(old.copied()).unwrap_or(Note {
            key: id,
            pile: Pile::Left,
            at: 0,
            date: None,
        })
    });
    let slot = Memo::new(move |old: Option<&u8>| match me.get().pile {
        Pile::Spent(s) => s,
        _ => old.copied().unwrap_or(0),
    });
    let is = move |test: fn(Pile) -> bool| test(me.get().pile);
    view! {
        <i
            class="note"
            class:gone=move || is(|p| matches!(p, Pile::Spent(_)))
            class:kept=move || is(|p| p == Pile::Saved)
            class:due=move || is(|p| p == Pile::Due)
            class:hot=move || hot.get() == Some(me.get().pile)
            class:cut=move || last.get() < 1.0 && notes.with(|n| n.len() == me.get().at + 1)
            data-key=id.to_string()
            data-slot=move || slot.get().to_string()
            style=("--col", move || (me.get().at % PER_ROW).to_string())
            style=("--row", move || (me.get().at / PER_ROW).to_string())
            style=("--i", move || me.get().at.to_string())
            style=("--cut", move || format!("{:.3}", last.get().max(0.12)))
        >
            <span class="face">{face}</span>
            <b class="tint"></b>
        </i>
    }
}

#[component]
pub fn TrayView(month: Memo<Option<Arc<MonthSummary>>>, hot: RwSignal<Option<Pile>>) -> impl IntoView {
    let app = expect_app();
    let order = RwSignal::new(Order::Category);
    let tray = StoredValue::new(Tray::default());
    let notes = RwSignal::new(Vec::<Note>::new());
    let unit = RwSignal::new(Paise(0));
    let cut = RwSignal::new(1.0);
    let label = RwSignal::new(String::new());
    Effect::new(move |_| {
        let order = order.get();
        let Some(m) = month.get() else { return };
        tray.update_value(|t| t.arrange(&parts(&m), order));
        tray.with_value(|t| {
            unit.set(t.unit);
            cut.set(t.last);
            label.set(picture(&m, t));
            notes.set(t.notes.clone());
        });
        if app.deal.get_untracked() && !m.available.is_zero() {
            let wait = if moving() { 700 + 11 * tray.with_value(|t| t.notes.len()) as u64 } else { 0 };
            set_timeout(move || app.deal.set(false), Duration::from_millis(wait));
        }
    });
    let face = Memo::new(move |_| unit.get().bare());
    let last = Memo::new(move |_| cut.get());
    let rows = Memo::new(move |_| notes.with(|n| n.len().div_ceil(PER_ROW).max(1)));
    let root = NodeRef::<Div>::new();
    let tip = RwSignal::new(None::<(u32, String, f64, f64)>);
    let words = Memo::new(move |old: Option<&String>| tip.get().map(|t| t.1).or_else(|| old.cloned()).unwrap_or_default());
    let place = Memo::new(move |old: Option<&(f64, f64)>| tip.get().map(|t| (t.2, t.3)).or_else(|| old.copied()).unwrap_or((0.0, 0.0)));
    let point = move |target: Option<web_sys::EventTarget>| {
        let found = target.and_then(|t| t.dyn_into::<Element>().ok()).and_then(|e| e.closest(".note").ok().flatten());
        let Some((note, key)) = found.and_then(|e| e.get_attribute("data-key")?.parse::<u32>().ok().map(|k| (e, k))) else {
            tip.set(None);
            return;
        };
        if tip.with_untracked(|t| t.as_ref().is_some_and(|t| t.0 == key)) {
            return;
        }
        let (Some(root), Some(m)) = (root.get_untracked(), month.get_untracked()) else { return };
        let Some(info) = notes.with_untracked(|all| all.iter().find(|n| n.key == key).map(|n| describe(&m, *n))) else { return };
        let (outer, inner) = (root.get_bounding_client_rect(), note.get_bounding_client_rect());
        let room = (outer.width() - 246.0).max(0.0);
        tip.set(Some((key, info, (inner.left() - outer.left()).clamp(0.0, room), inner.bottom() - outer.top() + 7.0)));
    };
    view! {
        <div class="tray-box">
            <div
                class="tray"
                node_ref=root
                on:pointermove=move |ev| point(ev.target())
                on:pointerdown=move |ev| point(ev.target())
                on:pointerleave=move |_| tip.set(None)
            >
                <div class="pile" class:focus=move || hot.get().is_some() class:deal=move || app.deal.get() style=("--rows", move || rows.get().to_string()) role="img" aria-label=label>
                    <For each=move || notes.get() key=|n| n.key let:note>
                        <NoteView id=note.key notes=notes face=face last=last hot=hot />
                    </For>
                </div>
                <div class="tip" class:on=move || tip.get().is_some() style=("--x", move || format!("{}px", place.get().0)) style=("--y", move || format!("{}px", place.get().1)) aria-hidden="true">
                    {words}
                </div>
            </div>
            <div class="cap">
                <span>{move || format!("Each note is {}, each full row {}.", unit.get().show(), Paise(unit.get().0 * PER_ROW as i64).show())}</span>
                <div class="tabs" role="group" aria-label="Sort the notes">
                    <button type="button" aria-pressed=move || (order.get() == Order::Category).to_string() on:click=move |_| order.set(Order::Category)>"By category"</button>
                    <button type="button" aria-pressed=move || (order.get() == Order::Day).to_string() on:click=move |_| order.set(Order::Day)>"By day"</button>
                </div>
            </div>
        </div>
    }
}
