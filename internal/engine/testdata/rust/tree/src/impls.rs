use std::cell::{Cell, RefCell};

pub struct Slot<T>(T);

impl Slot<u8> {
    pub fn empty() {}
}

impl Slot<String> {
    pub fn empty() {}
}

impl<'a, T> Slot<T> {
    pub fn get(&self) {}
}

impl std::fmt::Display for Slot<u8> {
    fn fmt(&self) {}
}

impl<'a, T> Pair<'a, T, u8> {
    pub fn swap() {}
}

impl<T, const N: usize> Buf<T, N> {
    pub fn len() {}
}

impl<'a> Display for &'a mut Slot<u8> {
    fn fmt(&self) {}
}

impl Display for &[u8] {
    fn fmt(&self) {}
}

thread_local! { /// Calls so far.
    static COUNT: Cell<u32> = const { Cell::new(0) };

    #[allow(unused)]
    pub static NAMES: RefCell<Vec<String>> = RefCell::new(Vec::new())
}

pub mod local {
    std::thread_local!(static DEPTH: Cell<u8> = Cell::new(0));
}

other_local! {
    static HIDDEN: u8 = 0;
}

fn scoped() {
    thread_local!(static INNER: u8 = 0);
}
