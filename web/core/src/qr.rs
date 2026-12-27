use qrcodegen::{QrCode, QrCodeEcc};
use std::fmt::Write;

pub const MARGIN: i32 = 4;

#[derive(Clone, Debug, PartialEq)]
pub struct Drawing {
    pub side: i32,
    pub path: String,
}

pub fn draw(text: &str) -> Option<Drawing> {
    let code = QrCode::encode_text(text, QrCodeEcc::Medium).ok()?;
    let mut path = String::new();
    for y in 0..code.size() {
        let mut x = 0;
        while x < code.size() {
            let run = (x..code.size()).take_while(|x| code.get_module(*x, y)).count() as i32;
            if run > 0 {
                let _ = write!(path, "M{} {}h{run}v1h-{run}z", x + MARGIN, y + MARGIN);
            }
            x += run + 1;
        }
    }
    Some(Drawing { side: code.size() + 2 * MARGIN, path })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn read(d: &Drawing) -> String {
        const SCALE: usize = 4;
        let side = d.side as usize;
        let mut dark = vec![false; side * side];
        for run in d.path.split('M').skip(1) {
            let (x, rest) = run.split_once(' ').unwrap();
            let (y, rest) = rest.split_once('h').unwrap();
            let (run, _) = rest.split_once('v').unwrap();
            let at = y.parse::<usize>().unwrap() * side + x.parse::<usize>().unwrap();
            dark[at..at + run.parse::<usize>().unwrap()].fill(true);
        }
        let mut image =
            rqrr::PreparedImage::prepare_from_greyscale(side * SCALE, side * SCALE, |x, y| if dark[y / SCALE * side + x / SCALE] { 0 } else { 255 });
        let found = image.detect_grids();
        assert_eq!(found.len(), 1);
        found[0].decode().unwrap().1
    }

    #[test]
    fn a_reader_gets_the_text_back() {
        for text in [
            "https://rokad-eight.vercel.app/#scan-abcdefghijklmnopqrstuvwxyz",
            "otpauth://totp/Rokad:asha%40example.com?secret=ABCDEFGHIJKLMNOPQRSTUVWXYZ234567&issuer=Rokad",
            &format!("otpauth://totp/Rokad:{}%40example.com?secret=ABCDEFGHIJKLMNOPQRSTUVWXYZ234567&issuer=Rokad", "long.name".repeat(26)),
        ] {
            let d = draw(text).unwrap();
            assert_eq!(read(&d), text);
        }
        assert_eq!(draw(&"x".repeat(5000)), None);
    }
}
