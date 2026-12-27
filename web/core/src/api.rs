use crate::date::{Date, Month};
use crate::money::Paise;
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Kind {
    #[default]
    Spend,
    Income,
    Save,
    Withdraw,
}

impl Kind {
    pub fn adds(self) -> bool {
        matches!(self, Kind::Income | Kind::Withdraw)
    }

    pub fn code(self) -> &'static str {
        match self {
            Kind::Spend => "spend",
            Kind::Income => "income",
            Kind::Save => "save",
            Kind::Withdraw => "withdraw",
        }
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum PaidBy {
    #[default]
    Upi,
    Cash,
    Card,
    Bank,
}

impl PaidBy {
    pub const ALL: [PaidBy; 4] = [PaidBy::Upi, PaidBy::Cash, PaidBy::Card, PaidBy::Bank];

    pub fn label(self) -> &'static str {
        match self {
            PaidBy::Upi => "UPI",
            PaidBy::Cash => "Cash",
            PaidBy::Card => "Card",
            PaidBy::Bank => "Bank",
        }
    }

    pub fn code(self) -> &'static str {
        match self {
            PaidBy::Upi => "upi",
            PaidBy::Cash => "cash",
            PaidBy::Card => "card",
            PaidBy::Bank => "bank",
        }
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Phase {
    Past,
    #[default]
    Current,
    Future,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum BillState {
    Paid,
    Skipped,
    Due,
    Late,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct User {
    pub id: String,
    pub email: String,
    pub name: String,
    pub payday: u8,
    pub theme: String,
    pub notices: bool,
    pub sample: bool,
    pub expires_at: Option<i64>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Entered {
    pub user: Option<User>,
    pub second: Option<String>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Device {
    pub id: String,
    pub device: String,
    pub place: String,
    pub since: i64,
    pub seen: i64,
    pub here: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Devices {
    pub devices: Vec<Device>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Passkey {
    pub id: String,
    pub name: String,
    pub synced: bool,
    pub created_at: i64,
    pub used_at: Option<i64>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Security {
    pub app: bool,
    pub backup_codes: u32,
    pub passkeys: Vec<Passkey>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct AppSetup {
    pub ticket: String,
    pub secret: String,
    pub address: String,
    pub expires_at: i64,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Spares {
    pub codes: Vec<String>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Scan {
    pub key: String,
    pub code: String,
    pub number: u32,
    pub expires_at: i64,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ScanStep {
    #[default]
    Waiting,
    Seen,
    Approved,
    Refused,
    Gone,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct ScanState {
    pub state: ScanStep,
    pub user: Option<User>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct ScanAsk {
    pub device: String,
    pub place: String,
    pub choices: Vec<u32>,
    pub expires_at: i64,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct ScanAnswer {
    pub allowed: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Start {
    pub user: Option<User>,
    pub signups: bool,
    pub samples: bool,
    pub verify_email: bool,
    pub mail: bool,
    pub version: String,
    pub today: Date,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Ticket {
    pub user: Option<User>,
    pub ticket: Option<String>,
    pub email: String,
    pub expires_at: i64,
    pub resend_at: i64,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Salary {
    pub gross: Paise,
    pub pf: Paise,
    pub tax: Paise,
    pub other: Paise,
    pub employer_pf: Paise,
    pub in_hand: Paise,
    pub source: String,
    pub from: Option<Month>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct CategoryLine {
    pub id: Option<String>,
    pub name: String,
    pub slot: u8,
    pub limit: Paise,
    pub spent: Paise,
    pub count: u32,
    pub archived: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct BillLine {
    pub id: String,
    pub name: String,
    pub amount: Paise,
    pub date: Date,
    pub state: BillState,
    pub kind: Kind,
    pub category_id: Option<String>,
    pub goal_id: Option<String>,
    pub entry_id: Option<String>,
    pub auto: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct DayLine {
    pub date: Date,
    pub kind: Kind,
    pub category_id: Option<String>,
    pub amount: Paise,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Earlier {
    pub month: Month,
    pub spent: Paise,
    pub spent_then: Paise,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct MonthSummary {
    pub month: Month,
    pub start: Date,
    pub end: Date,
    pub today: Date,
    pub phase: Phase,
    pub days: i64,
    pub day: i64,
    pub days_left: i64,
    pub salary: Salary,
    pub income: Paise,
    pub withdrawn: Paise,
    pub available: Paise,
    pub spent: Paise,
    pub saved: Paise,
    pub due: Paise,
    pub left: Paise,
    pub per_day: Paise,
    pub count: u32,
    pub categories: Vec<CategoryLine>,
    pub bills: Vec<BillLine>,
    pub daily: Vec<DayLine>,
    pub earlier: Option<Earlier>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct YearMonth {
    pub month: Month,
    pub phase: Phase,
    pub in_hand: Paise,
    pub extra: Paise,
    pub spent: Paise,
    pub saved: Paise,
    pub left: Paise,
    pub categories: Vec<CategoryLine>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct YearSummary {
    pub year: i32,
    pub start: Date,
    pub end: Date,
    pub months: Vec<YearMonth>,
    pub in_hand: Paise,
    pub extra: Paise,
    pub spent: Paise,
    pub saved: Paise,
    pub left: Paise,
    pub gross: Paise,
    pub pf: Paise,
    pub employer_pf: Paise,
    pub tax: Paise,
    pub categories: Vec<CategoryLine>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Entry {
    pub id: String,
    pub kind: Kind,
    pub amount: Paise,
    pub date: Date,
    pub note: String,
    pub category_id: Option<String>,
    pub goal_id: Option<String>,
    pub bill_id: Option<String>,
    pub bill_month: Option<Month>,
    pub paid_by: PaidBy,
    pub created_at: i64,
    pub left_after: Option<Paise>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize)]
pub struct Page {
    pub entries: Vec<Entry>,
    pub next: Option<String>,
    pub count: u32,
    pub out: Paise,
    #[serde(rename = "in")]
    pub came: Paise,
    pub saved: Paise,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Category {
    pub id: String,
    pub name: String,
    pub slot: u8,
    pub limit: Paise,
    pub archived: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Categories {
    pub categories: Vec<Category>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Slip {
    pub month: Month,
    pub once: bool,
    pub gross: Paise,
    pub pf: Paise,
    pub tax: Paise,
    pub tax_feb: Paise,
    pub other: Paise,
    pub employer_pf: Paise,
}

impl Slip {
    pub fn in_hand(&self) -> Paise {
        self.gross - self.pf - self.tax - self.other
    }
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Slips {
    pub slips: Vec<Slip>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Bill {
    pub id: String,
    pub name: String,
    pub amount: Paise,
    pub day: u8,
    pub category_id: Option<String>,
    pub goal_id: Option<String>,
    pub paid_by: PaidBy,
    pub auto: bool,
    pub from: Month,
    pub until: Option<Month>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Bills {
    pub bills: Vec<Bill>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Goal {
    pub id: String,
    pub name: String,
    pub target: Paise,
    pub opening: Paise,
    pub by: Option<Month>,
    pub closed: bool,
    #[serde(default)]
    pub balance: Paise,
    #[serde(default)]
    pub pace: Paise,
    #[serde(default)]
    pub reached: bool,
    #[serde(default)]
    pub eta: Option<Month>,
    #[serde(default)]
    pub needed: Paise,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Provident {
    pub total: Paise,
    pub monthly: Paise,
    pub since: Option<Month>,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Goals {
    pub goals: Vec<Goal>,
    pub put_away: Paise,
    pub pf: Provident,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Word {
    pub text: String,
    pub category_id: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize)]
pub struct Words {
    pub learned: Vec<Word>,
    pub common: Vec<Word>,
}

impl Words {
    pub fn guess(&self, note: &str) -> Option<String> {
        fn text(w: &Word) -> &str {
            &w.text
        }
        crate::guess::best(note, &self.learned, text).or_else(|| crate::guess::best(note, &self.common, text)).map(|w| w.category_id.clone())
    }
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct PreviewRow {
    pub line: u32,
    pub date: Date,
    pub note: String,
    pub raw: String,
    pub kind: Kind,
    pub amount: Paise,
    pub category_id: Option<String>,
    pub paid_by: PaidBy,
    pub duplicate: bool,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Skipped {
    pub line: u32,
    pub reason: String,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Preview {
    pub rows: Vec<PreviewRow>,
    pub skipped: Vec<Skipped>,
    pub out: Paise,
    #[serde(rename = "in")]
    pub came: Paise,
}

#[derive(Clone, Debug, PartialEq, Deserialize)]
pub struct Added {
    pub added: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize)]
pub struct Fault {
    pub code: String,
    pub message: String,
    #[serde(default)]
    pub fields: BTreeMap<String, String>,
    #[serde(default)]
    pub wait: u32,
    #[serde(skip)]
    pub status: u16,
}

#[derive(Deserialize)]
pub struct FaultBody {
    pub error: Fault,
}

impl Fault {
    pub fn offline() -> Fault {
        Fault { code: "offline".into(), message: "The server is not answering. Check your connection and try again.".into(), ..Fault::default() }
    }

    pub fn field(&self, name: &str) -> Option<String> {
        self.fields.get(name).cloned()
    }

    pub fn is_signed_out(&self) -> bool {
        self.status == 401 && self.code == "signed_out"
    }

    pub fn told(&self) -> String {
        self.fields.values().next().unwrap_or(&self.message).clone()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_server_answers() {
        let month: MonthSummary = serde_json::from_str(include_str!("../../../fixtures/month.json")).unwrap();
        let parts: Paise = month.categories.iter().map(|c| c.spent).sum();
        assert_eq!(parts, month.spent);
        let year: YearSummary = serde_json::from_str(include_str!("../../../fixtures/year.json")).unwrap();
        assert_eq!(year.months.len(), 12);
        let page: Page = serde_json::from_str(include_str!("../../../fixtures/entries.json")).unwrap();
        assert!(page.count as usize >= page.entries.len() && page.entries[0].left_after.is_some());
        let goals: Goals = serde_json::from_str(include_str!("../../../fixtures/goals.json")).unwrap();
        assert_eq!(goals.goals.iter().map(|g| g.balance).sum::<Paise>(), goals.put_away);
        let bills: Bills = serde_json::from_str(include_str!("../../../fixtures/bills.json")).unwrap();
        assert!(!bills.bills.is_empty());
        let slips: Slips = serde_json::from_str(include_str!("../../../fixtures/slips.json")).unwrap();
        assert_eq!(slips.slips[1].in_hand(), Paise::rupees(38000));
        let fault: FaultBody = serde_json::from_str(r#"{"error":{"code":"invalid","message":"x","fields":{"amount":"y"}}}"#).unwrap();
        assert_eq!(fault.error.field("amount"), Some("y".into()));
    }

    #[test]
    fn a_fault_says_the_most_useful_thing_it_knows() {
        assert_eq!(Fault::offline().told(), "The server is not answering. Check your connection and try again.");
        let fields = [("note".to_string(), "Keep it under 120 letters.".to_string())].into();
        let fault = Fault { code: "invalid".into(), message: "Check the marked fields.".into(), fields, ..Fault::default() };
        assert_eq!(fault.told(), "Keep it under 120 letters.");
        assert!(!fault.is_signed_out());
        assert!(Fault { code: "signed_out".into(), status: 401, ..Fault::default() }.is_signed_out());
        assert!(!Fault { code: "wrong_password".into(), status: 401, ..Fault::default() }.is_signed_out());
    }

    #[test]
    fn learned_words_win() {
        let word = |text: &str, id: &str| Word { text: text.into(), category_id: id.into() };
        let words = Words { learned: vec![word("sharma tea", "fun")], common: vec![word("tea", "food"), word("bus", "travel")] };
        assert_eq!(words.guess("Sharma tea stall"), Some("fun".into()));
        assert_eq!(words.guess("tea"), Some("food".into()));
        assert_eq!(words.guess("nothing here"), None);
    }
}
