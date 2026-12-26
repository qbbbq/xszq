package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

// Only use schema names, never echo the submitted values or unknown keys.
type fieldIssue struct {
	name  string
	cause error
}

func (e fieldIssue) Error() string { return e.name + ": " + e.cause.Error() }

func skillFieldMessage(err error) string {
	names := map[string]string{
		"injury_roll_seconds": "受伤翻滚时长（秒）",
		"config":              "技能配置", "contact": "概率与伤害", "effects": "效果", "play": "发动条件", "transfer": "属性掠夺", "rebound": "补射", "control": "控制", "protection": "突破防护",
		"skill": "技能名称", "skill_level": "同版本卡门槛", "skill_description": "技能描述", "trigger": "触发动作", "cooldown": "冷却时间", "chance": "概率", "target": "目标", "count": "人数", "duration": "倒地秒数", "injury": "受伤", "exit": "伤退", "down": "倒地", "loss": "降幅", "yellow": "黄牌", "red": "红牌", "seconds": "持续秒数", "percent": "变化比例", "scope": "范围", "stat": "属性", "kind": "类型", "exclude_keeper": "排除门将", "aim": "射正加成", "goal": "进球加成", "save": "扑救加成", "direct": "直接断球率", "radius": "距离", "ratio": "收益倍率",
	}
	var path []string
	for {
		part, ok := err.(fieldIssue)
		if !ok {
			break
		}
		label := names[part.name]
		if label == "" {
			label = part.name
		}
		path = append(path, label)
		err = part.cause
	}
	if len(path) == 0 {
		path = append(path, "技能配置")
	}
	reason := "格式不正确，请检查该项是否缺失或重复。"
	switch err.Error() {
	case "required", "null":
		reason = "未填写，请补全该项。"
	case "integer", "unsigned":
		reason = "必须填写整数。"
	default:
		var number *strconv.NumError
		if errors.As(err, &number) {
			reason = "请输入有效整数。"
		}
	}
	return strings.Join(path, " · ") + "：" + reason
}

// New formation inputs are nested. Validate the exact JSON schema before typed
// decoding so duplicate keys, null values and case aliases cannot be normalized away.
func strictJSONValue(d *json.Decoder, t reflect.Type, depth int) error {
	if depth > 16 {
		return fmt.Errorf("depth")
	}
	if t.Kind() == reflect.Ptr {
		return strictJSONValue(d, t.Elem(), depth)
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return fmt.Errorf("null")
	}
	switch t.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') {
			return fmt.Errorf("object")
		}
		fields := map[string]reflect.Type{}
		optional := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name != "" && name != "-" {
				fields[name] = f.Type
				optional[name] = f.Tag.Get("optional") == "true"
			}
		}
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			ft, exists := fields[name]
			if !ok || !exists || seen[name] {
				return fmt.Errorf("field")
			}
			seen[name] = true
			if err := strictJSONValue(d, ft, depth+1); err != nil {
				return fieldIssue{name, err}
			}
		}
		if _, err := d.Token(); err != nil {
			return err
		}
		for key := range fields {
			if !seen[key] && !optional[key] {
				return fieldIssue{key, fmt.Errorf("required")}
			}
		}
	case reflect.Slice, reflect.Array:
		if token != json.Delim('[') {
			return fmt.Errorf("array")
		}
		count := 0
		for d.More() {
			count++
			if err := strictJSONValue(d, t.Elem(), depth+1); err != nil {
				return fieldIssue{fmt.Sprintf("第%d项", count), err}
			}
		}
		if t.Kind() == reflect.Array && count != t.Len() {
			return fmt.Errorf("array length")
		}
		_, err = d.Token()
		return err
	case reflect.String:
		if _, ok := token.(string); !ok {
			return fmt.Errorf("string")
		}
	case reflect.Bool:
		if _, ok := token.(bool); !ok {
			return fmt.Errorf("bool")
		}
	case reflect.Int, reflect.Int64:
		n, ok := token.(json.Number)
		if !ok {
			return fmt.Errorf("integer")
		}
		_, err := strconv.ParseInt(string(n), 10, 64)
		return err
	case reflect.Uint64:
		n, ok := token.(json.Number)
		if !ok {
			return fmt.Errorf("unsigned")
		}
		_, err := strconv.ParseUint(string(n), 10, 64)
		return err
	default:
		return fmt.Errorf("unsupported")
	}
	return nil
}

func formationDecode(c *gin.Context, dst any) bool {
	return strictDecode(c, dst, formationFail, "阵型请求体超过 32 KiB")
}

func strictDecode(c *gin.Context, dst any, reject func(*gin.Context, error), tooLarge string) bool {
	return strictDecodeLimit(c, dst, reject, tooLarge, 32768)
}

func strictDecodeLimit(c *gin.Context, dst any, reject func(*gin.Context, error), tooLarge string, limit int64) bool {
	if c.ContentType() != "application/json" {
		reject(c, game.ErrInvalid)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			c.AbortWithStatusJSON(413, gin.H{"error": tooLarge})
		} else {
			reject(c, game.ErrInvalid)
		}
		return false
	}
	if !utf8.Valid(raw) {
		reject(c, game.ErrInvalid)
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := strictJSONValue(d, reflect.TypeOf(dst).Elem(), 0); err != nil {
		if _, skill := dst.(*game.SkillEdit); skill {
			c.AbortWithStatusJSON(400, gin.H{"error": skillFieldMessage(err)})
			return false
		}
		reject(c, game.ErrInvalid)
		return false
	}
	if d.Decode(new(any)) != io.EOF {
		reject(c, game.ErrInvalid)
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		reject(c, game.ErrInvalid)
		return false
	}
	return true
}
