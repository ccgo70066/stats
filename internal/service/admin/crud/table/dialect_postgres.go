package table

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
)

// postgresDialect PostgreSQL 方言实现
type postgresDialect struct{}

func (postgresDialect) QuoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func (postgresDialect) TablesSQL(hasExclusion bool) string {
	q := `
SELECT
    c.relname AS "table",
    COALESCE(obj_description(c.oid, 'pg_class'), '') AS "comment"
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind = 'r'
    AND n.nspname = current_schema()
`
	if hasExclusion {
		q += "    AND c.relname NOT IN (?)\n"
	}
	q += "ORDER BY c.relname"
	return q
}

func (postgresDialect) FieldsSQL() string {
	return `
SELECT
    a.attname AS "name",
    COALESCE(col_description(a.attrelid, a.attnum), '') AS "comment",
    EXISTS (
        SELECT 1
        FROM pg_catalog.pg_index i
        WHERE i.indrelid = a.attrelid
            AND i.indisprimary
            AND a.attnum = ANY(i.indkey)
    ) AS "is_pk"
FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = current_schema()
    AND c.relname = ?
    AND a.attnum > 0
    AND NOT a.attisdropped
ORDER BY a.attnum
`
}

func (postgresDialect) ColumnsSQL() string {
	return `
SELECT
    c.column_name AS "name",
    c.data_type AS "data_type",
    c.character_maximum_length AS "length",
    c.numeric_precision AS "numeric_precision",
    c.numeric_scale AS "numeric_scale",
    c.is_nullable AS "is_nullable",
    c.column_default AS "column_default",
    c.is_identity AS "is_identity",
    c.identity_generation AS "identity_generation",
    COALESCE(pg_catalog.col_description(t.oid, c.ordinal_position), '') AS "comment",
    EXISTS (
        SELECT 1 FROM pg_catalog.pg_index i
        WHERE i.indrelid = t.oid
            AND i.indisprimary
            AND c.ordinal_position = ANY(i.indkey)
    ) AS "is_pk",
    EXISTS (
        SELECT 1 FROM pg_catalog.pg_index i
        WHERE i.indrelid = t.oid
            AND i.indisunique
            AND NOT i.indisprimary
            AND array_length(i.indkey, 1) = 1
            AND c.ordinal_position = ANY(i.indkey)
    ) AS "is_unique"
FROM information_schema.columns c
JOIN pg_catalog.pg_class t ON t.relname = c.table_name
JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace AND n.nspname = c.table_schema
WHERE c.table_schema = current_schema()
    AND c.table_name = ?
ORDER BY c.ordinal_position
`
}

func (postgresDialect) FieldCommentsSQL() string {
	return `
SELECT
    a.attname AS "name",
    COALESCE(col_description(a.attrelid, a.attnum), '') AS "comment"
FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = current_schema()
    AND c.relname = ?
    AND a.attnum > 0
    AND NOT a.attisdropped`
}

func (postgresDialect) TableCommentSQL() string {
	return `
SELECT COALESCE(obj_description(t.oid, 'pg_class'), '') AS "comment"
FROM pg_catalog.pg_class t
JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
WHERE n.nspname = current_schema()
    AND t.relname = ?`
}

func (postgresDialect) TableExists(ctx context.Context, table string) bool {
	var exists bool
	if err := database.DB().WithContext(ctx).Raw("SELECT to_regclass(?) IS NOT NULL", table).Scan(&exists).Error; err != nil {
		return false
	}
	return exists
}

func (postgresDialect) ColumnExists(ctx context.Context, table, column string) bool {
	var count int64
	database.DB().WithContext(ctx).Raw(
		`SELECT COUNT(*) FROM information_schema.columns
WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
		table, column).Scan(&count)
	return count > 0
}

func (postgresDialect) UniqueConstraints(ctx context.Context, table, column string) []string {
	var names []string
	database.DB().WithContext(ctx).Raw(`
SELECT tc.constraint_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON kcu.constraint_name = tc.constraint_name AND kcu.table_schema = tc.table_schema
WHERE tc.table_schema = current_schema() AND tc.table_name = ? AND tc.constraint_type = 'UNIQUE' AND kcu.column_name = ?`,
		table, column).Scan(&names)
	return names
}

// NativeType 规范化类型映射为 PostgreSQL 原生列类型
func (postgresDialect) NativeType(f dto.CRUDFields) string {
	if f.DataType != "" {
		return f.DataType
	}
	switch f.Type {
	case "varchar", "char":
		if f.Length > 0 {
			return fmt.Sprintf("%s(%d)", f.Type, f.Length)
		}
	case "numeric":
		if f.Length > 0 && f.Precision > 0 {
			return fmt.Sprintf("numeric(%d,%d)", f.Length, f.Precision)
		}
	}
	return f.Type
}

func (d postgresDialect) CreateTableSQL(tableName, comment string, fields []dto.CRUDFields) []string {
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE IF NOT EXISTS %s (\n", d.QuoteIdent(tableName))
	cols := make([]string, 0, len(fields))
	for _, f := range fields {
		if f.Name == "" {
			continue
		}
		if f.PrimaryKey {
			cols = append(cols, "    "+d.QuoteIdent(f.Name)+" "+d.pkType(f)+" PRIMARY KEY")
		} else {
			cols = append(cols, "    "+d.QuoteIdent(f.Name)+" "+d.columnDef(f))
		}
	}
	b.WriteString(strings.Join(cols, ",\n"))
	b.WriteString("\n);")

	sqls := []string{b.String()}
	if comment != "" {
		sqls = append(sqls, "COMMENT ON TABLE "+d.QuoteIdent(tableName)+" IS '"+pgQuote(comment)+"'")
	}
	for _, f := range fields {
		if f.Name != "" && f.Comment != "" {
			sqls = append(sqls, d.commentColumnSQL(tableName, f.Name, f.Comment))
		}
	}
	return sqls
}

func (d postgresDialect) AddColumnSQL(tableName string, f dto.CRUDFields) []string {
	sqls := []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", d.QuoteIdent(tableName), d.QuoteIdent(f.Name), d.columnDef(f))}
	if f.Comment != "" {
		sqls = append(sqls, d.commentColumnSQL(tableName, f.Name, f.Comment))
	}
	return sqls
}

func (d postgresDialect) AlterColumnSQL(ctx context.Context, tableName string, f dto.CRUDFields) []string {
	col := d.QuoteIdent(f.Name)
	tbl := d.QuoteIdent(tableName)
	sqls := []string{
		fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s", tbl, col, d.NativeType(f)),
	}

	nullOp := "DROP NOT NULL"
	if !f.Null && !f.PrimaryKey {
		nullOp = "SET NOT NULL"
	}
	sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s", tbl, col, nullOp))

	if def := d.defaultValue(f); def != "" {
		sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", tbl, col, def))
	} else {
		sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", tbl, col))
	}

	// 唯一约束（主键隐含唯一，跳过）
	if !f.PrimaryKey {
		existing := d.UniqueConstraints(ctx, tableName, f.Name)
		if f.Unique {
			if len(existing) == 0 {
				constraint := fmt.Sprintf("%s_%s_key", tableName, f.Name)
				sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s)", tbl, d.QuoteIdent(constraint), col))
			}
		} else {
			for _, name := range existing {
				sqls = append(sqls, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", tbl, d.QuoteIdent(name)))
			}
		}
	}

	if f.Comment != "" {
		sqls = append(sqls, d.commentColumnSQL(tableName, f.Name, f.Comment))
	}
	return sqls
}

func (d postgresDialect) RenameColumnSQL(tableName, oldName, newName string) string {
	return fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", d.QuoteIdent(tableName), d.QuoteIdent(oldName), d.QuoteIdent(newName))
}

func (d postgresDialect) DropColumnSQL(tableName, column string) string {
	return fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QuoteIdent(tableName), d.QuoteIdent(column))
}

func (d postgresDialect) DropTableSQL(tableName string) string {
	return "DROP TABLE IF EXISTS " + d.QuoteIdent(tableName)
}

// columnDef 完整列定义（类型 + NOT NULL + UNIQUE + DEFAULT）
func (d postgresDialect) columnDef(f dto.CRUDFields) string {
	var b strings.Builder
	b.WriteString(d.NativeType(f))
	if !f.Null && !f.PrimaryKey {
		b.WriteString(" NOT NULL")
	}
	if f.Unique && !f.PrimaryKey {
		b.WriteString(" UNIQUE")
	}
	if def := d.defaultValue(f); def != "" {
		fmt.Fprintf(&b, " DEFAULT %s", def)
	}
	return b.String()
}

// pkType 主键列类型（含 IDENTITY 生成策略）
func (d postgresDialect) pkType(f dto.CRUDFields) string {
	switch f.Generated {
	case "GENERATED ALWAYS":
		return d.NativeType(f) + " GENERATED ALWAYS AS IDENTITY"
	case "GENERATED BY DEFAULT":
		return d.NativeType(f) + " GENERATED BY DEFAULT AS IDENTITY"
	}
	return d.NativeType(f)
}

// defaultValue 默认值表达式；无默认值返回空串
func (d postgresDialect) defaultValue(f dto.CRUDFields) string {
	switch f.DefaultType {
	case "EMPTY STRING":
		return "''"
	case "INPUT":
		if f.Default == "" {
			return ""
		}
		switch f.Type {
		case "jsonb":
			return "'" + jsonbDefault(f.Default) + "'::jsonb"
		case "varchar", "char", "text", "uuid":
			return "'" + pgQuote(f.Default) + "'"
		default:
			return f.Default
		}
	}
	return ""
}

// commentColumnSQL 列注释语句（COMMENT 不接受占位符，需内联并转义单引号）
func (d postgresDialect) commentColumnSQL(table, column, comment string) string {
	return "COMMENT ON COLUMN " + d.QuoteIdent(table) + "." + d.QuoteIdent(column) + " IS '" + pgQuote(comment) + "'"
}

// pgQuote 转义 PostgreSQL 单引号字符串
func pgQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// jsonbDefault 将 jsonb 默认值规范为合法 JSON 数组文本
func jsonbDefault(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "[") {
		// 已组装为数组: 单引号数组规范为双引号，合法 JSON 原样保留
		if !json.Valid([]byte(v)) {
			return strings.ReplaceAll(v, "'", `"`)
		}
		return v
	}
	// 逗号分隔形式转换 opt0,opt1 -> ["opt0","opt1"]
	parts := strings.Split(v, ",")
	for i := range parts {
		parts[i] = `"` + strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(parts[i]), `\`, `\\`), `"`, `\"`) + `"`
	}
	return "[" + strings.Join(parts, ",") + "]"
}
