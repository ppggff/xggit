package cmdexec

// IdentityMismatch distinguishes a foreign preparation from a missing one.
// A missing invocation or kernel has its own contract diagnostic.
func (e *Execution) IdentityMismatch(requestID, commandID string) bool {
	return e != nil && e.Kernel != nil && (e.Result.RequestID != requestID || e.Result.CommandID != commandID ||
		e.Kernel.Result.ExecutionID != requestID || e.Kernel.Result.CommandID != commandID)
}
