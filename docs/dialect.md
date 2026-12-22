目前 `dialect` 包内置了 Postgres、Sqlite3、Mysql 和 Mariadb 四种数据库的支持。
如果用户需要其它类型的数据库操作，可以自己实现 `core.Dialect` 接口。

Dialect 需要实现两个部分的内容：其中 `core.Dialect` 是必须要实现的接口，
另外，在 `sqlbuilder` 包中，还提供了一部分 **Hooker 的接口定义，
如果你当前的数据库实现与 sqlbuilder 中的默认实现不一样，则需要自行实现该接口。

比如 `sqlbuilder.InsertDefaultValueHooker` 接口，默认实现采用了比较常用的方法：

```sql
INSERT INTO table DEFAULT VALUES;
```

但是 mysql 不支持该语法，因此 `dialect.Mysql` 实现了该接口以生成 `INSERT INTO table () VALUES ()`，
而 postgres 和 sqlite3 不需要额外实现。
