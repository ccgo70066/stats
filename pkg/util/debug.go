package util

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"gorm.io/gorm"
)

func DebugLog(ctx context.Context, title, subTitle, content string) {
	entity := &model.DebugLog{
		Title:     title,
		SubTitle:  subTitle,
		Content:   content,
		CreatedAt: time.Now(),
	}
	if err := gorm.G[model.DebugLog](database.DB()).Create(ctx, entity); err != nil {
		log.Printf("crontab: 写入调试日志失败: %v", err)
	}
}

func Trace(data ...any) {
	_, file, line, ok := runtime.Caller(1)
	if ok {
		fmt.Printf("[Trace]: %s:%d\n", file, line)
	}
	for _, d := range data {

		dataJSON, _ := json.MarshalIndent(d, "", "  ")
		//fmt.Println(string(dataJSON))

		//Reset  = "\033[0m"
		//Red    = "\033[31m"
		//Green  = "\033[32m"
		//Yellow = "\033[33m"
		//Blue   = "\033[34m"
		//Bold   = "\033[1m"
		fmt.Printf("\033[33m%s\033[0m", string(dataJSON))
		fmt.Println()
	}
}
