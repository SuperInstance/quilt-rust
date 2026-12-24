//! # names.rs
//!
//! Finds the names of cells in the text of a formula.
//!
//! ## Role in the system
//!
//! The engine asks which cells an expression mentions; the formula
//! compiler asks which name starts at a position, to rewrite it to
//! `cells["name"]`. Both used to try every known name in turn, so
//! loading a sheet took time with the square of its size.
//!
//! ## Key decisions
//!
//! - A name counts only when it stands alone: the characters on either
//!   side are not letters, digits, `_` or `.`. So a name can only start
//!   and end at such an edge, and we look up just the pieces of text
//!   between two edges. The cost depends on the length of the
//!   expression, not on how many cells there are.
//!
//! ## Used by
//!
//! - `engine.rs` — dependencies of formulas, at load.
//! - `cells/formula.rs` — rewriting names before compiling.

use std::collections::HashSet;

fn is_word_char(c: char) -> bool {
    c.is_alphanumeric() || c == '_' || c == '.'
}

/// A set of cell ids, ready to be looked for in text.
pub(crate) struct NameIndex<'a> {
    names: HashSet<&'a str>,
    longest: usize,
}

impl<'a> NameIndex<'a> {
    pub(crate) fn new(names: impl IntoIterator<Item = &'a str>) -> Self {
        let names: HashSet<&str> = names.into_iter().filter(|n| !n.is_empty()).collect();
        let longest = names.iter().map(|n| n.len()).max().unwrap_or(0);
        Self { names, longest }
    }

    /// Every name that stands alone in `text` starting at byte `start`,
    /// shortest first. (`a` and `a-b` can both start at one place.)
    pub(crate) fn starting_at<'t>(
        &'t self,
        text: &'t str,
        start: usize,
    ) -> impl Iterator<Item = &'a str> + 't {
        let open = !text[..start].chars().next_back().is_some_and(is_word_char);
        let rest = if open { &text[start..] } else { "" };
        let mut chars = rest.char_indices().peekable();
        std::iter::from_fn(move || {
            while let Some((at, c)) = chars.next() {
                let end = at + c.len_utf8();
                if end > self.longest {
                    return None;
                }
                if chars.peek().is_some_and(|&(_, next)| is_word_char(next)) {
                    continue;
                }
                if let Some(name) = self.names.get(&rest[..end]) {
                    return Some(*name);
                }
            }
            None
        })
    }

    /// Every name that stands alone somewhere in `text`.
    pub(crate) fn mentioned_in(&self, text: &str) -> HashSet<&'a str> {
        text.char_indices()
            .flat_map(|(at, _)| self.starting_at(text, at).collect::<Vec<_>>())
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn found(names: &[&str], text: &str) -> Vec<String> {
        let index = NameIndex::new(names.iter().copied());
        let mut v: Vec<String> = index
            .mentioned_in(text)
            .into_iter()
            .map(String::from)
            .collect();
        v.sort();
        v
    }

    #[test]
    fn names_stand_alone() {
        let names = ["a", "a.b", "ab", "a-b", "é"];
        assert_eq!(found(&names, "a + 1"), ["a"]);
        assert_eq!(found(&names, "a.b * 2"), ["a.b"]);
        assert_eq!(found(&names, "xa + a_ + ab2"), Vec::<String>::new());
        assert_eq!(found(&names, "a-b"), ["a", "a-b"]);
        assert_eq!(found(&names, "(é)+cells[\"ab\"]"), ["ab", "é"]);
        assert_eq!(found(&names, ""), Vec::<String>::new());
    }
}
