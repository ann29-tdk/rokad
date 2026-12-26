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
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct Route {
    pub place: Place,
    pub month: Option<Month>,
    pub year: Option<i32>,
}

impl Route {
    pub const fn to(place: Place) -> Route {
        Route { place, month: None, year: None }
    }

    pub const fn month(place: Place, month: Option<Month>) -> Route {
        Route { place, month, year: None }
    }

    pub fn year(year: i32) -> Route {
        Route { place: Place::Year, month: None, year: Some(year) }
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
            "year" => Route { place: Place::Year, month: None, year: rest.parse().ok().filter(|y| (1970..=2199).contains(y)) },
            "account" => Route::to(Place::Account),
            "join" => Route::to(Place::Join),
            "signin" => Route::to(Place::SignIn),
            "forgot" => Route::to(Place::Forgot),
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
        };
        write!(f, "#{name}")?;
        if let Some(m) = self.month {
            write!(f, "-{m}")?;
        }
        if let Some(y) = self.year {
            write!(f, "-{y}")?;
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
        ] {
            assert_eq!(Route::read(&r.to_string()), r);
        }
        assert_eq!(Route::read(""), Route::to(Place::Month));
        assert_eq!(Route::read("#nonsense-1"), Route::to(Place::Month));
        assert_eq!(Route::read("#month-2026-99"), Route::to(Place::Month));
        assert_eq!(Route::read("#year-abc"), Route::to(Place::Year));
    }
}
