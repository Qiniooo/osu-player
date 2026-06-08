// main 包是 osu!mania 播放器的入口。
// 程序流程：接收命令行参数中的 .osz 路径 → 解压并解析谱面 →
// 初始化音频上下文 → 启动 Ebitengine 游戏循环。
// 依赖：player（游戏主循环）、ebiten（窗口与渲染）、osu（谱面解析）
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"osu-player/player"
)

// main 是程序入口函数，执行以下步骤：
//  1. 创建日志文件 osu-player.log
//  2. 注册 panic 恢复，崩溃时将堆栈写入日志
//  3. 从命令行参数获取 .osz 文件路径（无参数则使用默认路径）
//  4. 创建 Game 实例（内部完成 .osz 解压、谱面解析、音频初始化）
//  5. 配置 Ebitengine 窗口（800x600，60TPS）
//  6. 启动游戏循环（ebiten.RunGame），循环内处理输入、更新状态、渲染画面
func main() {
	// 1. 创建日志文件，所有 log.Printf/log.Println 输出同时写入文件和 stderr
	logFile, err := os.Create("osu-player.log")
	if err != nil {
		fmt.Printf("Warning: could not create log file: %v\n", err)
	} else {
		log.SetOutput(logFile)
		defer logFile.Close()
	}
	// 2. panic 恢复保护：防止 Ebitengine 崩溃时丢失诊断信息
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC: %v", r)
			if logFile != nil {
				fmt.Fprintf(logFile, "PANIC: %v\n", r)
			} else {
				fmt.Printf("PANIC: %v\n", r)
			}
		}
	}()

	log.Println("Starting osu!mania Player...")

	// 3. 获取 .osz 文件路径：
	//    命令行第一个参数（如 "osu-player song.osz"）或硬编码的默认路径
	oszPath := "767294 saikoro - far in the blue sky.osz"
	if len(os.Args) > 1 {
		oszPath = os.Args[1]
	}

	log.Printf("OSZ path: %s", oszPath)

	// 4. 验证文件存在
	if _, err := os.Stat(oszPath); os.IsNotExist(err) {
		log.Fatalf("File not found: %s", oszPath)
	}

	log.Println("File exists, creating game...")

	// 5. 创建 Game 实例（核心初始化：
	//    - 初始化音频上下文（44100Hz 采样率）
	//    - 加载系统字体（用于文本渲染）
	//    - 解压 .osz 文件到 extracted/ 目录
	//    - 解析所有 .osu 谱面文件，筛选 mania 模式（mode=3）
	//    - 加载音频文件
	//    - 预渲染精灵（轨道线、判定线、音符、进度条）
	game, err := player.NewGame(oszPath)
	if err != nil {
		log.Fatalf("Failed to create game: %v", err)
	}

	log.Println("Game created, configuring window...")

	// 6. 配置窗口参数
	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowTitle("osu!mania Player")
	ebiten.SetWindowResizable(false)
	ebiten.SetTPS(60)

	log.Println("Starting ebiten game loop...")

	// 7. 启动游戏循环（ebiten.RunGame 阻塞执行直到窗口关闭）：
	//    - Update()：每帧处理键盘输入、更新音符状态
	//    - Draw()：每帧绘制背景、轨道、音符、UI
	//    - Layout()：返回固定分辨率 800x600
	if err := ebiten.RunGame(game); err != nil {
		log.Fatalf("Game error: %v", err)
	}

	log.Println("Game exited normally")
	time.Sleep(100 * time.Millisecond) // 等待日志刷新到磁盘
}
