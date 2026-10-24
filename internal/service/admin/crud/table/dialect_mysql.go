package table

import (
	"context"
	"fmt"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
)

// mysqlDialect MySQL 方言实现（面向 MySQL 8.0+）
type mysqlDialect struct{}

func (mysqlDialect) QuoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

func (mysqlDialect) TablesSQL(hasExclusion bool) string {
	q := `
SELECT
    table_name AS ` + "`table`" + `,
    COALESCE(table_comment, '') AS ` + "`comment`" + `
FROM information_schema.tables
WHERE table_schema = DATABASE()
    AND table_type = 'BASE TABLE'
`
	if hasExclusion {
		q += "    AND table_name NOT IN (?)\n"
	}
	q += "ORDER BY table_name"
	return q
}

func (mysqlDialect) FieldsSQL() string {
	return `
SELECT
    column_name AS ` + "`name`" + `,
    COALESCE(column_comment, '') AS ` + "`comment`" + `,
    (column_key = 'PRI') AS ` + "`is_pk`" + `
FROM information_schema.columns
WHERE table_schema = DATABASE()
    AND table_name = ?
ORDER BY ordinal_position
`
}

func (mysqlDialect) ColumnsSQL() string {
	return `
SELECT
    c.column_name AS ` + "`name`" + `,
    CASE WHEN c.column_type = 'tinyint(1)' THEN 'boolean' ELSE c.data_type END AS ` + "`data_type`" + `,
    c.character_maximum_length AS ` + "`length`" + `,
    c.numeric_precision AS ` + "`numeric_precision`" + `,
    c.numeric_scale AS ` + "`numeric_scale`" + `,
    c.is_nullable AS ` + "`is_nullable`" + `,
    c.column_default AS ` + "`column_default`" + `,
    CASE WHEN c.extra LIKE '%auto_increment%' THEN 'YES' ELSE 'NO' END AS ` + "`is_identity`" + `,
    CASE WHEN c.extra LIKE '%auto_increment%' THEN 'BY DEFAULT' ELSE '' END AS ` + "`identity_generation`" + `,
    COALESCE(c.column_comment, '') AS ` + "`comment`" + `,
    (c.column_key = 'PRI') AS ` + "`is_pk`" + `,
    (c.column_key = 'UNI') AS ` + "`is_unique`" + `
FROM information_schema.columns c
WHERE c.table_schema = DATABASE()
    AND c.table_name = ?
ORDER BY c.ordinal_position
`
}

func (mysqlDialect) FieldCommentsSQL() string {
	return `
SELECT
    column_name AS ` + "`name`" + `,
    COALESCE(column_comment, '') AS ` + "`comment`" + `
FROM information_schema.columns
WHERE table_schema = DATABASE()
    AND table_name = ?
ORDER BY ordinal_position`
}

func (mysqlDialect) TableCommentSQL() string {
	return `
SELECT COALESCE(table_comment, '') AS ` + "`comment`" + `
FROM information_schema.tables
WHERE table_schema = DATABASE()
    AND table_name = ?`
}

func (mysqlDialect) TableExists(ctx context.Context, table string) bool {
	var count int64
	if err := database.DB().WithContext(ctx).Raw(
		`SELECT COUNT(*) FROM information_schema.tables
WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' AND table_name = ?`, table).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func (mysqlDialect) ColumnExists(ctx context.Context, table, column string) bool {
	var count int64
	database.DB().WithContext(ctx).Raw(
		`SELECT COUNT(*) FROM information_schema.columns
WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
		table, column).Scan(&count)
	return count > 0
}

func (mysqlDialect) UniqueConstraints(ctx context.Context, table, column string) []string {
	var names []string
	database.DB().WithContext(ctx).Raw(`
SELECT s.index_name
FROM information_schema.statistics s
WHERE s.table_schema = DATABASE()
    AND s.table_name = ?
    AND s.column_name = ?
    AND s.seq_in_index = 1
    AND s.non_unique = 0
    AND s.index_name <> 'PRIMARY'
    AND (
        SELECT COUNT(*) FROM information_schema.statistics s2
        WHERE s2.table_schema = s.table_schema AND s2.table_name = s.table_name AND s2.index_name = s.index_name
    ) = 1`,
		table, column).Scan(&names)
	return names
}

// NativeType 规范化类型映射为 MySQL 原生列类型
func (mysqlDialect) NativeType(f dto.CRUDFields) string {
	if f.DataType != "" {
		return f.DataType
	}
	switch f.Type {
	case "varchar":
		if f.Length > 0 {
			return fmt.Sprintf("varchar(%d)", f.Length)
		}
		return "varchar(255)"
	case "char":
		if f.Length > 0 {
			return fmt.Sprintf("char(%d)", f.Length)
		}
		return "char(255)"
	case "text":
		return "text"
	case "uuid":
		return "char(36)"
	case "bigint":
		return "bigint"
	case "integer":
		return "int"
	case "smallint":
		return "smallint"
	case "boolean":
		return "tinyint(1)"
	case "numeric":
		if f.Length > 0 && f.Precision > 0 {
			return fmt.Sprintf("decimal(%d,%d)", f.Length, f.Precision)
		}
		return "decimal(10,2)"
	case "real":
		return "float"
	case "double precision":
		return "double"
	case "json", "jsonb", "array":
		return "json"
	case "date":
		return "date"
	case "timestamp":
		return "datetime"
	case "timestamptz":
		return "datetime(3)"
	case "time", "timetz":
		return "time"
	default:
		return f.Type
	}
}

func (d mysqlDialect) CreateTableSQL(tableName, comment string, fields []dto.CRUDFields) []string {
	cols := make([]string, 0, len(fields)+1)
	pkName := ""
	for _, f := range fields {
		if f.Name == "" {
			continue
		}
		if f.PrimaryKey {
			pkName = f.Name
			cols = append(cols, d.QuoteIdent(f.Name)+" "+d.pkDef(f))
		} else {
			cols = append(cols, d.QuoteIdent(f.Name)+" "+d.columnDef(f))
		}
	}
	if pkName != "" {
		cols = append(cols, "PRIMARY KEY ("+d.QuoteIdent(pkName)+")")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE IF NOT EXISTS %s (\n    %s\n)", d.QuoteIdent(tableName), strings.Join(cols, ",\n    "))
	b.WriteString(" ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci")
	if comment != "" {
		b.WriteString(" COMMENT='" + mysqlQuote(comment) + "'")
	}
	return []string{b.String()}
}

func (d mysqlDialect) AddColumnSQL(tableName string, f dto.CRUDFields) []string {
	return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", d.QuoteIdent(tableName), d.QuoteIdent(f.Name), d.columnDef(f))}
}

func (d mysqlDialect) AlterColumnSQL(ctx context.Context, tableName string, f dto.CRUDFields) []string {
	// MODIFY COLUMN 需重述完整列定义（类型 + 可空 + 默认值 + 注释），唯一约束单独维护
	def := d.NativeType(f) + d.nullClause(f) + d.defaultClause(f) + d.commentClause(f)
	sqls := []string{fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s", d.QuoteIdent(tableName), d.QuoteIdent(f.Name), strings.TrimSpace(def))}

	if !f.PrimaryKey {
		existing := d.UniqueConstraints(ctx, tableName, f.Name)
		if f.Unique {
			if len(existing) == 0 {
				name := fmt.Sprintf("%s_%s_key", tableName, f.Name)
				sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s ADD UNIQUE KEY %s (%s)", d.QuoteIdent(tableName), d.QuoteIdent(name), d.QuoteIdent(f.Name)))
			}
		} else {
			for _, name := range existing {
				sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", d.QuoteIdent(tableName), d.QuoteIdent(name)))
			}
		}
	}
	return sqls
}

func (d mysqlDialect) RenameColumnSQL(tableName, oldName, newName string) string {
	return fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", d.QuoteIdent(tableName), d.QuoteIdent(oldName), d.QuoteIdent(newName))
}

func (d mysqlDialect) DropColumnSQL(tableName, column string) string {
	return fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QuoteIdent(tableName), d.QuoteIdent(column))
}

func (d mysqlDialect) DropTableSQL(tableName string) string {
	return "DROP TABLE IF EXISTS " + d.QuoteIdent(tableName)
}

// columnDef 完整列定义（类型 + NOT NULL + DEFAULT + UNIQUE + COMMENT）
func (d mysqlDialect) columnDef(f dto.CRUDFields) string {
	var b strings.Builder
	b.WriteString(d.NativeType(f))
	b.WriteString(d.nullClause(f))
	b.WriteString(d.defaultClause(f))
	if f.Unique && !f.PrimaryKey {
		b.WriteString(" UNIQUE")
	}
	b.WriteString(d.commentClause(f))
	return strings.TrimSpace(b.String())
}

// pkDef 主键列定义（整型自增主键使用 AUTO_INCREMENT，主键约束在建表语句末尾统一声明）
func (d mysqlDialect) pkDef(f dto.CRUDFields) string {
	var b strings.Builder
	b.WriteString(d.NativeType(f))
	b.WriteString(" NOT NULL")
	if f.Generated != "" {
		b.WriteString(" AUTO_INCREMENT")
	}
	b.WriteString(d.commentClause(f))
	return strings.TrimSpace(b.String())
}

// nullClause 非空约束
func (mysqlDialect) nullClause(f dto.CRUDFields) string {
	if !f.Null && !f.PrimaryKey {
		return " NOT NULL"
	}
	return ""
}

// defaultClause 默认值子句；无默认值或类型不支持字面量默认值时返回空串
func (d mysqlDialect) defaultClause(f dto.CRUDFields) string {
	if def := d.defaultValue(f); def != "" {
		return " DEFAULT " + def
	}
	return ""
}

// commentClause 内联列注释子句
func (d mysqlDialect) commentClause(f dto.CRUDFields) string {
	if f.Comment == "" {
		return ""
	}
	return " COMMENT '" + mysqlQuote(f.Comment) + "'"
}

// defaultValue 默认值表达式；MySQL 的 TEXT/JSON 等类型不支持字面量默认值，返回空串跳过
func (d mysqlDialect) defaultValue(f dto.CRUDFields) string {
	if f.PrimaryKey {
		return ""
	}
	switch f.Type {
	case "text", "json", "jsonb", "array":
		return ""
	}
	switch f.DefaultType {
	case "EMPTY STRING":
		return "''"
	case "INPUT":
		if f.Default == "" {
			return ""
		}
		switch f.Type {
		case "varchar", "char", "uuid":
			return "'" + mysqlQuote(f.Default) + "'"
		case "boolean":
			switch strings.ToLower(strings.TrimSpace(f.Default)) {
			case "true", "t", "yes", "y":
				return "1"
			case "false", "f", "no", "n":
				return "0"
			}
			return f.Default
		default:
			return f.Default
		}
	}
	return ""
}

// mysqlQuote 转义 MySQL 单引号字符串（反斜杠与单引号）
func mysqlQuote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s)
}
