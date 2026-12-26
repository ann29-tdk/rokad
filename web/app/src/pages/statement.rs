use super::month::entry_name;
use crate::net::Body;
use crate::state::{Deed, expect_app};
use crate::ui::art::BOOK;
use crate::ui::{Art, SheetFrame, Wrong};
use leptos::prelude::*;
use rokad_core::api::*;
use serde_json::json;
use wasm_bindgen::{JsCast, JsValue};
use web_sys::{File, HtmlInputElement};

const MOST_BYTES: f64 = 2_000_000.0;

#[derive(Clone, Copy)]
struct Line {
    row: StoredValue<PreviewRow>,
    keep: RwSignal<bool>,
    category: RwSignal<Option<String>>,
}

#[component]
pub fn StatementSheet() -> impl IntoView {
    let app = expect_app();
    let deed = Deed::new();
    let saving = Deed::new();
    let lines = RwSignal::new(None::<Vec<Line>>);
    let skipped = RwSignal::new(0usize);
    let over = RwSignal::new(false);
    let read = move |file: Option<File>| {
        let Some(file) = file else { return };
        if file.size() > MOST_BYTES {
            deed.fault.set(Some(Fault { message: "This file is over 2 MB. Export a shorter period.".into(), ..Fault::default() }));
            return;
        }
        deed.run("POST", "/api/statements/read".into(), Body::Text("text/csv", JsValue::from(file)), move |p: Preview| {
            skipped.set(p.skipped.len());
            lines.set(Some(
                p.rows
                    .into_iter()
                    .map(|r| Line { keep: RwSignal::new(!r.duplicate), category: RwSignal::new(r.category_id.clone()), row: StoredValue::new(r) })
                    .collect(),
            ));
        });
    };
    let chosen = move || lines.get().map_or(0, |l| l.iter().filter(|l| l.keep.get()).count());
    let save = move |_| {
        let rows: Vec<_> = lines
            .get_untracked()
            .unwrap_or_default()
            .iter()
            .filter(|l| l.keep.get_untracked())
            .map(|l| {
                let r = l.row.get_value();
                let category = (r.kind == Kind::Spend).then(|| l.category.get_untracked()).flatten();
                json!({"date": r.date, "note": r.note, "kind": r.kind, "amount": r.amount, "category_id": category, "paid_by": r.paid_by})
            })
            .collect();
        saving.run("POST", "/api/statements/keep".into(), Body::Json(json!({"rows": rows})), move |a: Added| {
            app.sheet.set(None);
            app.changed();
            app.say(if a.added == 1 { "1 entry added.".to_string() } else { format!("{} entries added.", a.added) });
        });
    };
    view! {
        <SheetFrame title="Bring in a statement">
            {move || match lines.get() {
                None => {
                    view! {
                        <label
                            class="drop"
                            class:over=move || over.get()
                            on:dragover=move |ev| {
                                ev.prevent_default();
                                over.set(true);
                            }
                            on:dragleave=move |_| over.set(false)
                            on:drop=move |ev| {
                                ev.prevent_default();
                                over.set(false);
                                let files = js_sys::Reflect::get(&ev, &"dataTransfer".into()).and_then(|t| js_sys::Reflect::get(&t, &"files".into())).ok().and_then(|f| f.dyn_into::<web_sys::FileList>().ok());
                                read(files.and_then(|f| f.get(0)));
                            }
                        >
                            <Art svg=BOOK />
                            <b>{move || if deed.busy.get() { "Reading the statement" } else { "Choose a CSV file" }}</b>
                            <span class="minor">"or drop it here"</span>
                            <input type="file" accept=".csv,.txt,.tsv,text/csv" class="hush" on:change=move |ev| {
                                let input: HtmlInputElement = event_target(&ev);
                                read(input.files().and_then(|f| f.get(0)));
                                input.set_value("");
                            } />
                        </label>
                        <Wrong fault=deed.fault />
                        <p class="minor">"In net banking, open the account statement and choose CSV or Delimited. HDFC, SBI, ICICI, Axis and most others work. Nothing is saved until you say so."</p>
                    }
                        .into_any()
                }
                Some(all) => {
                    let found = all.len();
                    let doubles = all.iter().filter(|l| l.row.with_value(|r| r.duplicate)).count();
                    let mut told = if found == 1 { "1 entry found.".to_string() } else { format!("{found} entries found.") };
                    match doubles {
                        0 => {}
                        1 => told += " 1 looks like one you already have, so it is not ticked.",
                        n => told += &format!(" {n} look like ones you already have, so they are not ticked."),
                    }
                    match skipped.get_untracked() {
                        0 => {}
                        1 => told += " 1 line had no date or amount.",
                        n => told += &format!(" {n} lines had no date or amount."),
                    }
                    view! {
                        <p class="sub">{told}</p>
                        <ul class="found">{all.iter().map(|l| view! { <FoundRow line=*l /> }).collect_view()}</ul>
                        <Wrong fault=saving.fault />
                        <div class="foot stuck">
                            <button type="button" class="btn" disabled=move || chosen() == 0 aria-busy=move || saving.busy.get().to_string() on:click=save>
                                {move || match chosen() {
                                    1 => "Add 1 entry".to_string(),
                                    n => format!("Add {n} entries"),
                                }}
                            </button>
                            <button type="button" class="link" on:click=move |_| lines.set(None)>"Choose another file"</button>
                        </div>
                    }
                        .into_any()
                }
            }}
        </SheetFrame>
    }
}

#[component]
fn FoundRow(line: Line) -> impl IntoView {
    let app = expect_app();
    let r = line.row.get_value();
    let spend = r.kind == Kind::Spend;
    let name = if r.note.is_empty() {
        entry_name(&Entry {
            id: String::new(),
            kind: r.kind,
            amount: r.amount,
            date: r.date,
            note: String::new(),
            category_id: None,
            goal_id: None,
            bill_id: None,
            bill_month: None,
            paid_by: r.paid_by,
            created_at: 0,
            left_after: None,
        })
    } else {
        r.note.clone()
    };
    view! {
        <li class:off=move || !line.keep.get()>
            <label class="check">
                <input type="checkbox" prop:checked=move || line.keep.get() on:change=move |ev| line.keep.set(event_target_checked(&ev)) />
                <span class="cell"><span class="name" title=r.raw.clone()>{name}</span><small>{move || r.date.near(app.today.get())}{r.duplicate.then_some(", already in your book")}</small></span>
            </label>
            {if spend {
                view! {
                    <select class="pick" aria-label="Category" on:change=move |ev| line.category.set(Some(event_target_value(&ev)).filter(|v| !v.is_empty()))>
                        <option value="" selected=move || line.category.with(Option::is_none)>"Unsorted"</option>
                        {untrack(|| app.active())
                            .into_iter()
                            .map(|c| {
                                let id = c.id.clone();
                                view! { <option value=c.id.clone() selected=move || line.category.with(|k| k.as_ref() == Some(&id))>{c.name}</option> }
                            })
                            .collect_view()}
                    </select>
                }
                    .into_any()
            } else {
                view! { <span class="minor">"Came in"</span> }.into_any()
            }}
            <span class="num" class:in=!spend>{if spend { "" } else { "+" }}{r.amount.show()}</span>
        </li>
    }
}
