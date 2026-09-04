from pathlib import Path


def replace_once(path: str, old: str, new: str) -> None:
    p = Path(path)
    s = p.read_text()
    if old not in s:
        raise SystemExit(f"anchor missing in {path}: {old[:100]!r}")
    p.write_text(s.replace(old, new, 1))


replace_once(
    "internal/frontend/typescript_complete.go",
    '''\tcase TypeScriptKindWhileStatement:\n\t\tstmt, err := l.lowerWhile(node)\n\t\treturn oneStatement(stmt, err)\n\tcase TypeScriptKindForStatement:\n\t\tstmt, err := l.lowerFor(node)\n\t\treturn oneStatement(stmt, err)\n''',
    '''\tcase TypeScriptKindWhileStatement:\n\t\tstmt, err := l.lowerWhile(node)\n\t\treturn oneStatement(stmt, err)\n\tcase TypeScriptKindDoStatement:\n\t\treturn l.lowerDoStatement(node)\n\tcase TypeScriptKindForStatement:\n\t\tstmt, err := l.lowerFor(node)\n\t\treturn oneStatement(stmt, err)\n\tcase TypeScriptKindForInStatement:\n\t\treturn l.lowerForEachStatement(node, false)\n\tcase TypeScriptKindForOfStatement:\n\t\treturn l.lowerForEachStatement(node, true)\n''',
)

replace_once(
    "internal/frontend/typescript_complete.go",
    '''\t\tif candidate, ok := typeScriptBinaryOperator(child.Kind); ok {\n\t\t\topIndex, op = i, candidate\n\t\t\tbreak\n\t\t}\n''',
    '''\t\tif candidate, ok := completeAssignmentOperator(child.Kind); ok {\n\t\t\topIndex, op = i, candidate\n\t\t\tbreak\n\t\t}\n\t\tif candidate, ok := typeScriptBinaryOperator(child.Kind); ok {\n\t\t\topIndex, op = i, candidate\n\t\t\tbreak\n\t\t}\n''',
)

replace_once(
    "internal/frontend/typescript_complete.go",
    '''\tif op == "=" {\n\t\tswitch left.(type) {\n\t\tcase Identifier, MemberExpr, IndexExpr:\n\t\t\treturn AssignmentExpr{Target: left, Value: right}, nil\n\t\tdefault:\n\t\t\treturn nil, l.base.gap(node, "assignment target")\n\t\t}\n\t}\n\treturn BinaryExpr{Op: op, Left: left, Right: right}, nil\n''',
    '''\tif op == "=" {\n\t\tswitch left.(type) {\n\t\tcase Identifier, MemberExpr, IndexExpr:\n\t\t\treturn AssignmentExpr{Target: left, Value: right}, nil\n\t\tdefault:\n\t\t\treturn nil, l.base.gap(node, "assignment target")\n\t\t}\n\t}\n\tswitch op {\n\tcase "+=", "-=", "*=", "/=", "%=", "&&=", "||=", "??=":\n\t\tvalue, err := l.lowerCompoundAssignment(left, right, op)\n\t\tif err != nil {\n\t\t\treturn nil, err\n\t\t}\n\t\tif value == nil {\n\t\t\treturn nil, l.base.gap(node, "compound assignment target")\n\t\t}\n\t\treturn value, nil\n\t}\n\treturn BinaryExpr{Op: op, Left: left, Right: right}, nil\n''',
)

replace_once(
    "internal/runtime/native.go",
    '''\tcase "__dou_apply":\n\t\treturn nativeBuiltinValue("__dou_apply", NativeValue{}), true\n''',
    '''\tcase "__dou_apply":\n\t\treturn nativeBuiltinValue("__dou_apply", NativeValue{}), true\n\tcase "__dou_values":\n\t\treturn nativeBuiltinValue("__dou_values", NativeValue{}), true\n\tcase "__dou_keys":\n\t\treturn nativeBuiltinValue("__dou_keys", NativeValue{}), true\n''',
)

replace_once(
    "internal/runtime/native.go",
    '''\tcase "__dou_apply":\n\t\treturn f.nativeApply(args)\n\tcase "Object.assign":\n''',
    '''\tcase "__dou_apply":\n\t\treturn f.nativeApply(args)\n\tcase "__dou_values":\n\t\treturn nativeIterableValues(args)\n\tcase "__dou_keys":\n\t\treturn nativeEnumerableKeys(args)\n\tcase "Object.assign":\n''',
)
