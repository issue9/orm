// SPDX-FileCopyrightText: 2014-2027 caixw
//
// SPDX-License-Identifier: MIT

package orm

import (
	"context"
	"database/sql"
	"reflect"
	"slices"

	"github.com/issue9/localeutil"

	"github.com/issue9/orm/v6/core"
	"github.com/issue9/orm/v6/internal/msgs"
	"github.com/issue9/orm/v6/sqlbuilder"
)

func (db *DB) newModel(obj TableNamer) (*core.Model, error) { return db.models.New(obj) }

func (tx *Tx) newModel(obj TableNamer) (*core.Model, error) { return tx.db.models.New(obj) }

func (e *txEngine) newModel(obj TableNamer) (*core.Model, error) { return e.tx.newModel(obj) }

func getModel(e Engine, v TableNamer) (*core.Model, reflect.Value, error) {
	m, err := e.newModel(v)
	if err != nil {
		return nil, reflect.Value{}, err
	}

	rval := reflect.ValueOf(v)
	for rval.Kind() == reflect.Pointer {
		rval = rval.Elem()
	}

	return m, rval, nil
}

// 根据 Model 中的主键或是唯一索引生成 where 语句，若两者都不存在，则返回错误信息。
func where(ws *sqlbuilder.WhereStmt, m *core.Model, rval reflect.Value) error {
	var keys []string
	var vals []any
	var constraint string

	if m.AutoIncrement != nil {
		if keys, vals = getKV(rval, m.AutoIncrement); len(keys) > 0 {
			goto RET
		}
	}

	if m.PrimaryKey != nil {
		if keys, vals = getKV(rval, m.PrimaryKey.Columns...); len(keys) > 0 {
			goto RET
		}
	}

	for _, u := range m.Uniques {
		k, v := getKV(rval, u.Columns...)
		if len(k) == 0 {
			continue
		}

		if len(keys) > 0 {
			// 可能每个唯一约束查询至的结果是不一样的
			msg := localeutil.Phrase("unique constraints %s and %s satisfy the query conditions.", constraint, u.Name)
			return msgs.NewBuildSQLError("WHERE", msg)
		}

		keys, vals = k, v
		constraint = u.Name
	}

RET:
	if len(keys) == 0 || len(vals) == 0 {
		msg := localeutil.Phrase("ai and pk are all empty, unable to generate sql statement for %s.", m.Name)
		return msgs.NewBuildSQLError("WHERE", msg)
	}

	for index, key := range keys {
		ws.And(string(core.QuoteLeft)+key+string(core.QuoteRight)+"=?", vals[index])
	}

	return nil
}

func getKV(rval reflect.Value, cols ...*core.Column) (keys []string, vals []any) {
	for _, col := range cols {
		field := rval.FieldByName(col.GoName)

		if field.IsZero() {
			return nil, nil
		}

		keys = append(keys, col.Name)
		vals = append(vals, field.Interface())
	}
	return keys, vals
}

// 创建表或是视图
func create(ctx context.Context, e Engine, v TableNamer) error {
	m, _, err := getModel(e, v)
	if err != nil {
		return err
	}

	if m.Type == core.View {
		return createView(ctx, e, m)
	}

	sb := e.SQLBuilder().CreateTable().Table(m.Name)
	for _, col := range m.Columns {
		if col.AI {
			sb.AutoIncrement(col.Name, col.PrimitiveType)
		} else {
			sb.Columns(col.Clone())
		}
	}

	for _, index := range m.Indexes {
		cols := make([]string, 0, len(index.Columns))
		for _, col := range index.Columns {
			cols = append(cols, col.Name)
		}
		sb.Index(core.IndexDefault, constraintName(m.Name, index.Name), cols...)
	}

	for _, unique := range m.Uniques {
		cols := make([]string, 0, len(unique.Columns))
		for _, col := range unique.Columns {
			cols = append(cols, col.Name)
		}
		sb.Unique(constraintName(m.Name, unique.Name), cols...)
	}

	for name, expr := range m.Checks {
		sb.Check(constraintName(m.Name, name), expr)
	}

	for _, fk := range m.ForeignKeys {
		name := constraintName(m.Name, fk.Name)
		sb.ForeignKey(name, fk.Column.Name, fk.RefTableName, fk.RefColName, fk.UpdateRule, fk.DeleteRule)
	}

	if m.AutoIncrement == nil && m.PrimaryKey != nil {
		cols := make([]string, 0, len(m.PrimaryKey.Columns))
		for _, col := range m.PrimaryKey.Columns {
			cols = append(cols, col.Name)
		}
		sb.PK(constraintName(m.Name, m.PrimaryKey.Name), cols...)
	}

	return sb.ExecContext(ctx)
}

func createView(ctx context.Context, e Engine, m *core.Model) error {
	stmt := e.SQLBuilder().CreateView().Name(m.Name)

	for _, col := range m.Columns {
		stmt.Column(col.Name)
	}
	return stmt.FromQuery(m.ViewAs).ExecContext(ctx)
}

func truncate(ctx context.Context, e Engine, v TableNamer) error {
	m, err := e.newModel(v)
	if err != nil {
		return err
	}

	if m.Type == core.View {
		return msgs.NewBuildSQLError("TRUNCATE", localeutil.Phrase("model %s is view, can not be delete data.", m.Name))
	}

	stmt := e.SQLBuilder().TruncateTable()
	if m.AutoIncrement != nil {
		stmt.Table(m.Name, constraintName(m.Name, m.AutoIncrement.Name))
	} else {
		stmt.Table(m.Name, "")
	}

	return stmt.ExecContext(ctx)
}

// 删除表或视图
func drop(ctx context.Context, e Engine, v TableNamer) error {
	m, err := e.newModel(v)
	if err != nil {
		return err
	}

	if m.Type == core.View {
		return e.SQLBuilder().DropView().Name(m.Name).ExecContext(ctx)
	}

	return e.SQLBuilder().DropTable().Table(m.Name).ExecContext(ctx)
}

func lastInsertID(ctx context.Context, e Engine, v TableNamer) (int64, error) {
	m, rval, err := getModel(e, v)
	if err != nil {
		return 0, err
	}

	if m.Type == core.View {
		return 0, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %s is view, can not be add data.", m.Name))
	}

	if m.AutoIncrement == nil {
		return 0, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %s ai column must be not nil", m.Name))
	}

	if obj, ok := v.(BeforeInserter); ok {
		if err = obj.BeforeInsert(); err != nil {
			return 0, err
		}
	}

	stmt := e.SQLBuilder().Insert().Table(m.Name)
	for _, col := range m.Columns {
		field := rval.FieldByName(col.GoName)
		if !field.IsValid() {
			return 0, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s field %[2]s is invalid", m.Name, col.GoName))
		}

		if col.AI && !field.IsZero() {
			return 0, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s ai column %[2]s must be zero", m.Name, col.Name))
		}

		// 自增或是含有默认值的零值列。
		if col.AI || (field.IsZero() && col.HasDefault) {
			continue
		}

		stmt.KeyValue(col.Name, field.Interface())
	}

	return stmt.LastInsertIDContext(ctx, m.AutoIncrement.Name)
}

func insert(ctx context.Context, e Engine, v TableNamer) (sql.Result, error) {
	m, rval, err := getModel(e, v)
	if err != nil {
		return nil, err
	}

	if m.Type == core.View {
		return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %s is view, can not be add data.", m.Name))
	}

	if obj, ok := v.(BeforeInserter); ok {
		if err = obj.BeforeInsert(); err != nil {
			return nil, err
		}
	}

	stmt := e.SQLBuilder().Insert().Table(m.Name)
	for _, col := range m.Columns {
		field := rval.FieldByName(col.GoName)
		if !field.IsValid() {
			return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s field %[2]s is invalid", m.Name, col.GoName))
		}

		if col.AI && !field.IsZero() {
			return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s ai column %[2]s must be zero", m.Name, col.Name))
		}

		// 自增或是含有默认值的零值列。
		if col.AI || (field.IsZero() && col.HasDefault) {
			continue
		}

		stmt.KeyValue(col.Name, field.Interface())
	}

	return stmt.ExecContext(ctx)
}

// 查找数据
//
// 根据 v 的 pk 或中唯一索引列查找一行数据，并赋值给 v。
// 若 v 为空，则不发生任何操作，v 可以是数组。
func find(ctx context.Context, e Engine, v TableNamer) (bool, error) {
	m, rval, err := getModel(e, v)
	if err != nil {
		return false, err
	}

	stmt := e.SQLBuilder().Select().Column("*").From(m.Name)
	if err = where(stmt.WhereStmt(), m, rval); err != nil {
		return false, err
	}

	size, err := stmt.QueryObjectContext(ctx, true, v)
	if err != nil {
		return false, err
	}
	return size > 0, nil
}

// for update 只能作用于事务
func forUpdate(ctx context.Context, tx *Tx, v TableNamer) error {
	m, rval, err := getModel(tx, v)
	if err != nil {
		return err
	}

	if m.Type == core.View {
		return msgs.NewBuildSQLError("FOR UPDATE", localeutil.Phrase("model %s is view, can not be update data.", m.Name))
	}

	if obj, ok := v.(BeforeUpdater); ok {
		if err = obj.BeforeUpdate(); err != nil {
			return err
		}
	}

	stmt := tx.SQLBuilder().Select().Column("*").From(m.Name).ForUpdate()
	if err = where(stmt.WhereStmt(), m, rval); err != nil {
		return err
	}

	_, err = stmt.QueryObjectContext(ctx, true, v)
	return err
}

// 更新 v 到数据库，默认情况下不更新零值。
// cols 表示必须要更新的列，即使是零值。
//
// 更新依据为每个对象的主键或是唯一索引列。
// 若不存在此两个类型的字段，则返回错误信息。
func update(ctx context.Context, e Engine, v TableNamer, cols ...string) (sql.Result, error) {
	stmt := e.SQLBuilder().Update()

	m, rval, err := getUpdateColumns(e, v, stmt, cols...)
	if err != nil {
		return nil, err
	}

	if err := where(stmt.WhereStmt(), m, rval); err != nil {
		return nil, err
	}

	return stmt.ExecContext(ctx)
}

func save(ctx context.Context, e Engine, v TableNamer, cols ...string) (int64, bool, error) {
	if found, err := e.SelectContext(ctx, v); err != nil || !found {
		id, err := lastInsertID(ctx, e, v)
		return id, true, err
	}

	_, err := update(ctx, e, v, cols...)
	return 0, false, err
}

func getUpdateColumns(e Engine, v TableNamer, stmt *sqlbuilder.UpdateStmt, cols ...string) (*core.Model, reflect.Value, error) {
	m, rval, err := getModel(e, v)
	if err != nil {
		return nil, reflect.Value{}, err
	}
	if m.Type == core.View {
		return nil, reflect.Value{}, msgs.NewBuildSQLError("UPDATE", localeutil.Phrase("model %s is view, can not be update data.", m.Name))
	}

	if obj, ok := v.(BeforeUpdater); ok {
		if err = obj.BeforeUpdate(); err != nil {
			return nil, reflect.Value{}, err
		}
	}

	var occValue any
	for _, col := range m.Columns {
		field := rval.FieldByName(col.GoName)
		if !field.IsValid() {
			return nil, reflect.Value{}, msgs.NewBuildSQLError("UPDATE", localeutil.Phrase("model %[1]s field %[2]s is invalid", m.Name, col.GoName))
		}

		if m.OCC == col { // 乐观锁
			occValue = field.Interface()
		} else if slices.Index(cols, col.Name) >= 0 || !field.IsZero() {
			// 非零值或是明确指定需要更新的列，才会更新
			stmt.Set(col.Name, field.Interface())
		}
	}

	if m.OCC != nil {
		stmt.OCC(m.OCC.Name, occValue)
	}

	stmt.Table(m.Name)

	return m, rval, nil
}

// 将 v 生成 delete 的 sql 语句
func del(ctx context.Context, e Engine, v TableNamer) (sql.Result, error) {
	m, rval, err := getModel(e, v)
	if err != nil {
		return nil, err
	}

	if m.Type == core.View {
		return nil, msgs.NewBuildSQLError("DELETE", localeutil.Phrase("model %s is view, can not be delete data.", m.Name))
	}

	stmt := e.SQLBuilder().Delete().Table(m.Name)
	if err = where(stmt.WhereStmt(), m, rval); err != nil {
		return nil, err
	}

	return stmt.ExecContext(ctx)
}

// rval 为结构体指针组成的数据
func buildInsertManySQL(e Engine, v ...TableNamer) (*sqlbuilder.InsertStmt, error) {
	query := e.SQLBuilder().Insert()
	if len(v) == 0 {
		return query, nil
	}

	var keys []string          // 保存列的顺序，方便后续元素获取值
	var firstType reflect.Type // 记录数组中第一个元素的类型，保证后面的都相同

	for i := range v {
		if obj, ok := v[i].(BeforeInserter); ok {
			if err := obj.BeforeInsert(); err != nil {
				return nil, err
			}
		}

		m, irval, err := getModel(e, v[i])
		if err != nil {
			return nil, err
		}

		if i == 0 { // 第一个元素，需要从中获取列信息。
			firstType = irval.Type()
			query.Table(m.Name)

			for _, col := range m.Columns {
				field := irval.FieldByName(col.GoName)
				if !field.IsValid() {
					return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s field %[2]s is invalid", m.Name, col.GoName))
				}

				// 在为零值的情况下，若该列是 AI 或是有默认值，则过滤掉。无论该零值是否为手动设置的。
				if field.IsZero() && (col.AI || col.HasDefault) {
					continue
				}

				query.KeyValue(col.Name, field.Interface())
				keys = append(keys, col.Name)
			}
		} else { // 之后的元素，只需要获取其对应的值就行
			if firstType != irval.Type() { // 与第一个元素的类型不同
				return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("rows types must be same"))
			}

			vals := make([]any, 0, len(keys))
			for _, name := range keys {
				col := m.FindColumn(name)
				if col == nil {
					return nil, core.ErrColumnNotFound(name)
				}

				field := irval.FieldByName(col.GoName)
				if !field.IsValid() {
					return nil, msgs.NewBuildSQLError("INSERT", localeutil.Phrase("model %[1]s field %[2]s is invalid", m.Name, col.GoName))
				}

				vals = append(vals, field.Interface())
			}
			query.Values(vals...)
		}
	}

	return query, nil
}

func constraintName(table, name string) string { return table + "_" + name }
