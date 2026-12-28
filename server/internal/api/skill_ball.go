package api

import (
	"football/internal/game"
	"strings"
)

func mentions(p string, terms ...string) bool {
	for _, s := range terms {
		if strings.Contains(p, s) {
			return true
		}
	}
	return false
}
func inferTrigger(p, fallback string) string {
	switch {
	case mentions(p, "射门", "射向球门", "射向对方球门", "打门"):
		return "shot"
	case mentions(p, "横扫", "刀光", "拦截", "抢断"):
		return "intercept"
	case mentions(p, "传球", "传给"):
		return "pass"
	case mentions(p, "扑救", "扑出"):
		return "save"
	case mentions(p, "突破", "过人"):
		return "dribble"
	case mentions(p, "盯防"):
		return "mark"
	}
	return fallback
}
func ballRequest(p string) (shape string, transform bool) {
	p = strings.ToLower(p)
	ball := mentions(p, "足球", "皮球", "球变", "球化", "射门", "射向", "打门", "土豆", "西瓜", "五角星", "陨石")
	for _, verb := range []string{"变成", "变为", "幻化", "变身", "变作", "换成", "改成", "化作", "变换为", "变大成", "化为"} {
		if i := strings.LastIndex(p, verb); i >= 0 {
			before := p[:i]
			p = p[i+len(verb):]
			transform = true
			if strings.HasSuffix(before, "不要") || strings.HasSuffix(before, "别") || strings.HasSuffix(before, "不再") || mentions(before, "不要把足球", "不要让足球", "别让足球") {
				p = ""
			}
		}
	}
	for _, pair := range [][2]string{{"土豆", "potato"}, {"马铃薯", "potato"}, {"洋芋", "potato"}, {"potato", "potato"}, {"西瓜", "watermelon"}, {"五角星", "star"}, {"星星", "star"}, {"陨石", "meteor"}} {
		i := strings.LastIndex(p, pair[0])
		if i < 0 {
			continue
		}
		before := p[:i]
		if strings.HasSuffix(before, "不要") || strings.HasSuffix(before, "不是") || strings.HasSuffix(before, "去掉") || strings.HasSuffix(before, "别用") {
			continue
		}
		if transform || mentions(p, "足球", "射门", "射向", "打门", "改成") {
			return pair[1], true
		}
	}
	return "", transform && ball
}
func nativeForm(shape string, p string) game.AnimationScene {
	color := map[string]string{"potato": "#DF9D46", "watermelon": "#65CA62", "star": "#FFCF38", "meteor": "#D46841"}[shape]
	b := &game.BallForm{Shape: shape, Size: 71, Spin: 1, Arc: 56}
	if mentions(p, "巨大", "超大", "硕大", "巨型", "巨无霸", "巨土豆") {
		b.Size = 110
	} else if mentions(p, "微小", "小小", "迷你") {
		b.Size = 38
	}
	return game.AnimationScene{Kind: "morph", MS: 1900, Power: 4, Color: color, Form: b}
}
func morphScenes(in studioPrompt, shape string) []game.AnimationScene {
	frames := in.Scenes
	p := in.Prompt
	if len(frames) == 0 {
		frames = []game.AnimationScene{{Kind: "approach", MS: 630, Color: "#FFE4AD", Power: 3}, {Kind: "return", MS: 480, Color: "#FFE4AD", Power: 3}}
	}
	index := -1
	for i, f := range frames {
		if f.Kind == "morph" {
			index = i
		}
	}
	if index < 0 && shape != "" {
		index = len(frames) - 1
		frames = append(frames, frames[index])
		frames[index] = nativeForm(shape, p)
	}
	if index < 0 {
		return frames
	}
	f := &frames[index]
	if shape != "" && f.Form.Shape != shape {
		*f = nativeForm(shape, p)
	}
	b := f.Form
	switch {
	case mentions(p, "巨大", "巨型", "超大"):
		b.Size = 110
	case mentions(p, "大一点", "再大", "放大"):
		b.Size = min(116, b.Size+18)
	case mentions(p, "小一点", "缩小"):
		b.Size = max(30, b.Size-20)
	}
	switch {
	case mentions(p, "不旋转", "不转"):
		b.Spin = 0
	case mentions(p, "反转", "反向旋转"):
		b.Spin = -1
	case mentions(p, "快速旋转", "高速旋转"):
		b.Spin = 2
	}
	if mentions(p, "高弧", "吊射") {
		b.Arc = 95
	} else if mentions(p, "低平", "贴地") {
		b.Arc = 0
	}
	if mentions(p, "快一点", "更快") {
		f.MS = max(500, f.MS-300)
	}
	in.Scenes = frames
	return localScenes(in)
}

// Reject an ordinary action returned in lieu of an explicitly requested effect.
// Ambiguous edits (removal, caption text, replacement) still go to the editor.
func missingVisual(p string, plan game.AnimationPlan) string {
	if mentions(p, "不要", "别用", "去掉", "删除", "不再", "取消", "换成", "改成", "台词", "字幕", "喊出", "说出", "不带", "没有") {
		return ""
	}
	for _, fx := range [][2]string{{"刀光", "sweep"}, {"横扫", "sweep"}, {"罗花圈", "wreath"}, {"火焰", "fire"}, {"旋风", "wind"}, {"闪电", "lightning"}, {"狼影", "wolf"}, {"冲击波", "shockwave"}} {
		if !strings.Contains(p, fx[0]) {
			continue
		}
		found := false
		for _, f := range plan.Scenes {
			if f.Kind == fx[1] {
				found = true
				break
			}
		}
		if !found {
			return fx[0]
		}
	}
	return ""
}
func nativeLocal(p string) bool {
	return mentions(p, "横扫", "刀光", "花圈", "气场", "狼", "旋风", "火焰", "闪电", "冲击波", "特写", "碰撞")
}
