// Package doccheck holds a test that enforces the project's documentation
// standard on every Go source file in the module:
//
//   - every package has a package comment;
//   - every function, method and type, exported or not, has a doc comment;
//   - each doc comment starts with the name it documents, optionally after
//     "A", "An" or "The", as Go convention expects.
//
// Test files are exempt. The check runs as part of go test ./..., so it
// applies both locally and in CI.
package doccheck
