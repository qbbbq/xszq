package game

import "strings"

type PositionOption struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Code  string `json:"code"`
}

var positionOptions = []PositionOption{
	{"前场", "前锋", "CF"}, {"前场", "左边锋", "LW"}, {"前场", "右边锋", "RW"},
	{"中场", "中前卫", "CM"}, {"中场", "边前卫", "WM"}, {"中场", "前腰", "CAM"}, {"中场", "后腰", "CDM"},
	{"后场", "中后卫", "CB"}, {"后场", "左后卫", "LB"}, {"后场", "右后卫", "RB"},
	{"门将", "门将", "GK"}, {"特例", "自由人", "CWP"},
}

func PositionOptions() []PositionOption { return append([]PositionOption(nil), positionOptions...) }

func validPositions(values []string) bool {
	if len(values) < 1 || len(values) > 3 {
		return false
	}
	seen := map[string]bool{}
	for _, code := range values {
		if seen[code] || legacyPosition(code) == "" {
			return false
		}
		seen[code] = true
	}
	return true
}

func legacyPosition(code string) string {
	switch code {
	case "CF", "LW", "RW":
		return "FW"
	case "CM", "WM", "CAM", "CDM":
		return "MF"
	case "CB", "LB", "RB", "CWP":
		return "DF"
	case "GK":
		return "GK"
	default:
		return ""
	}
}

func defaultPositions(position string) []string {
	switch position {
	case "FW":
		return []string{"CF"}
	case "MF":
		return []string{"CM"}
	case "DF":
		return []string{"CB"}
	case "GK":
		return []string{"GK"}
	default:
		return []string{}
	}
}

func positionNames(values []string) []string {
	names := make([]string, 0, len(values))
	for _, code := range values {
		for _, option := range positionOptions {
			if option.Code == code {
				names = append(names, option.Name)
				break
			}
		}
	}
	return names
}

func positionAbbreviation(values []string) string { return strings.Join(values, " / ") }
