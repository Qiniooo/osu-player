package osu

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OszLoader 负责加载和解析 .osz 文件。
// .osz 文件本质上是 ZIP 归档，内部包含：
//   - .osu 谱面文件（一个或多个难度）
//   - 音频文件（.mp3/.ogg/.wav）
//   - 背景图片（.png/.jpg）
//   - 皮肤资源（可选）
//
// 工作流程：解压 → 遍历文件 → 解析 .osu → 提取音频和背景
type OszLoader struct {
	ExtractDir string // 解压输出目录（相对于工作目录）
}

// NewOszLoader 创建 OSZ 加载器，指定提取目录名。
func NewOszLoader(extractDir string) *OszLoader {
	return &OszLoader{ExtractDir: extractDir}
}

// LoadResult 包含加载 .osz 文件后的结果。
// 包含所有解析后的 mania 谱面、第一个发现的音频文件路径和背景图片路径。
type LoadResult struct {
	Beatmaps    []*Beatmap // 解析出的 mania 谱面列表（Mode=3）
	AudioPath   string     // 第一个找到的音频文件完整路径
	BgImagePath string     // 第一个找到的背景图片完整路径
	ExtractPath string     // 解压目录的完整路径
}

// Load 打开并解压 .osz 文件，解析其中所有 mania 模式的 .osu 谱面。
// 流程：
//  1. 打开 ZIP 读取器
//  2. 创建提取目录（删除已存在的同名目录）
//  3. 遍历 ZIP 内所有文件：
//     a. 提取到磁盘
//     b. .osu 文件 → 解析为 Beatmap（仅保留 Mode=3）
//     c. 音频文件 → 记录第一个
//     d. 图片文件 → 记录第一个
//  4. 如果没有找到 mania 谱面，返回错误
func (l *OszLoader) Load(oszPath string) (*LoadResult, error) {
	r, err := zip.OpenReader(oszPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open .osz file: %w", err)
	}
	defer r.Close()

	// 创建提取目录，完整路径：extractDir/osz文件名_extracted/
	extractPath := filepath.Join(l.ExtractDir, filepath.Base(oszPath)+"_extracted")
	os.RemoveAll(extractPath) // 清理上次残留
	if err := os.MkdirAll(extractPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create extract directory: %w", err)
	}

	result := &LoadResult{
		ExtractPath: extractPath,
	}

	// 遍历 ZIP 内的所有文件
	for _, f := range r.File {
		savePath := filepath.Join(extractPath, f.Name)

		// 创建子目录（如音频文件可能在子目录中）
		if err := os.MkdirAll(filepath.Dir(savePath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory: %w", err)
		}

		// 打开 ZIP 内的文件
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open file in zip: %w", err)
		}

		// 创建磁盘上的输出文件
		outFile, err := os.Create(savePath)
		if err != nil {
			rc.Close()
			return nil, fmt.Errorf("failed to create file: %w", err)
		}

		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to extract file: %w", err)
		}

		// 根据扩展名分类文件
		ext := strings.ToLower(filepath.Ext(f.Name))
		switch ext {
		case ".osu":
			beatmap, err := ParseBeatmapFile(savePath)
			if err != nil {
				fmt.Printf("Warning: failed to parse beatmap %s: %v\n", f.Name, err)
				continue
			}
			// 仅保留 mania 模式（Mode=3）
			if beatmap.Mode == 3 {
				result.Beatmaps = append(result.Beatmaps, beatmap)
			}
		case ".mp3", ".ogg", ".wav":
			if result.AudioPath == "" {
				result.AudioPath = savePath // 记录第一个音频文件
			}
		case ".png", ".jpg", ".jpeg":
			if result.BgImagePath == "" {
				result.BgImagePath = savePath // 记录第一个背景图片
			}
		}
	}

	if len(result.Beatmaps) == 0 {
		return nil, fmt.Errorf("no mania beatmaps found in .osz file")
	}

	// 如果遍历时未找到音频文件，尝试用第一个谱面中声明的 AudioFilename 查找
	if result.AudioPath == "" && result.Beatmaps[0].AudioFilename != "" {
		audioPath := filepath.Join(extractPath, result.Beatmaps[0].AudioFilename)
		if _, err := os.Stat(audioPath); err == nil {
			result.AudioPath = audioPath
		}
	}

	return result, nil
}

// Cleanup 删除解压目录及所有提取的文件。
// 应在程序退出时调用以释放磁盘空间。
func (l *OszLoader) Cleanup(result *LoadResult) {
	if result != nil && result.ExtractPath != "" {
		os.RemoveAll(result.ExtractPath)
	}
}
