// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

// Package locales 本地化数据
package locales

import "embed"

//go:embed *.yaml
var locales embed.FS

// Locales 提供当前库内置的本地化文件
//
// 可由 [github.com/issue9/messages] 加载。
func Locales() embed.FS { return locales }
