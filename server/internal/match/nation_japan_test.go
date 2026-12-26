package match

import "testing"

func TestJapanTransferEffectiveAndReplay(t *testing.T) {
	s := drill()
	s.ms = 1990
	s.second = 1
	s.startTransfer(4, 8, TransferRule{From: "opponent", To: "self", Stat: 0, ToStat: 1, Percent: 20, Ratio: 100, Seconds: 600}, &activation{})
	s.projectTransfers()
	actor, target := s.effective(4), s.effective(8)
	if int(actor.tackle+0.5) != 96 || int(actor.shoot+0.5) != 80 || int(target.shoot+0.5) != 64 || int(target.tackle+0.5) != 80 {
		t.Fatal(actor, target)
	}
	if s.stateAt(4, 601989).stats[1] != 96 || s.stateAt(4, 601990).stats[1] != 80 || s.stateAt(8, 601990).stats[0] != 80 {
		t.Fatal(s.Transfers)
	}
	r := s.replay()
	if len(r.TransferMS) != 2 || r.TransferMS[0] != [2]int{1990, 601990} || r.TransferMS[1] != r.TransferMS[0] {
		t.Fatal(r.TransferMS)
	}
}
