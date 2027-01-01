// SPDX-FileCopyrightText: 2014-2027 caixw
//
// SPDX-License-Identifier: MIT

package dialect

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	xm "github.com/go-sql-driver/mysql"
	"github.com/issue9/localeutil"

	"github.com/issue9/orm/v6/core"
	"github.com/issue9/orm/v6/internal/msgs"
	"github.com/issue9/orm/v6/sqlbuilder"
)

const (
	mysqlEngine  = "mysql_engine"
	mysqlCharset = "mysql_charset"
)

type mysql struct {
	base
	isMariadb bool
	innoDB    bool // 仅此支持事务 DDL
}

var (
	_ sqlbuilder.DropConstraintStmtHooker = &mysql{}
	_ sqlbuilder.InsertDefaultValueHooker = &mysql{}
)

// Mysql 返回一个适配 mysql 的 [core.Dialect] 接口
//
// 支持以下 options 属性
//
//	mysql_charset 字符集，语法为： charset(utf-8)
//	mysql_engine 使用的引擎，语法为： engine(innodb)
func Mysql(driverName string) core.Dialect { return newMysql(false, "mysql", driverName) }

// Mariadb 返回一个适配 mariadb 的 [core.Dialect] 接口
//
// options 属性可参考 [Mysql]，大部分内容是相同的。
func Mariadb(driverName string) core.Dialect { return newMysql(true, "mariadb", driverName) }

func newMysql(isMariadb bool, name, driverName string) core.Dialect {
	return &mysql{
		base:      newBase(name, driverName, '`', '`'),
		isMariadb: isMariadb,
		innoDB:    true, // 两个数据默认都为 true
	}
}

func (m *mysql) Fix(query string, args []any) (string, []any, error) {
	return fixQueryAndArgs(query, args)
}

func (m *mysql) LastInsertIDSQL(_, _ string) (sql string, append bool) { return "", false }

func (m *mysql) VersionSQL() string { return `select version();` }

func (m *mysql) Prepare(query string) (string, map[string]int, error) {
	s, a := PrepareNamedArgs(query)
	return s, a, nil
}

func (m *mysql) CreateTableOptionsSQL(w *core.Builder, options map[string][]string) error {
	if len(options[mysqlEngine]) == 1 {
		engine := options[mysqlEngine][0]
		w.WString(" ENGINE=")
		w.WString(engine)
		w.WBytes(' ')
		m.innoDB = strings.ToLower(engine) == "innodb"
	} else if len(options[mysqlEngine]) > 0 {
		return localeutil.Error("invalid db options %s", mysqlCharset)
	}

	if len(options[mysqlCharset]) == 1 {
		w.WString(" CHARACTER SET=")
		w.WString(options[mysqlCharset][0])
		w.WBytes(' ')
	} else if len(options[mysqlCharset]) > 0 {
		return localeutil.Error("invalid db options %s", mysqlCharset)
	}

	return nil
}

func (m *mysql) LimitSQL(limit any, offset ...any) (string, []any) {
	return mysqlLimitSQL(limit, offset...)
}

func (m *mysql) DropConstraintStmtHook(stmt *sqlbuilder.DropConstraintStmt) ([]string, error) {
	b := core.NewBuilder("ALTER TABLE ").WString(stmt.TableName).WString(" DROP ")
	if stmt.IsPK {
		b.WString(" PRIMARY KEY ")
	} else {
		b.WString(" CONSTRAINT ").QuoteKey(stmt.Name)
	}

	query := b.String()
	return []string{query}, nil
}

func (m *mysql) DropIndexSQL(table, index string) (string, error) {
	if table == "" {
		return "", msgs.NewBuildSQLError("DROP", msgs.UnsetTableName)
	}
	if index == "" {
		return "", msgs.NewBuildSQLError("DROP", msgs.UnsetColumn)
	}

	return core.NewBuilder("ALTER TABLE ").
		QuoteKey(table).
		WString(" DROP INDEX ").
		QuoteKey(index).
		String(), nil
}

func (m *mysql) TruncateTableSQL(table, _ string) ([]string, error) {
	builder := core.NewBuilder("TRUNCATE TABLE ").QuoteKey(table)
	return []string{builder.String()}, nil
}

func (m *mysql) CreateViewSQL(replace, temporary bool, name, selectQuery string, cols []string) ([]string, error) {
	builder := core.NewBuilder("CREATE ")

	if replace {
		builder.WString(" OR REPLACE ")
	}

	if temporary {
		builder.WString(" ALGORITHM=TEMPTABLE ")
	}

	return []string{appendViewBody(builder, name, selectQuery, cols)}, nil
}

func (m *mysql) InsertDefaultValueHook(table string) (string, []any, error) {
	query := core.NewBuilder("INSERT INTO").
		QuoteKey(table).
		WString("() VALUES ()").
		String()

	return query, nil, nil
}

func (m *mysql) TransactionalDDL() bool { return m.innoDB }

func (m *mysql) ExistsSQL(name string, view bool) (string, []any) {
	t := "BASE TABLE"
	if view {
		t = "VIEW"
	}
	return "SELECT TABLE_NAME as name FROM information_schema.tables WHERE TABLE_TYPE=? AND TABLE_NAME=?", []any{t, name}
}

func (m *mysql) SQLType(col *core.Column) (string, error) {
	if col == nil {
		return "", errColIsNil
	}

	switch col.PrimitiveType {
	case core.Bool:
		return m.buildType("BOOLEAN", col, false, 0)
	case core.Int8:
		return m.buildType("SMALLINT", col, false, 1)
	case core.Int16:
		return m.buildType("MEDIUMINT", col, false, 1)
	case core.Int32:
		return m.buildType("INT", col, false, 1)
	case core.Int64, core.Int: // reflect.Int 大小未知，都当作是 BIGINT 处理
		return m.buildType("BIGINT", col, false, 1)
	case core.Uint8:
		return m.buildType("SMALLINT", col, true, 1)
	case core.Uint16:
		return m.buildType("MEDIUMINT", col, true, 1)
	case core.Uint32:
		return m.buildType("INT", col, true, 1)
	case core.Uint64, core.Uint:
		return m.buildType("BIGINT", col, true, 1)
	case core.Float32:
		return m.buildType("FLOAT", col, false, 0)
	case core.Float64:
		return m.buildType("DOUBLE PRECISION", col, false, 0)
	case core.Decimal:
		if len(col.Length) != 2 {
			return "", missLength(col)
		}
		return m.buildType("DECIMAL", col, false, 2)
	case core.String:
		if len(col.Length) == 0 || col.Length[0] == -1 || col.Length[0] > 65533 {
			return m.buildType("LONGTEXT", col, false, 0)
		}
		return m.buildType("VARCHAR", col, false, 1)
	case core.Bytes:
		return m.buildType("BLOB", col, false, 0)
	case core.Time:
		if len(col.Length) == 0 {
			return m.buildType("DATETIME", col, false, 0)
		}
		if col.Length[0] < 0 || col.Length[0] > 6 {
			return "", invalidTimeFractional(col)
		}
		return m.buildType("DATETIME", col, false, 1)
	default:
		return "", errUnsupportedPrimitiveType(col)
	}
}

// l 表示需要取的长度数量
func (m *mysql) buildType(typ string, col *core.Column, unsigned bool, l int) (string, error) {
	w := core.NewBuilder(typ)

	switch {
	case l == 1 && len(col.Length) > 0:
		w.Quote(strconv.Itoa(col.Length[0]), '(', ')')
	case l == 2 && len(col.Length) > 1:
		w.WBytes('(').
			WString(strconv.Itoa(col.Length[0])).
			WBytes(',').
			WString(strconv.Itoa(col.Length[1])).
			WBytes(')')
	}

	if unsigned {
		w.WString(" UNSIGNED")
	}

	if col.AI {
		w.WString(" PRIMARY KEY AUTO_INCREMENT")
	}

	if !col.Nullable {
		w.WString(" NOT NULL")
	}

	if col.HasDefault {
		v, err := m.formatSQL(col)
		if err != nil {
			return "", err
		}
		w.WString(" DEFAULT ").WString(v)
	}

	return w.String(), nil
}

func (m *mysql) formatSQL(col *core.Column) (f string, err error) {
	v := col.Default
	if vv, ok := v.(driver.Valuer); ok {
		v, err = vv.Value()
		if err != nil {
			return "", err
		}
	}

	if v == nil {
		return "NULL", nil
	}

	switch vv := v.(type) {
	case bool:
		if vv {
			return "1", nil
		}
		return "0", nil
	case string:
		return "'" + escapeApostrophe.Replace(vv) + "'", nil
	case time.Time: // datetime
		return formatTime(col, vv)
	case sql.NullTime: // datetime
		return formatTime(col, vv.Time)
	}

	return fmt.Sprint(v), nil
}

func formatTime(col *core.Column, t time.Time) (string, error) {
	t = t.In(time.UTC)

	if len(col.Length) == 0 {
		return "'" + t.Format(datetimeLayouts[0]) + "'", nil
	}
	if len(col.Length) > 1 {
		return "", invalidTimeFractional(col)
	}

	index := col.Length[0]
	if index < 0 || index > 6 {
		return "", invalidTimeFractional(col)
	}
	return "'" + t.Format(datetimeLayouts[index]) + "'", nil
}

func (m *mysql) Backup(dsn, dest string) (err error) {
	var conf *xm.Config
	conf, err = xm.ParseDSN(dsn)
	if err != nil {
		return err
	}

	if conf.DBName == "" {
		panic("未指定数据库名")
	}

	var h, p string
	h, p, err = net.SplitHostPort(conf.Addr)
	if err != nil {
		return err
	}

	var output *os.File
	output, err = os.Create(dest)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, output.Close())
	}()

	cmd := newCommand("mysqldump", []string{}, []string{
		buildCmdArgs("--host", h),
		buildCmdArgs("--port", p),
		buildCmdArgs("--protocol", conf.Net),
		buildCmdArgs("--user", conf.User),
		buildCmdArgs("--password", conf.Passwd),
		conf.DBName,
	})
	cmd.Stderr = os.Stderr
	cmd.Stdout = output

	err = cmd.Run() // defer 需要用到
	return err
}
