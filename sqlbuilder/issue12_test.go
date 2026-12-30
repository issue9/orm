// SPDX-FileCopyrightText: 2014-2026 caixw
//
// SPDX-License-Identifier: MIT

package sqlbuilder_test

import (
	"testing"

	"github.com/issue9/assert/v6"

	"github.com/issue9/orm/v6/internal/sqltest"
	"github.com/issue9/orm/v6/sqlbuilder"
)

// Regress https://github.com/issue9/orm/issues/12
func TestIssue12_deleteWithoutWhere(t *testing.T) {
	a := assert.New(t, false)
	q, args, err := sqlbuilder.Delete(nil).Table("users").SQL()
	a.NotError(err).Empty(args)
	sqltest.Equal(a, q, "DELETE FROM {users}")
}

func TestIssue12_updateOCCWithoutWhere(t *testing.T) {
	a := assert.New(t, false)
	q, args, err := sqlbuilder.Update(nil).Table("users").Set("name", "a").OCC("version", 1).SQL()
	a.NotError(err)
	a.Equal(args, []any{"a", 1, 1})
	sqltest.Equal(a, q, "UPDATE {users} SET {name}=?,{version}={version}+? WHERE (version=?)")
}

func TestIssue12_whereLiteralAtAndQuestion(t *testing.T) {
	a := assert.New(t, false)

	q, args, err := sqlbuilder.Where().And("email='a@b.com'").SQL()
	a.NotError(err).Empty(args)
	sqltest.Equal(a, q, "email='a@b.com'")

	q, args, err = sqlbuilder.Where().And("url LIKE '%?%'").SQL()
	a.NotError(err).Empty(args)
	sqltest.Equal(a, q, "url LIKE '%?%'")

	u := sqlbuilder.Update(nil).Table("users").Set("name", "x").Where("email='a@b.com'")
	q, args, err = u.SQL()
	a.NotError(err).Equal(args, []any{"x"})
	sqltest.Equal(a, q, "UPDATE {users} SET {name}=? WHERE email='a@b.com'")
	combined, err := u.CombineSQL()
	a.NotError(err)
	sqltest.Equal(a, combined, "UPDATE {users} SET {name}='x' WHERE email='a@b.com'")
}
