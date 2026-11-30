package service

import "strings"

// Actor 是需要执行授权规则的用例所用的调用者身份
// （提权校验、自我保护、超管短路）。
//
// handler 从 middleware.Principal 构造它，这样 service 层永远不依赖 HTTP 类型。
type Actor struct {
	UserID      int64
	SuperAdmin  bool
	Permissions []string
}

// Can 判断调用者是否持有 code。超管持有全部权限码。
func (a Actor) Can(code string) bool {
	if a.SuperAdmin {
		return true
	}
	for _, held := range a.Permissions {
		if held == code {
			return true
		}
	}
	return false
}

// MissingPermissions 按首次出现顺序返回调用者没有的去重非空权限码。
// 提权校验用它说明拒绝原因。
func (a Actor) MissingPermissions(codes []string) []string {
	missing := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		if !a.Can(code) {
			missing = append(missing, code)
		}
	}
	return missing
}
