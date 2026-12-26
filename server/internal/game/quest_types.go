package game

type QuestReward struct {
	Kind   string `json:"kind"`
	ID     uint64 `json:"id"`
	Level  int    `json:"level"`
	Amount int64  `json:"amount"`
}
type QuestTask struct {
	ID          string        `json:"id"`
	Category    string        `json:"category"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Metric      string        `json:"metric"`
	Target      int           `json:"target"`
	Activity    int           `json:"activity"`
	Sort        int           `json:"sort"`
	Enabled     bool          `json:"enabled"`
	Resend      bool          `json:"resend"`
	Start       int64         `json:"start"`
	End         int64         `json:"end"`
	Chain       string        `json:"chain"`
	Stage       int           `json:"stage"`
	Rewards     []QuestReward `json:"rewards"`
}
type QuestDraw struct {
	Enabled    bool     `json:"enabled"`
	Count      int      `json:"count"`
	Rounds     int      `json:"rounds"`
	Level      int      `json:"level"`
	Mode       string   `json:"mode"`
	Quality    int      `json:"quality"`
	Guarantees int      `json:"guarantees"`
	Positions  []int    `json:"positions"`
	Repeat     bool     `json:"repeat"`
	Weights    []int    `json:"weights"`
	Pool       []uint64 `json:"pool"`
}
type QuestConfig struct {
	Revision uint64      `json:"revision"`
	Tasks    []QuestTask `json:"tasks"`
	Draw     QuestDraw   `json:"draw"`
}
type QuestCard struct {
	ID      uint64 `json:"id"`
	Quality int    `json:"quality"`
	Level   int    `json:"level"`
}
type QuestRow struct {
	QuestTask
	Progress int    `json:"progress"`
	Claimed  bool   `json:"claimed"`
	Locked   bool   `json:"locked"`
	Period   string `json:"period"`
	Expires  int64  `json:"expires"`
}
type QuestState struct {
	Now            int64       `json:"now"`
	DailyReset     int64       `json:"daily_reset"`
	WeeklyReset    int64       `json:"weekly_reset"`
	DailyActivity  int         `json:"daily_activity"`
	WeeklyActivity int         `json:"weekly_activity"`
	Beginner       bool        `json:"beginner"`
	Tasks          []QuestRow  `json:"tasks"`
	Draw           QuestDraw   `json:"draw"`
	Cards          []QuestCard `json:"cards"`
	Remaining      int         `json:"remaining"`
}
type QuestPayout struct {
	Rewards []QuestReward `json:"rewards"`
	Cards   []QuestCard   `json:"cards"`
}
