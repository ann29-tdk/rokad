use serde::{Deserialize, Serialize};
use std::ops::{Add, Neg, Sub};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, PartialOrd, Ord, Hash, Serialize, Deserialize)]
#[serde(transparent)]
pub struct Paise(pub i64);

pub const MAX: Paise = Paise(99_999_999_900);

impl Add for Paise {
    type Output = Paise;
    fn add(self, other: Paise) -> Paise {
        Paise(self.0 + other.0)
    }
}

impl Sub for Paise {
    type Output = Paise;
    fn sub(self, other: Paise) -> Paise {
        Paise(self.0 - other.0)
    }
}

impl Neg for Paise {
    type Output = Paise;
    fn neg(self) -> Paise {
        Paise(-self.0)
    }
}

impl std::iter::Sum for Paise {
    fn sum<I: Iterator<Item = Paise>>(all: I) -> Paise {
        Paise(all.map(|p| p.0).sum())
    }
}

impl Paise {
    pub fn rupees(n: i64) -> Paise {
        Paise(n * 100)
    }

    pub fn is_zero(self) -> bool {
        self.0 == 0
    }

    pub fn abs(self) -> Paise {
        Paise(self.0.abs())
    }

    pub fn share(self, of: Paise) -> f64 {
        if of.0 <= 0 { 0.0 } else { self.0 as f64 / of.0 as f64 }
    }

    pub fn bare(self) -> String {
        let whole = grouped(self.0.unsigned_abs() / 100);
        let part = self.0.unsigned_abs() % 100;
        let sign = if self.0 < 0 { "\u{2212}" } else { "" };
        if part == 0 { format!("{sign}{whole}") } else { format!("{sign}{whole}.{part:02}") }
    }

    pub fn show(self) -> String {
        let bare = self.bare();
        match bare.strip_prefix('\u{2212}') {
            Some(rest) => format!("\u{2212}₹{rest}"),
            None => format!("₹{bare}"),
        }
    }

    pub fn whole(self) -> String {
        let floor = Paise(self.0.div_euclid(100) * 100);
        floor.show()
    }

    pub fn field(self) -> String {
        let (whole, part) = (self.0 / 100, self.0 % 100);
        if part == 0 { whole.to_string() } else { format!("{whole}.{part:02}") }
    }

    pub fn parse(text: &str) -> Option<Paise> {
        let mut text = text.trim().to_lowercase();
        for mark in ["₹", "rs.", "rs", "inr"] {
            if let Some(rest) = text.strip_prefix(mark) {
                text = rest.trim().to_string();
                break;
            }
        }
        let mut scale = 100.0;
        for (mark, times) in [("k", 1_000.0), ("lakh", 100_000.0), ("l", 100_000.0)] {
            if let Some(rest) = text.strip_suffix(mark) {
                text = rest.trim().to_string();
                scale *= times;
                break;
            }
        }
        text.retain(|c| c != ',' && c != ' ');
        let (whole, part) = text.split_once('.').unwrap_or((&text, ""));
        let digits = |s: &str| s.bytes().all(|b| b.is_ascii_digit());
        if (whole.is_empty() && part.is_empty()) || !digits(whole) || !digits(part) || whole.len() > 12 || part.len() > 3 {
            return None;
        }
        if scale == 100.0 && part.len() > 2 {
            return None;
        }
        let value: f64 = format!("0{whole}.{part}0").parse().ok()?;
        let paise = (value * scale).round() as i64;
        (paise > 0 && paise <= MAX.0).then_some(Paise(paise))
    }
}

pub fn grouped(n: u64) -> String {
    let digits = n.to_string();
    if digits.len() <= 3 {
        return digits;
    }
    let (head, tail) = digits.split_at(digits.len() - 3);
    let mut out = String::new();
    for (i, c) in head.chars().enumerate() {
        if i > 0 && (head.len() - i).is_multiple_of(2) {
            out.push(',');
        }
        out.push(c);
    }
    format!("{out},{tail}")
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    #[test]
    fn groups_the_indian_way() {
        for (n, want) in [(0, "0"), (999, "999"), (1000, "1,000"), (34000, "34,000"), (100000, "1,00,000"), (1234567, "12,34,567"), (999999999, "99,99,99,999")]
        {
            assert_eq!(grouped(n), want);
        }
    }

    #[test]
    fn shows_rupees() {
        assert_eq!(Paise(1421200).show(), "₹14,212");
        assert_eq!(Paise(26450).show(), "₹264.50");
        assert_eq!(Paise(5).show(), "₹0.05");
        assert_eq!(Paise(-230000).show(), "\u{2212}₹2,300");
        assert_eq!(Paise(94799).whole(), "₹947");
        assert_eq!(Paise(26450).field(), "264.50");
        assert_eq!(Paise(26400).field(), "264");
    }

    #[test]
    fn reads_what_people_type() {
        for (text, want) in [
            ("240", 24000),
            ("1,250", 125000),
            ("₹ 99.5", 9950),
            ("Rs. 12.05", 1205),
            ("1.5k", 150000),
            ("2K", 200000),
            ("1.25 lakh", 12500000),
            (".5", 50),
            ("999999999", 99_999_999_900),
        ] {
            assert_eq!(Paise::parse(text), Some(Paise(want)), "{text}");
        }
        for text in ["", "0", "-5", "abc", "1.234", "1..2", "1000000000", "9999999999999", "५००", "1e5", "₹"] {
            assert_eq!(Paise::parse(text), None, "{text}");
        }
    }

    proptest! {
        #[test]
        fn field_reads_back(n in 1i64..=MAX.0) {
            prop_assert_eq!(Paise::parse(&Paise(n).field()), Some(Paise(n)));
            prop_assert_eq!(Paise::parse(&Paise(n).show()), Some(Paise(n)));
        }

        #[test]
        fn never_panics(text in "\\PC*") {
            let _ = Paise::parse(&text);
        }

        #[test]
        fn grouping_only_adds_commas(n in any::<u64>()) {
            prop_assert_eq!(grouped(n).replace(',', ""), n.to_string());
        }
    }
}
