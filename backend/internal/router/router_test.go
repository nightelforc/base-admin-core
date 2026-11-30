package router

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/config"
)

func TestGinMode(t *testing.T) {
	cases := map[string]string{
		config.EnvDevelopment: gin.DebugMode,
		config.EnvTest:        gin.TestMode,
		config.EnvProduction:  gin.ReleaseMode,
	}
	for env, want := range cases {
		if got := ginMode(env); got != want {
			t.Errorf("ginMode(%q) = %q, want %q", env, got, want)
		}
	}
}

// allowedUnguarded 是显式允许"只要求登录、不要求权限码"的路由。
// 键的格式是「接收者 方法 路径」，接收者就是注册代码里的分组变量名。
//
// 往这里加条目前先问一句：普通账号真的需要它吗？新增管理接口不应该进这张表。
var allowedUnguarded = map[string]bool{
	"api POST /auth/login":            true,
	"api POST /auth/refresh":          true,
	"secured POST /auth/logout":       true,
	"secured GET /auth/profile":       true,
	"secured PUT /auth/profile":       true,
	"secured PUT /auth/password":      true,
	"secured GET /auth/codes":         true,
	"secured GET /auth/menus":         true,
	"secured GET /dashboard/overview": true,
	"engine GET /healthz":             true,
	"engine GET /readyz":              true,
}

var routeMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"PATCH":   true,
	"DELETE":  true,
	"HEAD":    true,
	"OPTIONS": true,
}

// TestEveryRouteIsGuarded 扫描包内所有路由注册语句，确保没有接口忘记挂权限码。
//
// 判定规则（从宽到严）：
//  1. 注册调用本身带 middleware.RequirePermission(...)；
//  2. 所在分组在 Group(...) 时整体挂了权限码（例如 /logs）；
//  3. 命中 allowedUnguarded 的显式清单。
//
// 三条都不满足就失败，并把「接收者 方法 路径」打出来。
func TestEveryRouteIsGuarded(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}

	guarded := make(map[string]bool)
	var routes, guardedCount int
	var unguarded []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				// 记录分组：users := secured.Group("/users")，
				// 分组自己挂了权限码时，组内路由视为已保护。
				if len(node.Lhs) != 1 || len(node.Rhs) != 1 {
					return true
				}
				lhs, ok := node.Lhs[0].(*ast.Ident)
				if !ok {
					return true
				}
				call, ok := node.Rhs[0].(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Group" {
					return true
				}
				parent, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				guarded[lhs.Name] = guarded[parent.Name] || hasPermission(call)
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				receiver, ok := sel.X.(*ast.Ident)
				if !ok || !routeMethods[sel.Sel.Name] {
					return true
				}
				routes++
				path := routePath(node)
				if hasPermission(node) || guarded[receiver.Name] {
					guardedCount++
					return true
				}
				key := receiver.Name + " " + sel.Sel.Name + " " + path
				if !allowedUnguarded[key] {
					unguarded = append(unguarded, key)
				}
			}
			return true
		})
	}

	if routes == 0 {
		t.Fatal("no routes were detected; the scanner likely needs updating")
	}
	if len(unguarded) > 0 {
		t.Errorf("发现未挂权限码的路由（要么加 RequirePermission，要么加进 allowedUnguarded）：\n  %s",
			strings.Join(unguarded, "\n  "))
	}
	t.Logf("路由 %d 条，其中带权限码或所在分组受保护 %d 条，仅登录 %d 条",
		routes, guardedCount, routes-guardedCount)
}

// hasPermission 判断调用参数里是否出现 middleware.RequirePermission(...)。
func hasPermission(call *ast.CallExpr) bool {
	for _, arg := range call.Args {
		inner, ok := arg.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := inner.Fun.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "RequirePermission" {
			return true
		}
	}
	return false
}

// routePath 取路由注册的第二个参数（第一个是路径字面量）。
func routePath(call *ast.CallExpr) string {
	if len(call.Args) == 0 {
		return "<missing>"
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "<dynamic>"
	}
	path, err := strconv.Unquote(lit.Value)
	if err != nil {
		return lit.Value
	}
	return path
}
