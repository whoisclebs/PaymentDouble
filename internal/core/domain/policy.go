package domain

// ProviderPolicy configures how the core engine handles provider-specific semantics
// without leaking provider branching into core flows.
type ProviderPolicy struct {
	PersistDeclined         bool `json:"persistDeclined"`
	AllowPartialCapture     bool `json:"allowPartialCapture"`
	AllowPartialRefund      bool `json:"allowPartialRefund"`
	AutoCaptureDefault      bool `json:"autoCaptureDefault"`
	DuplicateReferenceError bool `json:"duplicateReferenceError"`
}
