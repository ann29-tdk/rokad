use crate::api::{Kind, MonthSummary};
use crate::date::Date;
use crate::money::Paise;

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub enum Pile {
    Spent(u8),
    Saved,
    Due,
    Left,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Order {
    Category,
    Day,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Part {
    pub pile: Pile,
    pub amount: Paise,
    pub days: Vec<(Date, Paise)>,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Note {
    pub key: u32,
    pub pile: Pile,
    pub at: usize,
    pub date: Option<Date>,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Tray {
    pub unit: Paise,
    pub notes: Vec<Note>,
    pub last: f64,
    next: u32,
}

pub const PER_ROW: usize = 10;
const MOST: i64 = 100;
const UNITS: [i64; 11] = [10, 50, 100, 200, 500, 1000, 2000, 5000, 10_000, 20_000, 50_000];

pub fn unit_for(total: Paise) -> Paise {
    UNITS.iter().map(|&u| Paise::rupees(u)).find(|u| total.0 <= u.0 * MOST).unwrap_or(Paise((total.0 / MOST / 10_000_000 + 1) * 10_000_000))
}

pub fn parts(m: &MonthSummary) -> Vec<Part> {
    let mut out = Vec::new();
    for c in &m.categories {
        let days = m.daily.iter().filter(|d| d.kind == Kind::Spend && d.category_id == c.id).map(|d| (d.date, d.amount)).collect();
        out.push(Part { pile: Pile::Spent(c.slot), amount: c.spent, days });
    }
    let days = m.daily.iter().filter(|d| d.kind == Kind::Save).map(|d| (d.date, d.amount)).collect();
    out.push(Part { pile: Pile::Saved, amount: m.saved, days });
    out.push(Part { pile: Pile::Due, amount: m.due, days: vec![] });
    out.push(Part { pile: Pile::Left, amount: m.left.max(Paise(0)), days: vec![] });
    out
}

fn shares(parts: &[Part], unit: Paise, count: usize) -> Vec<usize> {
    let mut out: Vec<usize> = parts.iter().map(|p| (p.amount.0 / unit.0) as usize).collect();
    let mut rest: Vec<(i64, usize)> = parts.iter().enumerate().map(|(i, p)| (p.amount.0 % unit.0, i)).filter(|r| r.0 > 0).collect();
    rest.sort_by(|a, b| b.0.cmp(&a.0).then(a.1.cmp(&b.1)));
    let mut spare = count.saturating_sub(out.iter().sum());
    for (_, i) in rest {
        if spare == 0 {
            break;
        }
        out[i] += 1;
        spare -= 1;
    }
    out
}

fn dated(part: &Part, n: usize, of: usize) -> Option<Date> {
    let want = (n as f64 + 0.5) / of as f64 * part.amount.0 as f64;
    let mut so_far = 0.0;
    for (date, amount) in &part.days {
        so_far += amount.0 as f64;
        if so_far >= want {
            return Some(*date);
        }
    }
    part.days.last().map(|d| d.0)
}

impl Tray {
    pub fn arrange(&mut self, parts: &[Part], order: Order) {
        let total: Paise = parts.iter().map(|p| p.amount).sum();
        let unit = unit_for(total);
        if unit != self.unit {
            self.notes.clear();
        }
        self.unit = unit;
        let count = ((total.0 + unit.0 - 1) / unit.0) as usize;
        let odd = total.0 % unit.0;
        self.last = if odd == 0 { 1.0 } else { odd as f64 / unit.0 as f64 };
        let mut wanted: Vec<(usize, Pile, Option<Date>)> = Vec::with_capacity(count);
        for (i, (part, n)) in parts.iter().zip(shares(parts, unit, count)).enumerate() {
            wanted.extend((0..n).map(|k| (i, part.pile, dated(part, k, n))));
        }
        let mut old = std::mem::take(&mut self.notes);
        let mut keys: Vec<Option<u32>> = vec![None; wanted.len()];
        for (slot, (_, pile, _)) in keys.iter_mut().zip(&wanted) {
            if let Some(i) = old.iter().position(|n| n.pile == *pile) {
                *slot = Some(old.remove(i).key);
            }
        }
        for slot in keys.iter_mut().filter(|k| k.is_none()) {
            *slot = Some(if old.is_empty() {
                self.next += 1;
                self.next
            } else {
                old.remove(0).key
            });
        }
        let mut sorted: Vec<usize> = (0..wanted.len()).collect();
        if order == Order::Day {
            sorted.sort_by_key(|&i| {
                let (part, pile, date) = wanted[i];
                let group = match pile {
                    Pile::Spent(_) | Pile::Saved => 0,
                    Pile::Due => 1,
                    Pile::Left => 2,
                };
                (group, date, part, i)
            });
        }
        let mut place = vec![0; wanted.len()];
        for (at, i) in sorted.into_iter().enumerate() {
            place[i] = at;
        }
        self.notes = wanted.iter().zip(keys).zip(place).map(|((&(_, pile, date), key), at)| Note { key: key.unwrap_or_default(), pile, at, date }).collect();
        self.notes.sort_by_key(|n| n.key);
    }

    pub fn rows(&self) -> usize {
        self.notes.len().div_ceil(PER_ROW).max(1)
    }

    pub fn count(&self, pile: Pile) -> usize {
        self.notes.iter().filter(|n| n.pile == pile).count()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;
    use std::collections::BTreeSet;

    fn part(pile: Pile, rupees: i64) -> Part {
        let day = |d| Date { y: 2026, m: 12, d };
        let days = match pile {
            Pile::Due | Pile::Left => vec![],
            _ => vec![(day(3), Paise::rupees(rupees / 2)), (day(9), Paise::rupees(rupees - rupees / 2))],
        };
        Part { pile, amount: Paise::rupees(rupees), days }
    }

    fn month(food: i64) -> Vec<Part> {
        vec![
            part(Pile::Spent(1), 8500),
            part(Pile::Spent(2), food),
            part(Pile::Saved, 1000),
            part(Pile::Due, 939),
            part(Pile::Left, 34300 - 8500 - 1000 - 939 - food),
        ]
    }

    #[test]
    fn picks_a_note_size() {
        for (rupees, unit) in
            [(500, 10), (900, 10), (1001, 50), (34000, 500), (50000, 500), (50001, 1000), (180000, 2000), (900000, 10000), (99_999_999, 1_000_000)]
        {
            assert_eq!(unit_for(Paise::rupees(rupees)), Paise::rupees(unit), "{rupees}");
        }
    }

    #[test]
    fn lays_out_a_month() {
        let mut tray = Tray::default();
        tray.arrange(&month(3920), Order::Category);
        assert_eq!((tray.notes.len(), tray.rows(), tray.unit), (69, 7, Paise::rupees(500)));
        assert!((tray.last - 0.6).abs() < 1e-9);
        assert_eq!(
            [tray.count(Pile::Spent(1)), tray.count(Pile::Spent(2)), tray.count(Pile::Saved), tray.count(Pile::Due), tray.count(Pile::Left)],
            [17, 8, 2, 2, 40]
        );
    }

    #[test]
    fn spending_moves_notes_from_the_pile() {
        let mut tray = Tray::default();
        tray.arrange(&month(3920), Order::Category);
        let before = tray.clone();
        tray.arrange(&month(4920), Order::Category);
        let changed: Vec<_> = tray.notes.iter().filter(|n| before.notes.iter().any(|b| b.key == n.key && b.pile != n.pile)).collect();
        assert_eq!(changed.len(), 2);
        assert!(changed.iter().all(|n| n.pile == Pile::Spent(2)));
        assert_eq!(tray.notes.iter().map(|n| n.key).collect::<Vec<_>>(), before.notes.iter().map(|n| n.key).collect::<Vec<_>>());
    }

    #[test]
    fn sorting_by_day_keeps_every_note() {
        let mut tray = Tray::default();
        tray.arrange(&month(3920), Order::Category);
        let before = tray.clone();
        tray.arrange(&month(3920), Order::Day);
        assert!(tray.notes.iter().zip(&before.notes).all(|(a, b)| a.key == b.key && a.pile == b.pile));
        let mut sorted = tray.notes.clone();
        sorted.sort_by_key(|n| n.at);
        let dates: Vec<_> = sorted.iter().filter_map(|n| n.date).collect();
        assert!(dates.is_sorted() && !dates.is_empty());
        assert_eq!(sorted.last().map(|n| n.pile), Some(Pile::Left));
        assert_ne!(tray.notes.iter().map(|n| n.at).collect::<Vec<_>>(), before.notes.iter().map(|n| n.at).collect::<Vec<_>>());
    }

    #[test]
    fn nothing_to_show() {
        let mut tray = Tray::default();
        tray.arrange(&[part(Pile::Left, 0)], Order::Category);
        assert!(tray.notes.is_empty());
        assert_eq!(tray.rows(), 1);
    }

    proptest! {
        #[test]
        fn always_adds_up(amounts in proptest::collection::vec(0i64..20_000_000, 1..12), by_day in any::<bool>()) {
            let parts: Vec<Part> = amounts.iter().enumerate().map(|(i, &a)| Part { pile: if i < 9 { Pile::Spent(i as u8) } else { [Pile::Saved, Pile::Due, Pile::Left][i - 9] }, amount: Paise(a), days: vec![] }).collect();
            let total: i64 = amounts.iter().sum();
            let mut tray = Tray::default();
            tray.arrange(&parts, if by_day { Order::Day } else { Order::Category });
            let n = tray.notes.len();
            prop_assert!(n <= 100);
            let shown = if n == 0 { 0.0 } else { (n as f64 - 1.0 + tray.last) * tray.unit.0 as f64 };
            prop_assert!((shown - total as f64).abs() < 1.0);
            for p in &parts {
                let gap = tray.count(p.pile) as f64 - p.amount.0 as f64 / tray.unit.0 as f64;
                prop_assert!(gap.abs() < 1.0 + 1e-9, "{:?} is off by {gap}", p.pile);
            }
            let places: BTreeSet<_> = tray.notes.iter().map(|n| n.at).collect();
            let keys: BTreeSet<_> = tray.notes.iter().map(|n| n.key).collect();
            prop_assert_eq!(places.len(), n);
            prop_assert_eq!(keys.len(), n);
            prop_assert!(places.iter().all(|&p| p < n));
        }

        #[test]
        fn keys_survive_changes(a in 0i64..3_000_000, b in 0i64..3_000_000) {
            let total = 3_880_000;
            let parts = |x: i64| vec![Part { pile: Pile::Spent(1), amount: Paise(x), days: vec![] }, Part { pile: Pile::Left, amount: Paise(total - x), days: vec![] }];
            let mut tray = Tray::default();
            tray.arrange(&parts(a), Order::Category);
            let first: Vec<_> = tray.notes.iter().map(|n| n.key).collect();
            tray.arrange(&parts(b), Order::Day);
            prop_assert_eq!(first, tray.notes.iter().map(|n| n.key).collect::<Vec<_>>());
        }
    }
}
