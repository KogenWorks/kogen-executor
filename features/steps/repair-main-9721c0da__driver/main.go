package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: driver <mode>\n")
		os.Exit(2)
	}
	dir := filepath.Join("executor", "claudecode")
	switch os.Args[1] {
	case "calls":
		checkCalls(dir)
	case "helper":
		checkHelper(filepath.Join(dir, "fake_test.go"))
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n", os.Args[1])
		os.Exit(2)
	}
}

func checkCalls(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", dir, err)
		os.Exit(1)
	}
	fset := token.NewFileSet()
	var findings []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, err)
			os.Exit(1)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if name == "fake_test.go" && fn.Name.Name == "writeExecutable" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 3 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "WriteFile" {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "os" {
					return true
				}
				lit, ok := call.Args[2].(*ast.BasicLit)
				if !ok || lit.Kind != token.INT {
					return true
				}
				mode, err := strconv.ParseInt(lit.Value, 0, 64)
				if err != nil || mode&0o111 == 0 {
					return true
				}
				pos := fset.Position(call.Pos())
				findings = append(findings, fmt.Sprintf("%s:%d: os.WriteFile with executable mode %s", pos.Filename, pos.Line, lit.Value))
				return true
			})
		}
	}
	if len(findings) > 0 {
		for _, f := range findings {
			fmt.Println(f)
		}
		os.Exit(1)
	}
	fmt.Println("ok")
}

func checkHelper(path string) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, err)
		os.Exit(1)
	}
	var target *ast.FuncDecl
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == "writeExecutable" && fn.Body != nil {
			target = fn
			break
		}
	}
	if target == nil {
		fmt.Fprintf(os.Stderr, "%s: writeExecutable not found\n", path)
		os.Exit(1)
	}
	lockIdx, unlockIdx, writeIdx := -1, -1, -1
	for i, stmt := range target.Body.List {
		if isForkLockCall(stmt, "RLock", false) && lockIdx == -1 {
			lockIdx = i
		}
		if isForkLockCall(stmt, "RUnlock", true) && unlockIdx == -1 {
			unlockIdx = i
		}
		ast.Inspect(stmt, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "WriteFile" {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if ok && pkg.Name == "os" && writeIdx == -1 {
				writeIdx = i
			}
			return true
		})
	}
	if lockIdx == -1 || unlockIdx == -1 || writeIdx == -1 || !(lockIdx < unlockIdx && lockIdx < writeIdx) {
		fmt.Fprintf(os.Stderr, "%s: writeExecutable does not hold syscall.ForkLock.RLock around os.WriteFile (lock=%d unlock=%d write=%d)\n", path, lockIdx, unlockIdx, writeIdx)
		os.Exit(1)
	}
	fmt.Println("ok")
}

func isForkLockCall(stmt ast.Stmt, method string, deferred bool) bool {
	var call *ast.CallExpr
	if deferred {
		d, ok := stmt.(*ast.DeferStmt)
		if !ok {
			return false
		}
		call = d.Call
	} else {
		e, ok := stmt.(*ast.ExprStmt)
		if !ok {
			return false
		}
		var okCall bool
		call, okCall = e.X.(*ast.CallExpr)
		if !okCall {
			return false
		}
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != method {
		return false
	}
	inner, ok := sel.X.(*ast.SelectorExpr)
	if !ok || inner.Sel.Name != "ForkLock" {
		return false
	}
	pkg, ok := inner.X.(*ast.Ident)
	return ok && pkg.Name == "syscall"
}
