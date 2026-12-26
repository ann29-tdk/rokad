use crate::api::PaidBy;
use crate::date::{Date, Month, month_number, weekday_number};
use crate::money::Paise;

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Quick {
    pub amount: Option<Paise>,
    pub note: String,
    pub date: Option<Date>,
    pub paid_by: Option<PaidBy>,
    pub income: bool,
}

const JOINERS: [&str; 5] = ["on", "by", "via", "in", "last"];

fn method(word: &str) -> Option<PaidBy> {
    Some(match word {
        "cash" => PaidBy::Cash,
        "card" => PaidBy::Card,
        "bank" | "netbanking" => PaidBy::Bank,
        "upi" | "gpay" | "phonepe" | "paytm" | "bhim" => PaidBy::Upi,
        _ => return None,
    })
}

fn day_number(word: &str) -> Option<u8> {
    let digits = ["st", "nd", "rd", "th"].iter().find_map(|s| word.strip_suffix(s)).unwrap_or(word);
    digits.parse().ok().filter(|d| (1..=31).contains(d) && digits.len() <= 2)
}

fn recent(today: Date, m: u8, d: u8) -> Option<Date> {
    [today.y + 1, today.y, today.y - 1].into_iter().filter_map(|y| Date::new(y, m, d)).find(|date| date.since(today) <= 31)
}

fn date_at(words: &[String], i: usize, today: Date) -> Option<(Date, usize)> {
    let word = words[i].as_str();
    match word {
        "today" => return Some((today, 1)),
        "yesterday" => return Some((today.plus(-1), 1)),
        _ => {}
    }
    let joined = i > 0 && matches!(words[i - 1].as_str(), "on" | "last");
    if let Some(day) = weekday_number(word)
        && (joined || word.ends_with("day"))
    {
        let back = (i64::from(today.weekday()) - i64::from(day)).rem_euclid(7);
        return Some((today.plus(-if back == 0 && joined { 7 } else { back }), 1));
    }
    let next = words.get(i + 1).map(String::as_str);
    if let (Some(d), Some(m)) = (day_number(word), next.and_then(month_number)) {
        return recent(today, m, d).map(|date| (date, 2));
    }
    if let (Some(m), Some(d)) = (month_number(word), next.and_then(day_number)) {
        return recent(today, m, d).map(|date| (date, 2));
    }
    let suffixed = word.ends_with(char::is_alphabetic);
    if let Some(d) = day_number(word)
        && (suffixed || joined)
    {
        let this = today.month();
        let date = Date::new(this.y, this.m, d).filter(|date| *date <= today).or_else(|| {
            let Month { y, m } = this.plus(-1);
            Date::new(y, m, d)
        });
        return date.map(|date| (date, 1));
    }
    None
}

pub fn read(text: &str, today: Date) -> Quick {
    let mut out = Quick::default();
    let text = text.trim();
    let text = match text.strip_prefix('+') {
        Some(rest) => {
            out.income = true;
            rest
        }
        None => text,
    };
    let shown: Vec<&str> = text.split_whitespace().collect();
    let words: Vec<String> = shown.iter().map(|w| w.trim_matches(|c: char| c == ',' || c == '.' || c == '!').to_lowercase()).collect();
    let mut used = vec![false; words.len()];
    let mut i = 0;
    while i < words.len() {
        if out.date.is_none()
            && let Some((date, n)) = date_at(&words, i, today)
        {
            out.date = Some(date);
            used[i..i + n].fill(true);
            if i > 0 && matches!(words[i - 1].as_str(), "on" | "last") {
                used[i - 1] = true;
            }
            i += n;
            continue;
        }
        i += 1;
    }
    let last = (0..words.len()).rev().find(|&i| !used[i]);
    for i in 0..words.len() {
        let led = i > 0 && matches!(words[i - 1].as_str(), "by" | "via" | "in") && !used[i - 1];
        if !used[i]
            && (Some(i) == last || led)
            && words.len() > 1
            && let Some(m) = method(&words[i])
        {
            out.paid_by = Some(m);
            used[i] = true;
            if led {
                used[i - 1] = true;
            }
            break;
        }
    }
    let money: Vec<(usize, usize, Paise, bool)> = (0..words.len())
        .filter(|&i| !used[i])
        .filter_map(|i| {
            let word = words[i].as_str();
            if matches!(word, "₹" | "rs" | "inr") && i + 1 < words.len() && !used[i + 1] {
                return Paise::parse(&words[i + 1]).map(|p| (i, 2, p, true));
            }
            let marked = word.starts_with(['₹']) || word.starts_with("rs") || word.ends_with('k');
            let numeric = word.contains(|c: char| c.is_ascii_digit());
            numeric.then(|| Paise::parse(word)).flatten().map(|p| (i, 1, p, marked))
        })
        .collect();
    let first_free = (0..words.len()).find(|&i| !used[i]);
    let last_free = (0..words.len()).rev().find(|&i| !used[i]);
    let pick = money
        .iter()
        .find(|c| c.3)
        .or_else(|| {
            let ends: Vec<_> = money.iter().filter(|c| Some(c.0) == first_free || Some(c.0) == last_free).collect();
            ends.into_iter().max_by_key(|c| c.2)
        })
        .or_else(|| money.iter().max_by_key(|c| c.2));
    if let Some(&(at, n, amount, _)) = pick {
        out.amount = Some(amount);
        used[at..at + n].fill(true);
    }
    while let Some(i) = (0..words.len()).rev().find(|&i| !used[i]) {
        if JOINERS.contains(&words[i].as_str()) && used[i..].iter().skip(1).any(|u| *u) {
            used[i] = true;
        } else {
            break;
        }
    }
    let mut note: Vec<&str> = (0..words.len()).filter(|&i| !used[i]).map(|i| shown[i]).collect();
    if note.first().is_some_and(|w| w.eq_ignore_ascii_case("for") || w.eq_ignore_ascii_case("on")) && note.len() > 1 {
        note.remove(0);
    }
    let mut letters = note.join(" ").chars().collect::<Vec<_>>();
    letters.truncate(120);
    if let Some(first) = letters.first_mut()
        && first.is_ascii_lowercase()
    {
        *first = first.to_ascii_uppercase();
    }
    out.note = letters.into_iter().collect();
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    fn today() -> Date {
        "2026-12-26".parse().unwrap()
    }

    fn told(text: &str) -> String {
        let q = read(text, today());
        let amount = q.amount.map_or("?".into(), |a| a.show());
        let date = q.date.map_or(String::new(), |d| format!(" {d}"));
        let paid = q.paid_by.map_or(String::new(), |p| format!(" {}", p.label()));
        format!("{}{amount} [{}]{date}{paid}", if q.income { "+" } else { "" }, q.note)
    }

    #[test]
    fn reads_everyday_lines() {
        for (text, want) in [
            ("240 dinner at the mess", "₹240 [Dinner at the mess]"),
            ("dinner 240", "₹240 [Dinner]"),
            ("chai 20 cash", "₹20 [Chai] Cash"),
            ("1200 petrol yesterday", "₹1,200 [Petrol] 2026-12-25"),
            ("8,500 rent on 1st", "₹8,500 [Rent] 2026-12-01"),
            ("rent 8500 1 dec by bank", "₹8,500 [Rent] 2026-12-01 Bank"),
            ("+1200 exam duty", "+₹1,200 [Exam duty]"),
            ("1.5k groceries", "₹1,500 [Groceries]"),
            ("₹ 350 haircut", "₹350 [Haircut]"),
            ("Rs 99.50 milk", "₹99.50 [Milk]"),
            ("2 chai 40", "₹40 [2 chai]"),
            ("shirt 2 pcs ₹900", "₹900 [Shirt 2 pcs]"),
            ("bus to Pune 380 on friday", "₹380 [Bus to Pune] 2026-12-25"),
            ("480 film on saturday", "₹480 [Film] 2026-12-19"),
            ("lunch 180 via gpay", "₹180 [Lunch] UPI"),
            ("500 gift card", "₹500 [Gift] Card"),
            ("card for mummy 120", "₹120 [Card for mummy]"),
            ("300 for auto", "₹300 [Auto]"),
            ("240", "₹240 []"),
            ("dinner", "? [Dinner]"),
            ("", "? []"),
            ("5 jan 200 cake", "₹200 [Cake] 2027-01-05"),
            ("28 feb 200 cake", "₹200 [Cake] 2026-02-28"),
            ("on 30 lunch 100", "₹100 [Lunch] 2026-11-30"),
            ("चाय 20", "₹20 [चाय]"),
            ("may trip deposit 2000", "₹2,000 [May trip deposit]"),
        ] {
            assert_eq!(told(text), want, "{text}");
        }
    }

    proptest! {
        #[test]
        fn never_panics(text in "\\PC{0,60}") {
            let q = read(&text, today());
            prop_assert!(q.note.chars().count() <= 120);
        }

        #[test]
        fn finds_amount_and_note(amount in 32i64..99999, word in "[b-ln-rt-z][a-z]{6,9}") {
            let q = read(&format!("{amount} {word}"), today());
            prop_assert_eq!(q.amount, Some(Paise::rupees(amount)));
            prop_assert_eq!(q.note.to_lowercase(), word.clone());
            let q = read(&format!("{word} {amount}"), today());
            prop_assert_eq!(q.amount, Some(Paise::rupees(amount)));
        }

        #[test]
        fn dates_are_real_and_recent(text in "[0-9a-z ]{0,30}") {
            if let Some(d) = read(&text, today()).date {
                prop_assert!(d.since(today()) <= 31 && today().since(d) <= 731);
            }
        }
    }
}
