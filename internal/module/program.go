package module

// Program is a fully resolved, dependency-ordered execution plan.
type Program struct {
	Modules []Module
}

// Module is one executable TypeScript module lowered to an in-memory wrapper.
type Module struct {
	Path         string
	Code         []byte
	Dependencies []int
}
