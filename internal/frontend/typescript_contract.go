package frontend

import "fmt"

const (
	typeScriptNodeFlagLet   uint32 = 1 << 0
	typeScriptNodeFlagConst uint32 = 1 << 1
)

// ValidateTypeScriptRuntimeContract enforces Dou-owned runtime constraints from
// Microsoft's official AST. It must not lex or parse TypeScript source again.
func ValidateTypeScriptRuntimeContract(source *TypeScriptSourceFile) error {
	if source == nil || source.Root <= 0 || source.Root >= len(source.Nodes) {
		return fmt.Errorf("typescript contract: invalid SourceFile")
	}
	root := source.Nodes[source.Root]
	children, err := source.Children(root.Index)
	if err != nil {
		return err
	}

	var statements *TypeScriptNode
	for i := range children {
		if children[i].Kind == TypeScriptKindNodeList {
			statements = &children[i]
			break
		}
	}
	if statements == nil {
		return nil
	}
	items, err := source.Children(statements.Index)
	if err != nil {
		return err
	}
	for _, statement := range items {
		if statement.Kind != TypeScriptKindVariableStatement {
			continue
		}
		exported, err := typeScriptNodeHasImmediateKind(source, statement, TypeScriptKindExportKeyword)
		if err != nil {
			return err
		}
		if !exported {
			continue
		}
		statementChildren, err := source.Children(statement.Index)
		if err != nil {
			return err
		}
		for _, child := range statementChildren {
			if child.Kind == TypeScriptKindVariableDeclarationList && child.Flags&typeScriptNodeFlagLet != 0 {
				return fmt.Errorf("%s: mutable runtime exports are not supported by Dou", source.FileName)
			}
		}
	}
	return nil
}

func typeScriptNodeHasImmediateKind(source *TypeScriptSourceFile, node TypeScriptNode, kind TypeScriptSyntaxKind) (bool, error) {
	children, err := source.Children(node.Index)
	if err != nil {
		return false, err
	}
	for _, child := range children {
		if child.Kind == kind {
			return true, nil
		}
		if child.Kind != TypeScriptKindNodeList {
			continue
		}
		items, err := source.Children(child.Index)
		if err != nil {
			return false, err
		}
		for _, item := range items {
			if item.Kind == kind {
				return true, nil
			}
		}
	}
	return false, nil
}
