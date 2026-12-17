package runtime

const (
	nativeStackInitialCap = 8
	nativeStackPoolSize   = 64
	nativeStackMaxPooled  = 64
)

// takeStack returns an empty operand stack for a synchronous call frame,
// reusing one released by an earlier call so the common call does not grow a
// fresh slice from nothing.
func (r *nativeRuntime) takeStack() []NativeValue {
	if n := len(r.stacks); n > 0 {
		stack := r.stacks[n-1]
		r.stacks = r.stacks[:n-1]
		return stack
	}
	return make([]NativeValue, 0, nativeStackInitialCap)
}

// releaseStack returns a finished frame's stack to the pool. It clears every
// slot so pooled stacks never retain values from the previous frame, and drops
// stacks that grew large instead of pinning their memory.
func (r *nativeRuntime) releaseStack(stack []NativeValue) {
	if cap(stack) > nativeStackMaxPooled || len(r.stacks) >= nativeStackPoolSize {
		return
	}
	stack = stack[:cap(stack)]
	clear(stack)
	r.stacks = append(r.stacks, stack[:0])
}
