package main

import (
	"context"
	"log"

	"PushMe/constant"
	"PushMe/internal/core"
	db "PushMe/internal/models"
	"PushMe/internal/setting"
	"PushMe/internal/ui"

	"github.com/egoist/mygo"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if err := db.InitDb(constant.DbPath); err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	store, err := setting.NewStore(constant.SettingPath)
	if err != nil {
		log.Fatalf("加载设置失败: %v", err)
	}
	c, err := core.New(store)
	if err != nil {
		log.Fatalf("初始化消息核心失败: %v", err)
	}
	a := ui.New(c, store)
	a.Install()
	c.Start(context.Background())

	runErr := mygo.App.Run()
	c.Close()
	if sqlDB, err := db.Db.DB(); err == nil {
		_ = sqlDB.Close()
	}
	if runErr != nil {
		log.Fatal(runErr)
	}
}
