// Package appdir 是应用落盘位置的唯一来源。
//
// 这个包存在的理由是一次真实事故：applog、ui、live 原来各自拼
// os.UserConfigDir()/os.UserCacheDir() + "alive"，于是 mygo build 出的正式版和
// go run 出的开发版写同一个目录——%APPDATA%\ALIVE 和 %APPDATA%\alive 在 Windows
// 上是同一个文件夹。开发版跑一次就把用户的 state.json（含登录态）和日志写掉了，
// 两个进程还能同时跑（单例锁的 key 不同），互相覆盖。
//
// 现在只有这里算一次，main 在启动最早期调 Init。两个目录都走 MyGo 的
// App.Path：名字由 mygo.App.Name() 决定——mygo build 出的是 mygo.json 的 name，
// `mygo dev` 的是 "ALIVE Dev"（框架自己命名的），go run / e2e 的是
// instanceName。名字一换，单例锁和这两个目录一起分开。
package appdir

import (
	"github.com/egoist/mygo"
)

var user, logs string

// Init 算一次落盘根目录。由 main 在 applog.Setup 之前调，之后 User/Logs 才有值。
//
// 日志走 PathLogs 而不是 PathCache：那是 MyGo 给日志定的位置
// （docs/app.md:296「PathLogs | where to write logs」），Windows 上是
// %APPDATA%\<name>\logs。缓存目录丢得起，日志丢不起——排障时按文档找到的必须是
// 真正在写的那个目录。
func Init() error {
	u, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	l, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return err
	}
	user, logs = u, l
	return nil
}

// User 是 state.json（含登录态）的目录。Init 之前或失败时是空串，调用方跳过落盘。
func User() string { return user }

// Logs 是日志目录。
func Logs() string { return logs }
