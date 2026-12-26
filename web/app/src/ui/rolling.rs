use leptos::prelude::*;
use rokad_core::say::{Bit, plain};

#[component]
pub fn Rolling(#[prop(into)] text: Signal<String>) -> impl IntoView {
    let size = Memo::new(move |_| text.with(|t| t.chars().count()));
    view! {
        <span class="roll" aria-hidden="true">
            <For each=move || (0..size.get()).rev() key=|i| *i let:i>
                {
                    let now = Memo::new(move |_| text.with(|t| t.chars().rev().nth(i)).unwrap_or(' '));
                    let digit = Memo::new(move |old: Option<&(bool, u32)>| match now.get().to_digit(10) {
                        Some(d) => (true, d),
                        None => (false, old.map_or(0, |o| o.1)),
                    });
                    let is_digit = Memo::new(move |_| digit.get().0);
                    move || {
                        if is_digit.get() {
                            view! {
                                <span class="reel">
                                    <u>{move || digit.get().1.to_string()}</u>
                                    <span style=("--n", move || digit.get().1.to_string())>{(0..10).map(|d| view! { <i>{d}</i> }).collect_view()}</span>
                                </span>
                            }
                                .into_any()
                        } else {
                            view! { <b>{move || now.get().to_string()}</b> }.into_any()
                        }
                    }
                }
            </For>
        </span>
    }
}

#[component]
pub fn Headline(#[prop(into)] bits: Signal<Vec<Bit>>, #[prop(optional)] small: bool) -> impl IntoView {
    let shape = Memo::new(move |_| bits.with(|all| all.iter().map(|b| matches!(b, Bit::Money(_))).collect::<Vec<_>>()));
    view! {
        <h1 class="say" class:small=small>
            <span class="hush">{move || bits.with(|b| plain(b))}</span>
            <span aria-hidden="true">
                {move || {
                    shape
                        .get()
                        .into_iter()
                        .enumerate()
                        .map(|(i, money)| {
                            let part = Signal::derive(move || {
                                bits.with(|b| match b.get(i) {
                                    Some(Bit::Money(p)) => p.whole(),
                                    Some(Bit::Text(t)) => t.clone(),
                                    None => String::new(),
                                })
                            });
                            if money { view! { <Rolling text=part /> }.into_any() } else { view! { <span>{move || part.get()}</span> }.into_any() }
                        })
                        .collect_view()
                }}
            </span>
        </h1>
    }
}
