// Module path has no host prefix on purpose: every package is under internal/ (ADR-0008),
// nothing outside this repository imports InferRoute, and no remote exists yet. Adding a
// github.com/<owner>/ prefix would require an owner handle that is not yet recorded (KI-007).
// Changing it later is a one-line edit here plus a mechanical rewrite of import paths.
module inferroute

// Language version, not toolchain version. Deliberately behind the installed toolchain
// (go1.27.0) so the module keeps building on the oldest supported Go (PROJECT_SPEC C4).
go 1.23

require go.yaml.in/yaml/v3 v3.0.5
