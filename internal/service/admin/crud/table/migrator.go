package table

import (
	"context"
	"errors"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"

	"gorm.io/gorm"
)

// TableExists 判断表是否存在
func TableExists(ctx context.Context, table string) bool {
	return Current().TableExists(ctx, table)
}

// DropTable 删除数据表
func DropTable(ctx context.Context, table string) error {
	return database.DB().WithContext(ctx).Exec(Current().DropTableSQL(table)).Error
}

// ColumnExists 判断列是否存在
func ColumnExists(ctx context.Context, table, column string) bool {
	return Current().ColumnExists(ctx, table, column)
}

// QuoteIdent 按当前方言规则包裹标识符
func QuoteIdent(s string) string {
	return Current().QuoteIdent(s)
}

// CreateTable 按字段定义创建数据表
func CreateTable(ctx context.Context, tableName string, table dto.CRUDTable, fields []dto.CRUDFields, sqls *[]string) error {
	db := database.DB().WithContext(ctx)
	for _, sql := range Current().CreateTableSQL(tableName, table.Comment, fields) {
		if err := execAndLog(db, sqls, sql); err != nil {
			return err
		}
	}
	return nil
}

// SyncTableDesign 将 DesignChange 中的字段变更同步到已存在的数据表
func SyncTableDesign(ctx context.Context, tableName string, table dto.CRUDTable, fields []dto.CRUDFields, sqls *[]string) error {
	changes := table.DesignChange
	hasChange := false
	for _, c := range changes {
		if c.Sync {
			hasChange = true
			break
		}
	}
	if !hasChange {
		return nil
	}

	db := database.DB().WithContext(ctx)
	d := Current()

	// 第一轮: 改名与删除（优先执行，避免先改名再改属性时找不到字段）
	for _, c := range changes {
		if !c.Sync {
			continue
		}
		switch c.Type {
		case "change-field-name":
			if !ColumnExists(ctx, tableName, c.Name) {
				return errors.New("rename field does not exist: " + c.Name)
			}
			if err := execAndLog(db, sqls, d.RenameColumnSQL(tableName, c.Name, c.NewName)); err != nil {
				return err
			}
		case "del-field":
			if f, ok := findFieldByName(fields, c.Name); ok && f.PrimaryKey {
				continue // 跳过主键字段删除
			}
			if !ColumnExists(ctx, tableName, c.Name) {
				return errors.New("field does not exist: " + c.Name)
			}
			if err := execAndLog(db, sqls, d.DropColumnSQL(tableName, c.Name)); err != nil {
				return err
			}
		}
	}

	// 第二轮: 修改属性与添加
	for _, c := range changes {
		if !c.Sync {
			continue
		}
		switch c.Type {
		case "change-field-attr":
			f, ok := findFieldByName(fields, c.Name)
			if !ok {
				return errors.New("property field does not exist: " + c.Name)
			}
			if f.PrimaryKey {
				continue // 主键字段跳过
			}
			if !ColumnExists(ctx, tableName, c.Name) {
				return errors.New("property field does not exist: " + c.Name)
			}
			for _, sql := range d.AlterColumnSQL(ctx, tableName, f) {
				if err := execAndLog(db, sqls, sql); err != nil {
					return err
				}
			}
		case "add-field":
			f, ok := findFieldByName(fields, c.NewName)
			if !ok {
				return errors.New("field does not exist: " + c.NewName)
			}
			if f.PrimaryKey {
				continue // 主键字段跳过
			}
			if ColumnExists(ctx, tableName, c.NewName) {
				return errors.New("field already exists: " + c.NewName)
			}
			for _, sql := range d.AddColumnSQL(tableName, f) {
				if err := execAndLog(db, sqls, sql); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// findFieldByName 按字段名查找字段
func findFieldByName(fields []dto.CRUDFields, name string) (dto.CRUDFields, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return dto.CRUDFields{}, false
}

// execAndLog 执行 SQL 并追加到日志列表
func execAndLog(db *gorm.DB, sqls *[]string, sql string) error {
	if sqls != nil {
		*sqls = append(*sqls, sql)
	}
	return db.Exec(sql).Error
}
