package frontend

// Additional pinned SyntaxKind values used by the TypeScript completeness
// lowerer. Values come from the exact Microsoft TypeScript compiler commit
// declared by Dou; they are not parsed or inferred from source text.
const (
	TypeScriptKindDefaultKeyword          TypeScriptSyntaxKind = 89
	TypeScriptKindImportKeyword           TypeScriptSyntaxKind = 101
	TypeScriptKindThisKeyword             TypeScriptSyntaxKind = 109
	TypeScriptKindPropertyDeclaration     TypeScriptSyntaxKind = 173
	TypeScriptKindObjectBindingPattern    TypeScriptSyntaxKind = 207
	TypeScriptKindArrayBindingPattern     TypeScriptSyntaxKind = 208
	TypeScriptKindBindingElement          TypeScriptSyntaxKind = 209
	TypeScriptKindSpreadElement           TypeScriptSyntaxKind = 231
	TypeScriptKindEnumDeclaration         TypeScriptSyntaxKind = 267
	TypeScriptKindCaseBlock               TypeScriptSyntaxKind = 270
	TypeScriptKindExportAssignment        TypeScriptSyntaxKind = 278
	TypeScriptKindExportDeclaration       TypeScriptSyntaxKind = 279
	TypeScriptKindNamedExports            TypeScriptSyntaxKind = 280
	TypeScriptKindNamespaceExport         TypeScriptSyntaxKind = 281
	TypeScriptKindExportSpecifier         TypeScriptSyntaxKind = 282
	TypeScriptKindCaseClause              TypeScriptSyntaxKind = 297
	TypeScriptKindDefaultClause           TypeScriptSyntaxKind = 298
	TypeScriptKindSpreadAssignment        TypeScriptSyntaxKind = 305
	TypeScriptKindEnumMember              TypeScriptSyntaxKind = 306
)
