// SPDX-FileCopyrightText: 2014-2027 caixw
//
// SPDX-License-Identifier: MIT

package core

import (
	"slices"

	"github.com/issue9/localeutil"
)

var errInvalidColumnType = localeutil.Error("column type invalid")

// ErrInvalidColumnType 无效的列类型
//
// 当一个数据无法表达为数据库中的对应的字段类型时返回此错误。
func ErrInvalidColumnType() error { return errInvalidColumnType }

// ErrColumnNotFound 返回列不存在的错误
func ErrColumnNotFound(s string) error { return localeutil.Error("not found column %s", s) }

// Column 列结构
type Column struct {
	Name       string // 数据库的字段名
	AI         bool
	Nullable   bool
	HasDefault bool
	Default    any
	Length     []int

	PrimitiveType PrimitiveType
	GoName        string // Go 中的字段名
}

// NewColumn 从 Go 类型中生成 [Column]
func NewColumn(p PrimitiveType) (*Column, error) {
	if p <= Auto || p >= maxPrimitiveType {
		return nil, ErrInvalidColumnType()
	}

	return &Column{
		PrimitiveType: p,
	}, nil
}

// Clone 复制 Column
func (c *Column) Clone() *Column {
	cc := &Column{}
	*cc = *c
	return cc
}

// Check 检测 [Column] 内容是否合法
func (c *Column) Check() error {
	if c.AI && c.HasDefault {
		return localeutil.Error("ai can not has default")
	}

	if c.AI && c.Nullable {
		return localeutil.Error("ai can not has nullable")
	}

	if c.PrimitiveType == String || c.PrimitiveType == Bytes {
		if len(c.Length) > 0 && (c.Length[0] < -1 || c.Length[0] == 0) {
			return localeutil.Error("the length of column %s must be great than 0 or equal -1", c.Name)
		}
	} else {
		for _, v := range c.Length {
			if v < 0 {
				return localeutil.Error("the length of column %s must be great than 0 or equal 0", c.Name)
			}
		}
	}

	return nil
}

// AddColumns 添加新列
func (m *Model) AddColumns(col ...*Column) error {
	for _, c := range col {
		if err := m.AddColumn(c); err != nil {
			return err
		}
	}

	return nil
}

// AddColumn 添加新列
//
// 按添加顺序确定位置，越早添加的越在前。
func (m *Model) AddColumn(col *Column) error {
	if col.Name == "" {
		return localeutil.Error("column must has a name")
	}

	if m.FindColumn(col.Name) != nil {
		return localeutil.Error("column %s already exists", col.Name)
	}

	m.Columns = append(m.Columns, col)

	if col.AI {
		return m.SetAutoIncrement(col)
	}
	return nil
}

// FindColumn 查找指定名称的列
//
// 不存在该列则返回 nil
func (m *Model) FindColumn(name string) *Column {
	for _, col := range m.Columns {
		if col.Name == name {
			return col
		}
	}
	return nil
}

func (m *Model) columnExists(col *Column) bool { return slices.Contains(m.Columns, col) }
