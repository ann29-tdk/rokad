use rokad_core::date::Month;
use std::fmt;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Place {
    Month,
    Passbook,
    Plan,
    Savings,
    Year,
    Account,
    Join,
    SignIn,
    Forgot,
    Scan,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct Code([u8; 26]);

impl Code {
    fn read(text: &str) -> Option<Code> {
        let letters: [u8; 26] = text.as_bytes().try_into().ok()?;
        letters.iter().all(|b| b.is_ascii_lowercase() || b.is_ascii_digit()).then_some(Code(letters))
    }
}

impl fmt::Display for Code {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str(std::str::from_utf8(&self.0).unwrap_or_default())
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct Route {
    pub place: Place,
    pub month: Option<Month>,
    pub year: Option<i32>,
    pub code: Option<Code>,
}

impl Route {
    pub const fn to(place: Place) -> Route {
        Route { place, month: None, year: None, code: None }
    }

    pub const fn month(place: Place, month: Option<Month>) -> Route {
        Route { place, month, year: None, code: None }
    }

    pub fn year(year: i32) -> Route {
        Route { year: Some(year), ..Route::to(Place::Year) }
    }

    pub fn inside(self) -> bool {
        !matches!(self.place, Place::Join | Place::SignIn | Place::Forgot)
    }

    pub fn read(hash: &str) -> Route {
        let hash = hash.trim_start_matches('#');
        let (name, rest) = hash.split_once('-').unwrap_or((hash, ""));
        match name {
            "passbook" => Route::month(Place::Passbook, rest.parse().ok()),
            "plan" => Route::to(Place::Plan),
            "savings" => Route::to(Place::Savings),
            "year" => Route { year: rest.parse().ok().filter(|y| (1970..=2199).contains(y)), ..Route::to(Place::Year) },
            "account" => Route::to(Place::Account),
            "join" => Route::to(Place::Join),
            "signin" => Route::to(Place::SignIn),
            "forgot" => Route::to(Place::Forgot),
            "scan" => Route { code: Code::read(rest), ..Route::to(Place::Scan) },
            _ => Route::month(Place::Month, rest.parse().ok()),
        }
    }
}

impl fmt::Display for Route {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        let name = match self.place {
            Place::Month => "month",
            Place::Passbook => "passbook",
            Place::Plan => "plan",
            Place::Savings => "savings",
            Place::Year => "year",
            Place::Account => "account",
            Place::Join => "join",
            Place::SignIn => "signin",
            Place::Forgot => "forgot",
            Place::Scan => "scan",
        };
        write!(f, "#{name}")?;
        if let Some(m) = self.month {
            write!(f, "-{m}")?;
        }
        if let Some(y) = self.year {
            write!(f, "-{y}")?;
        }
        if let Some(c) = self.code {
            write!(f, "-{c}")?;
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn addresses_read_back() {
        let month = Some(Month { y: 2026, m: 11 });
        for r in [
            Route::to(Place::Month),
            Route::month(Place::Month, month),
            Route::month(Place::Passbook, month),
            Route::year(2025),
            Route::to(Place::Year),
            Route::to(Place::Plan),
            Route::to(Place::SignIn),
            Route::to(Place::Account),
            Route { code: Code::read("abcdefghijklmnopqrstuv2345"), ..Route::to(Place::Scan) },
        ] {
            assert_eq!(Route::read(&r.to_string()), r);
        }
        assert_eq!(Route::read(""), Route::to(Place::Month));
        assert_eq!(Route::read("#nonsense-1"), Route::to(Place::Month));
        assert_eq!(Route::read("#month-2026-99"), Route::to(Place::Month));
        assert_eq!(Route::read("#year-abc"), Route::to(Place::Year));
        for bad in ["#scan", "#scan-", "#scan-short", "#scan-ABCDEFGHIJKLMNOPQRSTUV2345", "#scan-abcdefghijklmnopqrstuv234\u{e9}"] {
            assert_eq!(Route::read(bad), Route::to(Place::Scan));
        }
        assert!(Route::read("#scan-abcdefghijklmnopqrstuv2345").code.is_some());
    }
}
