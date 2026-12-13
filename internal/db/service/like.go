package service

import (
	"strings"

	"gorm.io/gorm"
)

// escapeLike escapes the LIKE metacharacters (%, _, \) in s so that it matches literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// whereOwnedName matches entities stored as "<prefix>:<name>" whose name is exactly name,
// whatever the prefix. The prefix (a parent ID or a UUID) never contains ":", but the name
// may, so a stored name with another ":" before ":<name>" is a different name that only
// ends in ":<name>" (for example "5:onnx:weights" when looking up "weights").
func whereOwnedName(query *gorm.DB, column string, name string) *gorm.DB {
	escaped := escapeLike(name)
	return query.Where(column+" LIKE ? AND "+column+" NOT LIKE ?", "%:"+escaped, "%:%:"+escaped)
}
