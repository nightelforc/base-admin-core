package migrate

import "strings"

// splitStatements 按顶层分号切分脚本。它跳过行注释、可嵌套的块注释、单引号
// 字符串、双引号标识符和美元引用字符串，因此这些位置里的分号不会被当成语句
// 分隔符。
//
// 它只服务于两件事：统计 no-transaction 文件是否恰好一条语句，以及 Load 时
// 判断文件是否为空。真正的执行仍然把整个文件交给 PostgreSQL。
func splitStatements(script string) []string {
	var statements []string
	start := 0
	for i := 0; i < len(script); {
		switch {
		case strings.HasPrefix(script[i:], "--"):
			i = skipLineComment(script, i)
		case strings.HasPrefix(script[i:], "/*"):
			i = skipBlockComment(script, i)
		case script[i] == '\'':
			i = skipQuoted(script, i, '\'')
		case script[i] == '"':
			i = skipQuoted(script, i, '"')
		case script[i] == '$':
			if tag, body, ok := dollarQuoteTag(script, i); ok {
				i = skipDollarQuoted(script, body, tag)
			} else {
				i++
			}
		case script[i] == ';':
			if segment := script[start:i]; hasCode(segment) {
				statements = append(statements, strings.TrimSpace(segment))
			}
			start = i + 1
			i++
		default:
			i++
		}
	}
	if segment := script[start:]; hasCode(segment) {
		statements = append(statements, strings.TrimSpace(segment))
	}
	return statements
}

// hasCode 报告片段里是否含有注释与空白之外的内容。只用 strings.TrimSpace
// 判断会把 "SELECT 1; /* 尾注释 */" 里的注释当成第二条语句。
func hasCode(script string) bool {
	for i := 0; i < len(script); {
		switch {
		case strings.HasPrefix(script[i:], "--"):
			i = skipLineComment(script, i)
		case strings.HasPrefix(script[i:], "/*"):
			i = skipBlockComment(script, i)
		case script[i] == ' ', script[i] == '\t', script[i] == '\n', script[i] == '\r':
			i++
		default:
			return true
		}
	}
	return false
}

// noTransaction 只在文件开头的连续行注释里找指令；已经出现 SQL 之后出现的
// 指令不算数，避免复制粘贴一段 SQL 时误触发。
func noTransaction(script string) bool {
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "--") {
			return false
		}
		if strings.Contains(line, "migrate:no-transaction") {
			return true
		}
	}
	return false
}

func skipLineComment(script string, i int) int {
	if end := strings.IndexByte(script[i:], '\n'); end >= 0 {
		return i + end + 1
	}
	return len(script)
}

func skipBlockComment(script string, i int) int {
	depth := 0
	for i < len(script) {
		switch {
		case strings.HasPrefix(script[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(script[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(script)
}

// skipQuoted 跳过以 quote 包裹的串；两个连续引号表示转义。反斜杠按转义处理，
// 对标准字符串略宽松，但对切分是安全的。
func skipQuoted(script string, i int, quote byte) int {
	i++ // 跳过开引号
	for i < len(script) {
		switch {
		case script[i] == '\\':
			i += 2
		case script[i] == quote:
			if i+1 < len(script) && script[i+1] == quote {
				i += 2
				continue
			}
			return i + 1
		default:
			i++
		}
	}
	return len(script)
}

// dollarQuoteTag 识别 $tag$ 形式的开标记，返回完整标记与标签体之后的位置。
func dollarQuoteTag(script string, i int) (tag string, body int, ok bool) {
	j := i + 1
	for j < len(script) && isTagChar(script[j]) {
		j++
	}
	if j >= len(script) || script[j] != '$' {
		return "", 0, false
	}
	return script[i : j+1], j + 1, true
}

func skipDollarQuoted(script string, body int, tag string) int {
	if end := strings.Index(script[body:], tag); end >= 0 {
		return body + end + len(tag)
	}
	return len(script)
}

func isTagChar(b byte) bool {
	return b == '_' ||
		b >= 'a' && b <= 'z' ||
		b >= 'A' && b <= 'Z' ||
		b >= '0' && b <= '9'
}
