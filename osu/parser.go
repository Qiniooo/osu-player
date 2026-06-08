package osu

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ParseBeatmapFile 解析一个 .osu 谱面文件，返回 Beatmap 结构体。
// 支持解析以下章节：
//   - [General]：音频文件、模式、预览时间
//   - [Metadata]：标题、艺术家、制作者、难度名
//   - [Difficulty]：HP、键位数（CircleSize）、OD、AR
//   - [Events]：背景图片
//   - [TimingPoints]：BPM 和节拍变化
//   - [HitObjects]：击打对象（普通和长按）
//
// 解析完成后自动调用 GetColumn() 计算每个 HitObject 的列索引。
func ParseBeatmapFile(filepath string) (*Beatmap, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to open beatmap file: %w", err)
	}
	defer file.Close()

	beatmap := &Beatmap{}
	scanner := bufio.NewScanner(file)
	var currentSection string

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// 跳过空行和注释行（以 // 开头）
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		// 识别章节头：如 [General]、[Metadata] 等
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = line[1 : len(line)-1]
			continue
		}

		// 根据当前章节名分发到不同的解析函数
		switch currentSection {
		case "General":
			parseGeneral(beatmap, line)
		case "Metadata":
			parseMetadata(beatmap, line)
		case "Difficulty":
			parseDifficulty(beatmap, line)
		case "Events":
			parseEvents(beatmap, line)
		case "TimingPoints":
			parseTimingPoint(beatmap, line)
		case "HitObjects":
			parseHitObject(beatmap, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading beatmap file: %w", err)
	}

	// 解析完成后为所有 HitObject 计算列号
	keyCount := beatmap.GetKeyCount()
	for i := range beatmap.HitObjects {
		beatmap.HitObjects[i].Column = beatmap.HitObjects[i].GetColumn(keyCount)
	}

	return beatmap, nil
}

// parseGeneral 解析 [General] 章节的一行配置。
// 格式：Key: Value
// 支持的键：AudioFilename, AudioLeadIn, PreviewTime, Mode
func parseGeneral(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "AudioFilename":
		b.AudioFilename = value
	case "AudioLeadIn":
		b.AudioLeadIn, _ = strconv.Atoi(value)
	case "PreviewTime":
		b.PreviewTime, _ = strconv.Atoi(value)
	case "Mode":
		b.Mode, _ = strconv.Atoi(value)
	}
}

// parseMetadata 解析 [Metadata] 章节的一行配置。
// 格式：Key: Value
// 支持的键：Title, TitleUnicode, Artist, ArtistUnicode, Creator, Version, BeatmapID, BeatmapSetID
func parseMetadata(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "Title":
		b.Title = value
	case "TitleUnicode":
		b.TitleUnicode = value
	case "Artist":
		b.Artist = value
	case "ArtistUnicode":
		b.ArtistUnicode = value
	case "Creator":
		b.Creator = value
	case "Version":
		b.Version = value
	case "BeatmapID":
		b.BeatmapID, _ = strconv.Atoi(value)
	case "BeatmapSetID":
		b.BeatmapSetID, _ = strconv.Atoi(value)
	}
}

// parseDifficulty 解析 [Difficulty] 章节的一行配置。
// 格式：Key: Value
// 注意：在 mania 模式下，CircleSize 表示键位数（KeyCount），而非圈大小。
func parseDifficulty(b *Beatmap, line string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	switch key {
	case "HPDrainRate":
		b.HPDrainRate, _ = strconv.ParseFloat(value, 64)
	case "CircleSize":
		// osu!mania 中 CircleSize 表示键位数
		val, _ := strconv.ParseFloat(value, 64)
		b.KeyCount = int(val)
	case "OverallDifficulty":
		b.OverallDifficulty, _ = strconv.ParseFloat(value, 64)
	case "ApproachRate":
		b.ApproachRate, _ = strconv.ParseFloat(value, 64)
	}
}

// parseEvents 解析 [Events] 章节的一行事件配置。
// 背景图片事件格式：0,0,"filename.jpg",0,0
// 解析其中的第三个字段（双引号包围的文件名）作为背景图片。
func parseEvents(b *Beatmap, line string) {
	parts := strings.Split(line, ",")
	if len(parts) >= 3 {
		bgFile := strings.Trim(parts[2], "\"")
		if bgFile != "" {
			b.BackgroundImage = bgFile
		}
	}
}

// parseTimingPoint 解析 [TimingPoints] 章节的一行时间点配置。
// 格式：time,beatLength,meter,sampleSet,sampleIndex,volume,uninherited,effects
// 例如：1000,500.0,4,0,0,100,1,0 表示从 1 秒开始 120BPM
func parseTimingPoint(b *Beatmap, line string) {
	parts := strings.Split(line, ",")
	if len(parts) < 8 {
		return
	}

	tp := TimingPoint{}
	tp.Time, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	tp.BeatLength, _ = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	tp.Meter, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	tp.SampleSet, _ = strconv.Atoi(strings.TrimSpace(parts[3]))
	tp.SampleIndex, _ = strconv.Atoi(strings.TrimSpace(parts[4]))
	tp.Volume, _ = strconv.Atoi(strings.TrimSpace(parts[5]))
	uninherited, _ := strconv.Atoi(strings.TrimSpace(parts[6]))
	tp.Uninherited = uninherited == 1 // 1=非继承(BPM点), 0=继承(速度点)
	tp.Effects, _ = strconv.Atoi(strings.TrimSpace(parts[7]))

	b.TimingPoints = append(b.TimingPoints, tp)
}

// parseHitObject 解析 [HitObjects] 章节的一行击打对象配置。
// 格式：x,y,time,type,hitSound,extras
// 对于 hold 音符（Type & 128 != 0），extras 的第一个冒号分隔字段是释放时间。
// 例如普通音符：256,192,5000,1,0,0:0:0:0:
// 例如长按音符：256,192,5000,133,0,7000:0:0:0:
func parseHitObject(b *Beatmap, line string) {
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return
	}

	h := HitObject{}
	h.X, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	h.Y, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	h.HitTime, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	h.Type, _ = strconv.Atoi(strings.TrimSpace(parts[3]))
	h.HitSound, _ = strconv.Atoi(strings.TrimSpace(parts[4]))

	// 检查是否为 hold 音符：Type 的 bit 7（128）表示长按头
	if h.Type&128 != 0 {
		h.IsHold = true
		// 从 extras 字段解析释放时间
		// extras 格式：endTime:sampleSet:additionalSampleSet:customSampleBank:volume
		if len(parts) >= 6 {
			extras := strings.Split(parts[5], ":")
			if len(extras) >= 1 {
				endTime, err := strconv.Atoi(strings.TrimSpace(extras[0]))
				if err == nil {
					h.HoldReleaseTime = endTime
					h.HitEndTime = endTime
				}
			}
		}
	}

	b.HitObjects = append(b.HitObjects, h)
}
