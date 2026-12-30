//! Token model for the fixture crate.
//!
//! More prose after the first paragraph.
#![allow(dead_code)]

use std::fmt;
use std::io;
use std::num::ParseIntError;

/// A lexical token.
#[derive(Debug, Clone)]
pub struct Token {
    kind: u8,
}

impl Token {
    /// Builds a token.
    pub fn new(kind: u8) -> Self {
        Token { kind }
    }

    pub const WIDTH: usize = 1;

    pub fn r#type(&self) -> u8 {
        self.kind
    }
}

impl fmt::Display for Token {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "{}", self.kind)
    }
}

pub struct Pair<K, V>
where
    K: Ord,
{
    key: K,
    value: V,
}

pub struct Meters(pub f64);

pub struct Marker;

pub enum Shape {
    Circle(f64),
    Square { side: f64 },
}

pub union Bits {
    int: u32,
    float: f32,
}

pub type Result<T> = std::result::Result<T, Error>;

pub const LIMIT: usize = 64;

pub static mut COUNTER: u32 = 0;

const _: () = ();

#[derive(Debug)]
pub enum Error {
    Io(io::Error),
    Parse(ParseIntError),
}

impl From<io::Error> for Error {
    fn from(e: io::Error) -> Self {
        Error::Io(e)
    }
}

impl From<ParseIntError> for Error {
    fn from(e: ParseIntError) -> Self {
        Error::Parse(e)
    }
}

pub trait Visitor {
    type Output;
    const DEPTH: usize;
    fn visit(&mut self, token: &Token) -> Self::Output;
    fn done(&self) -> bool {
        true
    }
}

impl<T: Clone> Visitor for T {
    type Output = ();
    const DEPTH: usize = 0;
    fn visit(&mut self, token: &Token) {}
}

impl<'a> Visitor for &'a Token {
    type Output = u8;
    const DEPTH: usize = 1;
    fn visit(&mut self, token: &Token) -> u8 {
        token.kind
    }
}

pub fn parse<T>(text: &str) -> Option<T>
where
    T: std::str::FromStr,
{
    text.parse().ok()
}

#[cfg(unix)]
pub fn platform() -> &'static str {
    "unix"
}

#[cfg(not(unix))]
pub fn platform() -> &'static str {
    "other"
}

macro_rules! vec_of {
    ($($x:expr),*) => { vec![$($x),*] };
}

generate! {
    fn hidden() {}
}

pub fn S() {}

pub struct S {}

pub mod x {
    //! Inner module doc, not a header.

    pub struct Parser;

    impl Parser {
        pub fn parse(&self) {}
    }

    macro_rules! helper {
        () => {};
    }

    pub mod deep {
        pub fn leaf() {}
    }
}

impl x::Parser {
    pub fn reset(&mut self) {}
}

extern "C" {
    pub fn abs(input: i32) -> i32;
    pub static errno: i32;
}

pub mod declared;

pub struct Callback;

impl From<fn(&'static u8)> for Callback {
    fn from(callback: fn(&'static u8)) -> Self {
        Callback
    }
}

impl From<for<'a> fn(&'a u8)> for Callback {
    fn from(callback: for<'a> fn(&'a u8)) -> Self {
        Callback
    }
}

fn outer() {
    fn inner() {}
    struct Local;
}

#[inline]
/// Inlined.
pub fn inlined() {}

/* Note. */ #[cold]
pub fn noted() {}

pub struct Prev; /// Trailing doc.
pub fn after_trailing() {}

impl Prev {
    #[inline]
    /** Nested. */
    pub fn nested(&self) {}
    #[inline]
    /** Beside. */ pub fn beside(&self) {}
}

#[cfg(test)] // unit tests
mod tests {}

#[inline]
// Plain.
pub fn remarked() {}

#[inline]

pub fn spaced() {}

// Above the doc comment.
/// Documented.
// Plain.
pub fn documented() {}

// Plain only.
pub fn plain() {}

pub struct Tail; // Trails the item.
pub fn last() {}
