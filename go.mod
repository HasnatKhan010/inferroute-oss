// Module path has no host prefix on purpose: every package is under internal/ (ADR-0008),
// nothing outside this repository imports InferRoute, and no remote exists yet. Adding a
// github.com/<owner>/ prefix would require an owner handle that is not yet recorded (KI-007).
// Changing it later is a one-line edit here plus a mechanical rewrite of import paths.
module inferroute

// Language version, not toolchain version. Deliberately behind the installed toolchain
// (go1.27.0) so the module keeps building on the oldest supported Go (PROJECT_SPEC C4).
go 1.26.0

require go.yaml.in/yaml/v3 v3.0.5

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/prometheus/client_golang v1.24.1
	github.com/prometheus/client_model v0.6.2 // indirect
	github.com/prometheus/common v0.70.1 // indirect
	github.com/prometheus/procfs v0.21.1 // indirect
	golang.org/x/sys v0.47.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
)
