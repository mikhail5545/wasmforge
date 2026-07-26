//! WasmForge guest SDK.
//!
//! New code should import [`v1`] explicitly. Root-level re-exports are kept as
//! a source-compatible shim for existing guests.

pub mod v1;
pub use v1::*;
