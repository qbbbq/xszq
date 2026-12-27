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
		c.JSON(200, gin.H{"book": b, "ai": cfg.endpoint != "", "provider": cfg.label})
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
			directoryError(c, "请核对分镜，保存最新技能配置，并在实战启用后再发布")
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, b)
	})
	slots := make(chan struct{}, 2)
	g.POST(base+"/generate", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		var in studioPrompt
		if !strictDecode(c, &in, adminFail, "描述过长") {
			return
		}
		in.Prompt = strings.TrimSpace(in.Prompt)
		if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 800 {
			directoryError(c, "请输入 1 至 800 字的动画描述")
			return
		}
		skill, err := s.AnimationSkill(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		plan := game.AnimationPlan{Version: 1, SkillID: id, Trigger: skill.Edit.Config.Trigger, Name: skill.Edit.Skill, Scenes: in.Scenes, Outcomes: in.Outcomes}
		if (len(in.Scenes) > 0 && !plan.Valid()) || (len(in.Scenes) == 0 && in.Outcomes != nil) {
			directoryError(c, "当前分镜不符合时长或动作限制")
			return
		}
		switch in.Mode {
		case "local":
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
		if !plan.Valid() {
			directoryError(c, "分镜越界或总时长超过 10 秒，未替换当前版本")
			return
		}
		c.JSON(200, plan)
	})
}

// Explicit offline storyboard presets, never presented as model results.
func localScenes(in studioPrompt) []game.AnimationScene {
	p := in.Prompt
	frames := in.Scenes
	frame := func(k string, ms int) game.AnimationScene {
		return game.AnimationScene{Kind: k, MS: ms, Power: 3, Color: "#FCB644"}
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
