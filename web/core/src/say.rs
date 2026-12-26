use crate::api::{BillState, MonthSummary, Phase, YearSummary};
use crate::money::Paise;

#[derive(Clone, Debug, PartialEq)]
pub enum Bit {
    Text(String),
    Money(Paise),
}

fn text(s: impl Into<String>) -> Bit {
    Bit::Text(s.into())
}

pub fn plain(bits: &[Bit]) -> String {
    bits.iter()
        .map(|b| match b {
            Bit::Text(t) => t.clone(),
            Bit::Money(p) => p.whole(),
        })
        .collect()
}

pub fn is_blank(m: &MonthSummary) -> bool {
    m.salary.source == "none" && m.available.is_zero() && m.count == 0
}

pub fn month_headline(m: &MonthSummary) -> Vec<Bit> {
    let name = m.month.name();
    if is_blank(m) {
        return vec![text(format!("Add your salary to lay out {name}."))];
    }
    let left = m.left;
    match m.phase {
        Phase::Current if left.0 < 0 => vec![Bit::Money(-left), text(" over what came in this month.")],
        Phase::Current if left.0 < 100 => vec![text("Nothing left till payday.")],
        Phase::Current if m.days_left == 1 => vec![Bit::Money(left), text(" left, and payday is tomorrow.")],
        Phase::Current => vec![Bit::Money(left), text(" left till payday. That is "), Bit::Money(m.per_day), text(" a day.")],
        Phase::Past if left.0 < 0 => vec![text(format!("{name} ended ")), Bit::Money(-left), text(" over.")],
        Phase::Past if left.0 < 100 => vec![text(format!("{name} closed with nothing left over."))],
        Phase::Past => vec![text(format!("{name} closed with ")), Bit::Money(left), text(" left over.")],
        Phase::Future => vec![text(format!("{name} starts with ")), Bit::Money(m.available), text(".")],
    }
}

fn joined(names: &[&str]) -> String {
    match names {
        [] => String::new(),
        [one] => (*one).to_string(),
        [one, two] => format!("{one} and {two}"),
        many => format!("{} bills", many.len()),
    }
}

pub fn month_detail(m: &MonthSummary) -> String {
    if is_blank(m) {
        return "Copy the numbers from your offer letter or payslip. It takes a minute.".into();
    }
    let mut out = Vec::new();
    let waiting: Vec<&str> = m.bills.iter().filter(|b| matches!(b.state, BillState::Due | BillState::Late)).map(|b| b.name.as_str()).collect();
    match m.phase {
        Phase::Current => {
            out.push(match m.days_left {
                1 => "Last day of this salary.".to_string(),
                n => format!("{n} days to go, counting today."),
            });
            if m.due.0 > 0 {
                out.push(format!("{} is set aside for {}.", m.due.show(), joined(&waiting)));
            }
        }
        Phase::Past => {
            out.push(if m.saved.0 > 0 {
                format!("You spent {} and saved {}.", m.spent.show(), m.saved.show())
            } else {
                format!("You spent {}.", m.spent.show())
            });
        }
        Phase::Future => {
            if m.due.0 > 0 {
                out.push(format!("{} is already spoken for by {}.", m.due.show(), joined(&waiting)));
            }
        }
    }
    if let Some(e) = &m.earlier {
        let gap = m.spent - e.spent_then;
        if gap.abs().0 >= 5000 {
            let side = if gap.0 > 0 { "more" } else { "less" };
            let than = if m.phase == Phase::Past { format!("than in {}", e.month.name()) } else { format!("than by this day in {}", e.month.name()) };
            out.push(format!("You have spent {} {side} {than}.", gap.abs().whole()));
        }
    }
    out.join(" ")
}

pub fn year_title(year: i32) -> String {
    format!("{year}-{:02}", (year + 1).rem_euclid(100))
}

pub fn year_headline(y: &YearSummary) -> Vec<Bit> {
    let came = y.in_hand + y.extra;
    let kept = came - y.spent;
    if came.is_zero() && y.spent.is_zero() {
        return vec![text(format!("Nothing is written down for {} yet.", year_title(y.year)))];
    }
    if kept.0 < 0 {
        return vec![text("You spent "), Bit::Money(-kept), text(" more than came in.")];
    }
    vec![text("You kept "), Bit::Money(kept), text(" of "), Bit::Money(came), text(".")]
}

#[cfg(test)]
mod tests {
    use super::*;

    fn month() -> MonthSummary {
        serde_json::from_str(include_str!("../../../fixtures/month.json")).unwrap()
    }

    fn said(m: &MonthSummary) -> String {
        plain(&month_headline(m))
    }

    #[test]
    fn speaks_about_this_month() {
        let mut m = month();
        m.left = Paise::rupees(14212);
        m.per_day = Paise(94746);
        assert_eq!(said(&m), "₹14,212 left till payday. That is ₹947 a day.");
        m.days_left = 1;
        assert_eq!(said(&m), "₹14,212 left, and payday is tomorrow.");
        m.left = Paise(40);
        assert_eq!(said(&m), "Nothing left till payday.");
        m.left = Paise::rupees(-2300);
        assert_eq!(said(&m), "₹2,300 over what came in this month.");
    }

    #[test]
    fn speaks_about_other_months() {
        let mut m = month();
        m.phase = Phase::Past;
        m.left = Paise::rupees(4138);
        assert_eq!(said(&m), "December closed with ₹4,138 left over.");
        m.left = Paise(0);
        assert_eq!(said(&m), "December closed with nothing left over.");
        m.left = Paise::rupees(-5);
        assert_eq!(said(&m), "December ended ₹5 over.");
        m.phase = Phase::Future;
        m.available = Paise::rupees(34000);
        assert_eq!(said(&m), "December starts with ₹34,000.");
        m.salary.source = "none".into();
        m.available = Paise(0);
        m.count = 0;
        assert_eq!(said(&m), "Add your salary to lay out December.");
    }

    #[test]
    fn explains_the_month() {
        let mut m = month();
        m.days_left = 15;
        m.spent = Paise::rupees(1000);
        m.earlier = Some(crate::api::Earlier { month: m.month.plus(-1), spent: Paise::rupees(9000), spent_then: Paise::rupees(2860) });
        let waiting: Vec<_> = m.bills.iter().filter(|b| matches!(b.state, BillState::Due | BillState::Late)).cloned().collect();
        assert!(!waiting.is_empty());
        let text = month_detail(&m);
        assert!(
            text.starts_with("15 days to go, counting today. ")
                && text.contains("is set aside for")
                && text.ends_with("You have spent ₹1,860 less than by this day in November."),
            "{text}"
        );
        assert!(!text.contains(['\u{2014}', ';']), "{text}");
    }

    #[test]
    fn speaks_about_the_year() {
        let mut y: YearSummary = serde_json::from_str(include_str!("../../../fixtures/year.json")).unwrap();
        (y.in_hand, y.extra, y.spent) = (Paise::rupees(212000), Paise::rupees(2400), Paise::rupees(160000));
        assert_eq!(plain(&year_headline(&y)), "You kept ₹54,400 of ₹2,14,400.");
        y.spent = Paise::rupees(215000);
        assert_eq!(plain(&year_headline(&y)), "You spent ₹600 more than came in.");
        assert_eq!(year_title(1999), "1999-00");
        assert_eq!(year_title(2026), "2026-27");
    }
}
