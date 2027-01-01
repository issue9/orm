// SPDX-FileCopyrightText: 2014-2026 caixw
//
// SPDX-License-Identifier: MIT

package sqlbuilder

import (
	"bufio"
	"database/sql"
	"fmt"
	"strings"
	"unicode"

	"github.com/issue9/localeutil"
	"github.com/issue9/orm/v6/core"
)

var quoteReplacer = strings.NewReplacer("{", "", "}", "")

// 将参数替换成实际的值
func fillArgs(query string, args []any) (string, error) {
	// 获取所有命名参数列表
	named := make(map[string]any, len(args))
	for _, arg := range args {
		if n, ok := arg.(sql.NamedArg); ok {
			named[n.Name] = n.Value
			continue
		}
	}

	w := func(builder *core.Builder, name string) error {
		v, found := named[name]
		if !found {
			return localeutil.Error("not found named arg:%s", name)
		}
		builder.Quote(fmt.Sprint(v), 39, 39) // '''
		return nil
	}

	builder := core.NewBuilder("")
	var index int
	start := -1
	inSingle, inDouble := false, false
	runes := []rune(query)
	for i := 0; i < len(runes); i++ {
		c := runes[i]

		// 引号内的内容原样输出，避免把字面量里的 @ / ? 当成占位符（#12）
		if start == -1 {
			if c == 39 && !inDouble { // '''
				if inSingle && i+1 < len(runes) && runes[i+1] == 39 {
					builder.WRunes(c, runes[i+1])
					i++
					continue
				}
				inSingle = !inSingle
				builder.WRunes(c)
				continue
			}
			if c == '"' && !inSingle {
				inDouble = !inDouble
				builder.WRunes(c)
				continue
			}
			if inSingle || inDouble {
				builder.WRunes(c)
				continue
			}
		}

		switch {
		case c == '@' && start == -1:
			start = i + 1
		case start != -1 && !unicode.IsLetter(c):
			if err := w(builder, string(runes[start:i])); err != nil {
				return "", err
			}
			start = -1
			index++
			// 重新处理当前字符（可能是引号或普通字符）
			i--
		case start == -1:
			if c == '?' {
				builder.Quote(fmt.Sprint(args[index]), 39, 39) // '''
				index++
			} else {
				builder.WRunes(c)
			}
		}
	}

	if start > -1 {
		if err := w(builder, string(runes[start:])); err != nil {
			return "", err
		}
	}

	return builder.String(), nil
}

// 从表达式中获取列的名称
//
// 如果不存在别名，则取其列名或是整个表达式作为别名。
//   - => *
//     table.*  => *
//     table.col  => {col}
//     table.col as col  => {col}
//     sum(table.count) as cnt  ==> {cnt}
//     func1(func2(table.col1),table.col2) as fn1  ==> {fn1}
//     count({table.*})  => {count(table.*)}
func getColumnName(expr string) string {
	if expr == "*" {
		return expr
	}

	s := bufio.NewScanner(strings.NewReader(expr))
	s.Split(splitWithAS)

	var name string
	for s.Scan() {
		name = s.Text()
	}

	if len(name) == 0 || name == "*" {
		return name
	}

	// 尽量取列名部分作为别名，如果包含了函数信息，
	// 则将整个表达式作为别名。
	var deep, start int
	for i, b := range name {
		switch {
		case b == '{':
			deep++
		case b == '}':
			deep--
		case b == '.' && deep == 0:
			start = i
		case b == '(': // 包含函数信息，则将整个表达式作为别名
			return "{" + quoteReplacer.Replace(name) + "}"
		}
	}

	if start > 0 {
		name = name[start+1:]
	}

	if name == "*" || name[0] == '{' {
		return name
	}

	return "{" + name + "}"
}

func splitWithAS(data []byte, atEOF bool) (advance int, token []byte, err error) {
	var start, deep int
	var b byte

	// 去掉行首的空格
	for start, b = range data {
		if !unicode.IsSpace(rune(b)) {
			break
		}
	}

	// 找到第一个 AS 字符串
	for i, b := range data {
		if b == '{' {
			deep++
			continue
		}

		if b == '}' {
			deep--
			continue
		}

		if deep != 0 {
			continue
		}

		if !unicode.IsSpace(rune(b)) {
			continue
		}

		if len(data) <= i+3 {
			break
		}

		b1 := data[i+1]
		b2 := data[i+2]
		b3 := data[i+3]
		if (b1 == 'a' || b1 == 'A') &&
			(b2 == 's' || b2 == 'S') &&
			unicode.IsSpace(rune(b3)) {
			return i + 4, data[start:i], nil
		}
	}

	if atEOF && len(data) > start {
		return len(data), data[start:], nil
	}

	return start, nil, nil
}
