package frontend

// ExportAliasDecl represents an ES module export whose public name differs
// from (or simply re-exports) an existing local binding. It has no runtime
// execution effect; the module linker consumes it.
type ExportAliasDecl struct {
	Local    string
	Exported string
}

func (ExportAliasDecl) isStatement() {}

// ExportStarDecl links all non-default exports of a dependency.
type ExportStarDecl struct{ Path string }

func (ExportStarDecl) isStatement() {}
