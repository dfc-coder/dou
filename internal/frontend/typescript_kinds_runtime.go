package frontend

// Additional SyntaxKind values consumed by the TS2 runtime lowerer. These
// values are pinned to TypeScriptCompilerCommit together with the AST protocol.
const (
	TypeScriptKindEndOfFile                     TypeScriptSyntaxKind = 1
	TypeScriptKindNoSubstitutionTemplateLiteral TypeScriptSyntaxKind = 14
	TypeScriptKindTemplateHead                  TypeScriptSyntaxKind = 15
	TypeScriptKindTemplateMiddle                TypeScriptSyntaxKind = 16
	TypeScriptKindTemplateTail                  TypeScriptSyntaxKind = 17
	TypeScriptKindDotDotDotToken                TypeScriptSyntaxKind = 25
	TypeScriptKindQuestionDotToken              TypeScriptSyntaxKind = 28
	TypeScriptKindEqualsEqualsEqualsToken       TypeScriptSyntaxKind = 36
	TypeScriptKindExclamationEqualsEqualsToken  TypeScriptSyntaxKind = 37
	TypeScriptKindEqualsGreaterThanToken        TypeScriptSyntaxKind = 38
	TypeScriptKindPlusToken                     TypeScriptSyntaxKind = 39
	TypeScriptKindMinusToken                    TypeScriptSyntaxKind = 40
	TypeScriptKindAsteriskToken                 TypeScriptSyntaxKind = 41
	TypeScriptKindSlashToken                    TypeScriptSyntaxKind = 43
	TypeScriptKindExclamationToken              TypeScriptSyntaxKind = 53
	TypeScriptKindEqualsToken                   TypeScriptSyntaxKind = 63
	TypeScriptKindExportKeyword                 TypeScriptSyntaxKind = 94
	TypeScriptKindFalseKeyword                  TypeScriptSyntaxKind = 96
	TypeScriptKindInstanceOfKeyword             TypeScriptSyntaxKind = 103
	TypeScriptKindNullKeyword                   TypeScriptSyntaxKind = 105
	TypeScriptKindTrueKeyword                   TypeScriptSyntaxKind = 111
	TypeScriptKindStaticKeyword                 TypeScriptSyntaxKind = 125
	TypeScriptKindAsyncKeyword                  TypeScriptSyntaxKind = 133
	TypeScriptKindTypeKeyword                   TypeScriptSyntaxKind = 156
	TypeScriptKindParameter                     TypeScriptSyntaxKind = 170
	TypeScriptKindMethodDeclaration             TypeScriptSyntaxKind = 175
	TypeScriptKindConstructor                   TypeScriptSyntaxKind = 177
	TypeScriptKindArrayLiteralExpression        TypeScriptSyntaxKind = 210
	TypeScriptKindObjectLiteralExpression       TypeScriptSyntaxKind = 211
	TypeScriptKindElementAccessExpression       TypeScriptSyntaxKind = 213
	TypeScriptKindNewExpression                 TypeScriptSyntaxKind = 215
	TypeScriptKindTypeAssertionExpression       TypeScriptSyntaxKind = 217
	TypeScriptKindParenthesizedExpression       TypeScriptSyntaxKind = 218
	TypeScriptKindArrowFunction                 TypeScriptSyntaxKind = 220
	TypeScriptKindTypeOfExpression              TypeScriptSyntaxKind = 222
	TypeScriptKindPrefixUnaryExpression         TypeScriptSyntaxKind = 225
	TypeScriptKindBinaryExpression              TypeScriptSyntaxKind = 227
	TypeScriptKindTemplateExpression            TypeScriptSyntaxKind = 229
	TypeScriptKindOmittedExpression             TypeScriptSyntaxKind = 233
	TypeScriptKindAsExpression                  TypeScriptSyntaxKind = 235
	TypeScriptKindNonNullExpression             TypeScriptSyntaxKind = 236
	TypeScriptKindSatisfiesExpression           TypeScriptSyntaxKind = 239
	TypeScriptKindTemplateSpan                  TypeScriptSyntaxKind = 240
	TypeScriptKindBlock                         TypeScriptSyntaxKind = 242
	TypeScriptKindEmptyStatement                TypeScriptSyntaxKind = 243
	TypeScriptKindReturnStatement               TypeScriptSyntaxKind = 254
	TypeScriptKindThrowStatement                TypeScriptSyntaxKind = 258
	TypeScriptKindTryStatement                  TypeScriptSyntaxKind = 259
	TypeScriptKindVariableDeclaration           TypeScriptSyntaxKind = 261
	TypeScriptKindVariableDeclarationList       TypeScriptSyntaxKind = 262
	TypeScriptKindClassDeclaration              TypeScriptSyntaxKind = 264
	TypeScriptKindImportClause                  TypeScriptSyntaxKind = 274
	TypeScriptKindNamespaceImport               TypeScriptSyntaxKind = 275
	TypeScriptKindNamedImports                  TypeScriptSyntaxKind = 276
	TypeScriptKindImportSpecifier               TypeScriptSyntaxKind = 277
	TypeScriptKindCatchClause                   TypeScriptSyntaxKind = 300
	TypeScriptKindPropertyAssignment            TypeScriptSyntaxKind = 303
	TypeScriptKindShorthandPropertyAssignment   TypeScriptSyntaxKind = 304
)
