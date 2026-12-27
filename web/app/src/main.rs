mod net;
mod pages;
mod passkey;
mod route;
mod state;
mod ui;

use leptos::mount::mount_to;
use leptos::prelude::*;
use wasm_bindgen::JsCast;

fn main() {
    std::panic::set_hook(Box::new(|info| leptos::logging::error!("{info}")));
    let root = document().get_element_by_id("app").expect("the page has no #app");
    root.set_inner_html("");
    mount_to(root.unchecked_into(), pages::App).forget();
}
