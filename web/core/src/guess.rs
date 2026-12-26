pub fn normal(text: &str) -> String {
    let mut out = String::new();
    let mut gap = false;
    for c in text.to_lowercase().chars() {
        if c.is_alphanumeric() || is_mark(c) {
            if gap && !out.is_empty() {
                out.push(' ');
            }
            gap = false;
            out.push(c);
        } else {
            gap = true;
        }
    }
    out
}

fn is_mark(c: char) -> bool {
    matches!(c as u32, 0x0300..=0x036F | 0x0900..=0x0903 | 0x093A..=0x094F | 0x0951..=0x0957 | 0x0962..=0x0963 | 0x200D)
}

const LONG_WORD: usize = 5;

pub fn has(text: &str, phrase: &str) -> bool {
    let tokens: Vec<&str> = text.split_whitespace().collect();
    let want: Vec<&str> = phrase.split_whitespace().collect();
    if want.is_empty() || want.len() > tokens.len() {
        return false;
    }
    tokens.windows(want.len()).any(|part| part.iter().zip(&want).all(|(t, w)| t == w || (want.len() == 1 && w.len() >= LONG_WORD && t.starts_with(w))))
}

pub fn best<'a, T>(note: &str, words: &'a [T], read: impl Fn(&T) -> &str) -> Option<&'a T> {
    let text = normal(note);
    let mut found: Option<&T> = None;
    let mut longest = 0;
    for w in words {
        let phrase = read(w);
        if phrase.len() > longest && has(&text, phrase) {
            longest = phrase.len();
            found = Some(w);
        }
    }
    found
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde::Deserialize;

    #[derive(Deserialize)]
    struct Case {
        note: String,
        word: Option<String>,
    }

    fn dictionary() -> Vec<String> {
        let source = include_str!("../../../server/internal/statement/words.go");
        let mut out = Vec::new();
        for line in source.lines().map(str::trim) {
            let numbered = line.split_once(": \"").filter(|(n, _)| n.parse::<u8>().is_ok());
            if let Some((_, rest)) = numbered {
                out.extend(rest.trim_end_matches("\",").split(',').map(str::to_string));
            }
        }
        out
    }

    #[test]
    fn agrees_with_the_server() {
        let words = dictionary();
        assert!(words.len() > 150);
        let cases: Vec<Case> = serde_json::from_str(include_str!("../../../fixtures/guess.json")).unwrap();
        for c in cases {
            assert_eq!(best(&c.note, &words, |w| w).cloned(), c.word, "{}", c.note);
        }
    }
}
