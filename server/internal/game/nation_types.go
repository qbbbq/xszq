package game

import "football/internal/match"

type NationSeason struct {
	ID        uint64        `json:"id"`
	Revision  int           `json:"revision"`
	Name      string        `json:"name"`
	Country   string        `json:"country"`
	Flag      string        `json:"flag"`
	Start     int64         `json:"start"`
	End       int64         `json:"end"`
	Status    string        `json:"status"`
	Formation string        `json:"formation"`
	Players   []uint64      `json:"players"`
	Free      int           `json:"free"`
	Limit     int           `json:"limit"`
	Price     int           `json:"price"`
	Levels    []NationLevel `json:"levels"`
	Ranks     []NationPrize `json:"ranks"`
}
type NationLevel struct {
	Enhance int           `json:"enhance"`
	Skill   int           `json:"skill"`
	Fixed   int           `json:"fixed"`
	Percent int           `json:"percent"`
	First   []QuestReward `json:"first"`
	Repeat  []QuestReward `json:"repeat"`
}
type NationPrize struct {
	From    int           `json:"from"`
	To      int           `json:"to"`
	Rewards []QuestReward `json:"rewards"`
}
type NationTeam struct {
	Shape     Formation       `json:"-"`
	Squad     [7]match.Player `json:"-"`
	Formation string          `json:"formation"`
	Country   string          `json:"country"`
	Rating    int             `json:"rating"`
	Players   []NationPlayer  `json:"players"`
}
type NationPlayer struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Position string `json:"position"`
	Quality  int    `json:"quality"`
	Stats    [5]int `json:"stats"`
	Skill    string `json:"skill"`
}
type NationState struct {
	Season    *NationSeason `json:"season"`
	Now       int64         `json:"now"`
	Teams     []NationTeam  `json:"teams"`
	Cleared   int           `json:"cleared"`
	Remaining int           `json:"remaining"`
	Bought    int           `json:"bought"`
}
type NationResult struct {
	Report  *match.Report `json:"report"`
	Rewards []QuestReward `json:"rewards"`
	Mailed  bool          `json:"mailed"`
}
type NationHistory struct {
	Board   []NationRecord `json:"board"`
	Records []NationRecord `json:"records"`
}
type NationRecord struct {
	ID         uint64        `json:"id"`
	OwnerID    uint64        `json:"owner_id"`
	Club       string        `json:"club"`
	Difficulty int           `json:"difficulty"`
	Score      [2]int        `json:"score"`
	Time       int64         `json:"time"`
	Rewards    []QuestReward `json:"rewards"`
	Mailed     bool          `json:"mailed"`
}
