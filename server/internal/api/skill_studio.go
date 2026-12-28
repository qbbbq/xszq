package api

import (
	"errors"
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"strings"
	"unicode/utf8"
)

func registerLiveAnimations(g *gin.RouterGroup, s *game.Service) {
	g.GET("/skill-animations", func(c *gin.Context) {
		items, err := s.LiveAnimations()
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
}

type studioEdit struct {
	Action   string             `json:"action"`
	Revision uint64             `json:"revision"`
	Number   uint64             `json:"number" optional:"true"`
	Prompt   string             `json:"prompt" optional:"true"`
	Plan     game.AnimationPlan `json:"plan" optional:"true"`
}
type studioPrompt struct {
	Name     string                  `json:"name,omitempty" optional:"true"`
	Trigger  string                  `json:"trigger,omitempty" optional:"true"`
	Outcomes *game.AnimationOutcomes `json:"outcomes,omitempty" optional:"true"`
	Prompt   string                  `json:"prompt"`
	Mode     string                  `json:"mode"`
	Scenes   []game.AnimationScene   `json:"scenes"`
}

func registerStudio(g *gin.RouterGroup, s *game.Service) {
	const base = "/skills/:id/animation"
	g.GET(base, func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		b, err := s.AnimationBook(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		cfg := studioSettings()
		c.JSON(200, gin.H{"book": b, "sweep": sweepSample(id), "ai": cfg.endpoint != "", "provider": cfg.label})
	})
	g.PUT(base, func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		var in studioEdit
		if !strictDecode(c, &in, adminFail, "分镜过大") {
			return
		}
		b, err := s.EditAnimation(id, in.Revision, in.Number, in.Action, c.GetString("adminOperator"), in.Prompt, in.Plan)
		if errors.Is(err, game.ErrConflict) {
			c.AbortWithStatusJSON(409, gin.H{"error": "其他人已更新动画，请重新打开工作室后再试"})
			return
		}
		if errors.Is(err, game.ErrInvalid) {
			directoryError(c, "请核对分镜，保存最新技能配置，并在实战启用后再发布。横扫如有伤害，须为单名对位球员、结果互斥、伤退为 0。")
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, b)
	})
	slots := make(chan struct{}, 2)
	generate := func(c *gin.Context) {
		var in studioPrompt
		if !strictDecode(c, &in, adminFail, "描述过长") {
			return
		}
		in.Prompt = strings.TrimSpace(in.Prompt)
		if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 800 {
			directoryError(c, "请输入 1 至 800 字的动画描述")
			return
		}
		plan := game.AnimationPlan{Version: 1, SkillID: 1, Trigger: in.Trigger, Name: strings.TrimSpace(in.Name), Scenes: in.Scenes, Outcomes: in.Outcomes}
		if c.Param("id") != "" {
			id, err := adminID(c.Param("id"))
			if err != nil || in.Name != "" || in.Trigger != "" {
				adminFail(c, game.ErrInvalid)
				return
			}
			skill, err := s.AnimationSkill(id)
			if err != nil {
				adminFail(c, err)
				return
			}
			plan.SkillID = id
			plan.Trigger = skill.Edit.Config.Trigger
			plan.Name = skill.Edit.Skill
		} else {
			if plan.Name == "" {
				plan.Name = "新技能"
			}
			if plan.Trigger == "" || plan.Trigger == "auto" {
				plan.Trigger = inferTrigger(in.Prompt, "shot")
			}
			switch plan.Trigger {
			case "shot", "intercept", "mark", "dribble", "pass", "save":
			default:
				adminFail(c, game.ErrInvalid)
				return
			}
			if utf8.RuneCountInString(plan.Name) > 64 {
				adminFail(c, game.ErrInvalid)
				return
			}
		}
		if (len(in.Scenes) > 0 && !plan.Valid()) || (len(in.Scenes) == 0 && in.Outcomes != nil) {
			directoryError(c, "当前分镜不符合时长或动作限制")
			return
		}
		shape, transform := ballRequest(in.Prompt)
		if transform && plan.Trigger != "shot" {
			directoryError(c, "足球变形需要射门动作。请在新建技能中选择射门，或先调整当前技能的触发动作。")
			return
		}
		native := false
		// Deterministic built-in geometry can be generated without a paid model or
		// a named skill. Do not show this path as a model response in the editor.
		if in.Mode == "local" || in.Mode == "ai" {
			hasForm := false
			for _, s := range in.Scenes {
				hasForm = hasForm || s.Kind == "morph"
			}
			if (shape != "" && (in.Mode == "local" || len(in.Scenes) == 0 && !mentions(in.Prompt, "台词", "字幕", "先出现", "先播放", "然后", "喊出", "说出", "雨滴", "翅膀", "带着"))) || (in.Mode == "local" && hasForm && !transform) {
				plan.Scenes = morphScenes(in, shape)
				native = true
			} else if in.Mode == "local" && transform {
				directoryError(c, "本地还不会画这个物体，请切到 AI 对话生成组合图形，原分镜未变。")
				return
			}
		}
		if !native {
			switch in.Mode {
			case "local":
				if len(in.Scenes) == 0 && !nativeLocal(in.Prompt) {
					directoryError(c, "本地未识别出可绘制的动作，请补充主体或使用 AI 组合图形。未生成通用镜头。")
					return
				}
				plan.Scenes = localScenes(in)
				if len(in.Scenes) == 0 && strings.Contains(in.Prompt, "罗花圈") {
					plan.Outcomes = &game.AnimationOutcomes{
						Down:   game.AnimationEnding{MS: 2400, Color: "#FFCC70", Power: 3},
						Injury: game.AnimationEnding{MS: 4100, Color: "#FF985C", Power: 3},
						Exit:   game.AnimationEnding{MS: 6100, Color: "#F6D3AB", Power: 3},
					}
				}
			case "ai":
				cfg := studioSettings()
				if cfg.endpoint == "" {
					c.AbortWithStatusJSON(503, gin.H{"error": "尚未配置对话模型，请使用本地样例"})
					return
				}
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				default:
					c.AbortWithStatusJSON(429, gin.H{"error": "生成任务繁忙，请稍后重试"})
					return
				}
				storyboard, err := studioModel(c.Request.Context(), cfg, plan, in.Prompt)
				if err != nil {
					msg := badModel
					errors.As(err, &msg)
					c.AbortWithStatusJSON(502, gin.H{"error": string(msg) + "；原分镜未变"})
					return
				}
				plan.Scenes, plan.Outcomes = storyboard.Scenes, storyboard.Outcomes
			default:
				adminFail(c, game.ErrInvalid)
				return
			}
		}
		if transform {
			found := false
			for _, f := range plan.Scenes {
				if f.Kind == "morph" && f.Form != nil && (f.Form.Shape == shape || shape == "" && f.Form.Shape == "custom") {
					found = true
				}
			}
			if !found {
				directoryError(c, "没有生成描述中的变形物体，已保留原分镜。请补充物体的外形或颜色。")
				return
			}
		}
		if missing := missingVisual(in.Prompt, plan); missing != "" {
			directoryError(c, "分镜缺少「"+missing+"」效果，已保留原稿，请调整描述后重试。")
			return
		}
		if plan.HasSweep() {
			if plan.Trigger != "intercept" {
				directoryError(c, "横扫仅用于防守拦截。请将触发动作设为拦截，或在技能管理中新建技能。")
				return
			}
			if plan.Outcomes == nil {
				plan.Outcomes = sweepSample(plan.SkillID).Outcomes
			}
			if !plan.Valid() {
				directoryError(c, "请核对分镜时长。横扫限一次，不能与罗花圈混用。")
				return
			}
		}
		if !plan.Valid() {
			directoryError(c, "分镜越界或总时长超过 10 秒，未替换当前版本")
			return
		}
		if native {
			c.JSON(200, struct {
				game.AnimationPlan
				Renderer string `json:"renderer"`
			}{plan, "native"})
			return
		}
		c.JSON(200, plan)
	}
	g.POST(base+"/generate", generate)
	g.POST("/skill-library/animation/generate", generate)
}

func sweepSample(id uint64) game.AnimationPlan { return game.SweepPlan(id) }

func localScenes(in studioPrompt) []game.AnimationScene {
	p := in.Prompt
	frames := in.Scenes
	frame := func(k string, ms int) game.AnimationScene {
		return game.AnimationScene{Kind: k, MS: ms, Power: 3, Color: "#FCB644"}
	}
	if strings.Contains(p, "横扫") || strings.Contains(p, "刀光") {
		sample := sweepSample(1)
		if len(frames) == 0 {
			frames = sample.Scenes
		} else if !(game.AnimationPlan{Scenes: frames}).HasSweep() {
			at := len(frames) - 1
			frames = append(frames, frames[at])
			frames[at] = sample.Scenes[1]
		}
	}
	if len(frames) == 0 && strings.Contains(p, "罗花圈") {
		frames = []game.AnimationScene{frame("approach", 1350), frame("wreath", 1900), frame("return", 480)}
	}
	if len(frames) == 0 {
		frames = []game.AnimationScene{frame("approach", 1000), frame("focus", 450), frame("impact", 500), frame("return", 900)}
	}
	for _, fx := range []struct {
		label, kind string
		ms          int
	}{{"花圈", "wreath", 1900}, {"气场", "aura", 600}, {"狼", "wolf", 950}, {"旋风", "wind", 950}, {"火焰", "fire", 900}, {"闪电", "lightning", 550}, {"冲击波", "shockwave", 450}} {
		if !strings.Contains(p, fx.label) {
			continue
		}
		found := false
		for _, f := range frames {
			if f.Kind == fx.kind {
				found = true
			}
		}
		if found {
			continue
		}
		at := len(frames) - 1
		for j, f := range frames {
			if f.Kind == "impact" {
				at = j
				break
			}
		}
		frames = append(frames, game.AnimationScene{})
		copy(frames[at+1:], frames[at:])
		frames[at] = frame(fx.kind, fx.ms)
		switch fx.kind {
		case "wind":
			frames[at].Color = "#65D7FA"
		case "fire":
			frames[at].Color = "#FF6029"
		}
	}
	for i := 1; i < len(frames)-1; i++ {
		f := &frames[i]
		switch {
		case strings.Contains(p, "红"):
			f.Color = "#F64438"
		case strings.Contains(p, "蓝"):
			f.Color = "#43A9FF"
		case strings.Contains(p, "紫"):
			f.Color = "#A45CDB"
		}
		if strings.Contains(p, "更强") || strings.Contains(p, "大一点") {
			f.Power = min(5, f.Power+1)
		}
		if strings.Contains(p, "慢一点") {
			f.MS = min(2500, f.MS+200)
		}
	}
	return frames
}
