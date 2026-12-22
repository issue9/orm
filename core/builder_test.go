// SPDX-FileCopyrightText: 2014-2026 caixw
//
// SPDX-License-Identifier: MIT

package core

import (
	"testing"

	"github.com/issue9/assert/v6"
)

func TestSQLBuilder(t *testing.T) {
	a := assert.New(t, false)

	b := NewBuilder()
	b.WBytes('1')
	b.WString("23")

	str := b.String()
	a.Equal("123", str)
	a.Equal(3, b.Len())

	b.Reset()
	str = b.String()
	a.Equal(str, "")
	a.Equal(b.Len(), 0)

	b.WBytes('B', 'y', 't', 'e').
		WRunes('R', 'u', 'n', 'e').
		WString("String")
	str = b.String()
	a.Equal(str, "ByteRuneString")

	b.WBytes('1', '2')
	b.TruncateLast(2)
	str = b.String()
	a.Equal(str, "ByteRuneString").Equal(14, b.Len())

	b.Reset()
	b.QuoteKey("key")
	bs := b.Bytes()
	a.Equal(bs, []byte("{key}"))

	buf := NewBuilder("buf-")
	buf.Append(b)
	bs = buf.Bytes()
	a.Equal(bs, "buf-{key}")
}
