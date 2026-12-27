const LETTERS: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

pub fn encode(data: &[u8]) -> String {
    let mut out = String::with_capacity(data.len().div_ceil(3) * 4);
    for part in data.chunks(3) {
        let n = part.iter().fold(0, |n, b| n << 8 | u32::from(*b)) << (8 * (3 - part.len()));
        for i in 0..=part.len() {
            out.push(LETTERS[(n >> (18 - 6 * i) & 63) as usize] as char);
        }
    }
    out
}

pub fn decode(text: &str) -> Option<Vec<u8>> {
    let mut out = Vec::with_capacity(text.len() * 3 / 4);
    for part in text.trim_end_matches('=').as_bytes().chunks(4) {
        if part.len() == 1 {
            return None;
        }
        let mut n = 0;
        for b in part {
            n = n << 6 | LETTERS.iter().position(|l| l == b)? as u32;
        }
        n <<= 6 * (4 - part.len());
        out.extend_from_slice(&n.to_be_bytes()[1..part.len()]);
    }
    Some(out)
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    #[test]
    fn known_texts() {
        for (data, text) in [(&b""[..], ""), (b"f", "Zg"), (b"fo", "Zm8"), (b"foo", "Zm9v"), (b"foob", "Zm9vYg"), (&[0xfb, 0xff, 0xfe], "-__-")] {
            assert_eq!(encode(data), text);
            assert_eq!(decode(text).as_deref(), Some(data));
        }
        assert_eq!(decode("Zg=="), Some(b"f".to_vec()));
        assert_eq!(decode("Zm9vY"), None);
        assert_eq!(decode("a+b/"), None);
    }

    proptest! {
        #[test]
        fn reads_back(data: Vec<u8>) {
            prop_assert_eq!(decode(&encode(&data)), Some(data));
        }

        #[test]
        fn never_panics(text: String) {
            let _ = decode(&text);
        }
    }
}
