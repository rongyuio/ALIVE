//go:build !e2e

package main

// instanceName 是开发构建的应用名，也就是数据目录和单实例锁的名字。
//
// 正式版从 mygo.json 的 name 拿到 "ALIVE"，开发构建（go run / go test /
// go build）拿到的是可执行文件名 "alive"：Windows 上 %APPDATA%\alive 和
// %APPDATA%\ALIVE 是同一个文件夹，不换名字就会和正式版共写 state.json。
//
// `mygo dev`（make dev）自己就把开发版命名为 "ALIVE Dev"，main 里因此只在名字
// 还不是这个值时才调 SetName——SetName 会把开发版和正式版拴到一起
// （third_party/mygo/docs/app.md:303）。
//
// e2e 构建用另一个名字（见 automation_e2e.go）：它要和 make dev 同时开着。
const instanceName = "ALIVE Dev"
