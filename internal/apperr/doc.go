// Package apperr will hold the single canonical error type, the client-facing error code
// catalogue from docs/api/errors.md, and the one renderer that turns an error into a
// response envelope. It is the lowest layer of the dependency graph in ADR-0008: it may
// import nothing else from this repository, which is what makes it safe for every other
// package to import.
//
// The type itself is IR-015. This file exists now because IR-010's acceptance criterion
// is that the layering is enforced by tooling rather than by memory, and enforcement
// needs a package to enforce it on: an import of internal/api from here must fail lint.
package apperr
