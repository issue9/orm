// SPDX-FileCopyrightText: 2014-2027 caixw
//
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/issue9/localeutil"
)

// Stmt 实现自定义的 Stmt 实例
//
// 功能与 [sql.Stmt] 完全相同，但是实现了对 [sql.NamedArgs] 的支持。
type Stmt struct {
	*sql.Stmt
	orders map[string]int
}

// NewStmt 声明 [Stmt] 实例
//
// 如果 orders 为空，则 Stmt 的表现和 [sql.Stmt] 是完全相同的，
// 如果不为空，则可以处理 [sql.NamedArg] 类型的参数。
func NewStmt(stmt *sql.Stmt, orders map[string]int) *Stmt {
	if len(orders) > 0 {
		vals := make([]int, 0, len(orders))
		for _, v := range orders {
			vals = append(vals, v)
		}
		slices.Sort(vals)

		for k, v := range vals {
			if k != v {
				panic(fmt.Sprintf("orders 并不是连续的参数，缺少了 %d", k))
			}
		}
	}

	return &Stmt{
		Stmt:   stmt,
		orders: orders,
	}
}

// Close 关闭 Stmt 实例
func (stmt *Stmt) Close() error {
	stmt.orders = nil
	return stmt.Stmt.Close()
}

// Exec 以指定的参数执行预编译的语句
func (stmt *Stmt) Exec(args ...any) (sql.Result, error) {
	return stmt.ExecContext(context.Background(), args...)
}

// ExecContext 以指定的参数执行预编译的语句
func (stmt *Stmt) ExecContext(ctx context.Context, args ...any) (sql.Result, error) {
	args, err := stmt.buildArgs(args)
	if err != nil {
		return nil, err
	}
	return stmt.Stmt.ExecContext(ctx, args...)
}

// Query 以指定的参数执行预编译的语句
func (stmt *Stmt) Query(args ...any) (*sql.Rows, error) {
	return stmt.QueryContext(context.Background(), args...)
}

// QueryContext 以指定的参数执行预编译的语句
func (stmt *Stmt) QueryContext(ctx context.Context, args ...any) (*sql.Rows, error) {
	args, err := stmt.buildArgs(args)
	if err != nil {
		return nil, err
	}
	return stmt.Stmt.QueryContext(ctx, args...)
}

// QueryRow 以指定的参数执行预编译的语句
func (stmt *Stmt) QueryRow(args ...any) *sql.Row {
	return stmt.QueryRowContext(context.Background(), args...)
}

// QueryRowContext 以指定的参数执行预编译的语句
func (stmt *Stmt) QueryRowContext(ctx context.Context, args ...any) *sql.Row {
	args, err := stmt.buildArgs(args)
	if err != nil {
		panic(err)
	}
	return stmt.Stmt.QueryRowContext(ctx, args...)
}

func (stmt *Stmt) buildArgs(args []any) ([]any, error) {
	if len(stmt.orders) == 0 {
		return args, nil
	}

	if len(args) != len(stmt.orders) {
		return nil, localeutil.Error("the number of parameter args %d does not match the number of stmt.orders %d", len(args), len(stmt.orders))
	}

	ret := make([]any, len(args))

	for index, arg := range args {
		named, ok := arg.(sql.NamedArg)
		if !ok {
			return nil, localeutil.Error("the %d-th parameter is not of type sql.NamedArg", index)
		}

		i, found := stmt.orders[named.Name]
		if !found {
			return nil, localeutil.Error("parameter %s does not exist in the prepare", named.Name)
		}
		ret[i] = named.Value
	}

	return ret, nil
}
