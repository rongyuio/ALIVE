// Package appdir 是应用落盘位置的唯一来源。
//
// 这个包存在的理由是一次真实事故：applog、ui、live 原来各自拼
// os.UserConfigDir()/os.UserCacheDir() + "alive"，于是 mygo build 出的正式版和
// go run 出的开发版写同一个目录——%APPDATA%\ALIVE 和 %APPDATA%\alive 在 Windows
// 上是同一个文件夹。开发版跑一次就把用户的 state.json、登录态和日志写掉了，
// 两个进程还能同时跑（单例锁的 key 不同），互相覆盖。
//
// 现在只有这里算一次，main 在启动最早期调 Init。名字由 mygo.App.Name() 决定：
// mygo build 出的是 mygo.json 的 name，go run 出的是可执行文件名。main 用
// mygo.IsDev() 把开发版改名成 "ALIVE Dev"，名字一换，单例锁和这两个目录一起分开。
package appdir

import (
	"path/filepath"

	"github.com/egoist/mygo"
)

var user, logs string

// Init 算一次落盘根目录。由 main 在 applog.Setup 之前调，之后 User/Logs 才有值。
func Init() error {
	u, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	c, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return err
	}
	user, logs = u, filepath.Join(c, "logs")
	return nil
}

// User 是 state.json 和会话文件的目录。Init 之前或失败时是空串，调用方跳过落盘。
func User() string { return user }

// Logs 是日志目录。
func Logs() string { return logs }
