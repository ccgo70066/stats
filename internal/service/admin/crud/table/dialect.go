package table

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
)

// Dialect 抽象 CRUD 生成器的数据库方言差异，涵盖元数据读取与 DDL 生成两部分。
// 元数据读取方法返回对应方言的原始 SQL（占位符与调用方约定一致），
// DDL 方法返回可依次执行的 SQL 语句列表。
type Dialect interface {
	// QuoteIdent 按方言规则包裹标识符（PG 双引号 / MySQL 反引号）
	QuoteIdent(s string) string

	// —— 元数据读取 SQL ——

	// TablesSQL 数据表列表 SQL，返回列 table、comment；
	// hasExclusion 为 true 时包含一个 NOT IN (?) 占位符，参数为排除表名切片
	TablesSQL(hasExclusion bool) string
	// FieldsSQL 字段列表 SQL，返回列 name、comment、is_pk；参数为表名
	FieldsSQL() string
	// ColumnsSQL 字段完整元数据 SQL，扫描进 RawColumn；参数为表名
	ColumnsSQL() string
	// FieldCommentsSQL 字段注释 SQL，返回列 name、comment；参数为表名
	FieldCommentsSQL() string
	// TableCommentSQL 表注释 SQL，返回单列 comment；参数为表名
	TableCommentSQL() string

	// —— 存在性与约束的实时查询 ——

	// TableExists 判断数据表是否存在
	TableExists(ctx context.Context, table string) bool
	// ColumnExists 判断列是否存在
	ColumnExists(ctx context.Context, table, column string) bool
	// UniqueConstraints 返回列上的单列唯一约束名（排除主键）
	UniqueConstraints(ctx context.Context, table, column string) []string

	// —— DDL 生成 ——

	// NativeType 将字段的规范化类型映射为方言原生列类型（不含约束/默认值）
	NativeType(f dto.CRUDFields) string
	// CreateTableSQL 生成建表相关的全部语句（含表/列注释）
	CreateTableSQL(tableName, comment string, fields []dto.CRUDFields) []string
	// AddColumnSQL 生成新增列的全部语句（含列注释）
	AddColumnSQL(tableName string, f dto.CRUDFields) []string
	// AlterColumnSQL 生成修改列属性的全部语句（类型/可空/默认值/唯一/注释）
	AlterColumnSQL(ctx context.Context, tableName string, f dto.CRUDFields) []string
	// RenameColumnSQL 生成重命名列语句
	RenameColumnSQL(tableName, oldName, newName string) string
	// DropColumnSQL 生成删除列语句
	DropColumnSQL(tableName, column string) string
	// DropTableSQL 生成删除表语句
	DropTableSQL(tableName string) string
}

// Current 依据配置的 database.type 返回当前方言实现，默认 PostgreSQL
func Current() Dialect {
	if strings.ToLower(strings.TrimSpace(config.Get().Database.Type)) == "mysql" {
		return mysqlDialect{}
	}
	return postgresDialect{}
}
