package main

import (
	"log"
	"os"
	"runtime/pprof"
	"strings"
)

// startCPUProfileFromEnv 按 DFO_CPU_PROFILE 采集本进程 CPU 剖析。
// 返回的清理函数在进程退出时停止采集并关闭文件；未设置环境变量时是空操作。
//
// 只用于启动耗时诊断：正常服务端运行不需要这个开关，也不因此多占任何资源。
func startCPUProfileFromEnv() func() {
	path := strings.TrimSpace(os.Getenv("DFO_CPU_PROFILE"))
	if path == "" {
		return func() {}
	}
	f, err := os.Create(path)
	if err != nil {
		log.Printf("CPU profile: cannot create %s: %v", path, err)
		return func() {}
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		log.Printf("CPU profile: start failed: %v", err)
		_ = f.Close()
		return func() {}
	}
	log.Printf("CPU profile: writing to %s", path)
	return func() {
		pprof.StopCPUProfile()
		if err := f.Close(); err != nil {
			log.Printf("CPU profile: close failed: %v", err)
		}
	}
}
