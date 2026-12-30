// Package glyph names one symbol, unit or file in a repository: the form is unit "#" member, as
// docs/glyph.md defines it. This package is pure Go, standard library only, no cgo and no
// dependencies, so any program can import it without the engine.
//
// Parse is the syntactic check: it reads no source and accepts exactly the alphabet of the
// language it is given. String is a total pure printer: it never validates the Glyph it is given
// and never returns an error. Go, C#, Python, TypeScript and Rust are the Languages this package
// implements. CanonicalCSharpType and CanonicalRustType give the one spelling a C# parameter type
// or a Rust self type or trait qualifier must take inside a glyph.
package glyph
