//! Function bodies holding syntax the grammar cannot parse.

pub struct Names;

impl Names {
    pub fn listed(&self) -> usize {
        let names: &[&str] = &[@"a", "b"];
        names.len()
    }
}

pub fn loose() -> usize {
    let names: &[&str] = &[@"c"];
    names.len()
}

pub const AFTER: u8 = 1;
