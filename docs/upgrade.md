
upgrade 可以当作是数据库升级的小助手，在大部分情况下，都能胜任。
如果数据库本身是支持事务中执行 DDL 的，那么在执行失败时，会回滚。

```go
type User struct {
    ID   int64  `orm:"name(id);ai"`
    Name string `orm:"name(name);len(20)"` // 新加的列
}

func (u *User) TableName() string { return "users" }

u, err := db.Upgrade(&User{})
if err != nil {
    panic(err)
}

err = u.
    AddColumn("name").      // 将该列添加到数据库
    DropColumn("username"). // 删除数据库中的 username 列
    Do()                    // 执行以上操作
```
