// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

// Package msgs 定义了常用的本地化内容
package msgs

import "github.com/issue9/localeutil"

// NewBuildSQLError 创建表示构建 SQL 语句中产生的错误
//
// typ 表示语句的类型，比如 SELECT、UPDATE 等；msg 为具体的错误信息。
func NewBuildSQLError(typ string, msg any) error {
	return localeutil.Error("occurred error %[1]s while build sql statement %[2]s", msg, typ)
}

const (
	UnsetTableName          = localeutil.StringPhrase("unset table name")
	UnsetColumn             = localeutil.StringPhrase("unset column")
	UnsetConstraintName     = localeutil.StringPhrase("unset constraint name")
	ColumnValuesNotMatch    = localeutil.StringPhrase("columns and values do not match")
	UnionSelectColsNotEqual = localeutil.StringPhrase("the number of columns is not equal in union select")
	NoUpdateValues          = localeutil.StringPhrase("no update values")
	DuplicateColumnName     = localeutil.StringPhrase("duplicate column name")
)
