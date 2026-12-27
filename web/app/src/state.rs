use crate::net::{self, Body};
use crate::route::{Place, Route};
use leptos::prelude::*;
use leptos::task::spawn_local;
use rokad_core::api::*;
use rokad_core::date::{Date, Month};
use serde::de::DeserializeOwned;
use std::collections::{HashMap, HashSet};
use std::hash::Hash;
use std::sync::Arc;
use std::time::Duration;
use wasm_bindgen::prelude::*;

struct Item<V> {
    epoch: u32,
    value: Option<Arc<V>>,
    fault: Option<Fault>,
}

pub struct Cache<K: 'static, V: 'static> {
    items: RwSignal<HashMap<K, Item<V>>>,
    busy: StoredValue<HashSet<K>>,
    epoch: RwSignal<u32>,
    path: fn(&K) -> String,
}

impl<K, V> Clone for Cache<K, V> {
    fn clone(&self) -> Self {
        *self
    }
}

impl<K, V> Copy for Cache<K, V> {}

impl<K, V> Cache<K, V>
where
    K: Clone + Eq + Hash + Send + Sync + 'static,
    V: DeserializeOwned + PartialEq + Send + Sync + 'static,
{
    fn new(epoch: RwSignal<u32>, path: fn(&K) -> String) -> Self {
        Cache { items: RwSignal::new(HashMap::new()), busy: StoredValue::new(HashSet::new()), epoch, path }
    }

    pub fn get(self, key: K) -> Option<Arc<V>> {
        let epoch = self.epoch.get();
        let (value, fresh) = self.items.with(|m| m.get(&key).map_or((None, false), |i| (i.value.clone(), i.epoch == epoch)));
        if !fresh {
            self.load(key, epoch);
        }
        value
    }

    pub fn fault(self, key: &K) -> Option<Fault> {
        self.items.with(|m| m.get(key).filter(|i| i.value.is_none()).and_then(|i| i.fault.clone()))
    }

    pub fn warm(self, key: K) {
        let epoch = self.epoch.get_untracked();
        if !self.items.with_untracked(|m| m.get(&key).is_some_and(|i| i.epoch == epoch)) {
            self.load(key, epoch);
        }
    }

    fn load(self, key: K, epoch: u32) {
        if !self.busy.try_update_value(|b| b.insert(key.clone())).unwrap_or(false) {
            return;
        }
        spawn_local(async move {
            let reply = net::get::<V>(&(self.path)(&key)).await;
            self.busy.update_value(|b| {
                b.remove(&key);
            });
            if reply.as_ref().is_err_and(|f| f.status == 401) {
                expect_app().signed_out();
                return;
            }
            self.items.update(|m| {
                let old = m.remove(&key).and_then(|i| i.value);
                let item = match reply {
                    Ok(v) => Item { epoch, value: Some(old.filter(|o| **o == v).unwrap_or_else(|| Arc::new(v))), fault: None },
                    Err(f) => Item { epoch, value: old, fault: Some(f) },
                };
                m.insert(key, item);
            });
        });
    }

    fn clear(self) {
        self.items.set(HashMap::new());
    }
}

thread_local! {
    static APP: std::cell::Cell<Option<App>> = const { std::cell::Cell::new(None) };
}

pub fn expect_app() -> App {
    APP.with(std::cell::Cell::get).expect("the app has not started")
}

#[derive(Clone, Debug, PartialEq)]
pub enum Sheet {
    NewEntry { kind: Kind, goal: Option<String> },
    EditEntry(Entry),
    Bill(BillLine, Month),
    Slip { month: Month, once: bool },
    EditBill(Option<Bill>),
    EditGoal(Option<Goal>),
    Category(Option<Category>),
    Statement,
    Password,
    AppOn,
    AppOff,
    NewSpares,
    NewPasskey,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Undo {
    Remove(String),
    Restore(String),
}

#[derive(Clone, Debug, PartialEq)]
pub struct Toast {
    pub text: String,
    pub undo: Option<Undo>,
    pub id: u32,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Filter {
    pub text: String,
    pub kind: Option<Kind>,
    pub category: Option<String>,
    pub paid_by: Option<PaidBy>,
}

impl Filter {
    pub fn is_off(&self) -> bool {
        *self == Filter::default()
    }
}

#[derive(Clone, Copy)]
pub struct App {
    pub start: RwSignal<Option<Start>>,
    pub failed: RwSignal<Option<Fault>>,
    pub user: RwSignal<Option<User>>,
    pub route: RwSignal<Route>,
    pub today: RwSignal<Date>,
    pub sheet: RwSignal<Option<Sheet>>,
    pub toast: RwSignal<Option<Toast>>,
    pub filter: RwSignal<Filter>,
    pub deal: RwSignal<bool>,
    pub opening: RwSignal<bool>,
    epoch: RwSignal<u32>,
    pub months: Cache<Month, MonthSummary>,
    pub entries: Cache<Month, Page>,
    pub years: Cache<i32, YearSummary>,
    pub categories: Cache<(), Categories>,
    pub goals: Cache<(), Goals>,
    pub bills: Cache<(), Bills>,
    pub slips: Cache<(), Slips>,
    pub words: Cache<(), Words>,
    pub security: Cache<(), Security>,
    pub devices: Cache<(), Devices>,
}

fn address() -> Route {
    Route::read(&window().location().hash().unwrap_or_default())
}

pub const ENTRIES_SHOWN: usize = 500;
const MINUTE: f64 = 60_000.0;

impl App {
    pub fn launch() -> App {
        let epoch = RwSignal::new(1);
        let app = App {
            start: RwSignal::new(None),
            failed: RwSignal::new(None),
            user: RwSignal::new(None),
            route: RwSignal::new(address()),
            today: RwSignal::new(Date { y: 2026, m: 12, d: 1 }),
            sheet: RwSignal::new(None),
            toast: RwSignal::new(None),
            filter: RwSignal::new(Filter::default()),
            deal: RwSignal::new(true),
            opening: RwSignal::new(false),
            epoch,
            months: Cache::new(epoch, |m| format!("/api/months/{m}")),
            entries: Cache::new(epoch, |m| format!("/api/entries?month={m}&limit={ENTRIES_SHOWN}")),
            years: Cache::new(epoch, |y| format!("/api/years/{y}")),
            categories: Cache::new(epoch, |()| "/api/categories".into()),
            goals: Cache::new(epoch, |()| "/api/goals".into()),
            bills: Cache::new(epoch, |()| "/api/bills".into()),
            slips: Cache::new(epoch, |()| "/api/slips".into()),
            words: Cache::new(epoch, |()| "/api/words".into()),
            security: Cache::new(epoch, |()| "/api/security".into()),
            devices: Cache::new(epoch, |()| "/api/devices".into()),
        };
        APP.with(|a| a.set(Some(app)));
        window_event_listener(leptos::ev::hashchange, move |_| app.travel(address()));
        window_event_listener(leptos::ev::visibilitychange, move |_| {
            if !document().hidden() {
                app.recheck();
            }
        });
        app.begin();
        app
    }

    pub fn begin(self) {
        self.failed.set(None);
        spawn_local(async move {
            match net::get::<Start>("/api/start").await {
                Ok(s) => {
                    self.today.set(s.today);
                    let user = s.user.clone();
                    self.start.set(Some(s));
                    if let Some(u) = user {
                        self.enter(u, false);
                    }
                }
                Err(f) => self.failed.set(Some(f)),
            }
        });
    }

    fn recheck(self) {
        if self.user.with_untracked(Option::is_none) {
            return;
        }
        spawn_local(async move {
            if let Ok(s) = net::get::<Start>("/api/start").await {
                if s.user.is_none() {
                    self.signed_out();
                } else if s.today != self.today.get_untracked() {
                    self.today.set(s.today);
                    self.changed();
                }
            }
        });
    }

    fn travel(self, next: Route) {
        if next == self.route.get_untracked() {
            return;
        }
        if net::silence() > MINUTE {
            self.recheck();
        }
        let same = next.place == self.route.get_untracked().place;
        let go = move || {
            self.route.set(address());
            if !same {
                window().scroll_to_with_x_and_y(0.0, 0.0);
            }
        };
        if same { go() } else { smoothly(go) }
    }

    pub fn go(self, to: Route) {
        let _ = window().location().set_hash(&to.to_string());
    }

    pub fn payday(self) -> u8 {
        self.user.with(|u| u.as_ref().map_or(1, |u| u.payday))
    }

    pub fn this_month(self) -> Month {
        Month::of(self.today.get(), self.payday())
    }

    pub fn viewing(self) -> Month {
        self.route.get().month.unwrap_or_else(|| self.this_month())
    }

    pub fn at(self, place: Place, month: Month) -> Route {
        Route::month(place, (month != self.this_month()).then_some(month))
    }

    pub fn changed(self) {
        self.epoch.update(|e| *e += 1);
    }

    pub fn enter(self, user: User, opened: bool) {
        let payday = user.payday;
        set_theme(&user.theme);
        self.user.set(Some(user));
        self.deal.set(true);
        self.opening.set(opened && moving() && self.route.get_untracked().place != Place::Scan);
        if !self.route.get_untracked().inside() {
            self.route.set(Route::to(Place::Month));
            self.go(Route::to(Place::Month));
        }
        let month = Month::of(self.today.get_untracked(), payday);
        self.months.warm(month);
        self.entries.warm(month);
        self.categories.warm(());
        self.words.warm(());
        set_timeout(
            move || {
                if self.user.with_untracked(Option::is_some) {
                    self.months.warm(month.plus(-1));
                    self.goals.warm(());
                    self.slips.warm(());
                    self.bills.warm(());
                    self.years.warm(month.year());
                }
            },
            Duration::from_millis(900),
        );
    }

    pub fn signed_out(self) {
        if self.user.with_untracked(Option::is_none) {
            return;
        }
        let out = Route::to(Place::SignIn);
        if self.route.get_untracked().place != Place::Scan {
            self.route.set(out);
            self.go(out);
        }
        self.user.set(None);
        self.sheet.set(None);
        self.filter.set(Filter::default());
        self.months.clear();
        self.entries.clear();
        self.years.clear();
        self.categories.clear();
        self.goals.clear();
        self.bills.clear();
        self.slips.clear();
        self.words.clear();
        self.security.clear();
        self.devices.clear();
        set_theme("system");
    }

    pub fn say(self, text: impl Into<String>) {
        self.tell(text.into(), None);
    }

    pub fn say_undo(self, text: impl Into<String>, undo: Undo) {
        self.tell(text.into(), Some(undo));
    }

    pub fn undo(self, undo: Undo) {
        self.toast.set(None);
        let (method, path) = match undo {
            Undo::Remove(id) => ("DELETE", format!("/api/entries/{id}")),
            Undo::Restore(id) => ("POST", format!("/api/entries/{id}/restore")),
        };
        spawn_local(async move {
            match net::text(method, &path, Body::None, None).await {
                Ok(_) => {
                    self.changed();
                    self.say("Undone.");
                }
                Err(f) => self.trouble(&f),
            }
        });
    }

    pub fn trouble(self, fault: &Fault) {
        if fault.is_signed_out() {
            self.signed_out();
        } else {
            self.say(fault.told());
        }
    }

    fn tell(self, text: String, undo: Option<Undo>) {
        let id = self.toast.with_untracked(|t| t.as_ref().map_or(0, |t| t.id)) + 1;
        let stay = if undo.is_some() { 9 } else { 5 };
        self.toast.set(Some(Toast { text, undo, id }));
        set_timeout(
            move || {
                if self.toast.with_untracked(|t| t.as_ref().is_some_and(|t| t.id == id)) {
                    self.toast.set(None);
                }
            },
            Duration::from_secs(stay),
        );
    }

    pub fn category(self, id: Option<&str>) -> Option<Category> {
        let id = id?;
        self.categories.get(())?.categories.iter().find(|c| c.id == id).cloned()
    }

    pub fn active(self) -> Vec<Category> {
        self.categories.get(()).map(|c| c.categories.iter().filter(|c| !c.archived).cloned().collect()).unwrap_or_default()
    }
}

#[derive(Clone, Copy)]
pub struct Deed {
    pub busy: RwSignal<bool>,
    pub fault: RwSignal<Option<Fault>>,
    aloud: bool,
}

impl Deed {
    pub fn new() -> Deed {
        Deed { busy: RwSignal::new(false), fault: RwSignal::new(None), aloud: false }
    }

    pub fn aloud() -> Deed {
        Deed { aloud: true, ..Deed::new() }
    }

    pub fn run<T: DeserializeOwned + 'static>(self, method: &'static str, path: String, body: Body, done: impl FnOnce(T) + 'static) {
        self.run_once(method, path, body, None, done);
    }

    pub fn run_once<T: DeserializeOwned + 'static>(self, method: &'static str, path: String, body: Body, key: Option<String>, done: impl FnOnce(T) + 'static) {
        let work = async move {
            let text = net::text(method, &path, body, key.as_deref()).await?;
            serde_json::from_str::<T>(if text.is_empty() { "null" } else { &text }).map_err(|_| Fault::offline())
        };
        self.follow(work, done);
    }

    pub fn follow<T: 'static>(self, work: impl Future<Output = Result<T, Fault>> + 'static, done: impl FnOnce(T) + 'static) {
        if self.busy.get_untracked() {
            return;
        }
        self.busy.set(true);
        self.fault.set(None);
        spawn_local(async move {
            let reply = work.await;
            let _ = self.busy.try_set(false);
            match reply {
                Ok(v) => done(v),
                Err(f) => {
                    let closed = self.fault.try_set(Some(f.clone())).is_some();
                    if closed || self.aloud || f.is_signed_out() {
                        expect_app().trouble(&f);
                    }
                }
            }
        });
    }
}

pub fn matches_media(query: &str) -> bool {
    window().match_media(query).ok().flatten().is_some_and(|m| m.matches())
}

pub fn moving() -> bool {
    !matches_media("(prefers-reduced-motion: reduce)")
}

pub fn set_theme(theme: &str) {
    if let Some(root) = document().document_element() {
        let _ = match theme {
            "light" | "dark" => root.set_attribute("data-theme", theme),
            _ => root.remove_attribute("data-theme"),
        };
    }
}

fn smoothly(change: impl Fn() + 'static) {
    let doc: JsValue = document().into();
    let start = js_sys::Reflect::get(&doc, &"startViewTransition".into()).ok().and_then(|f| f.dyn_into::<js_sys::Function>().ok());
    match start {
        Some(start) if moving() && !document().hidden() => {
            let run = Closure::once_into_js(move || {
                change();
                wasm_bindgen_futures::future_to_promise(async {
                    leptos::task::tick().await;
                    Ok(JsValue::UNDEFINED)
                })
            });
            let Ok(view) = start.call1(&doc, &run) else { return };
            for part in ["ready", "finished", "updateCallbackDone"] {
                if let Some(p) = js_sys::Reflect::get(&view, &part.into()).ok().and_then(|p| p.dyn_into::<js_sys::Promise>().ok()) {
                    spawn_local(async move {
                        let _ = wasm_bindgen_futures::JsFuture::from(p).await;
                    });
                }
            }
        }
        _ => change(),
    }
}
