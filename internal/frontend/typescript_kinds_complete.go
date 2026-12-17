package frontend

// Additional pinned SyntaxKind values used by the TypeScript completeness
// lowerer. Values come from the exact Microsoft TypeScript compiler commit
// declared by Dou; they are not parsed or inferred from source text.
const (
	TypeScriptKindComputedPropertyName                   TypeScriptSyntaxKind = 168
	TypeScriptKindReadonlyKeyword                        TypeScriptSyntaxKind = 148
	TypeScriptKindHeritageClause                         TypeScriptSyntaxKind = 299
	TypeScriptKindRegularExpressionLiteral               TypeScriptSyntaxKind = 13
	TypeScriptKindEqualsEqualsToken                      TypeScriptSyntaxKind = 34
	TypeScriptKindExclamationEqualsToken                 TypeScriptSyntaxKind = 35
	TypeScriptKindAsteriskAsteriskToken                  TypeScriptSyntaxKind = 42
	TypeScriptKindLessThanLessThanToken                  TypeScriptSyntaxKind = 47
	TypeScriptKindGreaterThanGreaterThanToken            TypeScriptSyntaxKind = 48
	TypeScriptKindGreaterThanGreaterThanGreaterThanToken TypeScriptSyntaxKind = 49
	TypeScriptKindAmpersandToken                         TypeScriptSyntaxKind = 50
	TypeScriptKindBarToken                               TypeScriptSyntaxKind = 51
	TypeScriptKindCaretToken                             TypeScriptSyntaxKind = 52
	TypeScriptKindInKeyword                              TypeScriptSyntaxKind = 102
	TypeScriptKindPrivateKeyword                         TypeScriptSyntaxKind = 122
	TypeScriptKindProtectedKeyword                       TypeScriptSyntaxKind = 123
	TypeScriptKindPublicKeyword                          TypeScriptSyntaxKind = 124
	TypeScriptKindFunctionExpression                     TypeScriptSyntaxKind = 219
	TypeScriptKindDeleteExpression                       TypeScriptSyntaxKind = 221

	TypeScriptKindDefaultKeyword       TypeScriptSyntaxKind = 89
	TypeScriptKindImportKeyword        TypeScriptSyntaxKind = 101
	TypeScriptKindThisKeyword          TypeScriptSyntaxKind = 109
	TypeScriptKindPropertyDeclaration  TypeScriptSyntaxKind = 173
	TypeScriptKindPrivateIdentifier    TypeScriptSyntaxKind = 80
	TypeScriptKindIndexSignature       TypeScriptSyntaxKind = 182
	TypeScriptKindDeclareKeyword       TypeScriptSyntaxKind = 137
	TypeScriptKindAbstractKeyword      TypeScriptSyntaxKind = 127
	TypeScriptKindAccessorKeyword      TypeScriptSyntaxKind = 128
	TypeScriptKindObjectBindingPattern TypeScriptSyntaxKind = 207
	TypeScriptKindArrayBindingPattern  TypeScriptSyntaxKind = 208
	TypeScriptKindBindingElement       TypeScriptSyntaxKind = 209
	TypeScriptKindSpreadElement        TypeScriptSyntaxKind = 231
	TypeScriptKindEnumDeclaration      TypeScriptSyntaxKind = 267
	TypeScriptKindCaseBlock            TypeScriptSyntaxKind = 270
	TypeScriptKindExportAssignment     TypeScriptSyntaxKind = 278
	TypeScriptKindExportDeclaration    TypeScriptSyntaxKind = 279
	TypeScriptKindNamedExports         TypeScriptSyntaxKind = 280
	TypeScriptKindNamespaceExport      TypeScriptSyntaxKind = 281
	TypeScriptKindExportSpecifier      TypeScriptSyntaxKind = 282
	TypeScriptKindCaseClause           TypeScriptSyntaxKind = 297
	TypeScriptKindDefaultClause        TypeScriptSyntaxKind = 298
	TypeScriptKindSpreadAssignment     TypeScriptSyntaxKind = 305
	TypeScriptKindEnumMember           TypeScriptSyntaxKind = 306
)
