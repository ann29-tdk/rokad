use leptos::prelude::*;
use rokad_core::api::Fault;
use std::sync::atomic::{AtomicU32, Ordering};

static NEXT: AtomicU32 = AtomicU32::new(1);

pub fn fresh_id(name: &str) -> String {
    format!("{name}-{}", NEXT.fetch_add(1, Ordering::Relaxed))
}

fn wrong_for(fault: RwSignal<Option<Fault>>, name: &'static str) -> Signal<Option<String>> {
    Signal::derive(move || fault.with(|f| f.as_ref().and_then(|f| f.field(name))))
}

#[component]
pub fn Field(
    #[prop(into)] label: String,
    name: &'static str,
    value: RwSignal<String>,
    fault: RwSignal<Option<Fault>>,
    #[prop(default = "text")] kind: &'static str,
    #[prop(optional)] mode: &'static str,
    #[prop(default = "off")] auto: &'static str,
    #[prop(optional)] placeholder: &'static str,
    #[prop(optional, into)] hint: Option<String>,
    #[prop(default = 120)] most: u32,
) -> impl IntoView {
    let id = fresh_id(name);
    let wrong = wrong_for(fault, name);
    let note = format!("{id}-note");
    view! {
        <div class="field" data-bad=move || wrong.get().is_some().to_string()>
            <label for=id.clone()>{label}</label>
            <input
                id=id
                name=name
                type=kind
                inputmode=mode
                autocomplete=auto
                placeholder=placeholder
                maxlength=most
                bind:value=value
                aria-invalid=move || wrong.get().is_some().to_string()
                aria-describedby=note.clone()
            />
            <p id=note class=move || if wrong.get().is_some() { "wrong" } else { "hint" }>{move || wrong.get().or_else(|| hint.clone())}</p>
        </div>
    }
}

#[component]
pub fn MoneyField(
    #[prop(into)] label: String,
    name: &'static str,
    value: RwSignal<String>,
    fault: RwSignal<Option<Fault>>,
    #[prop(default = "0")] placeholder: &'static str,
    #[prop(optional, into)] hint: Option<String>,
) -> impl IntoView {
    let id = fresh_id(name);
    let wrong = wrong_for(fault, name);
    let note = format!("{id}-note");
    view! {
        <div class="field" data-bad=move || wrong.get().is_some().to_string()>
            <label for=id.clone()>{label}</label>
            <div class="money">
                <span aria-hidden="true">"₹"</span>
                <input id=id name=name inputmode="decimal" autocomplete="off" placeholder=placeholder maxlength=16 bind:value=value aria-invalid=move || wrong.get().is_some().to_string() aria-describedby=note.clone() />
            </div>
            <p id=note class=move || if wrong.get().is_some() { "wrong" } else { "hint" }>{move || wrong.get().or_else(|| hint.clone())}</p>
        </div>
    }
}

#[component]
pub fn Pick(
    #[prop(into)] label: String,
    name: &'static str,
    value: RwSignal<String>,
    #[prop(into)] options: Signal<Vec<(String, String)>>,
    #[prop(optional)] fault: Option<RwSignal<Option<Fault>>>,
) -> impl IntoView {
    let id = fresh_id(name);
    let blank = RwSignal::new(None);
    let wrong = wrong_for(fault.unwrap_or(blank), name);
    let note = format!("{id}-note");
    view! {
        <div class="field" data-bad=move || wrong.get().is_some().to_string()>
            <label for=id.clone()>{label}</label>
            <select id=id name=name prop:value=move || { options.track(); value.get() } on:change=move |ev| value.set(event_target_value(&ev)) aria-describedby=note.clone()>
                <For each=move || options.get() key=|o| o.clone() let:o>
                    <option value=o.0.clone() selected=move || value.get() == o.0>{o.1.clone()}</option>
                </For>
            </select>
            <p id=note class="wrong">{move || wrong.get()}</p>
        </div>
    }
}

#[component]
pub fn Wrong(fault: RwSignal<Option<Fault>>) -> impl IntoView {
    let shown = move || fault.with(|f| f.as_ref().filter(|f| f.fields.is_empty()).map(|f| f.message.clone()));
    view! { <div aria-live="polite">{move || shown().map(|m| view! { <p class="alert">{m}</p> })}</div> }
}
