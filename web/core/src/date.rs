use serde::{Deserialize, Deserializer, Serialize, Serializer, de::Error};
use std::fmt;
use std::str::FromStr;

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct Date {
    pub y: i32,
    pub m: u8,
    pub d: u8,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct Month {
    pub y: i32,
    pub m: u8,
}

const MONTHS: [&str; 12] = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const DAYS: [&str; 7] = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

fn leap(y: i32) -> bool {
    (y % 4 == 0 && y % 100 != 0) || y % 400 == 0
}

pub fn month_name(m: u8) -> &'static str {
    MONTHS[(m as usize + 11) % 12]
}

pub fn month_number(text: &str) -> Option<u8> {
    let text = text.to_lowercase();
    if text.len() < 3 {
        return None;
    }
    MONTHS.iter().position(|m| m.to_lowercase() == text || m[..3].to_lowercase() == text || (text == "sept" && m.starts_with("Sept"))).map(|i| i as u8 + 1)
}

pub fn weekday_number(text: &str) -> Option<u8> {
    let text = text.to_lowercase();
    if text.len() < 3 {
        return None;
    }
    DAYS.iter().position(|d| d.to_lowercase() == text || d[..3].to_lowercase() == text).map(|i| i as u8)
}

impl Month {
    pub fn plus(self, n: i32) -> Month {
        let all = self.y * 12 + i32::from(self.m) - 1 + n;
        Month { y: all.div_euclid(12), m: all.rem_euclid(12) as u8 + 1 }
    }

    pub fn since(self, other: Month) -> i32 {
        (self.y - other.y) * 12 + i32::from(self.m) - i32::from(other.m)
    }

    pub fn days(self) -> u8 {
        match self.m {
            2 if leap(self.y) => 29,
            2 => 28,
            4 | 6 | 9 | 11 => 30,
            _ => 31,
        }
    }

    pub fn name(self) -> &'static str {
        month_name(self.m)
    }

    pub fn title(self) -> String {
        format!("{} {}", self.name(), self.y)
    }

    pub fn of(date: Date, payday: u8) -> Month {
        let month = Month { y: date.y, m: date.m };
        if date.d < payday { month.plus(-1) } else { month }
    }

    pub fn year(self) -> i32 {
        if self.m < 4 { self.y - 1 } else { self.y }
    }
}

impl Date {
    pub fn new(y: i32, m: u8, d: u8) -> Option<Date> {
        let ok = (1900..=2300).contains(&y) && (1..=12).contains(&m) && d >= 1 && d <= Month { y, m }.days();
        ok.then_some(Date { y, m, d })
    }

    pub fn number(self) -> i64 {
        let y = i64::from(self.y) - i64::from(self.m <= 2);
        let era = y.div_euclid(400);
        let yoe = y.rem_euclid(400);
        let mp = (i64::from(self.m) + 9) % 12;
        let doy = (153 * mp + 2) / 5 + i64::from(self.d) - 1;
        era * 146_097 + yoe * 365 + yoe / 4 - yoe / 100 + doy - 719_468
    }

    pub fn from_number(n: i64) -> Date {
        let z = n + 719_468;
        let era = z.div_euclid(146_097);
        let doe = z.rem_euclid(146_097);
        let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
        let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
        let mp = (5 * doy + 2) / 153;
        let m = if mp < 10 { mp + 3 } else { mp - 9 };
        Date { y: (yoe + era * 400 + i64::from(m <= 2)) as i32, m: m as u8, d: (doy - (153 * mp + 2) / 5 + 1) as u8 }
    }

    pub fn plus(self, days: i64) -> Date {
        Date::from_number(self.number() + days)
    }

    pub fn since(self, other: Date) -> i64 {
        self.number() - other.number()
    }

    pub fn weekday(self) -> u8 {
        (self.number() + 3).rem_euclid(7) as u8
    }

    pub fn weekday_name(self) -> &'static str {
        DAYS[self.weekday() as usize]
    }

    pub fn month(self) -> Month {
        Month { y: self.y, m: self.m }
    }

    pub fn long(self) -> String {
        format!("{} {}", self.d, month_name(self.m))
    }

    pub fn full(self) -> String {
        format!("{} {} {}", self.d, month_name(self.m), self.y)
    }

    pub fn near(self, today: Date) -> String {
        match today.since(self) {
            0 => "today".into(),
            1 => "yesterday".into(),
            -1 => "tomorrow".into(),
            _ if today.y == self.y => self.long(),
            _ => self.full(),
        }
    }
}

impl fmt::Display for Date {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "{:04}-{:02}-{:02}", self.y, self.m, self.d)
    }
}

impl fmt::Display for Month {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "{:04}-{:02}", self.y, self.m)
    }
}

impl FromStr for Date {
    type Err = ();
    fn from_str(s: &str) -> Result<Date, ()> {
        let mut parts = s.split('-');
        let (y, m, d) = (parts.next(), parts.next(), parts.next());
        if parts.next().is_some() || s.len() != 10 {
            return Err(());
        }
        let read = |p: Option<&str>| p.and_then(|p| p.parse::<i32>().ok()).ok_or(());
        Date::new(read(y)?, u8::try_from(read(m)?).map_err(|_| ())?, u8::try_from(read(d)?).map_err(|_| ())?).ok_or(())
    }
}

impl FromStr for Month {
    type Err = ();
    fn from_str(s: &str) -> Result<Month, ()> {
        let date: Date = format!("{s}-01").parse()?;
        Ok(date.month())
    }
}

macro_rules! as_text {
    ($t:ty) => {
        impl Serialize for $t {
            fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
                s.collect_str(self)
            }
        }

        impl<'de> Deserialize<'de> for $t {
            fn deserialize<D: Deserializer<'de>>(d: D) -> Result<$t, D::Error> {
                let text = String::deserialize(d)?;
                text.parse().map_err(|_| D::Error::custom("not a date"))
            }
        }
    };
}

as_text!(Date);
as_text!(Month);

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    fn date(s: &str) -> Date {
        s.parse().unwrap()
    }

    #[test]
    fn knows_the_calendar() {
        assert_eq!(date("1970-01-01").number(), 0);
        assert_eq!(date("2026-12-26").weekday_name(), "Saturday");
        assert_eq!(date("2026-12-31").plus(1), date("2027-01-01"));
        assert_eq!(date("2028-03-01").plus(-1), date("2028-02-29"));
        assert_eq!(date("2027-01-05").since(date("2026-12-26")), 10);
        assert_eq!(Month { y: 2027, m: 1 }.plus(-1).title(), "December 2026");
        assert_eq!(Month { y: 2027, m: 3 }.year(), 2026);
        assert_eq!(Month { y: 2027, m: 4 }.year(), 2027);
    }

    #[test]
    fn refuses_bad_text() {
        for bad in ["", "2026-13-01", "2026-02-29", "2026-1-1", "26-12-2026", "2026-12-01x", "2026-12"] {
            assert!(bad.parse::<Date>().is_err(), "{bad}");
        }
        for bad in ["", "2026", "2026-13", "2026-1", "2026-12-01"] {
            assert!(bad.parse::<Month>().is_err(), "{bad}");
        }
    }

    #[test]
    fn month_starts_on_payday() {
        assert_eq!(Month::of(date("2026-12-06"), 7), Month { y: 2026, m: 11 });
        assert_eq!(Month::of(date("2026-12-07"), 7), Month { y: 2026, m: 12 });
        assert_eq!(Month::of(date("2027-01-01"), 28), Month { y: 2026, m: 12 });
    }

    #[test]
    fn speaks_plainly() {
        let today = date("2026-12-26");
        assert_eq!(date("2026-12-26").near(today), "today");
        assert_eq!(date("2026-12-25").near(today), "yesterday");
        assert_eq!(date("2026-12-14").near(today), "14 December");
        assert_eq!(date("2025-12-14").near(today), "14 December 2025");
    }

    proptest! {
        #[test]
        fn numbers_read_back(n in -20_000i64..120_000) {
            let d = Date::from_number(n);
            prop_assert_eq!(d.number(), n);
            prop_assert!(Date::new(d.y, d.m, d.d).is_some());
            prop_assert_eq!(d.to_string().parse::<Date>(), Ok(d));
        }

        #[test]
        fn months_add_and_subtract(n in -500i32..500, y in 2000i32..2100, m in 1u8..=12) {
            let from = Month { y, m };
            prop_assert_eq!(from.plus(n).since(from), n);
            prop_assert_eq!(from.plus(n).plus(-n), from);
        }
    }
}
