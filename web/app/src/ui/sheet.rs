use crate::pages;
use crate::state::{Sheet, expect_app};
use crate::ui::Icon;
use leptos::html::Dialog;
use leptos::prelude::*;
use std::time::Duration;
use wasm_bindgen::JsCast;

#[component]
pub fn SheetFrame(#[prop(into)] title: Signal<String>, children: Children) -> impl IntoView {
    let app = expect_app();
    view! {
        <div class="leaf">
            <header>
                <h2 id="sheet-title">{title}</h2>
                <button type="button" class="icon" aria-label="Close" on:click=move |_| app.sheet.set(None)>
                    <Icon name="close" />
                </button>
            </header>
            {children()}
        </div>
    }
}

#[component]
pub fn Sheets() -> impl IntoView {
    let app = expect_app();
    let frame = NodeRef::<Dialog>::new();
    let shown = RwSignal::new(None::<Sheet>);
    Effect::new(move |_| {
        let want = app.sheet.get();
        let Some(dialog) = frame.get() else { return };
        match want {
            Some(sheet) => {
                shown.set(Some(sheet));
                if !dialog.open() {
                    let _ = dialog.show_modal();
                }
            }
            None if dialog.open() => {
                dialog.close();
                set_timeout(
                    move || {
                        if app.sheet.with_untracked(Option::is_none) {
                            shown.set(None);
                        }
                    },
                    Duration::from_millis(340),
                );
            }
            None => {}
        }
    });
    view! {
        <dialog
            class="sheet"
            class:wide=move || matches!(shown.get(), Some(Sheet::Statement))
            node_ref=frame
            aria-labelledby="sheet-title"
            on:close=move |_| app.sheet.set(None)
            on:cancel=move |ev: web_sys::Event| {
                ev.prevent_default();
                app.sheet.set(None);
            }
            on:pointerdown=move |ev| {
                if ev.target().is_some_and(|t| t.has_type::<web_sys::HtmlDialogElement>()) {
                    app.sheet.set(None);
                }
            }
        >
            {move || {
                shown
                    .get()
                    .map(|sheet| match sheet {
                        Sheet::NewEntry { kind, goal } => view! { <pages::EntrySheet kind=kind goal=goal /> }.into_any(),
                        Sheet::EditEntry(entry) => view! { <pages::EntrySheet kind=entry.kind goal=entry.goal_id.clone() entry=entry /> }.into_any(),
                        Sheet::Bill(line, month) => view! { <pages::BillSheet line=line month=month /> }.into_any(),
                        Sheet::Slip { month, once } => view! { <pages::SlipSheet month=month once=once /> }.into_any(),
                        Sheet::EditBill(bill) => view! { <pages::BillForm bill=bill /> }.into_any(),
                        Sheet::EditGoal(goal) => view! { <pages::GoalForm goal=goal /> }.into_any(),
                        Sheet::Category(category) => view! { <pages::CategoryForm category=category /> }.into_any(),
                        Sheet::Statement => view! { <pages::StatementSheet /> }.into_any(),
                        Sheet::Password => view! { <pages::PasswordSheet /> }.into_any(),
                        Sheet::AppOn => view! { <pages::AppOnSheet /> }.into_any(),
                        Sheet::AppOff => view! { <pages::AppOffSheet /> }.into_any(),
                        Sheet::NewSpares => view! { <pages::SparesSheet /> }.into_any(),
                        Sheet::NewPasskey => view! { <pages::PasskeySheet /> }.into_any(),
                    })
            }}
        </dialog>
    }
}
