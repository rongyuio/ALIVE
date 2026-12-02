package main

import (
	"flag"
	"fmt"
)

// lintVersion 是钉住的 golangci-lint 版本。
//
// 它是这个版本号唯一的出处：Makefile 用 `buildkit lint-version` 取值，CI 用
// 同一条命令取值。两边各写一份的后果是「本地绿、CI 红」，而两处注释都写着
// 「是同一个值」——那种分叉没有任何判据看得见。
const lintVersion = "v2.15.0"

func lintVersionCmd(args []string) error {
	fs := flag.NewFlagSet("lint-version", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	fmt.Println(lintVersion)
	return nil
}
