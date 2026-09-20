package provider

// Capabilities reports the features and hard limits declared for an upstream model.
type Capabilities struct {
	Streaming             bool
	Tools                 bool
	ParallelTools         bool
	JSONMode              bool
	JSONSchema            bool
	Vision                bool
	Logprobs              bool
	Seed                  bool
	StopSequences         int
	ContextWindow         int
	MaxOutputTokens       int
	SupportsUsageInStream bool
}
