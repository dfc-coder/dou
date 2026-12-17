package runtime

type ring[T any] struct {
	values []T
	head   int
	len    int
}

func (r *ring[T]) push(value T) {
	if len(r.values) == 0 {
		r.values = make([]T, 8)
	} else if r.len == len(r.values) {
		values := make([]T, len(r.values)*2)
		for i := 0; i < r.len; i++ {
			values[i] = r.values[(r.head+i)&(len(r.values)-1)]
		}
		r.values = values
		r.head = 0
	}
	r.values[(r.head+r.len)&(len(r.values)-1)] = value
	r.len++
}

func (r *ring[T]) pop() T {
	index := r.head
	value := r.values[index]
	var zero T
	r.values[index] = zero
	r.head = (r.head + 1) & (len(r.values) - 1)
	r.len--
	if r.len == 0 {
		r.head = 0
	}
	return value
}
