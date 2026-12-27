package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"football/internal/game"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"
)

// Keep a margin within the football HTTP server's 30-second write deadline.
const studioTimeout = 22 * time.Second

type studioConfig struct {
	endpoint, model, key, label string
	deepseek                    bool
}

func studioSettings() studioConfig {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("SKILL_AI_PROVIDER")))
	key := strings.TrimSpace(os.Getenv("SKILL_AI_KEY"))
	model := strings.TrimSpace(os.Getenv("SKILL_AI_MODEL"))
	endpoint := strings.TrimSpace(os.Getenv("SKILL_AI_URL"))
	switch provider {
	case "deepseek":
		if key == "" {
			return studioConfig{}
		}
		if model == "" {
			model = "deepseek-flash"
		}
		return studioConfig{"https://api.deepseek.com/chat/completions", model, key, "DeepSeek", true}
	case "", "compatible":
		u, err := url.Parse(endpoint)
		if model == "" || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")) {
			return studioConfig{}
		}
		return studioConfig{u.String(), model, key, "兼容模型", false}
	default:
		return studioConfig{}
	}
}

const studioDirection = `你为七人制足球游戏制作比赛内的技能动画。只输出一个 JSON 对象，不使用代码块或额外字段。示例：{"scenes":[{"kind":"approach","ms":850,"color":"#FFB331","power":2,"text":""},{"kind":"wind","ms":950,"color":"#65D7FA","power":3,"text":""},{"kind":"fire","ms":900,"color":"#FF6029","power":5,"text":"破风！"},{"kind":"impact","ms":450,"color":"#FFC14A","power":4,"text":""},{"kind":"return","ms":800,"color":"#FFB331","power":2,"text":""}]}。
用户 JSON 中 name 是技能名，trigger 由比赛决定：shot 射门、pass 传球、save 扑救、intercept 抢断、dribble 突破、mark 盯防。instruction 仅用于美术编排，不得修改触发、球权或比分。scenes 非空时只改指令指定的部分，其他镜头、色值、时长和字幕原样保留，仍返回全组镜头。示例仅表示格式，不要照抄。
3到8镜，开场 approach 接近，收尾 return 回场；中间只能是 focus 特写、wreath 七人鞠躬（罗花圈，建议1900毫秒）、aura 气场、wolf 狼影、lightning 闪电、wind 旋风、fire 火焰、impact 碰撞、shockwave 冲击波。以球场动作衔接特效，铺垫→爆发→迅速回场；不用的特效不要叠加。每镜必须含示例全部字段，ms 为300到2500的整数，合计最多10000毫秒；color 六位十六进制 #RRGGBB，power 整数1至5，text 默认空串或最多24字简短台词。禁止代码、链接、路径和比赛胜负断言。`

type studioError string

func (e studioError) Error() string { return string(e) }

const (
	badModel  studioError = "模型未返回完整的合法分镜，请简化描述后重试"
	slowModel studioError = "模型响应超时，请稍后重试"
)

func modelFailure(ctx context.Context) studioError {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return slowModel
	}
	return "模型连接失败，请检查服务端网络与接口配置"
}

type studioStoryboard struct {
	Scenes   []game.AnimationScene   `json:"scenes"`
	Outcomes *game.AnimationOutcomes `json:"outcomes,omitempty" optional:"true"`
}

func studioModel(ctx context.Context, cfg studioConfig, plan game.AnimationPlan, prompt string) (*studioStoryboard, error) {
	ctx, cancel := context.WithTimeout(ctx, studioTimeout)
	defer cancel()
	if cfg.endpoint == "" {
		return nil, badModel
	}
	if plan.Scenes == nil {
		plan.Scenes = []game.AnimationScene{}
	}
	turn := map[string]any{"name": plan.Name, "trigger": plan.Trigger, "scenes": plan.Scenes, "instruction": prompt}
	direction := studioDirection
	if plan.Outcomes != nil {
		turn["outcomes"] = plan.Outcomes
		direction += `当前含结果动作，请在顶层一并返回 outcomes 对象，完整保留 down 倒地、injury 受伤、exit 伤退。每个结果只有 ms(1000至7000整数)、color、power、text，后三项与分镜规则相同。结果不计入公用镜头时长，未要求改的值保持不变。严禁输出概率和比赛数值。`
	}
	details, _ := json.Marshal(turn)
	body := map[string]any{"model": cfg.model, "messages": []map[string]string{{"role": "system", "content": direction}, {"role": "user", "content": string(details)}}, "response_format": map[string]string{"type": "json_object"}, "max_tokens": 1600}
	if cfg.deepseek {
		body["thinking"] = map[string]string{"type": "disabled"}
	}
	rawRequest, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.endpoint, bytes.NewReader(rawRequest))
	if err != nil {
		return nil, badModel
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.key != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.key)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, modelFailure(ctx)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 401, 403:
		return nil, studioError("模型鉴权失败，请管理员检查模型配置")
	case 402:
		return nil, studioError("模型账户余额不足，请联系管理员")
	case 429:
		return nil, studioError("模型请求过于频繁，请稍后重试")
	case 408, 504:
		return nil, slowModel
	case 400, 404, 422:
		return nil, studioError("模型拒绝请求，请检查模型名称、地址和 JSON 模式")
	default:
		return nil, studioError("模型服务暂不可用，请稍后重试")
	}
	var answer struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil {
		return nil, modelFailure(ctx)
	}
	if len(raw) > 65536 || json.Unmarshal(raw, &answer) != nil || len(answer.Choices) == 0 {
		return nil, badModel
	}
	choice := answer.Choices[0]
	if choice.Finish != "" && choice.Finish != "stop" {
		return nil, badModel
	}
	var output studioStoryboard
	content := choice.Message.Content
	d := json.NewDecoder(strings.NewReader(content))
	d.UseNumber()
	if strictJSONValue(d, reflect.TypeOf(output), 0) != nil || json.Unmarshal([]byte(content), &output) != nil {
		return nil, badModel
	}
	if (output.Outcomes != nil) != (plan.Outcomes != nil) || !output.Outcomes.Valid() {
		return nil, badModel
	}
	return &output, nil
}
