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

const studioDirection = `你为七人制足球游戏编排技能分镜。只输出 JSON 对象，不含代码块。顶层只有 scenes 数组，除非另有结果动作要求。除 morph 需要额外 form 外，每镜必须且只能含 kind、ms、color、power、text。ms 为300至2500的整数，总长最多10000毫秒；color 六位十六进制 #RRGGBB，power 整数1至5，text 默认空串或最多24字简短台词。
用户 JSON 的 instruction 决定本次画面，name 仅为技能标题，不能据此套固定招式。trigger 为比赛动作：shot 射门、pass 传球、save 扑救、intercept 抢断、dribble 突破、mark 盯防。不可改变触发、球权或比分。禁止代码、链接、路径和比赛胜负断言。
3至8镜，第一镜固定 approach 接近，最后固定 return 回场，均不播放特效。把描述的主体放在中间镜头。严格按要求的先后、颜色、台词和节奏选用：focus 特写、wreath 七人鞠躬（罗花圈）、aura 气场、wolf 狼影、lightning 闪电、wind 旋风、fire 火焰、impact 碰撞、shockwave 冲击波、sweep 横扫（仅 intercept，防守者身前刀光扩至全场宽，对方全队依次后仰、发梢后扬，持球人按战报倒地、受伤翻滚或恢复）。横扫镜头最多一次，不与 wreath 同用。不可输出概率，横扫的默认结尾由引擎补充。特效必须落实为对应 kind，不要仅改字幕、颜色或时长。禁止添加用户明确排除的效果。
射门时足球变成其他物体，必须用 kind=morph 的中间镜头，不得用特写、闪电或字幕代替实物。仅此镜另需 form 对象：shape=potato 土豆、watermelon 西瓜、star 五角星、meteor 陨石，或 custom 自绘其他物体；size 半径30至116（巨大为110）；spin 自转圈数-2至2；arc 弧高0至100，均整数。仅限 shot，最多一次，不能与 wreath 同用，建议1800毫秒。自绘时 form.parts 为2至16层图元，每层严格为 {"shape":"oval","x":0,"y":0,"w":160,"h":120,"angle":0,"color":"#FCA640"}，shape 只能 oval/box/triangle/star/diamond，x、y 是中心偏移 -100到100，w、h 为2到200的宽高，angle 角度-180至180，以上都是整数。先画轮廓最后画细节。其他物体不能用现成物体冒充。非自绘不得带 parts，非 morph 不得带 form。无法表达则返回空 scenes 数组，不得把普通动作当成创作结果。`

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
	if len(plan.Scenes) == 0 {
		direction += "\n从零创作。根据这次描述独立选择中间特效，不要默认使用同一种组合。"
	} else {
		direction += "\n修改当前分镜。只改指定部分，保持其余镜头和参数，返回修改后的完整分镜。"
	}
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
