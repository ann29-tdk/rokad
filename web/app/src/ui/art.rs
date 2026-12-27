use leptos::prelude::*;

macro_rules! art {
    ($($name:ident = $file:literal),* $(,)?) => {
        $(pub const $name: &str = include_str!(concat!("../../art/", $file, ".svg"));)*
    };
}

art! {
    BUS = "bus", WHEEL = "wheel", ROAD = "road", STONE = "stone", FLAG = "flag", HILLS = "cover-hills", MIDDLE = "cover-mid", NEAR = "cover-near",
    GULLAK = "gullak", COIN = "coin", BOOK = "book", SLIP = "slip", CAME = "came", BROKEN = "broken",
    LOCK = "lock", THUMB = "thumb", SCAN = "scan", APP_CODE = "appcode", KEYS = "keys", PHONE = "phone", LAPTOP = "laptop", TABLET = "tablet", TOKEN = "token",
    C0 = "c0", C1 = "c1", C2 = "c2", C3 = "c3", C4 = "c4", C5 = "c5", C6 = "c6", C7 = "c7", C8 = "c8",
}

const BY_SLOT: [&str; 9] = [C0, C1, C2, C3, C4, C5, C6, C7, C8];

#[component]
pub fn Art(svg: &'static str) -> impl IntoView {
    view! { <span class="art" aria-hidden="true" inner_html=svg></span> }
}

#[component]
pub fn CategoryArt(#[prop(into)] hue: Signal<u8>) -> impl IntoView {
    view! { <span class="art" aria-hidden="true" data-slot=move || hue.get().to_string() inner_html=move || BY_SLOT[hue.get() as usize % 9]></span> }
}

#[component]
pub fn Coach() -> impl IntoView {
    view! {
        <Art svg=BUS />
        <span class="wheel a"><Art svg=WHEEL /></span>
        <span class="wheel b"><Art svg=WHEEL /></span>
    }
}

#[component]
pub fn Icon(name: &'static str) -> impl IntoView {
    let path = match name {
        "back" => "M14.5 5 8 12l6.500 7",
        "next" => "M9.500 5 16 12l-6.500 7",
        "close" => "M6 6l12 12M18 6 6 18",
        "add" => "M12 5v14M5 12h14",
        "month" => "M3 7h18v10H3zM15 7v10M6 20h12",
        "book" => "M12 6.500C9 4.500 6 4.500 3 5.500v13c3-1 6-1 9 1 3-2 6-2 9-1v-13c-3-1-6-1-9 1zM12 6.500v13",
        "pot" => "M9 7q0-3 3-3t3 3M12 7c5 0 8.500 3 8.500 7 0 3-2 5-4.500 6H8c-2.500-1-4.500-3-4.500-6 0-4 3.500-7 8.500-7zM9.500 10.500h5",
        _ => "M6 3h12v18l-2-1.500-2 1.500-2-1.500-2 1.500-2-1.500L6 21zM9 8h6M9 12h6M9 16h3",
    };
    view! { <svg viewBox="0 0 24 24" aria-hidden="true"><path d=path></path></svg> }
}
