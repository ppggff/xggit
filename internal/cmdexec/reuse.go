package cmdexec

// ReuseRead records a dependent task only after the kernel has verified
// the original target, command, guard and effective Git binding. The
// consumer retains its own request ID and the original producer's ID.
func ReuseRead(e, producer *Execution, location string) (uint64, error) {
	task, err := e.Kernel.ReuseRead(producer.Kernel)
	if err != nil {
		return 0, err
	}
	info := e.Kernel.Binding.Info()
	e.Result.Tasks = append(e.Result.Tasks, TaskState{ExecutionID: e.Result.RequestID, ExecutionTaskID: task.State.ID, ReusedExecutionID: producer.Result.RequestID, Kind: "reused-read", Status: "running", Location: location, SourceID: e.Kernel.Guard.Owner.SourceID, Binding: &info})
	return task.State.ID, nil
}
